// Package sandbox runs a bash command inside a fresh, Landlock-sandboxed
// child process.
//
// Crush itself stays unrestricted. A Landlock domain is irreversible once
// applied and is inherited by every thread and child, so it must never be
// applied to the long-lived Crush process. Instead every external command is
// re-executed through the hidden "__sandbox-run" entry point of the running
// Crush binary, which applies the policy to itself and then replaces itself
// with the real command. The command therefore keeps its pid, its session,
// and its stdio, while gaining a policy that lets it read and execute
// anything but write only beneath its working directory, the temporary
// directories, and the package caches.
//
// Yolo mode enables the sandbox, because nothing prompts before a command
// runs there. --i-want-to-die (see [OptOut]) turns it off, and systems
// without Landlock run unrestricted: [Available] reports false and the bash
// tool does not ask for a sandbox at all.
package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	// ChildCommand is the hidden Crush subcommand that applies the sandbox
	// policy and execs the command it was given. It is dispatched in main
	// before any config, database, or UI startup.
	ChildCommand = "__sandbox-run"

	// ErrMarker prefixes the stderr line the child writes when the sandbox
	// itself fails: the policy could not be applied, or the command could
	// not be started. A command that fails inside a working sandbox never
	// produces it, so the marker tells a sandbox failure apart from an
	// ordinary non-zero exit.
	ErrMarker = "CRUSH_SANDBOX_ERR:"

	// specEnv carries the [Spec] to the child.
	specEnv = "CRUSH_SANDBOX_SPEC"

	// optOutEnv carries --i-want-to-die to a detached workspace server,
	// which parses no command line of its own and would otherwise apply
	// the sandbox the user just asked for.
	optOutEnv = "CRUSH_I_WANT_TO_DIE"
)

// optOut records --i-want-to-die for this process and its children.
var optOut atomic.Bool

func init() {
	if v := os.Getenv(optOutEnv); v != "" && v != "0" {
		optOut.Store(true)
	}
}

// OptOut reports whether the user turned the sandbox off with
// --i-want-to-die.
func OptOut() bool { return optOut.Load() }

// SetOptOut records --i-want-to-die and exports it, so a workspace server
// started from this process applies it too.
func SetOptOut(v bool) {
	optOut.Store(v)
	if v {
		_ = os.Setenv(optOutEnv, "1")
		return
	}
	_ = os.Unsetenv(optOutEnv)
}

// Spec is what the parent hands to the child: the command to run once the
// policy is in place, and the policy itself. It travels through the
// environment rather than through arguments so the child's argv stays
// uniform and nothing shows up in process listings beyond the spec.
type Spec struct {
	// Command is the absolute path of the program to exec.
	Command string `json:"command"`
	// Args is the command's full argv. Args[0] is the name the program runs
	// under, as the shell typed it.
	Args []string `json:"args,omitempty"`
	// Dir is the working directory to enter before exec. execve keeps the
	// current directory, so the child has to change it first.
	Dir string `json:"dir,omitempty"`
	// Env is the command's complete environment. Carrying it here keeps the
	// child's own environment free of policy decisions.
	Env []string `json:"env,omitempty"`
	// RWDirs are the only directories the command may modify, the working
	// directory included. Everything else is readable and executable but
	// not writable.
	RWDirs []string `json:"rw_dirs,omitempty"`
}

// WritableRoots returns the directories a command started in workDir may
// modify: workDir itself, the temporary directory, and the caches a
// toolchain needs. Writing to a cache is what keeps a sandboxed build from
// failing outright, and the caches hold nothing worth protecting that the
// command could not already read.
func WritableRoots(workDir string) []string {
	var roots []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		roots = append(roots, filepath.Clean(dir))
	}
	add(workDir)
	add(os.TempDir())
	if cache, err := os.UserCacheDir(); err == nil {
		add(cache)
	}
	add(moduleCacheDir())
	slices.Sort(roots)
	return slices.Compact(roots)
}

// moduleCacheDir returns the Go module cache when it exists. `go build` and
// `go mod download` write there, and it sits outside the caches above unless
// GOMODCACHE places it there.
func moduleCacheDir() string {
	if dir := os.Getenv("GOMODCACHE"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(home, "go", "pkg", "mod")
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return dir
}

// IsSandboxFailure reports whether a command failed in the sandbox itself
// rather than by exiting non-zero, judging by the marker [RunChild] prints.
func IsSandboxFailure(stderr string) bool {
	return strings.Contains(stderr, ErrMarker)
}

// Writable reports whether path may be modified under roots. It exists for
// the files Crush itself opens on a command's behalf, in Crush's own process,
// where no Landlock domain applies; the kernel policy and this check have to
// agree, or a redirection would reach past the sandbox.
//
// A path that does not exist yet is judged by the directory it would be
// created in, symlinks resolved, so a link placed inside a writable
// directory cannot aim a write somewhere else.
func Writable(path string, roots []string) bool {
	resolved := resolveForWrite(path)
	if resolved == "/dev/null" {
		// The one file-level grant the kernel policy makes, for the
		// programs that write there.
		return true
	}
	for _, root := range roots {
		if within(root, resolved) {
			return true
		}
	}
	return false
}

// within reports whether path is root itself or below it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveForWrite resolves path to what a write would actually touch.
func resolveForWrite(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	dir, base := filepath.Split(filepath.Clean(path))
	if resolved, err := filepath.EvalSymlinks(filepath.Clean(dir)); err == nil {
		return filepath.Join(resolved, base)
	}
	return filepath.Clean(path)
}

// WrapCmd rewrites cmd in place so it runs in the sandbox: Path becomes the
// Crush binary started as [ChildCommand], with the original command and its
// policy carried in the environment. Everything else about cmd is left
// alone, so the working directory, stdio, WaitDelay, and the session and
// process group the caller set up all still apply. The command ends up
// running in the child's pid, so process-group cancellation keeps reaching
// it.
func WrapCmd(cmd *exec.Cmd, workDir string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("sandbox: cannot locate the crush binary: %w", err)
	}

	command := cmd.Path
	if !filepath.IsAbs(command) {
		// The shell resolved the command against its own environment, which
		// this process may not share; keep the resolution it made.
		if abs, err := filepath.Abs(command); err == nil {
			command = abs
		}
	}

	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	spec := Spec{
		Command: command,
		Args:    slices.Clone(cmd.Args),
		Dir:     cmd.Dir,
		Env:     env,
		RWDirs:  WritableRoots(workDir),
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return fmt.Errorf("sandbox: encoding the spec: %w", err)
	}

	childEnv := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, specEnv+"=")
	})
	cmd.Path = self
	cmd.Args = []string{self, ChildCommand}
	cmd.Env = append(childEnv, specEnv+"="+string(raw))
	return nil
}

// RunChild runs the [ChildCommand] entry point and returns the process exit
// code. Crush calls it from main before anything else starts.
func RunChild() int {
	raw := os.Getenv(specEnv)
	if raw == "" {
		return fail(2, "missing "+specEnv+" environment variable")
	}
	var spec Spec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		return fail(2, "parsing the sandbox spec: "+err.Error())
	}
	if spec.Command == "" {
		return fail(2, "the sandbox spec names no command")
	}

	if err := enforce(spec); err != nil {
		return fail(3, "applying the sandbox policy: "+err.Error())
	}

	if spec.Dir != "" {
		// execve keeps the working directory, so enter it here. The policy
		// is already in place, which is why a directory it does not cover
		// is rejected rather than escaping the sandbox.
		if err := os.Chdir(spec.Dir); err != nil {
			return fail(3, "entering "+spec.Dir+": "+err.Error())
		}
	}

	argv := spec.Args
	if len(argv) == 0 {
		argv = []string{spec.Command}
	}
	env := slices.DeleteFunc(slices.Clone(spec.Env), func(kv string) bool {
		return strings.HasPrefix(kv, specEnv+"=")
	})
	if err := execReplace(spec.Command, argv, env); err != nil {
		return fail(127, "executing "+spec.Command+": "+err.Error())
	}
	return 0 // execReplace only returns when it failed
}

// fail writes a marker-prefixed error to stderr and returns the exit code.
func fail(code int, msg string) int {
	fmt.Fprintf(os.Stderr, "%s %s\n", ErrMarker, msg)
	return code
}

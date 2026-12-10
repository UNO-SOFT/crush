package sandbox

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
)

// bwrapEnv marks a process that already runs inside the bubblewrap sandbox.
// Its value is the workspace root the sandbox was built for, so a process
// that asks for a different root is not mistaken for one that is confined.
const bwrapEnv = "CRUSH_BWRAP"

// ErrNoBwrap reports that bubblewrap was asked for but cannot be used.
var ErrNoBwrap = errors.New("bubblewrap (bwrap) is not installed")

// BwrapAvailable reports whether bubblewrap can stand in for Landlock.
// Bubblewrap is Linux only, so a bwrap found on another system does not
// count.
func BwrapAvailable() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := exec.LookPath("bwrap")
	return err == nil
}

// InBwrap reports whether this process already runs inside the bubblewrap
// sandbox built for root. The sandbox is entered by re-exec, so it cannot be
// entered twice: the re-exec has to happen exactly once.
func InBwrap(root string) bool {
	dir, ok := os.LookupEnv(bwrapEnv)
	return ok && dir != "" && filepath.Clean(dir) == filepath.Clean(root)
}

// MarkEnforcing records confinement that was applied outside this process, as
// when Crush re-execed itself under bubblewrap. [Enforcing] answers for the
// permission layer whether the kernel holds the boundary, and for the
// bubblewrap case the answer is yes even though no policy was applied here.
func MarkEnforcing() { enforcing.Store(true) }

// BwrapArgs builds the bubblewrap command line that confines the process
// exe+argv to writing beneath [Workspace.WritableDirs]: everything stays
// readable and executable, and the writable directories are mounted over
// themselves. The caller supplies the binary path so the arguments can be
// built and inspected without running anything.
//
// No pid namespace is created on purpose. If one were, Crush exiting would
// kill every process left inside it, background shells and a detached
// workspace server included.
func (w Workspace) BwrapArgs(exe string, argv []string) []string {
	args := []string{
		"--ro-bind", "/", "/",
		// A fresh /dev, so /dev/null stays writable and the terminal
		// handover that pinentry and SSH askpass dialogs use keeps a
		// /dev/tty. /dev/pts and /dev/shm come with it.
		"--dev", "/dev",
		"--chdir", w.Root,
		"--setenv", bwrapEnv, w.Root,
	}
	cd, err := os.UserConfigDir()
	if err == nil {
		cd = filepath.Join(cd, "crush")
	}
	for _, dir := range w.bwrapBinds() {
		args = append(args, "--bind", dir, dir)
		if cd != "" && dir == cd {
			cd = ""
		}
	}
	if cd != "" {
		os.MkdirAll(cd, 0750)
		args = append(args, "--ro-bind", cd, cd)
	}
	args = append(args, "--", exe)
	return append(args, argv...)
}

// bwrapBinds returns the directories to mount read-write: the writable
// directories that exist on this system, with symlinks resolved so a bind
// lands where the write really goes, which is also where a symlinked
// workspace root points.
func (w Workspace) bwrapBinds() []string {
	dirs := make([]string, 0, len(w.WritableDirs()))
	for _, dir := range w.WritableDirs() {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

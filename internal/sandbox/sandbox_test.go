package sandbox

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMain doubles as the child entry point: a sandboxed test command
// re-executes this test binary, and the sandbox has to be applied before the
// testing framework takes over.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == ChildCommand {
		os.Exit(RunChild())
	}
	os.Exit(m.Run())
}

// specFrom returns the spec carried in env, failing the test when the child
// environment holds none.
func specFrom(t *testing.T, env []string) Spec {
	t.Helper()
	raw, ok := envValue(env, specEnv)
	require.True(t, ok, "child environment carries no spec: %v", env)
	var spec Spec
	require.NoError(t, json.Unmarshal([]byte(raw), &spec))
	return spec
}

func envValue(env []string, key string) (string, bool) {
	for _, kv := range env {
		if value, ok := strings.CutPrefix(kv, key+"="); ok {
			return value, true
		}
	}
	return "", false
}

func TestWrapCmdRewritesCommand(t *testing.T) {
	t.Parallel()

	cmd := exec.Cmd{
		Path:   "/bin/sh",
		Args:   []string{"sh", "-c", "true"},
		Dir:    "/somewhere",
		Env:    []string{"PATH=/bin", "HOME=/home/user"},
		Stdin:  bytes.NewReader(nil),
		Stdout: &bytes.Buffer{},
	}
	workDir := t.TempDir()
	require.NoError(t, WrapCmd(&cmd, workDir))

	self, err := os.Executable()
	require.NoError(t, err)
	require.Equal(t, self, cmd.Path, "the child is Crush itself")
	require.Equal(t, []string{self, ChildCommand}, cmd.Args)
	// The caller's stdio and directory survive, only the program changes.
	require.Equal(t, "/somewhere", cmd.Dir)
	require.NotNil(t, cmd.Stdout)

	spec := specFrom(t, cmd.Env)
	require.Equal(t, "/bin/sh", spec.Command)
	require.Equal(t, []string{"sh", "-c", "true"}, spec.Args)
	require.Equal(t, "/somewhere", spec.Dir)
	require.Equal(t, []string{"PATH=/bin", "HOME=/home/user"}, spec.Env)
	require.True(t, slices.Contains(spec.RWDirs, workDir), "the working directory must be writable: %v", spec.RWDirs)
}

func TestWrapCmdKeepsExistingEnvironment(t *testing.T) {
	t.Parallel()

	cmd := exec.Cmd{Path: "/bin/true", Args: []string{"true"}, Env: []string{"PATH=/bin"}}
	require.NoError(t, WrapCmd(&cmd, t.TempDir()))
	require.Equal(t, "PATH=/bin", cmd.Env[0], "the command keeps its own environment")
	require.Len(t, cmd.Env, 2, "exactly the spec is added")
}

func TestWrapCmdDropsStaleSpec(t *testing.T) {
	t.Parallel()

	cmd := exec.Cmd{
		Path: "/bin/true",
		Args: []string{"true"},
		Env:  []string{specEnv + `={"command":"/bin/false"}`, "PATH=/bin"},
	}
	require.NoError(t, WrapCmd(&cmd, t.TempDir()))
	spec := specFrom(t, cmd.Env)
	require.Equal(t, "/bin/true", spec.Command, "a nested sandbox must not reuse the outer spec")
}

func TestWritableRootsIncludesWorkingDir(t *testing.T) {
	t.Parallel()

	workDir := t.TempDir()
	roots := WritableRoots(workDir)
	require.Contains(t, roots, workDir)
	require.Equal(t, slices.Sorted(slices.Values(roots)), roots, "roots must be sorted for the policy")
	require.Len(t, slices.Compact(slices.Clone(roots)), len(roots), "roots must not repeat")
	require.NotEmpty(t, roots[0], "an empty root would grant the whole filesystem")
}

func TestRunChildWithoutSpecFails(t *testing.T) {
	t.Setenv(specEnv, "")

	require.Equal(t, 2, RunChild(), "a child with no spec must refuse to run anything")
}

func TestIsSandboxFailure(t *testing.T) {
	t.Parallel()

	require.True(t, IsSandboxFailure(ErrMarker+" applying the sandbox policy: nope"))
	require.False(t, IsSandboxFailure("touch: cannot touch '/etc/x': Permission denied"))
}

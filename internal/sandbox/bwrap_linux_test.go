//go:build linux

package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// shortBwrap returns the bubblewrap binary, skipping the test where it cannot
// create a sandbox at all: unprivileged user namespaces are disabled on some
// systems, and bubblewrap is not setuid there.
func shortBwrap(t *testing.T) string {
	t.Helper()

	path, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bubblewrap is not installed")
	}
	if out, err := exec.Command(path,
		"--ro-bind", "/", "/", "--", "/bin/sh", "-c", "true",
	).CombinedOutput(); err != nil {
		t.Skipf("bubblewrap cannot create a sandbox here: %s: %v", out, err)
	}
	return path
}

// TestExecBwrapReExecsOnce follows the whole re-exec: a helper process builds
// the sandbox and replaces itself with bubblewrap, which starts it again. The
// second run is confined, so it can write inside the workspace and nowhere
// else, and it would re-exec itself forever if the marker did not stop it.
func TestExecBwrapReExecsOnce(t *testing.T) {
	shortBwrap(t)

	root := t.TempDir()
	outside := outsideWrite(t)
	self, err := os.Executable()
	require.NoError(t, err)

	cmd := exec.Command(self, "-test.run=TestExecBwrapHelper", "-test.v")
	cmd.Env = append(os.Environ(),
		"CRUSH_BWRAP_TEST_ROOT="+root,
		"CRUSH_BWRAP_TEST_OUTSIDE="+outside,
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.Contains(t, string(out), "helper ok", "the confined run must reach its end: %s", out)
	require.FileExists(t, filepath.Join(root, "inside.txt"))
	require.NoFileExists(t, outside, "a write outside the workspace must be refused")
}

// TestExecBwrapHelper is the process TestExecBwrapReExecsOnce runs twice: first
// to build the sandbox, then inside it.
func TestExecBwrapHelper(t *testing.T) {
	root := os.Getenv("CRUSH_BWRAP_TEST_ROOT")
	if root == "" {
		t.Skip("helper process, started by TestExecBwrapReExecsOnce")
	}
	// The re-execed Crush has already changed into the workspace, and the
	// outer one changes into it before it execs.
	t.Chdir(root)

	if !InBwrap(root) {
		require.NoError(t, (Workspace{Root: root}).ExecBwrap())
		t.Fatal("ExecBwrap returned instead of replacing the process")
	}
	MarkEnforcing()
	require.True(t, Enforcing())

	require.NoError(t, os.WriteFile(filepath.Join(root, "inside.txt"), []byte("hi"), 0o600), "a write in the workspace")
	require.NoError(t, os.WriteFile(os.DevNull, []byte("hi"), 0o600), "a write to /dev/null")

	outside := os.Getenv("CRUSH_BWRAP_TEST_OUTSIDE")
	require.Error(t, os.WriteFile(outside, []byte("hi"), 0o600), "a write outside the workspace")

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	require.Error(t, os.WriteFile(filepath.Join(home, ".crush-bwrap-test-file"), []byte("hi"), 0o600), "a write in the home directory")

	t.Log("helper ok")
}

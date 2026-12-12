//go:build linux

package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestConfineHelper is the process the test below confines: a Landlock domain
// cannot be relaxed, so the policy has to be applied to a process of its own
// rather than to the test binary that runs the rest of the suite.
func TestConfineHelper(t *testing.T) {
	root := os.Getenv("SANDBOX_TEST_ROOT")
	if root == "" {
		t.Skip("helper process, started by TestApplyConfinesTheProcess")
	}
	outside := os.Getenv("SANDBOX_TEST_OUTSIDE")

	require.NoError(t, Workspace{Root: root}.Apply())
	require.True(t, Enforcing())

	// The project is writable, as is /dev/null and the temporary directory.
	require.NoError(t, os.WriteFile(filepath.Join(root, "inside.txt"), []byte("hi"), 0o600), "a write in the workspace")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "new", "dir"), 0o755), "a new directory in the workspace")
	require.NoError(t, os.WriteFile(filepath.Join(root, "new", "dir", "file.txt"), []byte("hi"), 0o600), "a file in a new directory")
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err, "a write to /dev/null")
	require.NoError(t, devNull.Close())

	// Reading anywhere stays allowed, the home directory included.
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	_, err = os.ReadDir(home)
	require.NoError(t, err, "reading the home directory")

	// Writing outside the workspace is what the policy refuses: the home
	// directory, which is readable but not writable, and any other place.
	require.Error(t, os.WriteFile(outside, []byte("hi"), 0o600), "a write outside the workspace")
	require.Error(t, os.WriteFile(filepath.Join(home, ".crush-workspace-test-file"), []byte("hi"), 0o600), "a write in the home directory")

	t.Log("helper ok")
}

func TestApplyConfinesTheProcess(t *testing.T) {
	if !Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	root := t.TempDir()
	outside := outsideWrite(t)
	self, err := os.Executable()
	require.NoError(t, err)

	cmd := exec.Command(self, "-test.run=TestConfineHelper", "-test.v")
	cmd.Env = append(os.Environ(),
		"SANDBOX_TEST_ROOT="+root,
		"SANDBOX_TEST_OUTSIDE="+outside,
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.True(t, strings.Contains(string(out), "helper ok"), "the helper must reach its end: %s", out)
	require.NoFileExists(t, outside, "the refused write must not have created a file")
	require.FileExists(t, filepath.Join(root, "inside.txt"))
}

// outsideWrite returns a path the policy does not make writable: a directory
// under the home directory, which stays read-only. The test skips when the
// home directory is itself inside a writable root.
func outsideWrite(t *testing.T) string {
	t.Helper()

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory to test an outside write against")
	}
	// The environment-derived roots are what matter here: the workspace
	// itself is the root the test chooses, and is not part of this check.
	for _, root := range (Workspace{}).WritableDirs() {
		if rel, err := filepath.Rel(root, home); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Skipf("home %s is inside writable root %s", home, root)
		}
	}

	dir, err := os.MkdirTemp(home, ".crush-workspace-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "file.txt")
}

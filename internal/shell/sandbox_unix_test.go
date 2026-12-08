//go:build !windows

package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/sandbox"
	"github.com/stretchr/testify/require"
)

// TestMain doubles as the child entry point for sandboxed commands: a
// sandboxed command re-executes this test binary, which has to apply the
// policy before the testing framework starts.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == sandbox.ChildCommand {
		os.Exit(sandbox.RunChild())
	}
	os.Exit(m.Run())
}

// unwritable returns a directory the sandbox does not make writable,
// skipping when there is none (for example when $HOME sits under /tmp).
func unwritable(t *testing.T) string {
	t.Helper()

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory to test an outside write against")
	}
	for _, root := range sandbox.WritableRoots("") {
		rel, err := filepath.Rel(root, home)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Skipf("home %s is inside writable root %s", home, root)
		}
	}
	dir, err := os.MkdirTemp(home, ".crush-shell-sandbox-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestSandboxedShellAllowsWritesInWorkingDir(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	dir := t.TempDir()
	sh := NewShell(&Options{WorkingDir: dir, Sandbox: true})

	stdout, stderr, err := sh.Exec(t.Context(), "echo hi > inside.txt && cat inside.txt")
	require.NoError(t, err, stderr)
	require.Equal(t, "hi\n", stdout)
	require.FileExists(t, filepath.Join(dir, "inside.txt"))
}

// TestSandboxedShellDeniesRedirectionOutside covers the interpreter's own
// opens: a redirection is opened inside Crush, where the kernel policy does
// not reach, so it has to be refused by the write-surface check.
func TestSandboxedShellDeniesRedirectionOutside(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	outside := filepath.Join(unwritable(t), "file.txt")
	sh := NewShell(&Options{WorkingDir: t.TempDir(), Sandbox: true})

	_, stderr, err := sh.Exec(t.Context(), "echo hi > "+outside)
	require.Error(t, err, stderr)
	require.Contains(t, strings.ToLower(stderr), "permission denied")
	require.NoFileExists(t, outside)
}

// TestSandboxedShellDeniesChildWriteOutside covers a command that writes by
// itself, which the kernel policy refuses rather than the check above.
func TestSandboxedShellDeniesChildWriteOutside(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	outside := filepath.Join(unwritable(t), "file.txt")
	sh := NewShell(&Options{WorkingDir: t.TempDir(), Sandbox: true})

	_, stderr, err := sh.Exec(t.Context(), "sh -c 'echo hi > "+outside+"'")
	require.Error(t, err, stderr)
	require.Contains(t, strings.ToLower(stderr), "permission denied")
	require.NoFileExists(t, outside)
}

func TestSandboxedShellAllowsDevNull(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	sh := NewShell(&Options{WorkingDir: t.TempDir(), Sandbox: true})
	_, stderr, err := sh.Exec(t.Context(), "echo hi > /dev/null")
	require.NoError(t, err, stderr)
}

func TestUnsandboxedShellWritesAnywhere(t *testing.T) {
	sh := NewShell(&Options{WorkingDir: t.TempDir()})

	outside := filepath.Join(unwritable(t), "file.txt")
	t.Cleanup(func() { _ = os.Remove(outside) })
	_, stderr, err := sh.Exec(t.Context(), "echo hi > "+outside)
	require.NoError(t, err, stderr)
	require.FileExists(t, outside)
}

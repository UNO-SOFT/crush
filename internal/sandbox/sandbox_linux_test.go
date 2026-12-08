//go:build linux

package sandbox

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// runSandboxed runs shellSource as a sandboxed command whose working
// directory is workDir, returning its combined output and exit error.
func runSandboxed(t *testing.T, workDir, shellSource string) (string, error) {
	t.Helper()

	sh, err := exec.LookPath("sh")
	require.NoError(t, err)

	cmd := exec.Cmd{
		Path: sh,
		Args: []string{"sh", "-c", shellSource},
		Env:  os.Environ(),
		Dir:  workDir,
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	require.NoError(t, WrapCmd(&cmd, workDir))
	err = cmd.Run()
	return out.String(), err
}

// outsideDir creates a directory no sandbox policy makes writable and
// returns it. The write surface is the working directory plus the temporary
// and cache directories, so anywhere else under $HOME will do; the test
// skips when $HOME is itself inside one of those.
func outsideDir(t *testing.T) string {
	t.Helper()

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory to test an outside write against")
	}
	for _, root := range WritableRoots("") {
		if within(root, home) {
			t.Skipf("home %s is inside writable root %s", home, root)
		}
	}

	// A fresh directory per test: the tests run in parallel and each removes
	// its own, so a shared name would let one delete the other's parent.
	dir, err := os.MkdirTemp(home, ".crush-sandbox-test-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestSandboxAllowsWritingBelowWorkingDir(t *testing.T) {
	t.Parallel()
	if !Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	out, err := runSandboxed(t, t.TempDir(), "echo hi > file.txt && cat file.txt")
	require.NoError(t, err, out)
	require.Equal(t, "hi\n", out)
}

func TestSandboxAllowsWritingToTempDir(t *testing.T) {
	t.Parallel()
	if !Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	target := filepath.Join(os.TempDir(), "crush-sandbox-test.txt")
	t.Cleanup(func() { _ = os.Remove(target) })
	out, err := runSandboxed(t, t.TempDir(), "echo hi > "+target)
	require.NoError(t, err, out)
	require.FileExists(t, target)
}

func TestSandboxAllowsReadingOutsideWorkingDir(t *testing.T) {
	t.Parallel()
	if !Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	self, err := os.Executable()
	require.NoError(t, err)
	out, err := runSandboxed(t, t.TempDir(), "head -c 1 "+self+" > /dev/null")
	require.NoError(t, err, out)
}

func TestSandboxDeniesWritingOutsideWorkingDir(t *testing.T) {
	t.Parallel()
	if !Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	target := filepath.Join(outsideDir(t), "file.txt")
	out, err := runSandboxed(t, t.TempDir(), "echo hi > "+target)
	require.Error(t, err, out)
	require.Contains(t, out, "Permission denied", "the denial must look like a permission error, not a crash")
	require.NotContains(t, out, ErrMarker, "a denied write is the command failing, not the sandbox failing")
	require.NoFileExists(t, target)
}

// TestUnsandboxedCommandWritesOutsideWorkingDir is the control for the
// denial test above: without the sandbox the same command succeeds, so the
// failure there is the policy's doing and not the filesystem's.
func TestUnsandboxedCommandWritesOutsideWorkingDir(t *testing.T) {
	t.Parallel()

	target := filepath.Join(outsideDir(t), "file.txt")
	t.Cleanup(func() { _ = os.Remove(target) })

	sh, err := exec.LookPath("sh")
	require.NoError(t, err)
	cmd := exec.Cmd{Path: sh, Args: []string{"sh", "-c", "echo hi > " + target}, Dir: t.TempDir()}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	require.NoError(t, cmd.Run(), out.String())
	require.FileExists(t, target)
}

func TestSandboxReportsBrokenSpec(t *testing.T) {
	t.Parallel()

	cmd := exec.Cmd{Path: "/bin/true", Args: []string{"true"}}
	require.NoError(t, WrapCmd(&cmd, t.TempDir()))
	// The child must refuse to run the command rather than run it
	// unsandboxed when the policy cannot be read.
	for i, kv := range cmd.Env {
		if strings.HasPrefix(kv, specEnv+"=") {
			cmd.Env[i] = specEnv + "={"
		}
	}

	out, err := cmd.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(out), ErrMarker, "a broken spec must name the sandbox as the cause")
}

func TestWritable(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	roots := WritableRoots(dir)

	require.True(t, Writable(filepath.Join(dir, "file.txt"), roots), "a new file in the working directory")
	require.True(t, Writable(filepath.Join(dir, "sub", "file.txt"), roots), "a new file in a new subdirectory")
	require.True(t, Writable("/dev/null", roots), "the one file-level grant")
	require.False(t, Writable(filepath.Join(outsideDir(t), "file.txt"), roots), "a file outside the working directory")
	require.False(t, Writable("/etc/profile", roots), "a file outside every root")
}

func TestWritableFollowsSymlinks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	roots := WritableRoots(dir)
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(outsideDir(t), link))
	require.False(t, Writable(filepath.Join(link, "file.txt"), roots), "a link must not smuggle a write out of the working directory")
	require.True(t, Writable(filepath.Join(dir, "not-there", "file.txt"), roots), "a path that does not exist is judged by its directory")
}

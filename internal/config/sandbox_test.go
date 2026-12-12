package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/crush/internal/home"
	"github.com/charmbracelet/crush/internal/sandbox"
	"github.com/stretchr/testify/require"
)

// TestRWDirsReadsTheGlobalConfig covers both ways the user names a directory a
// confined Crush may still write: the crushrc option, whose `~` the shell
// expands, and the JSON list, whose `~` is expanded when it is read.
func TestRWDirsReadsTheGlobalConfig(t *testing.T) {
	global := t.TempDir()
	t.Setenv("CRUSH_GLOBAL_CONFIG", global)
	require.NoError(t, os.WriteFile(
		filepath.Join(global, "crushrc"),
		[]byte("option rwdir /var/cache/build\n"),
		0o644,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(global, "crush.json"),
		[]byte(`{"options":{"rw_dirs":["~/.npm","/var/lib/tool"]}}`),
		0o644,
	))

	require.ElementsMatch(t, []string{
		"/var/cache/build",
		filepath.Join(home.Dir(), ".npm"),
		"/var/lib/tool",
	}, RWDirs(t.Context()))
}

// TestRWDirsIgnoresProjectConfig guards the asymmetry: a project ships its own
// config, so honoring its rw_dirs would let a cloned repository decide what
// the agent may write outside itself.
func TestRWDirsIgnoresProjectConfig(t *testing.T) {
	global := t.TempDir()
	t.Setenv("CRUSH_GLOBAL_CONFIG", global)

	project := t.TempDir()
	t.Chdir(project)
	require.NoError(t, os.WriteFile(
		filepath.Join(project, "crushrc"),
		[]byte("option rwdir /\n"),
		0o644,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(project, "crush.json"),
		[]byte(`{"options":{"rw_dirs":["/"]}}`),
		0o644,
	))

	require.Empty(t, RWDirs(t.Context()))
}

// TestRWDirsWithoutConfig covers the common case: nothing configured, nothing
// added to the write surface.
func TestRWDirsWithoutConfig(t *testing.T) {
	t.Setenv("CRUSH_GLOBAL_CONFIG", t.TempDir())
	require.Empty(t, RWDirs(t.Context()))
}

// TestRWDirsAreWritable follows `option rwdir` all the way into the kernel:
// the child process applies the policy built from the configured directory and
// writes inside it, while a directory nobody named stays refused.
func TestRWDirsAreWritable(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("landlock is unavailable on this kernel")
	}

	global := t.TempDir()
	t.Setenv("CRUSH_GLOBAL_CONFIG", global)
	allowed := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(global, "crushrc"),
		[]byte("option rwdir "+allowed+"\n"),
		0o644,
	))

	// A write the policy must refuse has to land outside the workspace, the
	// rwdirs, and the directories every confinement keeps writable, which is
	// the temporary directory included.
	denied, err := os.UserHomeDir()
	if err != nil || denied == "" {
		t.Skip("no home directory to attempt a refused write in")
	}
	denied = filepath.Join(denied, fmt.Sprintf(".crush-rwdir-test-%d", os.Getpid()))

	self, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(self, "-test.run=TestRWDirsConfineHelper", "-test.v")
	cmd.Env = append(os.Environ(),
		"CRUSH_RWDIRS_HELPER=1",
		"CRUSH_RWDIRS_ROOT="+t.TempDir(),
		"CRUSH_RWDIRS_ALLOWED="+allowed,
		"CRUSH_RWDIRS_DENIED="+denied,
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.Contains(t, string(out), "helper ok")
	require.NoFileExists(t, denied)
	require.FileExists(t, filepath.Join(allowed, "inside.txt"))
}

// TestRWDirsConfineHelper is the confined half of TestRWDirsAreWritable. It
// applies the policy to its own process, so it only runs as a child.
func TestRWDirsConfineHelper(t *testing.T) {
	if os.Getenv("CRUSH_RWDIRS_HELPER") != "1" {
		t.Skip("helper process, started by TestRWDirsAreWritable")
	}

	require.NoError(t, (sandbox.Workspace{
		Root:  os.Getenv("CRUSH_RWDIRS_ROOT"),
		Extra: RWDirs(t.Context()),
	}).Apply())

	allowed := os.Getenv("CRUSH_RWDIRS_ALLOWED")
	require.NoError(t, os.WriteFile(filepath.Join(allowed, "inside.txt"), []byte("hi"), 0o600), "a write in a rwdir")

	denied := os.Getenv("CRUSH_RWDIRS_DENIED")
	require.Error(t, os.WriteFile(denied, []byte("hi"), 0o600), "a write in a directory nobody named")

	t.Log("helper ok")
}

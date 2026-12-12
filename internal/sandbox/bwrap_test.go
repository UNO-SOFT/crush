package sandbox

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBwrapArgsBindsTheWritableSurface(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	extra := t.TempDir()
	args := Workspace{Root: root, Extra: []string{extra}}.BwrapArgs("/usr/bin/crush", []string{"--workspace", root})

	require.True(t, strings.HasPrefix(strings.Join(args, " "), "--ro-bind / /"),
		"everything stays readable and executable: %v", args)
	require.True(t, binds(args, root), "the workspace is writable: %v", args)
	require.True(t, binds(args, extra), "Crush's own directories are writable: %v", args)

	// The command runs after the arguments, so no option can swallow it.
	split := slices.Index(args, "--")
	require.Greater(t, split, 0, "the command must follow an explicit --: %v", args)
	require.Equal(t, []string{"/usr/bin/crush", "--workspace", root}, args[split+1:])

	require.Contains(t, args, bwrapEnv,
		"the re-execed Crush has to know it is already confined: %v", args)
}

func TestBwrapArgsKeepsTheHomeDirectoryReadOnly(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	args := Workspace{Root: root}.BwrapArgs("/usr/bin/crush", nil)

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	if home == "" {
		t.Skip("no home directory to check")
	}
	require.False(t, binds(args, home), "the home directory must stay read-only: %v", args)
	require.False(t, slices.Contains(args, "--unshare-pid"),
		"a pid namespace would kill background work when Crush exits: %v", args)
}

func TestBwrapArgsSkipsMissingDirectories(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	missing := root + "/not-there"
	args := Workspace{Root: root, Extra: []string{missing}}.BwrapArgs("/usr/bin/crush", nil)

	require.False(t, binds(args, missing), "bubblewrap cannot bind a directory that does not exist: %v", args)
	require.True(t, binds(args, root), "the workspace is still writable: %v", args)
}

func TestBwrapArgsResolvesSymlinks(t *testing.T) {
	t.Parallel()

	real := t.TempDir()
	link := t.TempDir() + "/link"
	require.NoError(t, os.Symlink(real, link))

	args := Workspace{Root: link}.BwrapArgs("/usr/bin/crush", nil)

	require.True(t, binds(args, real), "the bind has to land where the write goes: %v", args)
}

func TestInBwrapMatchesTheWorkspace(t *testing.T) {
	root := t.TempDir()
	require.False(t, InBwrap(root), "a process nobody confined is not in bubblewrap")

	t.Setenv(bwrapEnv, root)
	require.True(t, InBwrap(root), "the sandbox names the workspace it was built for")
	require.False(t, InBwrap(root+"/elsewhere"), "a different workspace is not this sandbox")

	t.Setenv(bwrapEnv, "")
	require.False(t, InBwrap(root), "an empty marker confines nothing")
}

// binds reports whether args mount dir read-write.
func binds(args []string, dir string) bool {
	for i := 0; i+2 < len(args); i++ {
		if args[i] == "--bind" && args[i+1] == dir && args[i+2] == dir {
			return true
		}
	}
	return false
}

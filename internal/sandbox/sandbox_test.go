package sandbox

import (
	"os"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnforcingIsOffByDefault(t *testing.T) {
	t.Parallel()

	require.False(t, Enforcing(), "a process that never applied the policy is not confined")
}

func TestWritableDirs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	extra := t.TempDir()
	dirs := Workspace{Root: root, Extra: []string{extra}}.WritableDirs()

	require.Contains(t, dirs, root, "the workspace is writable")
	require.Contains(t, dirs, extra, "Crush's own directories are writable")
	require.Contains(t, dirs, os.TempDir(), "commands need the temporary directory")
	require.NotContains(t, dirs, "", "an empty entry would mean the whole filesystem")

	require.True(t, slices.IsSorted(dirs), "the policy sorts its rules: %v", dirs)
	require.Len(t, slices.Compact(slices.Clone(dirs)), len(dirs), "no directory may repeat: %v", dirs)

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	if home != "" {
		require.NotContains(t, dirs, home, "the home directory stays read-only")
	}
}

func TestWritableDirsSkipsEmptyExtra(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.Equal(t,
		Workspace{Root: root}.WritableDirs(),
		Workspace{Root: root, Extra: []string{"", ""}}.WritableDirs(),
		"an empty extra adds nothing",
	)
}

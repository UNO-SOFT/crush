package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/crush/internal/config"
	"github.com/stretchr/testify/require"
)

func TestStartClean(t *testing.T) {
	// Register every key so the test restores the environment.
	for _, key := range []string{
		"CRUSH_CLEAN", "CRUSH_GLOBAL_CONFIG", "CRUSH_GLOBAL_DATA", "CRUSH_CACHE_DIR",
		"CRUSH_SKILLS_DIR", "CRUSH_DATA_DIR", "CRUSH_CLIENT_SERVER", "CRUSH_CLEAN_LOGINS",
		cleanDirEnv,
	} {
		t.Setenv(key, "/real/user/dir")
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(cleanDir)
		cleanDir = ""
	})

	require.NoError(t, startClean())
	require.DirExists(t, cleanDir)
	require.True(t, config.IsClean())
	require.False(t, clientServerEnabled(nil), "a clean start never shares a server")
	for _, path := range []string{
		config.GlobalConfig(), config.GlobalConfigData(), config.GlobalCacheDir(),
		os.Getenv("CRUSH_DATA_DIR"),
	} {
		rel, err := filepath.Rel(cleanDir, path)
		require.NoError(t, err)
		require.True(t, filepath.IsLocal(rel), "%s is in the scratch directory", path)
	}
	require.Equal(t, []string{filepath.Join(cleanDir, "skills")}, config.GlobalSkillsDirs(nil))
}

// TestStartCleanAfterReExec covers the scratch directory of a Crush that
// replaced its process, as the bubblewrap sandbox does: it adopts the one
// already in the environment, because a second one would sit outside the
// directories its sandbox allows it to write.
func TestStartCleanAfterReExec(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CRUSH_CLEAN", "true")
	t.Setenv(cleanDirEnv, dir)
	t.Cleanup(func() { cleanDir = "" })

	require.NoError(t, startClean())
	require.Equal(t, dir, cleanDir, "the re-execed Crush adopts the scratch directory it was given")
}

func TestCleanConflicts(t *testing.T) {
	for _, flag := range []string{"data-dir", "host", "session", "continue"} {
		annotations := rootCmd.Flags().Lookup(flag).Annotations
		if annotations == nil {
			annotations = rootCmd.PersistentFlags().Lookup(flag).Annotations
		}
		require.Contains(t, annotations["cobra_annotation_mutually_exclusive"], "clean "+flag, flag)
	}
}

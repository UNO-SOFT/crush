package config

import (
	"context"
	"log/slog"

	"github.com/charmbracelet/crush/internal/home"
)

// RWDirs returns the directories the user asked a --workspace confined Crush
// to keep writable: `option rwdir` in the global crushrc, or `rw_dirs` under
// `options` in the global crush.json.
//
// Only the user's own config is read. A project config ships with the
// project, and letting it widen the write surface would mean a cloned
// repository decides where the agent may write outside itself, which is the
// one decision --workspace is meant to take out of its hands.
//
// The sandbox is applied before the configuration is loaded, so this is an
// early read of the global files rather than a lookup in a loaded Config.
func RWDirs(ctx context.Context) []string {
	paths := []string{GlobalConfig(), shellConfigSibling(GlobalConfig())}
	cfg, _, err := loadFromConfigPaths(ctx, paths)
	if err != nil {
		slog.Warn("Failed to read rw_dirs from the global config", "error", err)
		return nil
	}
	if cfg.Options == nil {
		return nil
	}
	dirs := make([]string, 0, len(cfg.Options.RWDirs))
	for _, dir := range cfg.Options.RWDirs {
		if dir = home.Long(dir); dir != "" {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

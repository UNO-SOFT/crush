// Package sandbox confines the whole Crush process: with Linux Landlock, or
// with bubblewrap (bwrap) on a kernel that has no Landlock to offer.
//
// Crush writes to a small, knowable set of places: the project it works in,
// its own config, data, and cache directories, and the temporary and cache
// directories the tools and toolchains running under it need. `--workspace`
// names the project, and the rest is derived here. Once the policy is
// applied, the kernel refuses every write outside that set, for Crush itself
// and for everything it starts: shells, hooks, MCP servers, and the file
// tools, which otherwise run with the user's full authority.
//
// Two consequences are worth stating plainly. The home directory stays
// readable but not writable, so an agent cannot rewrite a shell profile or an
// SSH key even when nothing prompts. And neither a Landlock domain nor a
// bubblewrap mount namespace can be relaxed once applied, so the confinement
// lasts exactly as long as the process: see [Enforcing], which the permission
// layer uses to refuse a mode change that would promise what the kernel would
// not deliver.
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
)

// ErrUnavailable reports that this system cannot confine Crush. Choosing
// --workspace is an explicit request for confinement, so it fails rather
// than quietly running with none.
var ErrUnavailable = errors.New("landlock is not available; it needs Linux with Landlock ABI 3 (Linux 6.2 or later), or bubblewrap (bwrap) where it is not")

// enforcing records whether the policy is in place in this process.
var enforcing atomic.Bool

// Enforcing reports whether this process is confined.
func Enforcing() bool { return enforcing.Load() }

// Workspace is the write surface of a confined Crush.
type Workspace struct {
	// Root is the directory named by --workspace: the project the agent
	// works in, and the directory Crush changes into.
	Root string
	// Extra holds the directories Crush itself writes beyond Root: its
	// config, data, and cache directories, the directory a shared server
	// keeps its socket in, an explicit --data-dir, and the directories the
	// user named with `option rwdir`.
	Extra []string
}

// WritableDirs returns every directory a confined Crush may write. Missing
// paths are skipped by the policy itself, so naming a directory that does
// not exist on this system costs nothing.
func (w Workspace) WritableDirs() []string {
	dirs := []string{w.Root}
	dirs = append(dirs, w.Extra...)
	dirs = append(dirs,
		// Commands and toolchains write here constantly.
		os.TempDir(),
		// A shared server creates its Unix socket here.
		socketDir(),
		// The build cache an agent's `go build` or `cargo check` needs.
		cacheDir(),
		// The Go module cache, which `go mod download` writes and which
		// lives outside the caches above unless GOMODCACHE says otherwise.
		moduleCacheDir(),
	)

	cleaned := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		cleaned = append(cleaned, filepath.Clean(dir))
	}
	slices.Sort(cleaned)
	return slices.Compact(cleaned)
}

// Apply confines this process, and everything it starts from now on, to
// writing beneath [Workspace.WritableDirs]. It must be called before Crush
// opens anything it needs to write.
func (w Workspace) Apply() error {
	if !Available() {
		return ErrUnavailable
	}
	dirs := w.WritableDirs()
	if err := restrict(dirs); err != nil {
		return fmt.Errorf("applying the landlock policy: %w", err)
	}
	enforcing.Store(true)
	return nil
}

// cacheDir returns the directory build caches live in.
func cacheDir() string {
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return dir
	}
	return ""
}

// moduleCacheDir returns the Go module cache when it exists.
func moduleCacheDir() string {
	if dir := os.Getenv("GOMODCACHE"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	dir := filepath.Join(home, "go", "pkg", "mod")
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return dir
}

// socketDir returns the directory a shared server puts its Unix socket in,
// which Crush must be able to create.
func socketDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return os.TempDir()
}

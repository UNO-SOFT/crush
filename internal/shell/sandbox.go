package shell

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/charmbracelet/crush/internal/sandbox"
	"mvdan.cc/sh/v3/interp"
)

// sandboxOpenHandler confines the files the interpreter opens on a command's
// behalf — redirections, input files — to the same write surface sandboxed
// commands get. Those opens happen inside Crush, where no Landlock domain
// applies, so the policy is checked here instead. Without this, `echo x >
// ~/.bashrc` would reach past the sandbox that every external command goes
// through.
func sandboxOpenHandler(workDir string) interp.OpenHandlerFunc {
	roots := sandbox.WritableRoots(workDir)
	return func(ctx context.Context, path string, flag int, perm os.FileMode) (io.ReadWriteCloser, error) {
		full := path
		if full != "" && !filepath.IsAbs(full) {
			full = filepath.Join(interp.HandlerCtx(ctx).Dir, full)
		}
		// A *os.PathError is reported to stderr with exit status 1, which is
		// how a real shell reports a redirection it cannot open.
		if opensForWrite(flag) && !sandbox.Writable(full, roots) {
			return nil, &os.PathError{Op: "open", Path: full, Err: fs.ErrPermission}
		}
		return os.OpenFile(full, flag, perm)
	}
}

// opensForWrite reports whether flag opens the file for modification.
func opensForWrite(flag int) bool {
	return flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0
}

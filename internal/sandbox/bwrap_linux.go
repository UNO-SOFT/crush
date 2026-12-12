//go:build linux

package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// ExecBwrap replaces this process with bubblewrap running it again inside the
// sandbox, so the confinement covers Crush itself and everything it starts,
// and the pid, the session, the stdio, and the exit status stay the caller's.
// The replaced process is marked, so the Crush that bubblewrap starts does not
// re-exec itself a second time: it calls [MarkEnforcing] and goes on.
//
// It does not return on success.
func (w Workspace) ExecBwrap() error {
	path, err := exec.LookPath("bwrap")
	if err != nil {
		return ErrNoBwrap
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding the crush binary: %w", err)
	}
	args := w.BwrapArgs(exe, os.Args[1:])
	if err := syscall.Exec(path, append([]string{path}, args...), os.Environ()); err != nil {
		return fmt.Errorf("starting bubblewrap: %w", err)
	}
	return nil
}

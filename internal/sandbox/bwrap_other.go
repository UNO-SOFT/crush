//go:build !linux

package sandbox

import "errors"

// ErrBwrapNotLinux reports that bubblewrap is a Linux tool.
var ErrBwrapNotLinux = errors.New("bubblewrap only works on Linux")

// ExecBwrap is never reached: [BwrapAvailable] reports false here, so a
// caller that asks for bubblewrap fails before it would re-exec.
func (w Workspace) ExecBwrap() error { return ErrBwrapNotLinux }

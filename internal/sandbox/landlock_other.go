//go:build !linux

package sandbox

import "errors"

// enforce is never reached: only Linux has Landlock, so [Available] reports
// false and the bash tool never asks for a sandbox.
func enforce(Spec) error { return errors.New("landlock is only available on linux") }

// Available reports whether commands can be sandboxed. They cannot here, so
// yolo-mode commands run unrestricted.
func Available() bool { return false }

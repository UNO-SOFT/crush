//go:build !linux

package sandbox

import "errors"

// restrict is never reached: [Available] reports false here, so [Apply]
// fails before the policy would be applied.
func restrict([]string) error { return errors.New("landlock is only available on linux") }

// Available reports whether this system can confine Crush. Only Linux has
// Landlock.
func Available() bool { return false }

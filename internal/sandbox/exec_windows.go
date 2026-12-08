//go:build windows

package sandbox

import "errors"

// execReplace cannot work here: the sandbox exists only where Landlock does,
// so the child is never started on Windows.
func execReplace(string, []string, []string) error {
	return errors.New("not supported on windows")
}

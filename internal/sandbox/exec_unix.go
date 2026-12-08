//go:build !windows

package sandbox

import "syscall"

// execReplace replaces this process with the command, keeping its pid, its
// session, and its stdio. Keeping the pid is what lets the parent cancel a
// command by signalling the process group it started the child in: nothing
// may fork between the two.
func execReplace(path string, argv, env []string) error {
	return syscall.Exec(path, argv, env)
}

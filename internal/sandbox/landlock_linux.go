//go:build linux

package sandbox

import (
	"slices"
	"sync"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

// policyABI is the Landlock ABI level the policy asks for. V3 covers the
// whole file access surface, truncation included, and deliberately stops
// short of V4, which would also restrict TCP and UDP: a sandboxed command
// may still use the network, just as it could before.
var policyABI = landlock.V3

// minABI is the lowest ABI that can express the policy. Below it the
// sandbox is unavailable rather than partial: an ABI 1 or 2 kernel would
// silently allow truncating files the command can otherwise only read.
const minABI = 3

// enforce applies the policy to this process and, through inheritance, to
// everything it starts.
func enforce(spec Spec) error {
	rules := []landlock.Rule{
		// Reading and executing anything is allowed: a command must be able
		// to run the toolchain and read its inputs.
		landlock.RODirs("/").IgnoreIfMissing(),
		// Ordinary programs write to /dev/null (git among them). Grant the
		// file, not the device directory, which would expose the terminal
		// and every other device.
		landlock.RWFiles("/dev/null").IgnoreIfMissing(),
	}
	if dirs := slices.Compact(slices.Sorted(slices.Values(spec.RWDirs))); len(dirs) > 0 {
		// Refer lets a command rename files between writable directories,
		// which sorting a project into subdirectories needs.
		rules = append(rules, landlock.RWDirs(dirs...).WithRefer().IgnoreIfMissing())
	}
	return policyABI.Restrict(rules...)
}

var abiOnce = sync.OnceValue(func() int {
	// Asking for the ABI version creates no ruleset and restricts nothing;
	// it only reports whether this kernel has Landlock at all.
	v, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return 0
	}
	return int(v)
})

// Available reports whether commands can be sandboxed on this kernel.
func Available() bool { return abiOnce() >= minABI }

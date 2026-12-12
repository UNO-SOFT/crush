//go:build linux

package sandbox

import (
	"slices"
	"sync"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

// policyABI is the Landlock ABI level the policy asks for. V3 covers the
// whole file access surface, truncation included, and deliberately stops short
// of V4, which would also restrict TCP and UDP: a confined Crush still talks
// to its providers and to MCP servers over the network.
var policyABI = landlock.V3

// minABI is the lowest ABI that can express the policy. Below it the sandbox
// is unavailable rather than partial: an ABI 1 or 2 kernel would silently
// allow truncating files Crush can otherwise only read.
const minABI = 3

// restrict applies the policy to this process and to every thread in it, so
// that anything it starts inherits the same domain.
func restrict(writable []string) error {
	rules := []landlock.Rule{
		// Reading and executing anything stays allowed. The home directory
		// included: it is readable but, since it is not in the writable set
		// below, not writable.
		landlock.RODirs("/").IgnoreIfMissing(),
		// The two files a confined Crush and the tools under it still have to
		// write: the terminal for its own handover dialogs (pinentry, ssh
		// askpass) and the void every program writes to.
		landlock.RWFiles("/dev/null", "/dev/tty").IgnoreIfMissing(),
	}
	if dirs := slices.Compact(slices.Sorted(slices.Values(writable))); len(dirs) > 0 {
		// Refer lets a command move files between writable directories.
		rules = append(rules, landlock.RWDirs(dirs...).WithRefer().IgnoreIfMissing())
	}
	return policyABI.Restrict(rules...)
}

// Available reports whether this kernel can confine Crush.
func Available() bool { return abi() >= minABI }

var abi = sync.OnceValue(func() int {
	// Asking for the ABI version creates no ruleset and restricts nothing;
	// it only reports whether this kernel has Landlock at all.
	v, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if errno != 0 {
		return 0
	}
	return int(v)
})

//go:build !linux

package sandbox

// sys_other.go -- the sandbox runner only runs on Linux (it relies on process groups, rlimits,
// prctl and /sys/class/net). On other platforms these stubs keep the package building, and
// Supported() reports false so cmd/p2psandbox refuses to start (fail closed).

import (
	"errors"
	"os/exec"
)

const oNoFollow = 0

func setProcAttrs(cmd *exec.Cmd) {}
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
func termGroup(cmd *exec.Cmd) { killGroup(cmd) }
func (r *Runner) reap()       {}

// HardenOptions are the limits Harden applies (Linux only).
type HardenOptions struct{ MaxOpenFiles, MaxFileBytes, MaxProcs uint64 }

// Harden is not available outside Linux.
func Harden(HardenOptions) error { return errors.New("sandbox runner needs Linux") }

// CheckNoNetwork is not available outside Linux.
func CheckNoNetwork() error { return errors.New("sandbox runner needs Linux") }

// Supported reports whether this platform can run the sandbox.
func Supported() bool { return false }

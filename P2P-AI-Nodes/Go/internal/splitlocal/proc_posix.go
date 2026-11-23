//go:build !windows

package splitlocal

// proc_posix.go -- how the helper stops its two children on POSIX.

import (
	"os"
	"os/exec"
	"syscall"
)

// askToStop sends SIGTERM: p2pshard deregisters from the gateway and the tail closes its listener cleanly.
func askToStop(p *os.Process) { _ = p.Signal(syscall.SIGTERM) }

// adopt has nothing to do on POSIX (see prepare for how children follow the helper).
func adopt(*exec.Cmd) {}

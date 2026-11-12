//go:build !linux

package webrunner

// browse_proc_other.go -- the browser job's process handling where Linux process groups do not
// exist. The web runner runs only in a Linux container; this file lets the package build (and
// its tests run) on other systems, where only the child itself is killed.

import "os/exec"

// setProcessGroup does nothing here: exec.CommandContext kills the child at the deadline.
func setProcessGroup(cmd *exec.Cmd) {}

// killProcessGroup kills the child (no-op before Start).
func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

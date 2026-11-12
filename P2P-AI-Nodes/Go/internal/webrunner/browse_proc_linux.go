//go:build linux

package webrunner

// browse_proc_linux.go -- process-group handling for a browser job (browse.go) on Linux.
//
// Playwright MCP starts Chromium, which starts more processes. Killing only the Node.js process
// would leave them running. The child is therefore made the leader of its own process group, and
// the whole group gets SIGKILL when the job ends or its deadline passes.
//
// SECURITY: no browser process outlives its job (CWE-404, CWE-400: no leftover work holding
// memory or connections through the proxy).

import (
	"os/exec"
	"syscall"
)

// setProcessGroup puts the child in a new process group and makes the context's cancel kill it.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		killProcessGroup(cmd)
		return nil
	}
}

// killProcessGroup sends SIGKILL to the child's whole process group (no-op before Start).
func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process != nil && cmd.Process.Pid > 0 {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

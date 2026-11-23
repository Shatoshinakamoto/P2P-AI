//go:build linux

package shard

// prepare_linux.go -- process settings for the resident head on Linux.
// SECURITY: Pdeathsig ends the head if p2pshard itself dies without stopping it, so no orphan keeps the GPU and
// the head's key in use (CWE-404, NIST SC-5).

import (
	"os/exec"
	"syscall"
)

func prepareChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

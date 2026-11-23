//go:build linux

package splitlocal

// proc_linux.go -- children follow the helper: if the helper dies (even by SIGKILL), the kernel sends each child
// SIGTERM, so no stage keeps a GPU busy without its supervisor (CWE-404).

import (
	"os/exec"
	"syscall"
)

func prepare(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} }

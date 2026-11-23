//go:build !linux && !windows

package splitlocal

// proc_bsd.go -- macOS and the BSDs have no parent-death signal; the helper stops its children itself on exit.

import "os/exec"

func prepare(*exec.Cmd) {}

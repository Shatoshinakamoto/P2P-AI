//go:build !linux

package node

// toolhost_other.go - process attributes of the toolkit child outside Linux (see
// toolhost.go). There is no unprivileged network namespace here, so network_isolation
// "auto" runs without one and "required" is refused at start.
//
// TODO(security): on Windows, run the toolkit under a restricted token or AppContainer
// without network capabilities.
//
// Dependencies: Go standard library only (syscall).

import "syscall"

// netIsolationSupported is false: toolProcAttr cannot isolate the network here.
const netIsolationSupported = false

// toolProcAttr returns the SysProcAttr for the toolkit child (none needed here).
func toolProcAttr(isolate bool) *syscall.SysProcAttr { return nil }

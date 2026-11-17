//go:build !linux && !windows

package node

// toolhost_other.go - process attributes of the toolkit child outside Linux and Windows (see
// toolhost.go; macOS and the BSDs). There is no unprivileged network namespace here, so
// network_isolation "auto" runs without one and "required" is refused at start.
//
// TODO(security): on macOS, a sandbox-exec profile without network (deprecated by Apple but
// still shipped) or an App Sandbox helper could isolate the toolkit.
//
// Dependencies: Go standard library only (syscall).

import (
	"errors"
	"io"
	"syscall"
)

// netIsolationSupported is false: toolProcAttr cannot isolate the network here.
const netIsolationSupported = false

// toolProcAttr returns the SysProcAttr for the toolkit child (none needed here).
func toolProcAttr(isolate bool) *syscall.SysProcAttr { return nil }

// containedStart is false: isolation here is a process attribute (toolProcAttr), not a launcher.
const containedStart = false

// containedExtraEnv is only used on Windows.
var containedExtraEnv []string

// startContained is only used on Windows (toolhost_windows.go).
func startContained(bin string, args, env []string, dir, readDir, writeDir string) (procHandle, io.WriteCloser, io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil, nil, errors.New("not supported on this system")
}

//go:build linux

package node

// toolhost_linux.go - process attributes of the toolkit child on Linux (see toolhost.go).
//
// SECURITY controls:
//   - Pdeathsig SIGKILL: the toolkit never outlives the node (CWE-404).
//   - With isolate, a new user and network namespace: the child sees only a loopback
//     interface that is down, so it has no network at all (NIST SC-7, least privilege). The
//     node's own uid and gid are mapped to themselves, so file ownership is unchanged and
//     no privilege is gained; setgroups is denied inside the namespace.
//
// Dependencies: Go standard library only (syscall).

import (
	"errors"
	"io"
	"os"
	"syscall"
)

// netIsolationSupported is true where toolProcAttr can isolate the network.
const netIsolationSupported = true

// toolProcAttr returns the SysProcAttr for the toolkit child.
func toolProcAttr(isolate bool) *syscall.SysProcAttr {
	a := &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if isolate {
		uid, gid := os.Getuid(), os.Getgid()
		a.Cloneflags = syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET
		a.UidMappings = []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}}
		a.GidMappings = []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}}
		a.GidMappingsEnableSetgroups = false
	}
	return a
}

// containedStart is false: isolation here is a process attribute (toolProcAttr), not a launcher.
const containedStart = false

// containedExtraEnv is only used on Windows.
var containedExtraEnv []string

// startContained is only used on Windows (toolhost_windows.go).
func startContained(bin string, args, env []string, dir, readDir, writeDir string) (procHandle, io.WriteCloser, io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil, nil, errors.New("not supported on this system")
}

//go:build windows

package splitlocal

// proc_windows.go -- how the helper starts and stops its two children on Windows.
//
// The children run without a console window and at below-normal priority, so a game or other foreground work on
// the same computer keeps the CPU first (the maintainer games on the PC). The GPUs are still used fully.
// Both children are put in one job object that kills its processes when its last handle closes: when the helper
// ends for any reason (the desktop app stops it, or it crashes), Windows ends the stages too (CWE-404).
// Dependencies: golang.org/x/sys/windows.

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	createNoWindow           = 0x08000000
	belowNormalPriorityClass = 0x00004000
)

var (
	jobOnce sync.Once
	job     windows.Handle
)

func prepare(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | belowNormalPriorityClass}
}

// theJob creates the kill-on-close job once. The handle is never closed on purpose: it closes when the helper
// process ends, which is what ends the children.
func theJob() windows.Handle {
	jobOnce.Do(func() {
		h, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(h)
			return
		}
		job = h
	})
	return job
}

// adopt puts a started child in the job. Best effort: without a job the helper still stops children itself.
func adopt(c *exec.Cmd) {
	j := theJob()
	if j == 0 || c.Process == nil {
		return
	}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(c.Process.Pid))
	if err != nil {
		return
	}
	_ = windows.AssignProcessToJobObject(j, p)
	windows.CloseHandle(p)
}

// askToStop ends the child. Windows has no SIGTERM for a windowless process, so this is a kill; the gateway drops
// the head node after its heartbeat timeout instead of at once.
func askToStop(p *os.Process) { _ = p.Kill() }

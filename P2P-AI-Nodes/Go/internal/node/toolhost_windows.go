//go:build windows

package node

// toolhost_windows.go - starts the workspace toolkit (a Node.js MCP server, toolhost.go) on
// Windows inside an AppContainer with no capabilities, so it has no network at all.
//
// How: a per-user AppContainer profile "P2PAI.Node.Toolkit" is created once (userenv.dll).
// Its SID gets read and execute access to the toolkit folder (and to node.exe when that is
// not already readable by app containers) and modify access to the workspace root, as
// explicit inheritable ACEs. The child is created with CreateProcess and an extended
// startup info that carries SECURITY_CAPABILITIES (the AppContainer SID, zero capabilities)
// and an explicit list of the three pipe handles it may inherit. It starts suspended, is
// put in a job object that kills it when the node exits, and is then resumed.
//
// SECURITY controls:
//   - No network (NIST SC-7, AC-6): an AppContainer without the internetClient,
//     internetClientServer or privateNetworkClientServer capabilities cannot open any
//     connection, loopback included (loopback is blocked for app containers unless an
//     administrator exempts them).
//   - Least privilege on files (CWE-250, CWE-732): an AppContainer can open only objects
//     whose ACL names its SID or ALL APPLICATION PACKAGES; the node grants its SID the two
//     folders the toolkit needs and nothing else, so the user's profile, the node's identity
//     key and its enrollment token are out of reach even if the Node.js permission model
//     were bypassed (defence in depth with --permission).
//   - No inherited handles beyond stdin, stdout and stderr (PROC_THREAD_ATTRIBUTE_HANDLE_LIST,
//     CWE-403); the parent's pipe ends are not inheritable.
//   - The child cannot outlive the node and cannot start other processes: job object with
//     KILL_ON_JOB_CLOSE and an active process limit of 1 (CWE-404, CWE-400). It starts
//     suspended so it never runs outside the job.
//   - No console window (CREATE_NO_WINDOW), and a fixed environment block (toolEnv, CWE-526).
//   - Errors name the failed step and the Windows error code only, never a path (CWE-209).
//
// Dependencies: golang.org/x/sys/windows (already in the module graph through quic-go; the
// Go team's maintained Windows API bindings), and userenv.dll for the AppContainer profile.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// netIsolationSupported is true: the toolkit runs in an AppContainer (startContained).
const netIsolationSupported = true

// containedStart tells toolhost.go to use startContained instead of os/exec when isolating.
const containedStart = true

// toolAppContainer is the AppContainer profile name (per Windows user, created on first use).
const toolAppContainer = "P2PAI.Node.Toolkit"

// procThreadAttributeSecurityCapabilities is PROC_THREAD_ATTRIBUTE_SECURITY_CAPABILITIES.
const procThreadAttributeSecurityCapabilities = 0x00020009

// allAppPackages is the well-known SID S-1-15-2-1 (ALL APPLICATION PACKAGES).
const allAppPackages = "S-1-15-2-1"

// securityCapabilities is SECURITY_CAPABILITIES (winnt.h).
type securityCapabilities struct {
	AppContainerSid *windows.SID
	Capabilities    *windows.SIDAndAttributes
	CapabilityCount uint32
	Reserved        uint32
}

var (
	userenv                      = windows.NewLazySystemDLL("userenv.dll")
	procCreateAppContainerProf   = userenv.NewProc("CreateAppContainerProfile")
	procDeriveAppContainerSidNam = userenv.NewProc("DeriveAppContainerSidFromAppContainerName")

	containerOnce sync.Once
	containerSID  *windows.SID
	containerErr  error
)

// toolProcAttr is used when the toolkit runs without isolation (network_isolation "off", or
// "auto" after the AppContainer failed): no console window.
func toolProcAttr(isolate bool) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// appContainerSID returns the SID of the toolkit's AppContainer profile, creating the
// profile on first use. The SID is kept for the life of the process.
func appContainerSID() (*windows.SID, error) {
	containerOnce.Do(func() {
		name, _ := windows.UTF16PtrFromString(toolAppContainer)
		display, _ := windows.UTF16PtrFromString("P2P-AI node workspace toolkit")
		desc, _ := windows.UTF16PtrFromString("Runs the P2P-AI node's workspace tools without network access")
		var sid *windows.SID
		if err := procCreateAppContainerProf.Find(); err != nil {
			containerErr = errors.New("AppContainers need Windows 8 or later")
			return
		}
		hr, _, _ := procCreateAppContainerProf.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(display)),
			uintptr(unsafe.Pointer(desc)), 0, 0, uintptr(unsafe.Pointer(&sid)))
		// HRESULT_FROM_WIN32(ERROR_ALREADY_EXISTS): the profile is there from an earlier start.
		if uint32(hr) == 0x800700B7 {
			hr, _, _ = procDeriveAppContainerSidNam.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&sid)))
		}
		if uint32(hr) != 0 || sid == nil {
			containerErr = fmt.Errorf("AppContainer profile: HRESULT 0x%08x", uint32(hr))
			return
		}
		// Copy into Go memory and free the system allocation (FreeSid).
		c, err := sid.Copy()
		_ = windows.FreeSid(sid)
		containerSID, containerErr = c, err
	})
	return containerSID, containerErr
}

// hasAllowACE reports whether dacl already holds an explicit allow ACE for sid with all of
// mask and the wanted inheritance, so a restart does not rewrite (and re-propagate) the ACL.
func hasAllowACE(dacl *windows.ACL, sid *windows.SID, mask windows.ACCESS_MASK, inherit uint32) bool {
	if dacl == nil {
		return false
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(dacl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		const inherited = 0x10 // INHERITED_ACE
		if ace.Header.AceFlags&inherited != 0 {
			continue
		}
		aceSID := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		flags := uint32(ace.Header.AceFlags) & 0x3 // OBJECT_INHERIT_ACE | CONTAINER_INHERIT_ACE
		if aceSID.Equals(sid) && ace.Mask&mask == mask && flags&inherit == inherit {
			return true
		}
	}
	return false
}

// grant gives sid the access mask on path through an explicit ACE (inheritable for folders).
// SECURITY: only the AppContainer's own SID is added; existing ACEs are kept as they are.
func grant(path string, sid *windows.SID, mask windows.ACCESS_MASK, inherit uint32, step string) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("%s: read ACL: %w", step, winErrCode(err))
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("%s: read ACL: %w", step, winErrCode(err))
	}
	if hasAllowACE(dacl, sid, mask, inherit) {
		return nil
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{AccessPermissions: mask, AccessMode: windows.GRANT_ACCESS, Inheritance: inherit,
		Trustee: windows.TRUSTEE{TrusteeForm: windows.TRUSTEE_IS_SID, TrusteeType: windows.TRUSTEE_IS_UNKNOWN, TrusteeValue: windows.TrusteeValueFromSID(sid)}}}, dacl)
	if err != nil {
		return fmt.Errorf("%s: build ACL: %w", step, winErrCode(err))
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return fmt.Errorf("%s: set ACL: %w", step, winErrCode(err))
	}
	return nil
}

// readableByAppContainers reports whether path's DACL already lets ALL APPLICATION PACKAGES
// read and execute it (true for node.exe under Program Files).
func readableByAppContainers(path string) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return false
	}
	aap, err := windows.StringToSid(allAppPackages)
	if err != nil {
		return false
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(dacl, i, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		rx := windows.ACCESS_MASK(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(aap) && (ace.Mask&rx == rx || ace.Mask&windows.GENERIC_ALL != 0 || ace.Mask&(windows.GENERIC_READ|windows.GENERIC_EXECUTE) == windows.GENERIC_READ|windows.GENERIC_EXECUTE) {
			return true
		}
	}
	return false
}

// winErrCode keeps only the Windows error number of err (no path, CWE-209).
func winErrCode(err error) error {
	var en syscall.Errno
	if errors.As(err, &en) {
		return fmt.Errorf("error %d", uint32(en))
	}
	return errors.New("error")
}

// containedProc is a toolkit process in an AppContainer and a kill-on-close job.
type containedProc struct {
	mu      sync.Mutex
	process windows.Handle
	job     windows.Handle
	closed  bool
}

// Wait blocks until the process exits, then releases its handles.
func (c *containedProc) Wait() error {
	if _, err := windows.WaitForSingleObject(c.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	_ = windows.GetExitCodeProcess(c.process, &code)
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		_ = windows.CloseHandle(c.process)
		_ = windows.CloseHandle(c.job) // the job has no live process left; closing it ends it
	}
	c.mu.Unlock()
	if code != 0 {
		return fmt.Errorf("exit status %d", code)
	}
	return nil
}

// Kill ends the process (idempotent; a no-op after Wait returned).
func (c *containedProc) Kill() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	return windows.TerminateProcess(c.process, 1)
}

// containedExtraEnv are the variables an AppContainer start needs besides toolEnv.
var containedExtraEnv = []string{"APPDATA", "LOCALAPPDATA", "TEMP", "TMP", "USERPROFILE"}

// containerEnv returns KEY=VALUE for each containedExtraEnv variable the node has.
func containerEnv() []string {
	var out []string
	for _, k := range containedExtraEnv {
		if v := os.Getenv(k); v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// envBlock builds a CreateProcess UTF-16 environment block from KEY=VALUE strings.
func envBlock(env []string) (*uint16, error) {
	var b []uint16
	for _, kv := range env {
		if strings.ContainsRune(kv, 0) || !strings.Contains(kv, "=") {
			return nil, errors.New("bad environment entry")
		}
		u, err := windows.UTF16FromString(kv)
		if err != nil {
			return nil, err
		}
		b = append(b, u...) // UTF16FromString includes the terminating NUL
	}
	b = append(b, 0)
	if len(b) == 1 {
		b = append(b, 0)
	}
	return &b[0], nil
}

// startContained starts bin with args in the toolkit AppContainer. readDir gets read and
// execute access, writeDir modify access (both inheritable). It returns the process and the
// parent's ends of the child's stdin, stdout and stderr pipes.
func startContained(bin string, args, env []string, dir, readDir, writeDir string) (procHandle, io.WriteCloser, io.ReadCloser, io.ReadCloser, error) {
	sid, err := appContainerSID()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	const inherit = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
	rx := windows.ACCESS_MASK(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	if err := grant(readDir, sid, rx, inherit, "toolkit folder"); err != nil {
		return nil, nil, nil, nil, err
	}
	if err := grant(writeDir, sid, rx|windows.FILE_GENERIC_WRITE|windows.DELETE, inherit, "workspace root"); err != nil {
		return nil, nil, nil, nil, err
	}
	if !readableByAppContainers(bin) {
		// node.exe outside Program Files (for example a per-user install): give this one
		// AppContainer read and execute on the program file itself, nothing more. Under
		// Program Files a non-elevated node cannot change the ACL (error 5) and does not need
		// to (ALL APPLICATION PACKAGES may read there), so a refusal is not an error here:
		// CreateProcess fails cleanly if the container really cannot run the program.
		_ = grant(bin, sid, rx, windows.NO_INHERITANCE, "node.exe")
	}

	// Pipes: the child's ends are inheritable, the parent's are not.
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	var inR, inW, outR, outW, errR, errW windows.Handle
	closeAll := func(hs ...windows.Handle) {
		for _, h := range hs {
			if h != 0 {
				_ = windows.CloseHandle(h)
			}
		}
	}
	if err := windows.CreatePipe(&inR, &inW, sa, 0); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("pipes: %w", winErrCode(err))
	}
	if err := windows.CreatePipe(&outR, &outW, sa, 0); err != nil {
		closeAll(inR, inW)
		return nil, nil, nil, nil, fmt.Errorf("pipes: %w", winErrCode(err))
	}
	if err := windows.CreatePipe(&errR, &errW, sa, 0); err != nil {
		closeAll(inR, inW, outR, outW)
		return nil, nil, nil, nil, fmt.Errorf("pipes: %w", winErrCode(err))
	}
	childEnds := []windows.Handle{inR, outW, errW}
	for _, h := range []windows.Handle{inW, outR, errR} {
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, 0); err != nil {
			closeAll(inR, inW, outR, outW, errR, errW)
			return nil, nil, nil, nil, fmt.Errorf("pipes: %w", winErrCode(err))
		}
	}
	fail := func(step string, err error) (procHandle, io.WriteCloser, io.ReadCloser, io.ReadCloser, error) {
		closeAll(inR, inW, outR, outW, errR, errW)
		return nil, nil, nil, nil, fmt.Errorf("%s: %w", step, winErrCode(err))
	}

	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return fail("attribute list", err)
	}
	defer attrs.Delete()
	// SECURITY: the child inherits exactly these three handles (CWE-403).
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&childEnds[0]), uintptr(len(childEnds))*unsafe.Sizeof(childEnds[0])); err != nil {
		return fail("handle list", err)
	}
	// SECURITY: the AppContainer with zero capabilities: no network (NIST SC-7).
	caps := securityCapabilities{AppContainerSid: sid}
	if err := attrs.Update(procThreadAttributeSecurityCapabilities, unsafe.Pointer(&caps), unsafe.Sizeof(caps)); err != nil {
		return fail("security capabilities", err)
	}

	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = inR, outW, errW
	appName, err := windows.UTF16PtrFromString(bin)
	if err != nil {
		return fail("program name", err)
	}
	cmdLine, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{bin}, args...)))
	if err != nil {
		return fail("command line", err)
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return fail("folder", err)
	}
	// Windows rewrites TEMP, TMP and LOCALAPPDATA to the container's own folder and fails
	// CreateProcess with error 203 when they are missing, so they are passed (paths, no
	// secrets; the child sees the container folder, CWE-526).
	envp, err := envBlock(append(append([]string(nil), env...), containerEnv()...))
	if err != nil {
		return fail("environment", err)
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fail("job object", err)
	}
	// SECURITY: the toolkit dies with the node and cannot start other processes (CWE-404, CWE-400).
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return fail("job limits", err)
	}
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED)
	if err := windows.CreateProcess(appName, cmdLine, nil, nil, true, flags, envp, cwd, &si.StartupInfo, &pi); err != nil {
		_ = windows.CloseHandle(job)
		return fail("create process", err)
	}
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		closeAll(pi.Thread, pi.Process, job)
		return fail("assign job", err)
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		closeAll(pi.Thread, pi.Process, job)
		return fail("resume", err)
	}
	_ = windows.CloseHandle(pi.Thread)
	// The child holds its own copies now; close ours so EOF works.
	closeAll(inR, outW, errW)
	proc := &containedProc{process: pi.Process, job: job}
	return proc, os.NewFile(uintptr(inW), "toolkit-stdin"), os.NewFile(uintptr(outR), "toolkit-stdout"), os.NewFile(uintptr(errR), "toolkit-stderr"), nil
}

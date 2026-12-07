//go:build linux

package sandbox

// sys_linux.go -- process isolation helpers for the sandbox runner (Linux only).
//
// Security controls:
//   - Each step runs in its own process group so a timeout kills the whole tree (CWE-400).
//   - After a job, when the runner is PID 1 of its container, every other process in the PID
//     namespace is killed and reaped, so nothing a job started survives it (CWE-404).
//   - Harden() lowers the runner's own limits, which every job process inherits: no core dumps
//     (CWE-528), bounded open files, file size and process count (CWE-770); and marks the runner
//     non-dumpable so a job running as the same UID cannot ptrace it or read /proc/1/mem
//     (CWE-269); and sets no_new_privs so no setuid binary can raise privileges (CWE-250).
//   - CheckNoNetwork() refuses to start when the container has any network interface besides
//     loopback (NIST SC-7: no network by default).
//
// Dependencies: Go standard library (syscall) only.

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const (
	prSetDumpable   = 4  // PR_SET_DUMPABLE
	prSetNoNewPrivs = 38 // PR_SET_NO_NEW_PRIVS
	rlimitNproc     = 6  // RLIMIT_NPROC (not exported by package syscall on every arch)
)

// oNoFollow makes open fail on a symlink in the last path component (CWE-59).
const oNoFollow = syscall.O_NOFOLLOW

func setProcAttrs(cmd *exec.Cmd) {
	// SECURITY: new process group, so killGroup reaches every descendant that stays in it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil && cmd.Process.Pid > 0 {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// termGroup asks the process group to stop (SIGTERM); session stop then kills it after a grace
// period (session.go).
func termGroup(cmd *exec.Cmd) {
	if cmd.Process != nil && cmd.Process.Pid > 0 {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
}

// reap removes every process the job left behind. With KillAll (runner is PID 1 of its own PID
// namespace) kill(-1) reaches every process except the runner itself; then zombies are reaped.
func (r *Runner) reap() {
	if r.Subreaper {
		r.reapDescendants()
		return
	}
	if !r.KillAll {
		return
	}
	_ = syscall.Kill(-1, syscall.SIGKILL)
	for {
		var ws syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
		if pid <= 0 || err != nil {
			return
		}
	}
}

// maxReapRounds bounds the kill loop of reapDescendants: a job that forks while being killed is
// caught in a later round; 50 rounds of SIGKILL is far more than any fork race needs (CWE-400).
const maxReapRounds = 50

// reapDescendants kills every process below the runner and reaps them (native backend). The runner
// is the child subreaper (SetSubreaper), so a job's orphans and double-forked daemons are re-parented
// to it instead of to init and cannot outlive the job (CWE-404, NIST SC-4). Only safe because the
// native runner starts nothing but job processes.
func (r *Runner) reapDescendants() {
	self := os.Getpid()
	for round := 0; round < maxReapRounds; round++ {
		kids := descendants(self)
		for _, pid := range kids {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		for {
			var ws syscall.WaitStatus
			pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
			if pid <= 0 || err != nil {
				break
			}
		}
		if len(kids) == 0 {
			return
		}
	}
}

// descendants lists every process below pid, from /proc/<pid>/task/*/children (Linux 3.5+).
func descendants(pid int) []int {
	var out []int
	queue := []int{pid}
	seen := map[int]bool{pid: true}
	for len(queue) > 0 && len(out) < 65536 {
		p := queue[0]
		queue = queue[1:]
		tasks, _ := os.ReadDir(fmt.Sprintf("/proc/%d/task", p))
		for _, t := range tasks {
			b, err := os.ReadFile(fmt.Sprintf("/proc/%d/task/%s/children", p, t.Name()))
			if err != nil {
				continue
			}
			for _, f := range strings.Fields(string(b)) {
				var c int
				if _, err := fmt.Sscanf(f, "%d", &c); err == nil && c > 0 && !seen[c] {
					seen[c] = true
					out = append(out, c)
					queue = append(queue, c)
				}
			}
		}
	}
	return out
}

// SetSubreaper makes the runner the child subreaper of everything it starts (PR_SET_CHILD_SUBREAPER),
// so reapDescendants can find a job's orphans. Native backend only.
func SetSubreaper() error {
	const prSetChildSubreaper = 36
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); e != 0 {
		return fmt.Errorf("PR_SET_CHILD_SUBREAPER: %w", e)
	}
	return nil
}

// HardenOptions are the limits Harden applies to the runner process (inherited by jobs).
type HardenOptions struct {
	MaxOpenFiles uint64
	MaxFileBytes uint64
	MaxProcs     uint64
}

// Harden applies process-wide restrictions before any job runs. It fails closed: an error means
// the runner must not start.
func Harden(o HardenOptions) error {
	set := func(res int, v uint64) error {
		return syscall.Setrlimit(res, &syscall.Rlimit{Cur: v, Max: v})
	}
	if err := set(syscall.RLIMIT_CORE, 0); err != nil {
		return fmt.Errorf("RLIMIT_CORE: %w", err)
	}
	if err := set(syscall.RLIMIT_NOFILE, o.MaxOpenFiles); err != nil {
		return fmt.Errorf("RLIMIT_NOFILE: %w", err)
	}
	if err := set(syscall.RLIMIT_FSIZE, o.MaxFileBytes); err != nil {
		return fmt.Errorf("RLIMIT_FSIZE: %w", err)
	}
	// MaxProcs 0 = leave RLIMIT_NPROC alone: the native backend runs as the desktop user, whose own
	// programs count against the same limit, so p2p-nativebox sets it per step instead (--nproc).
	if o.MaxProcs > 0 {
		if err := set(rlimitNproc, o.MaxProcs); err != nil {
			return fmt.Errorf("RLIMIT_NPROC: %w", err)
		}
	}
	// SECURITY: no_new_privs is a per-thread flag, and os/exec forks from whichever thread runs
	// the goroutine, so it is set on every thread of the runner (CWE-250). AllThreadsSyscall is
	// unavailable in a cgo build (ENOTSUP); the release build is CGO_ENABLED=0, and the container's
	// no-new-privileges and the confinement helper set it too.
	if _, _, e := syscall.AllThreadsSyscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0); e == syscall.ENOTSUP {
		if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0); e != 0 {
			return fmt.Errorf("PR_SET_NO_NEW_PRIVS: %w", e)
		}
	} else if e != 0 {
		return fmt.Errorf("PR_SET_NO_NEW_PRIVS: %w", e)
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); e != 0 {
		return fmt.Errorf("PR_SET_DUMPABLE: %w", e)
	}
	return nil
}

// CheckNoNetwork returns an error naming the first non-loopback interface, if any.
func CheckNoNetwork() error {
	ents, err := os.ReadDir("/sys/class/net")
	if err != nil {
		return fmt.Errorf("cannot list network interfaces: %w", err)
	}
	for _, e := range ents {
		if e.Name() != "lo" {
			return fmt.Errorf("network interface %q present; the sandbox must run with network_mode: none", e.Name())
		}
	}
	return nil
}

// Supported reports whether this platform can run the sandbox.
func Supported() bool { return true }

// isExecutable reports whether a file found on PATH may be started: a regular file with an exec bit.
func isExecutable(fi os.FileInfo, name string) bool {
	return fi.Mode().IsRegular() && fi.Mode()&0o111 != 0
}

// lookCandidates are the names lookPath tries for name: on Linux only the name itself.
func lookCandidates(name string) []string { return []string{name} }

// hasPathSeparator reports whether argv[0] names a path rather than a command to find on PATH.
func hasPathSeparator(s string) bool { return strings.Contains(s, "/") }

// platformEnv adds nothing on Linux.
func platformEnv(ws string) []string { return nil }

// platformReservedEnv is false on Linux: names are case-sensitive and spec.go reservedEnv already
// refuses the fixed ones.
func platformReservedEnv(k string) bool { return false }

// ownedBy reports whether fi belongs to uid.
func ownedBy(fi os.FileInfo, uid int) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == uid
}

// prepareWorkspace is a no-op on Linux: Landlock, set up by the job helper, limits writes to the workspace.
func prepareWorkspace(string) error { return nil }

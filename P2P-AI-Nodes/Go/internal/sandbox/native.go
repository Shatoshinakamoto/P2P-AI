package sandbox

// native.go -- the built-in native sandbox backend (ADR-057, docs/features/native-sandbox.md): job
// steps run on the volunteer's own computer, confined by the helper program p2p-nativebox
// (P2P-AI-Nodes/nativebox, Rust) instead of a container or VM.
//
// How it fits: with P2P_SANDBOX_BACKEND=linux-native (cmd/p2psandbox), the runner sets
// Runner.NativeBox to the helper's absolute path. Every step is then started as
// `p2p-nativebox exec --workspace <ws> --read <root>... [limits] -- <bin> <argv...>`
// (confineArgv in confine_linux.go): the helper confines itself (Landlock, seccomp, namespaces,
// rlimits) and execs the step in place, so output streaming, sessions and process-group kills work
// exactly as before. NativeCheck runs `p2p-nativebox probe` at start-up and refuses to serve unless
// every required check passes.
//
// Trust boundaries: the helper path and read roots come from the operator (the desktop app writes
// them); the step's argv comes from a gateway-signed job (untrusted) and only ever reaches the
// helper after "--", so it can never be read as a helper option (CWE-88).
//
// Security controls:
//   - Fail closed (NIST SI-6, CA-7): no probe report or a failed required check = the runner exits 2.
//   - Least privilege (NIST AC-6): only the workspace is writable; read roots are an allow-list.
//   - Bounded helper output (CWE-400).
//
// Dependencies: Go standard library only.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Native backend names, as gateways allow-list them (P2P-AI-Nodes/spec/NODE-SPEC.md section 3).
const (
	BackendLinuxNative = "linux-native"
	BackendWindowsMXC  = "windows-mxc"
)

// DefaultNativeReadRoots are the folders and files a step may read and execute when the operator
// sets no P2P_SANDBOX_READ_ROOTS: system programs and libraries, CA certificates, a few harmless
// /etc files tools open at start, /proc and the CPU list. Missing entries are skipped by the helper.
// Not the user's home, not /tmp, not /run (sockets), not /var.
var DefaultNativeReadRoots = []string{
	"/usr", "/bin", "/sbin", "/lib", "/lib64", "/lib32", "/opt", "/etc/ld.so.cache", "/etc/ld.so.conf",
	"/etc/ld.so.conf.d", "/etc/alternatives", "/etc/ssl", "/etc/ca-certificates", "/etc/passwd",
	"/etc/group", "/etc/localtime", "/etc/timezone", "/etc/nsswitch.conf", "/etc/hosts",
	"/etc/os-release", "/etc/gitconfig", "/proc", "/sys/devices/system/cpu",
}

// maxNativeReadRoots matches the helper's limit (spec.rs MAX_READ_ROOTS = 32), less one for the
// helper's own probe entry.
const maxNativeReadRoots = 31

// ParseReadRoots validates a colon-separated read-root list (P2P_SANDBOX_READ_ROOTS).
//
// Security: absolute paths without ".", ".." or empty components, at most 31 (CWE-22, CWE-770);
// "/" alone is refused because it would open the whole disk to every job.
func ParseReadRoots(v string) ([]string, error) {
	if v == "" {
		return append([]string(nil), DefaultNativeReadRoots...), nil
	}
	parts := strings.Split(v, ":")
	if len(parts) > maxNativeReadRoots {
		return nil, errors.New("P2P_SANDBOX_READ_ROOTS may name at most 31 paths")
	}
	for _, p := range parts {
		if !nativePathOK(p) || p == "/" {
			return nil, errors.New("P2P_SANDBOX_READ_ROOTS must be absolute paths (not /), separated by ':'")
		}
	}
	return parts, nil
}

// nativePathOK mirrors the helper's check_path: absolute, no NUL, no ".", ".." or empty segments.
func nativePathOK(p string) bool {
	if p == "" || len(p) > 4096 || p[0] != '/' || strings.ContainsRune(p, 0) {
		return false
	}
	if p == "/" {
		return true
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// nativeArgv is the helper command line for one step: options from the runner, then "--", the
// resolved program and the step's own argv.
//
// SECURITY: the step's argv only ever follows "--" (CWE-88); limits come from the runner's own
// configuration, never from the job.
func (r *Runner) nativeArgv(ws, bin string, argv []string) []string {
	name := "p2p-nativebox"
	if r.NativeBackend == BackendCodexLinux {
		name = CodexLinuxHelperName
	}
	out := []string{name, "exec"}
	// SECURITY: runner configuration only, never anything from the job (CWE-88).
	out = append(out, r.NativeExtra...)
	out = append(out, "--workspace", ws)
	for _, p := range r.NativeReads {
		out = append(out, "--read", p)
	}
	if r.JobMemoryMB > 0 {
		out = append(out, "--mem-mb", strconv.Itoa(r.JobMemoryMB))
	}
	if r.JobProcs > 0 {
		// The helper adds this many to the user's processes running at that moment (spec.rs --nproc).
		out = append(out, "--nproc", strconv.Itoa(r.JobProcs))
	}
	out = append(out, "--", bin)
	return append(out, argv...)
}

// NativeReport is the part of `p2p-nativebox probe` output the runner reads.
type NativeReport struct {
	OK          bool           `json:"ok"`
	Backend     string         `json:"backend"`
	Version     string         `json:"version"`
	Confinement map[string]any `json:"confinement"`
	Checks      []struct {
		Name     string `json:"name"`
		OK       bool   `json:"ok"`
		Required bool   `json:"required"`
	} `json:"checks"`
	Error string `json:"error"`
}

// NativeCheck runs the helper's probe in work with the given read roots and returns its report.
// An error means the backend must not be used (fail closed); the message names the failed checks.
//
// extra are runner-configured options placed right after "probe" (codex-linux: --accept-unfixed-bwrap).
func NativeCheck(helper, work string, reads []string, extra ...string) (*NativeReport, error) {
	// The Codex helper's probe runs bubblewrap and two Codex stages: allow it a little longer.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := append([]string{"probe"}, extra...)
	args = append(args, "--work", work)
	for _, p := range reads {
		args = append(args, "--read", p)
	}
	cmd := exec.CommandContext(ctx, helper, args...)
	// SECURITY: the probe needs nothing from the runner's environment but PATH, which the Codex
	// helper uses to find (and check) the system bubblewrap, exactly as job steps will.
	cmd.Env = []string{}
	if p, ok := os.LookupEnv("PATH"); ok {
		cmd.Env = append(cmd.Env, "PATH="+p)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("native sandbox probe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("native sandbox probe could not start: %w", err)
	}
	// SECURITY: bounded read of the helper's report (CWE-400).
	data, _ := io.ReadAll(io.LimitReader(out, 64<<10))
	_ = cmd.Wait()
	var rep NativeReport
	if json.Unmarshal(data, &rep) != nil {
		return nil, errors.New("native sandbox probe gave no report")
	}
	if !rep.OK {
		var failed []string
		for _, c := range rep.Checks {
			if c.Required && !c.OK {
				failed = append(failed, c.Name)
			}
		}
		msg := rep.Error
		if msg == "" {
			msg = "checks failed: " + strings.Join(failed, ", ")
		}
		return &rep, fmt.Errorf("native sandbox probe: %s", msg)
	}
	return &rep, nil
}

package sandbox

// codex.go -- the platform-independent part of the Codex Windows sandbox backend (ADR-036,
// docs/features/codex-windows-sandbox.md): the backend names the runner reports, and how one job
// step becomes a request for the helper program p2p-winbox-codex.exe.
//
// How it fits: with P2P_SANDBOX_BACKEND=codex-elevated (cmd/p2psandbox, Windows desktops only),
// every step is started through the runner's own "p2psandbox-codex" helper mode (codex_windows.go),
// which builds the request below, runs p2p-winbox-codex.exe, and replays the command's output and
// exit code. The step then runs as Codex's offline sandbox account, not as the desktop user.
//
// Trust boundaries: the step's argv, cwd and env come from a gateway-signed job and are untrusted;
// p2p-winbox-codex.exe validates the request again (contract.rs), so this side only has to build a
// request that is no wider than the job (least privilege, NIST AC-6).
//
// Security controls:
//   - Writable roots: the job's workspace only (CWE-732).
//   - Read roots: the job's fixed PATH folders only (the program's own folder and Windows' folders
//     are added by the helper), at most 15 so the helper's limit of 16 is never hit (CWE-770).
//   - Environment: names the helper refuses (they change how Windows finds code, CWE-426, CWE-427)
//     and names outside its allow-list are dropped, never forwarded.
//   - origin is always "model": the helper then refuses codex-restricted, whatever the caller asks.
//   - network is always false (NIST SC-7).
//
// The same contract (version 1) is spoken by p2p-nativebox.exe for the windows-mxc backend
// (ADR-057, Microsoft MXC ProcessContainer): helperBackend tells the two helpers apart by file name,
// and the request carries that backend name, so each helper only ever gets its own backend.
//
// Dependencies: Go standard library only.

import (
	"encoding/json"
	"strings"
)

// BackendCodexLinux (ADR-039 M11, codex_linux.go) is the backend name a runner reports and gateways allow-list.
const BackendCodexLinux = "codex-linux"

// CodexLinuxHelperName is the helper's file name; the operator's path must end in it.
const CodexLinuxHelperName = "p2p-codexbox-linux"

// Backend names, as the gateway allow-lists them (P2P-AI-Nodes/spec/NODE-SPEC.md section 3).
const (
	BackendVM              = "vm"
	BackendAppContainer    = "appcontainer"
	BackendCodexElevated   = "codex-elevated"
	BackendCodexRestricted = "codex-restricted"
)

// HelperBackend is the backend a Windows step helper serves, chosen by its file name (the runner
// validated the path at start-up): p2p-nativebox.exe serves windows-mxc, anything else (the only
// other accepted helper, p2p-winbox-codex.exe) codex-elevated.
func HelperBackend(helper string) string {
	if strings.EqualFold(baseName(helper), "p2p-nativebox.exe") {
		return BackendWindowsMXC
	}
	return BackendCodexElevated
}

// helperArgs are the helper's arguments for one request on stdin: p2p-nativebox needs its "run"
// subcommand, p2p-winbox-codex reads a request when started without arguments.
func helperArgs(helper string) []string {
	if HelperBackend(helper) == BackendWindowsMXC {
		return []string{"run"}
	}
	return nil
}

// baseName is the last path element for both separators (the helper path is a Windows path, but
// this file is built and tested on Linux too).
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// CodexArgv0 is argv[0] of the helper mode that runs one step through p2p-winbox-codex.exe.
const CodexArgv0 = "p2psandbox-codex"

// codexDeniedEnv are names p2p-winbox-codex refuses (contract.rs DENIED_ENV); the runner's fixed
// environment sets some of them (platformEnv), so they are dropped here instead of failing the step.
var codexDeniedEnv = map[string]bool{
	"CODEX_HOME": true, "COMSPEC": true, "PATHEXT": true, "SYSTEMROOT": true, "WINDIR": true,
	"__COMPAT_LAYER": true, "_NT_SYMBOL_PATH": true, "_NT_ALT_SYMBOL_PATH": true,
}

// codexMaxReadRoots keeps the request inside the helper's list limit (16).
const codexMaxReadRoots = 15

// codexRequest is the helper's request (contract version 1).
type codexRequest struct {
	Version        int               `json:"version"`
	Backend        string            `json:"backend"`
	Origin         string            `json:"origin"`
	Program        string            `json:"program"`
	Args           []string          `json:"args"`
	Cwd            string            `json:"cwd"`
	Env            map[string]string `json:"env"`
	WritableRoots  []string          `json:"writable_roots"`
	ReadRoots      []string          `json:"read_roots"`
	DenyRead       []string          `json:"deny_read"`
	Network        bool              `json:"network"`
	WallS          int64             `json:"wall_s"`
	MaxOutputBytes int64             `json:"max_output_bytes"`
}

// codexResponse is the part of the helper's result the runner reads.
type codexResponse struct {
	OK       bool `json:"ok"`
	ExitCode *int `json:"exit_code"`
	TimedOut bool `json:"timed_out"`
	// OutputLimited: the helper's memory guard ended the command because its output passed the
	// helper's memory bound (winbox-codex memguard.rs, CWE-400); the exit code is then 125.
	OutputLimited bool   `json:"output_limited"`
	StdoutB64     string `json:"stdout_b64"`
	StderrB64     string `json:"stderr_b64"`
	Error         string `json:"error"`
	Message       string `json:"message"`
}

// codexEnvName reports whether the helper accepts k as an environment name (contract.rs allow-list).
func codexEnvName(k string) bool {
	if k == "" || len(k) > 256 {
		return false
	}
	for _, c := range k {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '(' || c == ')') {
			return false
		}
	}
	return !codexDeniedEnv[strings.ToUpper(k)]
}

// buildCodexRequest turns one step into a helper request.
//
// Parameters: backend is the helper's backend (HelperBackend), ws is the job's workspace (the only writable root), cwd the step's folder inside it,
// bin the resolved program, argv the step's argv (argv[0] is replaced by bin), environ the step's
// full environment as KEY=value lines, wallS the step's time limit and maxOut the per-stream cap.
//
// Security: see the file header. The result is no wider than the job; the helper checks it again.
func buildCodexRequest(backend, ws, cwd, bin string, argv, environ []string, wallS, maxOut int64) ([]byte, error) {
	env := map[string]string{}
	var readRoots []string
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		// Windows keeps per-drive folders as "=C:=C:\x"; those and unknown names are not forwarded.
		if !ok || !codexEnvName(k) {
			continue
		}
		env[k] = v
		if strings.EqualFold(k, "PATH") {
			for _, p := range strings.Split(v, ";") {
				if p != "" && len(readRoots) < codexMaxReadRoots {
					readRoots = append(readRoots, p)
				}
			}
		}
	}
	args := []string{}
	if len(argv) > 1 {
		args = argv[1:]
	}
	return json.Marshal(codexRequest{
		Version: 1, Backend: backend, Origin: "model",
		Program: bin, Args: args, Cwd: cwd, Env: env,
		WritableRoots: []string{ws}, ReadRoots: readRoots, DenyRead: []string{},
		Network: false, WallS: wallS, MaxOutputBytes: maxOut,
	})
}

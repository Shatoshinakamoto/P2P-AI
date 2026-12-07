package sandbox

// codex_linux.go -- the codex-linux backend (ADR-039 M11, choice O10; docs/features/codex-linux-sandbox.md):
// job steps run on the volunteer's Linux computer inside OpenAI Codex's Linux sandbox (bubblewrap from
// the system, seccomp, no_new_privs), through the helper program p2p-codexbox-linux
// (P2P-AI-Nodes/codexbox-linux, Rust, pinned to Codex tag rust-v0.172.0).
//
// How it fits: the helper speaks the same command line as p2p-nativebox (`exec ... -- PROGRAM ARGV`,
// `probe`), so the runner drives it with the native backend's code (native.go): Runner.NativeBox is the
// helper path and Runner.NativeBackend is BackendCodexLinux. cmd/p2psandbox runs the probe at start-up
// and refuses to serve unless every required check passes (fail closed).
//
// Trust boundaries: the helper path and the bubblewrap opt-in come from the operator; the step's argv
// comes from a gateway-signed job and only ever follows "--" (CWE-88).
//
// Security controls: the helper refuses Codex's bundled bubblewrap 0.11.2 and, unless the operator
// accepts a distribution package, any bubblewrap older than 0.12.0 (CVE-2026-87766, CWE-59); only the
// workspace is writable; network is off (NIST AC-6, SC-7).
//
// Dependencies: Go standard library only.

import (
	"errors"
	"os"
	"path/filepath"
)

// BackendCodexLinux is the backend name a runner reports and gateways allow-list.
const BackendCodexLinux = "codex-linux"

// CodexLinuxHelperName is the helper's file name; the operator's path must end in it.
const CodexLinuxHelperName = "p2p-codexbox-linux"

// CheckHelperPath validates an operator-given helper path: absolute, clean, a regular file with the
// expected base name, not writable by group or others.
//
// Security: CWE-426 (untrusted search path) and CWE-732 (a writable helper would let anyone with that
// write access replace the sandbox); fail closed.
func CheckHelperPath(helper, name string) error {
	if !filepath.IsAbs(helper) || filepath.Base(helper) != name || filepath.Clean(helper) != helper {
		return errors.New("must be the absolute path of " + name)
	}
	fi, err := os.Stat(helper)
	if err != nil || !fi.Mode().IsRegular() {
		return errors.New("does not name a file")
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return errors.New("must not be writable by group or others")
	}
	return nil
}

// Command p2plab is the native offline-security-lab engine (ADR-063,
// docs/features/offline-security-lab.md). It runs as the single step of a lab job, inside a
// sandbox container that has no network but its own loopback. It reads the person's own target
// from the workspace, runs local security tooling against it, optionally asks a model through the
// node's chat-only broker, and writes a SARIF + Markdown report to the collect folder.
//
// Usage (the lab runner sets argv and the environment; a person never calls this directly):
//
//	p2plab scan   -- static checks over the target source in the workspace (default)
//
// Environment (set by the lab runner, lab.go; never by the job):
//
//	P2P_LAB_ENGINE         native (this engine) | artex (handled by the engine image, not here)
//	P2P_LAB_INFER_SOCKET   the broker socket for model calls, or empty (then no model step)
//	P2P_LAB_OUT            the output folder to write the report to (default /work/out)
//	P2P_LAB_TARGET         the workspace subfolder holding the target (default: the workspace root)
//	P2P_LAB_MAX_FINDINGS   cap on findings kept, 1-10000 (default 2000)
//
// Trust boundaries: the target files and any model answer are untrusted (a person's code, which
// may be malicious or vulnerable by intent). The engine never executes the target; it reads it as
// data and runs fixed, allow-listed scanners. Output is written as data, never rendered.
//
// Security controls: no network use at all (the sandbox blocks it; this engine opens no sockets
// but the broker's Unix socket); the broker request carries chat text only (CWE-918); findings and
// the model answer are escaped when written to Markdown (CWE-79, CWE-116 for the reader);
// ReDoS-safe RE2 patterns (CWE-1333); bounded file sizes and counts (CWE-400, CWE-770); secrets
// found in the target are redacted in the human report (CWE-532).
//
// Dependencies: Go standard library only. Optional external scanners (semgrep, gosec, bandit,
// trivy) are used only when present on the lab image's PATH; their absence is not an error.
package main

import (
	"fmt"
	"os"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/lab"
)

func main() {
	mode := "scan"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	if err := lab.Run(mode); err != nil {
		fmt.Fprintln(os.Stderr, "p2plab:", err)
		os.Exit(1)
	}
}

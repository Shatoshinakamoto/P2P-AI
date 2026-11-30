package gateway

// codex_record_test.go -- the joint check with the Codex Windows sandbox thread (ADR-035 with the
// Codex helper p2p-winbox-codex.exe): the gateway reads the record that the real p2psandbox.exe
// printed with `--check` on the maintainer's PC (P2P_SANDBOX_BACKEND=codex-elevated, 2026-11-30;
// testdata/sandbox-info.codex-elevated.pc.json, copied unchanged). It proves the field names and
// values the node side sends are the ones this gateway parses, and that the trust gate still holds:
// such a runner gets code only with GATEWAY_ACCEPT_HOST_RUNNERS (ADR-028), never as a VM.
//
// Security: the record is test data from a reviewed file, parsed with the same code as a live
// node's capabilities (allow-lists, CWE-20).

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
)

func TestCodexElevatedRecordFromPC(t *testing.T) {
	b, err := os.ReadFile("testdata/sandbox-info.codex-elevated.pc.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec Map
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	s, err := parseSandboxCaps(rec)
	if err != nil {
		t.Fatalf("real codex-elevated record refused: %v", err)
	}
	if s.Isolation != isoHostOS || s.Backend != flow.BackendCodexElevated ||
		len(s.Backends) != 1 || s.Backends[0] != flow.BackendCodexElevated {
		t.Fatalf("parsed %+v", s)
	}
	// SECURITY: a desktop runner is accepted only with the host-runner switch (NIST AC-6).
	cfg := DefaultConfig()
	if runnerAccepted(&cfg, s) {
		t.Fatal("codex-elevated runner accepted with default settings")
	}
	cfg.AcceptHostRunners = true
	if !runnerAccepted(&cfg, s) {
		t.Fatal("codex-elevated runner refused with GATEWAY_ACCEPT_HOST_RUNNERS")
	}
	// The gateway's default Windows ceiling allows it (after vm and appcontainer).
	cfg.flowDefaults()
	if !containsStr(cfg.FlowWindowsBackends, s.Backend) {
		t.Fatalf("codex-elevated not in the default ceiling %v", cfg.FlowWindowsBackends)
	}
}

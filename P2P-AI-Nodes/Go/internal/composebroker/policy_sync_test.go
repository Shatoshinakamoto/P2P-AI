package composebroker

// policy_sync_test.go -- the broker's allow-list (policy.go) must be the gateway's (compose_policy.go), apart from
// the package line. SECURITY: the node checks every compose document again before it runs it and must apply
// exactly the rules the gateway shows to the user; a copy that drifts could accept what the gateway refuses
// (CWE-284). Skipped when the gateway's source is not next to this module (for example inside an image build).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyMatchesGateway(t *testing.T) {
	gw := filepath.Join("..", "..", "..", "..", "P2P-AI-Gateways", "Go", "internal", "gateway", "compose_policy.go")
	want, err := os.ReadFile(gw)
	if err != nil {
		t.Skip("gateway source not found next to this module")
	}
	got, err := os.ReadFile("policy.go")
	if err != nil {
		t.Fatal(err)
	}
	// Line endings do not count: Git for Windows checks both files out with CRLF (core.autocrlf), and the policy is
	// the same either way (found on the PC, 2026-11-12).
	lf := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
	norm := func(b []byte) string {
		return strings.Replace(lf(b), "\npackage gateway\n", "\npackage composebroker\n", 1)
	}
	if norm(want) != lf(got) {
		t.Fatal("policy.go differs from P2P-AI-Gateways/Go/internal/gateway/compose_policy.go; copy it again: " +
			"sed '0,/^package gateway$/s//package composebroker/' <gateway file> > policy.go")
	}
}

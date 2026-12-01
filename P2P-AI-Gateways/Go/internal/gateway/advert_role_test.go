// advert_role_test.go — ADR-039 M0: the hub parser accepts the shared sandbox_os and dev-orchestrator vectors,
// refuses every malformed case with the protocol's error code, and never picks a dev-orchestrator as a hub.
package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAdvertRoleVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	type refused []struct{ Name, Error, Text string }
	var v struct {
		Now       int64   `json:"now"`
		SandboxOS string  `json:"advert_sandbox_os"`
		OSRefused refused `json:"advert_sandbox_os_refused"`
		Orch      string  `json:"advert_dev_orchestrator"`
		GwRole    string  `json:"advert_gateway_role"`
		Refused   refused `json:"advert_role_refused"`
		Plain     string  `json:"advert"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"sandbox_os": v.SandboxOS, "gateway_role": v.GwRole, "plain": v.Plain} {
		a, code := verifyOfferAdvert(text, v.Now, false)
		if a == nil {
			t.Fatalf("%s refused: %q", name, code)
		}
		if a.DevOrchestrator {
			t.Errorf("%s marked as dev-orchestrator", name)
		}
	}
	a, code := verifyOfferAdvert(v.Orch, v.Now, false)
	if a == nil || !a.DevOrchestrator {
		t.Fatalf("dev-orchestrator advert: %v %q", a, code)
	}
	if len(v.OSRefused) != 6 || len(v.Refused) != 13 {
		t.Fatalf("want 6 and 13 refused cases, got %d and %d", len(v.OSRefused), len(v.Refused))
	}
	for _, c := range append(v.OSRefused, v.Refused...) {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
}

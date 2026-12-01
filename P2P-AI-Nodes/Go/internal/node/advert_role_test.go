// advert_role_test.go — ADR-039 M0: the node's advert parser matches the shared vectors for sandbox_os and
// dev-orchestrator records, and discovery auto-join never picks a dev-orchestrator.
package node

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAdvertRoleSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	type refused []struct{ Name, Error, Text string }
	var v struct {
		Now       int64   `json:"now"`
		Plain     string  `json:"advert"`
		SandboxOS string  `json:"advert_sandbox_os"`
		OSRefused refused `json:"advert_sandbox_os_refused"`
		Orch      string  `json:"advert_dev_orchestrator"`
		GwRole    string  `json:"advert_gateway_role"`
		Refused   refused `json:"advert_role_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"plain": v.Plain, "sandbox_os": v.SandboxOS, "gateway_role": v.GwRole} {
		a, code := verifyAdvert(text, v.Now, false)
		if a == nil || a.DevOrchestrator {
			t.Fatalf("%s: %v %q", name, a, code)
		}
	}
	if a, _ := verifyAdvert(v.SandboxOS, v.Now, false); !a.OffersSandbox {
		t.Error("sandbox_os record lost offers.sandbox")
	}
	if a, code := verifyAdvert(v.Orch, v.Now, false); a == nil || !a.DevOrchestrator {
		t.Fatalf("dev-orchestrator vector: %q", code)
	}
	if len(v.OSRefused) != 6 || len(v.Refused) != 13 {
		t.Fatalf("want 6 and 13 refused cases, got %d and %d", len(v.OSRefused), len(v.Refused))
	}
	for _, r := range append(v.OSRefused, v.Refused...) {
		if _, code := verifyAdvert(r.Text, v.Now, false); code != r.Error {
			t.Errorf("%s: got %q, want %q", r.Name, code, r.Error)
		}
	}
}

// TestDiscoverSkipsDevOrchestrators: a signed dev-orchestrator record is valid, but auto-join leaves it out and names
// it in the rejected list (ADR-039: helping a Dev-Orchestrator is an owner opt-in).
func TestDiscoverSkipsDevOrchestrators(t *testing.T) {
	gw := newTestGW(t, 1, 0)
	orch := newTestGW(t, 2, 0)
	slots := map[string]any{}
	for k := range advertSlotCaps {
		slots[k] = int64(1)
	}
	dir := dirServer(t, gw.advert(t, nil), orch.advert(t, func(m map[string]any) {
		m["role"] = "dev-orchestrator"
		m["open_slots"] = slots
		m["enrollment"] = "open"
	}))
	servers := []*httptest.Server{dir, gw.srv, orch.srv}
	list, rej := Discover(context.Background(), discCfg(dir.URL), func() time.Time { return time.Unix(dNow, 0) }, trustClient(servers...), true)
	if len(list) != 1 || list[0].GatewayID != gw.id {
		t.Fatalf("want only the gateway: %+v (rejected %v)", list, rej)
	}
	if rej[orch.id] != "dev-orchestrator (opt-in only)" {
		t.Errorf("dev-orchestrator: %q", rej[orch.id])
	}
}

package node

// Tests for ADR-039 M5: picking a Dev-Orchestrator from the directories (DiscoverOrchestrators, PickOrchestrator,
// JoinPickOrchLines). Security focus: only signed dev-orchestrator records, only account-verified ones unless the
// owner lifts it, only with an open place this node fits, never without the owner's "auto" opt-in, and printed
// lines in their exact form (CWE-345, NIST IA-2, AC-6, CWE-93).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// orchAdvert makes a test gateway's record a Dev-Orchestrator with the given free places (others 0).
func orchAdvert(t *testing.T, g *testGW, free map[string]int64) string {
	return g.advert(t, func(m map[string]any) {
		slots := map[string]any{}
		for k := range advertSlotCaps {
			slots[k] = free[k]
		}
		m["role"], m["open_slots"], m["enrollment"] = "dev-orchestrator", slots, "closed"
	})
}

// dirServerVerified answers like a directory that names some ids as published by a signed-in person.
func dirServerVerified(t *testing.T, verified []string, adverts ...string) *httptest.Server {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"adverts": adverts, "operator_verified": verified})
	}))
	t.Cleanup(s.Close)
	return s
}

func TestDiscoverOrchestratorsPicksVerifiedHubsWithAPlace(t *testing.T) {
	fast := newTestGW(t, 21, 0)
	slow := newTestGW(t, 22, 30*time.Millisecond)
	unverified := newTestGW(t, 23, 0)
	full := newTestGW(t, 24, 0)
	toolsOnly := newTestGW(t, 25, 0)
	plain := newTestGW(t, 26, 0)
	denied := newTestGW(t, 27, 0)
	dir := dirServerVerified(t, []string{fast.id, slow.id, full.id, toolsOnly.id, plain.id, denied.id, "NOT-AN-ID\n"},
		orchAdvert(t, fast, map[string]int64{"small_ollama": 3}), orchAdvert(t, slow, map[string]int64{"big_nexus": 1}),
		orchAdvert(t, unverified, map[string]int64{"small_ollama": 5}), orchAdvert(t, full, nil),
		orchAdvert(t, toolsOnly, map[string]int64{"tools_linux": 2}), plain.advert(t, nil),
		orchAdvert(t, denied, map[string]int64{"small_ollama": 1}))
	client := trustClient(dir, fast.srv, slow.srv, unverified.srv, full.srv, toolsOnly.srv, plain.srv, denied.srv)
	now := func() time.Time { return time.Unix(dNow, 0) }
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.HelpDevOrchestrators, cfg.Role, cfg.DiscoveryProbes = "auto", HelpDevAuto, RoleModels, 2
	cfg.DiscoveryDenylist = []string{denied.id}

	list, rej := DiscoverOrchestrators(context.Background(), cfg, now, client, true)
	if len(list) != 2 || list[0].GatewayID != fast.id || list[1].GatewayID != slow.id {
		t.Fatalf("ranking %+v (rejected %v)", list, rej)
	}
	if !list[0].DevOrchestrator || !list[0].OperatorVerified || list[0].OpenSlots["small_ollama"] != 3 {
		t.Fatalf("entry %+v", list[0])
	}
	for id, want := range map[string]string{unverified.id: "not account-verified", full.id: "no open place for this node",
		toolsOnly.id: "no open place for this node", denied.id: "denylisted"} {
		if rej[id] != want {
			t.Errorf("%s: %q want %q", id[:6], rej[id], want)
		}
	}
	if _, has := rej[plain.id]; has {
		t.Error("a plain gateway is not a Dev-Orchestrator candidate and is not reported here")
	}

	// A tools node fits the hub with a tools place only.
	cfg.Role = RoleTools
	list, _ = DiscoverOrchestrators(context.Background(), cfg, now, client, true)
	if len(list) != 1 || list[0].GatewayID != toolsOnly.id {
		t.Fatalf("tools node: %+v", list)
	}

	// The owner lifted the account check (private network): the unverified hub qualifies too.
	cfg.Role, cfg.HelpDevAllowUnverified = RoleModels, true
	list, _ = DiscoverOrchestrators(context.Background(), cfg, now, client, true)
	if len(list) != 3 {
		t.Fatalf("allow unverified: %+v", list)
	}

	// SECURITY: without the owner's "auto" opt-in nothing is picked (NIST AC-6).
	for _, mode := range []string{HelpDevOff, HelpDevAsk} {
		cfg.HelpDevOrchestrators = mode
		if l, r := DiscoverOrchestrators(context.Background(), cfg, now, client, true); len(l) != 0 || r["help_dev_orchestrators"] != "not auto" {
			t.Fatalf("%s: %+v %v", mode, l, r)
		}
	}
}

func TestPickOrchestratorAndLines(t *testing.T) {
	hub := newTestGW(t, 31, 0)
	// The pin must be the probe server's real leaf: probes check the signed pin (ADR-037 P4).
	sum := sha256.Sum256(hub.srv.Certificate().Raw)
	pin := hex.EncodeToString(sum[:])
	text := hub.advert(t, func(m map[string]any) {
		slots := map[string]any{}
		for k := range advertSlotCaps {
			slots[k] = int64(0)
		}
		slots["medium_ollama"] = int64(2)
		m["role"], m["open_slots"], m["enrollment"], m["tls_pin_sha256"] = "dev-orchestrator", slots, "closed", pin
		m["node_gateway_id"] = "orch-1"
	})
	dir := dirServerVerified(t, []string{hub.id}, text)
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.HelpDevOrchestrators, cfg.DiscoveryProbes = "auto", HelpDevAuto, 1
	got, pick, err := PickOrchestrator(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(dir, hub.srv), true)
	if err != nil {
		t.Fatal(err)
	}
	if got.GatewayID != "orch-1" || got.TLS.PinSHA256 != pin || !got.TLS.PinOnly {
		t.Fatalf("config %+v", got)
	}
	// httptest URLs are https://127.0.0.1:port, which the line format accepts.
	lines, err := JoinPickOrchLines(got, pick)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(lines, "role=dev-orchestrator\n") || !strings.Contains(lines, "advert_id="+hub.id+"\n") || strings.Count(lines, "\n") != 9 { // 2026-12-07: + rendezvous
		t.Fatalf("lines %q", lines)
	}
	// Nothing qualifies: an error, never a half-filled config.
	empty := dirServerVerified(t, nil)
	cfg.DiscoveryDirectories = []string{empty.URL}
	if _, _, err := PickOrchestrator(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(empty), true); err == nil {
		t.Fatal("empty directory must not pick")
	}
}

func TestHelpDevAllowUnverifiedNeedsAuto(t *testing.T) {
	c := Defaults()
	c.HelpDevAllowUnverified = true
	if err := validateUpstreams(&c); err == nil || !strings.Contains(err.Error(), "help_dev_allow_unverified") {
		t.Fatalf("want refusal, got %v", err)
	}
	c.HelpDevOrchestrators = HelpDevAuto
	if err := validateUpstreams(&c); err != nil {
		t.Fatal(err)
	}
}

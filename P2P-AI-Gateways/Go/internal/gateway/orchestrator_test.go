// orchestrator_test.go - ADR-039 M3a: GATEWAY_ROLE=dev-orchestrator, its lock-down, the lower-only slot caps and the
// advert's role / open_slots. Security cases: every setting that would open the hub to others is refused (NIST AC-6),
// caps above the defaults or malformed are refused rather than clamped (CWE-20), and the advert the mode signs passes
// the same strict parser every node and gateway uses (advert_role.go), with counts only (CWE-200).
package gateway

import (
	"strings"
	"testing"
)

func orchEnv(extra map[string]string) func(string) string {
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_ROLE": "dev-orchestrator"}
	for k, v := range extra {
		env[k] = v
	}
	return func(s string) string { return env[s] }
}

func TestOrchestratorRoleAndCaps(t *testing.T) {
	c, err := ConfigFromEnv(orchEnv(nil))
	if err != nil || c.Role != roleDevOrchestrator {
		t.Fatalf("plain dev-orchestrator: %v %q", err, c.Role)
	}
	if c.OrchSlots.Pools["small_nexus"] != 40 || c.OrchSlots.Pools["big_ollama"] != 5 || c.OrchSlots.Tools != 12 || c.OrchSlots.ToolsPerOS != 3 {
		t.Fatalf("defaults: %+v", c.OrchSlots)
	}
	c, err = ConfigFromEnv(orchEnv(map[string]string{"GATEWAY_ORCH_SLOTS_SMALL_NEXUS": "8", "GATEWAY_ORCH_SLOTS_TOOLS": "4", "GATEWAY_ORCH_SLOTS_TOOLS_PER_OS": "1"}))
	if err != nil || c.OrchSlots.Pools["small_nexus"] != 8 || c.OrchSlots.Tools != 4 || c.OrchSlots.ToolsPerOS != 1 {
		t.Fatalf("lowered caps: %v %+v", err, c.OrchSlots)
	}
	for _, bad := range []map[string]string{
		{"GATEWAY_ROLE": "hub"},
		{"GATEWAY_ORCH_SLOTS_SMALL_NEXUS": "41"}, // above the default: caps only go down
		{"GATEWAY_ORCH_SLOTS_BIG_OLLAMA": "-1"},
		{"GATEWAY_ORCH_SLOTS_TOOLS": "2.5"},
		{"GATEWAY_ORCH_SLOTS_TOOLS": "x"},
		{"GATEWAY_ORCH_SLOTS_TOOLS": "2", "GATEWAY_ORCH_SLOTS_TOOLS_PER_OS": "3"},
	} {
		if _, err := ConfigFromEnv(orchEnv(bad)); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	// A plain gateway reads the role default and still refuses a malformed cap (it would fail when switched over).
	if c, err := ConfigFromEnv(func(s string) string { return map[string]string{"GATEWAY_ADMIN_KEY": adminKey}[s] }); err != nil || c.Role != roleGateway {
		t.Fatalf("plain gateway: %v %q", err, c.Role)
	}
}

// Every setting that would let other people use a Dev-Orchestrator is refused at start.
func TestOrchestratorLockDown(t *testing.T) {
	for _, c := range []struct {
		label string
		mod   func(*Config)
	}{
		{"federation member", func(c *Config) { c.Federation = "on" }},
		{"federation hub", func(c *Config) { c.FederationHub = "on" }},
		{"master gateway", func(c *Config) { c.Master = "on" }},
		{"offered hub", func(c *Config) { c.DiscoveryHubURL = "https://hub.example.org/" }},
		{"client access", func(c *Config) { c.DiscoveryClientAccess = "key" }},
		{"open node enrollment", func(c *Config) { c.NodeOpenEnrollment = true }},
		{"open discovery enrollment", func(c *Config) { c.DiscoveryEnrollment = "open" }},
	} {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.Role = adminKey, roleDevOrchestrator
		c.mod(&cfg)
		if err := cfg.validateOrchestrator(); err == nil || !strings.Contains(err.Error(), "dev-orchestrator") {
			t.Errorf("%s: not refused (%v)", c.label, err)
		}
		cfg.Role = roleGateway
		if err := cfg.validateOrchestrator(); err != nil {
			t.Errorf("%s: a plain gateway must not be held to the lock-down: %v", c.label, err)
		}
	}
}

// The Dev-Orchestrator advert carries role and open_slots in the shape the strict parser accepts; a plain gateway's
// advert has neither.
func TestOrchestratorAdvertPassesTheStrictParser(t *testing.T) {
	cfg := discCfg()
	cfg.Role = roleDevOrchestrator
	cfg.OrchSlots = defaultOrchSlots()
	cfg.OrchSlots.Pools["small_nexus"] = 7
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	text, err := d.buildAdvert(1, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"m"}, map[string]any{"private": 0, "trusted": 1, "public": 0})
	if err != nil {
		t.Fatal(err)
	}
	a, why := verifyOfferAdvert(text, 1800000000, false)
	if a == nil || !a.DevOrchestrator {
		t.Fatalf("advert refused (%s): %s", why, text)
	}
	if !strings.Contains(text, `"small_nexus":7`) || !strings.Contains(text, `"swarm_small":3`) || !strings.Contains(text, `"tools_windows":3`) {
		t.Fatalf("open_slots: %s", text)
	}
	plain := discCfg()
	text, _ = testDiscovery(t, &Gateway{Cfg: plain}).buildAdvert(1, 1800000000, "gw-1", strings.Repeat("11", 32), nil, map[string]any{"private": 0, "trusted": 0, "public": 0})
	if strings.Contains(text, `"role"`) || strings.Contains(text, "open_slots") {
		t.Fatalf("a plain gateway's advert changed: %s", text)
	}
}

// openSlots never announces more than a cap or less than zero, and swarm places never exceed their Nexus pool.
func TestOpenSlotsClamps(t *testing.T) {
	s := defaultOrchSlots()
	s.Tools = 2
	got := openSlots(s, map[string]int{"big_nexus": 9, "swarm_big": 1, "small_ollama": 50, "tools": 1})
	want := map[string]int64{"big_nexus": 1, "swarm_big": 1, "small_ollama": 0, "medium_nexus": 20, "swarm_medium": 10, "tools_linux": 1, "tools_universal": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %v, want %d", k, got[k], v)
		}
	}
	if _, ok := advertRoleOK(map[string]any{"role": "dev-orchestrator", "open_slots": got}); !ok {
		t.Fatalf("clamped record fails the parser: %v", got)
	}
}

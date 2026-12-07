// advert_rendezvous_only_test.go: ADR-026 rendezvous-only adverts (2026-12-07) on the gateway side.
//
// A gateway with no relay, only rendezvous services and public STUN servers, must build exactly the TypeScript
// vector's bytes (decentralized/protocol advert_reach_rendezvous), and the hub choice's parser (verifyOfferAdvert)
// must accept that advert and refuse every shared refusal case with the reference code. The config checks refuse
// every way of advertising STUN servers that nodes could not use or that point at a private host.
//
// Security: the refusal vectors cover the input-validation rules (CWE-20) and the private/LAN target rules that
// stop an advert from steering nodes at internal hosts (CWE-918).
package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRendezvousOnlyAdvertMatchesSharedVectors checks byte equality with the TypeScript reference and the shared
// refusal codes.
func TestRendezvousOnlyAdvertMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Advert  string                               `json:"advert_reach_rendezvous"`
		Refused []struct{ Name, Error, Text string } `json:"advert_reach_rendezvous_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Advert == "" || len(v.Refused) == 0 {
		t.Fatal("vectors missing advert_reach_rendezvous")
	}
	cfg := discCfg()
	cfg.DiscoveryPublicURL, cfg.DiscoveryAttachURL = "", ""
	cfg.DiscoveryReachRelays = nil
	cfg.DiscoveryReachRendezvous = []string{"https://hub.example.org/"}
	cfg.DiscoveryReachSTUN = []string{"stun.example.org:3478", "203.0.113.9:3478"}
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("rendezvous-only config refused: %v", err)
	}
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	got, err := d.buildAdvert(7, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != v.Advert {
		t.Fatalf("rendezvous-only advert differs from the TypeScript vector:\n go %s\n ts %s", got, v.Advert)
	}
	if a, code := verifyOfferAdvert(v.Advert, v.Now, false); a == nil {
		t.Fatalf("rendezvous-only advert refused: %q", code)
	}
	for _, c := range v.Refused {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
	// SECURITY: adverts without STUN keep their exact bytes (no "stun" key), so older parsers still accept them.
	relayed := discCfg()
	relayed.DiscoveryPublicURL, relayed.DiscoveryAttachURL = "", ""
	relayed.DiscoveryReachRelays = []string{"https://relay.example.org/"}
	d2 := testDiscovery(t, &Gateway{Cfg: relayed})
	text, _ := d2.buildAdvert(2, 1800000000, "gw-1", strings.Repeat("11", 32), nil, map[string]any{"private": 0, "trusted": 0, "public": 0})
	if strings.Contains(text, `"stun"`) {
		t.Fatalf("relayed advert without STUN carries a stun key: %s", text)
	}
}

// TestRendezvousOnlyConfigValidation refuses STUN lists that are unusable, too long, duplicated or private.
func TestRendezvousOnlyConfigValidation(t *testing.T) {
	base := func() Config {
		c := discCfg()
		c.DiscoveryPublicURL, c.DiscoveryAttachURL = "", ""
		c.DiscoveryReachRendezvous = []string{"https://hub.example.org/"}
		c.DiscoveryReachSTUN = []string{"stun.example.org:3478"}
		return c
	}
	ok := base()
	if err := validDiscoveryConfig(&ok); err != nil {
		t.Fatalf("good config refused: %v", err)
	}
	for name, mod := range map[string]func(c *Config){
		"rendezvous without stun": func(c *Config) { c.DiscoveryReachSTUN = nil },
		"stun without rendezvous": func(c *Config) { c.DiscoveryReachRendezvous = nil },
		"five stun": func(c *Config) {
			c.DiscoveryReachSTUN = []string{"a.example.org:1", "b.example.org:1", "c.example.org:1", "d.example.org:1", "e.example.org:1"}
		},
		"duplicate stun":   func(c *Config) { c.DiscoveryReachSTUN = []string{"s.example.org:3478", "s.example.org:3478"} },
		"private stun":     func(c *Config) { c.DiscoveryReachSTUN = []string{"192.168.1.2:3478"} },
		"loopback stun":    func(c *Config) { c.DiscoveryReachSTUN = []string{"127.0.0.1:3478"} },
		"localhost stun":   func(c *Config) { c.DiscoveryReachSTUN = []string{"localhost:3478"} },
		"mdns stun":        func(c *Config) { c.DiscoveryReachSTUN = []string{"box.local:3478"} },
		"metadata stun":    func(c *Config) { c.DiscoveryReachSTUN = []string{"169.254.169.254:3478"} },
		"port zero":        func(c *Config) { c.DiscoveryReachSTUN = []string{"stun.example.org:0"} },
		"port too big":     func(c *Config) { c.DiscoveryReachSTUN = []string{"stun.example.org:65536"} },
		"no port":          func(c *Config) { c.DiscoveryReachSTUN = []string{"stun.example.org"} },
		"url not hostport": func(c *Config) { c.DiscoveryReachSTUN = []string{"stun://stun.example.org:3478"} },
		"relay name rendezvous": func(c *Config) {
			c.DiscoveryReachRendezvous = []string{"https://x.reach.p2p-ai.invalid/"}
		},
	} {
		c := base()
		mod(&c)
		if err := validDiscoveryConfig(&c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// SECURITY: STUN alone never makes a reach object (it would mean nothing to nodes).
	c := discCfg()
	c.DiscoveryReachSTUN = []string{"stun.example.org:3478"}
	if err := validDiscoveryConfig(&c); err == nil {
		t.Error("stun without relays or rendezvous accepted")
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_DISCOVERY_REACH_RENDEZVOUS": "https://hub.example.org",
		"GATEWAY_DISCOVERY_REACH_STUN": "stun.example.org:3478, 203.0.113.9:3478"}
	pc, err := parseEnv(func(k string) string { return env[k] })
	if err != nil || len(pc.DiscoveryReachSTUN) != 2 {
		t.Fatalf("parsed: %v %+v", err, pc.DiscoveryReachSTUN)
	}
}

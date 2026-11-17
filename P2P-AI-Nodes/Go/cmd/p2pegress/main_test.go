// main_test.go -- tests of p2pegress's configuration parsing (docs/commands/p2pegress.md).
//
// Security: the settings are the volunteer's trusted input, but every one fails closed when out of range
// (NIST CM-6, CWE-20); these tests pin the ranges, so a later change to a ceiling is a visible, reviewed
// change.
package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestMaxConnSecondsRange checks the tunnel lifetime setting: default, both ends of the range, and the
// first value outside each end.
func TestMaxConnSecondsRange(t *testing.T) {
	cases := []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{"", 120 * time.Second, true},
		{"5", 5 * time.Second, true},
		{"900", 900 * time.Second, true},
		{"14400", 4 * time.Hour, true},
		{"4", 0, false},
		{"14401", 0, false},
		{"1e3", 0, false},
	}
	for _, c := range cases {
		t.Setenv("P2P_EGRESS_MODE", "docs")
		t.Setenv("P2P_EGRESS_ALLOW_DEFAULTS", "0")
		t.Setenv("P2P_EGRESS_ALLOW_HOSTS", ".microsoft.com")
		t.Setenv("P2P_EGRESS_MAX_CONN_S", c.value)
		cfg, _, err := loadConfig()
		if c.ok {
			if err != nil {
				t.Errorf("MAX_CONN_S=%q: unexpected error %v", c.value, err)
			} else if cfg.MaxConnTime != c.want {
				t.Errorf("MAX_CONN_S=%q: got %v, want %v", c.value, cfg.MaxConnTime, c.want)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "P2P_EGRESS_MAX_CONN_S") {
			t.Errorf("MAX_CONN_S=%q: want a P2P_EGRESS_MAX_CONN_S error, got %v", c.value, err)
		}
	}
}

// TestMicrosoftOnlyAllowList checks the configuration compose.windows.yml gives the Windows VM's proxy: the
// built-in list off and only names below microsoft.com allowed.
func TestMicrosoftOnlyAllowList(t *testing.T) {
	t.Setenv("P2P_EGRESS_MODE", "docs")
	t.Setenv("P2P_EGRESS_ALLOW_DEFAULTS", "0")
	t.Setenv("P2P_EGRESS_ALLOW_HOSTS", ".microsoft.com")
	t.Setenv("P2P_EGRESS_MAX_CONN_S", "14400")
	cfg, _, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	for _, host := range []string{"www.microsoft.com", "software-static.download.prss.microsoft.com", "go.microsoft.com"} {
		if !cfg.Policy.Allow.Match(host) {
			t.Errorf("%s should be allowed", host)
		}
	}
	for _, host := range []string{"archive.org", "dl.bobpony.com", "microsoft.com.example.org", "evilmicrosoft.com", "pypi.org"} {
		if cfg.Policy.Allow.Match(host) {
			t.Errorf("%s should not be allowed", host)
		}
	}
}

// TestGatewayModeReachRelays: P2P_EGRESS_REACH_RELAYS turns on the relay-name dialer (ADR-026 phase 1) and every
// bad value stops the start (fail closed, NIST CM-6).
func TestGatewayModeReachRelays(t *testing.T) {
	t.Setenv("P2P_EGRESS_GATEWAY_TARGETS", "0123456789abcdef0123456789abcdef01234567.reach.p2p-ai.invalid:8090")
	cfg, _, err := loadRelayConfig()
	if err != nil || cfg.ReachDial != nil {
		t.Fatalf("no relays: %v, dialer set %v", err, cfg.ReachDial != nil)
	}
	t.Setenv("P2P_EGRESS_REACH_RELAYS", "https://relay.example.org/, https://relay2.example.org:8443/")
	if cfg, _, err = loadRelayConfig(); err != nil || cfg.ReachDial == nil {
		t.Fatalf("relays: %v", err)
	}
	for _, bad := range []string{"http://relay.example.org/", "https://10.0.0.1/", "https://a.org/ https://b.org/ https://c.org/ https://d.org/ https://e.org/"} {
		t.Setenv("P2P_EGRESS_REACH_RELAYS", bad)
		if _, _, err := loadRelayConfig(); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	t.Setenv("P2P_EGRESS_REACH_RELAYS", "https://relay.example.org/")
	t.Setenv("P2P_EGRESS_REACH_CA", t.TempDir()+"/missing.pem")
	if _, _, err := loadRelayConfig(); err == nil {
		t.Error("missing CA file accepted")
	}
	t.Setenv("P2P_EGRESS_REACH_CA", "")
	// Phase 3b: a rendezvous beside the relays, or alone with STUN servers.
	t.Setenv("P2P_EGRESS_REACH_RENDEZVOUS", "https://hub.example.org:8443/")
	if cfg, _, err = loadRelayConfig(); err != nil || cfg.ReachDial == nil {
		t.Fatalf("relay plus rendezvous: %v", err)
	}
	t.Setenv("P2P_EGRESS_REACH_RELAYS", "")
	if _, _, err := loadRelayConfig(); err == nil {
		t.Error("rendezvous only without STUN accepted")
	}
	t.Setenv("P2P_EGRESS_REACH_STUN", "stun.example.org:3478")
	if cfg, _, err = loadRelayConfig(); err != nil || cfg.ReachDial == nil {
		t.Fatalf("rendezvous only: %v", err)
	}
	for k, bad := range map[string]string{"P2P_EGRESS_REACH_STUN": "stun.example.org", "P2P_EGRESS_REACH_RENDEZVOUS": "http://hub.example.org/",
		"P2P_EGRESS_REACH_PUNCH": "0"} {
		prev := os.Getenv(k)
		t.Setenv(k, bad)
		if _, _, err := loadRelayConfig(); err == nil {
			t.Errorf("accepted %s=%q", k, bad)
		}
		t.Setenv(k, prev)
	}
	t.Setenv("P2P_EGRESS_REACH_RENDEZVOUS", "https://10.0.0.1/")
	if _, _, err := loadRelayConfig(); err == nil {
		t.Error("private rendezvous accepted")
	}
}

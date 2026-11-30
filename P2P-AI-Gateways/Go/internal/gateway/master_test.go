package gateway

// master_test.go -- tests for master.go (ADR-032 phase 2): the GATEWAY_MASTER switch, the "master" origin and the
// node-side opt-in serve_master. Security exercised: opt-out sends nothing (NIST CM-7), https-only master and exact
// keys (CWE-319, CWE-20), fail-closed routing to nodes that opted in (CWE-636), no host-runner bypass (ADR-032 M2).

import (
	"context"
	"strings"
	"testing"
)

func masterEnv(extra map[string]string) func(string) string {
	env := map[string]string{
		"GATEWAY_MASTER":              "on",
		"GATEWAY_MASTER_URL":          "https://master.example.org",
		"GATEWAY_MASTER_HUB_KEYS":     strings.Repeat("ab", 32),
		"GATEWAY_FEDERATION_KEY_FILE": "/tmp/fk",
	}
	for k, v := range extra {
		if v == "" {
			delete(env, k)
		} else {
			env[k] = v
		}
	}
	return func(k string) string { return env[k] }
}

func TestMasterSettings(t *testing.T) {
	// ADR-037: off unless asked, even with a master address and key known.
	if c, err := parseEnv(masterEnv(map[string]string{"GATEWAY_MASTER": ""})); err != nil || c.Master != "off" || c.MasterActive || c.Federation != "off" {
		t.Fatalf("GATEWAY_MASTER unset must be off: %v %+v", err, c)
	}
	// Opted in, master known: an open join of the master, unrestricted tokens, public nodes, origin master.
	c, err := parseEnv(masterEnv(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.Master != "on" || !c.MasterActive || c.Federation != "on" || !c.FederationOpen ||
		c.FederationURL != "https://master.example.org" || c.FederationMinNodeTrust != "public" ||
		c.FederationMonthlyTokens != masterUnlimitedTokens || fedOrigin(&c) != originMaster {
		t.Fatalf("master join not set up: %+v", c)
	}
	if c.FederationMaxConcurrent != DefaultConfig().FederationMaxConcurrent {
		t.Fatal("the concurrency limit (owner first) must stay")
	}
	// The operator's own limits win.
	c, _ = parseEnv(masterEnv(map[string]string{"GATEWAY_FEDERATION_MONTHLY_TOKENS": "5000", "GATEWAY_FEDERATION_MIN_NODE_TRUST": "trusted"}))
	if c.FederationMonthlyTokens != 5000 || c.FederationMinNodeTrust != "trusted" {
		t.Fatalf("operator limits overridden: %d %s", c.FederationMonthlyTokens, c.FederationMinNodeTrust)
	}
	// SECURITY: opt-out changes nothing, so nothing can reach the master (NIST CM-7).
	c, _ = parseEnv(masterEnv(map[string]string{"GATEWAY_MASTER": "off"}))
	if c.MasterActive || c.Federation != "off" || c.FederationURL != "" || c.FederationOpen {
		t.Fatalf("GATEWAY_MASTER=off still set up a link: %+v", c)
	}
	// On but no master published yet: dormant, nothing set.
	c, _ = parseEnv(masterEnv(map[string]string{"GATEWAY_MASTER_URL": "", "GATEWAY_MASTER_HUB_KEYS": ""}))
	if c.MasterActive || c.Federation != "off" {
		t.Fatal("no master address must leave sharing dormant")
	}
	// No member key file: dormant with a reason, never a start-up failure.
	c, err = parseEnv(masterEnv(map[string]string{"GATEWAY_FEDERATION_KEY_FILE": ""}))
	if err != nil || c.MasterActive || c.MasterNote == "" {
		t.Fatalf("missing key file: %v %+v", err, c)
	}
	// A gateway with its own hub keeps it; master work comes through that hub.
	c, _ = parseEnv(masterEnv(map[string]string{"GATEWAY_FEDERATION": "on", "GATEWAY_FEDERATION_URL": "https://own.example.org",
		"GATEWAY_FEDERATION_HUB_KEYS": strings.Repeat("cd", 32), "GATEWAY_FEDERATION_TOKEN_FILE": "/tmp/t"}))
	if c.MasterActive || c.FederationURL != "https://own.example.org" || c.FederationOpen || fedOrigin(&c) != "" {
		t.Fatalf("own hub replaced: %+v", c)
	}
	// SECURITY: bad values fail closed (CWE-20, CWE-319, CWE-522).
	for name, extra := range map[string]map[string]string{
		"mode":       {"GATEWAY_MASTER": "maybe"},
		"http":       {"GATEWAY_MASTER_URL": "http://master.example.org"},
		"userinfo":   {"GATEWAY_MASTER_URL": "https://u:p@master.example.org"},
		"short key":  {"GATEWAY_MASTER_HUB_KEYS": "abcd"},
		"no key":     {"GATEWAY_MASTER_HUB_KEYS": "", "GATEWAY_MASTER_URL": "https://master.example.org"},
		"same twice": {"GATEWAY_MASTER_HUB_KEYS": strings.Repeat("ab", 32) + "," + strings.Repeat("ab", 32)},
	} {
		if _, err := parseEnv(masterEnv(extra)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The full start-up validation accepts the master join.
	c, _ = parseEnv(masterEnv(nil))
	c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
	if err := c.Validate(); err != nil {
		t.Fatalf("master join refused by Validate: %v", err)
	}
}

// Master work runs only on nodes with serve_master, never on a node that only serves the public network.
func TestMasterMemberOnlyUsesServeMasterNodes(t *testing.T) {
	he := newHubEnv(t, openHub)
	mg := he.realMemberWith(t, "", func(c *Config) {
		c.FederationOpen, c.FederationTokenFile, c.FederationMinNodeTrust = true, "", "public"
		c.Master, c.MasterActive = "on", true
	})
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("open connect: %v", err)
	}
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	user := he.keyWithTrust(t, "public")
	setNodes := func(public, master bool) {
		mg.env.gw.Reg.mu.Lock()
		for _, n := range mg.env.gw.Reg.Nodes {
			n.ServesPublic, n.ServesMaster = public, master
		}
		mg.env.gw.Reg.mu.Unlock()
	}
	setNodes(true, false) // public opt-in is not a master opt-in (ADR-032 M5)
	if r := mg.drive(t, he.chatAsync(user, chat("from master", nil))); r.status == 200 {
		t.Fatalf("a node without serve_master served master work: %s", r.text)
	}
	mg.node.mu.Lock()
	hits := mg.node.hits
	mg.node.mu.Unlock()
	if hits != 0 {
		t.Fatalf("non-opted node got %d request(s)", hits)
	}
	setNodes(false, true)
	if r := mg.drive(t, he.chatAsync(user, chat("from master", nil))); r.status != 200 {
		t.Fatalf("serve_master node did not serve: %d %s", r.status, r.text)
	}
}

// serve_master comes from the node's capabilities as a strict boolean; dispatch refuses master work otherwise.
func TestAttachedNodeServeMasterOptIn(t *testing.T) {
	for name, tc := range map[string]struct {
		caps Map
		want bool
	}{"absent": {nil, false}, "false": {Map{"serve_master": false}, false}, "string": {Map{"serve_master": "true"}, false}, "true": {Map{"serve_master": true}, true}} {
		ae := setupAttach(t, nil)
		f := newFakeNode(t, ae)
		f.extraCaps = tc.caps
		f.attach(enroll)
		nodes := attachedNodes(ae.gw)
		if len(nodes) != 1 || nodes[0].ServesMaster != tc.want {
			t.Fatalf("%s: nodes %d, ServesMaster want %v", name, len(nodes), tc.want)
		}
		if !tc.want {
			resp, err := ae.gw.attach.dispatchOrigin(context.Background(), nodes[0], Map{"model": "m", "messages": []any{Map{"role": "user", "content": "x"}}}, originMaster)
			if err != nil || resp.StatusCode != 503 {
				t.Fatalf("%s: dispatch to a non-serving node = %v %v, want 503", name, resp, err)
			}
		}
	}
	// SECURITY: an unknown origin is never served (deny by default).
	if nodeServesOrigin(&Node{ServesPublic: true, ServesMaster: true}, "everyone") {
		t.Fatal("unknown origin served")
	}
}

// ADR-032 M2: "unrestricted" never bypasses isolation: master code reaches a host runner only like public code.
func TestMasterCodeIsAStrangerForHostRunners(t *testing.T) {
	c := DefaultConfig()
	host := &attachedPeer{sandbox: &sandboxCaps{Isolation: isoHostOS}}
	if hostCodeAllowed(&c, host, originMaster) || hostCodeAllowed(&c, host, originPublicNetwork) {
		t.Fatal("stranger code reached a host runner without GATEWAY_PUBLIC_HOST_CODE")
	}
	if !hostCodeAllowed(&c, host, "") {
		t.Fatal("own code refused")
	}
	c.PublicHostCode = true
	if !hostCodeAllowed(&c, host, originMaster) {
		t.Fatal("GATEWAY_PUBLIC_HOST_CODE must allow it")
	}
}

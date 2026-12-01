// tool_host_test.go checks ADR-037 P3 (tool_host.go): node roles models|tools|both, GATEWAY_TOOL_HOST and the
// gateway's own tools nodes (GATEWAY_LOCAL_TOOL_PEERS). Tests only; fake nodes, no network beyond loopback.
// Security: a node that may not host tools keeps no sandbox, web, compose or workspace record; a tools node gets no
// inference; the gateway's own tools node is private trust; bad settings are refused (NIST AC-4, CM-7, CWE-20).
package gateway

import (
	"strings"
	"testing"
)

// toolHostPeer is what the gateway recorded for one fake node after its capabilities.
type toolHostPeer struct {
	sandbox, workspace bool
	models             int
	trust              Trust
}

func toolHostState(t *testing.T, ae *attachEnv, f *fakeNode) toolHostPeer {
	t.Helper()
	a := ae.gw.attach
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.peers[f.peer]
	if p == nil || p.node == nil {
		t.Fatalf("peer %s not routed", f.peer)
	}
	_, ws := p.caps["workspace"]
	return toolHostPeer{sandbox: p.sandbox != nil, workspace: ws, models: len(p.loaded), trust: p.node.Trust()}
}

// attachWithRole attaches a fake node that has a runner, a workspace record and one loaded model, and reports role
// ("" = no role field, as before P3).
func attachWithRole(t *testing.T, ae *attachEnv, role string) *fakeNode {
	t.Helper()
	f := newFakeNode(t, ae)
	f.extraCaps = Map{"sandbox": workspaceRecord(), "workspace": Map{"max_files": 100.0, "max_bytes": 1e6,
		"max_file_bytes": 1e5, "features": []any{"workspace_sync_v1"}}}
	if role != "" {
		f.extraCaps["role"] = role
	}
	f.attach(enroll)
	return f
}

func TestToolHostRolesAndChoices(t *testing.T) {
	cases := []struct {
		name, host string
		local      bool // the node's peer id is in GATEWAY_LOCAL_TOOL_PEERS
		role       string
		want       toolHostPeer
	}{
		// GATEWAY_TOOL_HOST=any: the pre-P3 behaviour for every node that does not say "models".
		{"any, no role field", "any", false, "", toolHostPeer{true, true, 1, TrustTrusted}},
		{"any, both", "any", false, "both", toolHostPeer{true, true, 1, TrustTrusted}},
		{"any, odd role counts as both", "any", false, "admin", toolHostPeer{true, true, 1, TrustTrusted}},
		{"any, models node keeps no tool records", "any", false, "models", toolHostPeer{false, false, 1, TrustTrusted}},
		{"any, tools node gets no models", "any", false, "tools", toolHostPeer{true, true, 0, TrustTrusted}},
		// gateway: only the gateway's own tools nodes; they are private trust.
		{"gateway, other node", "gateway", false, "tools", toolHostPeer{false, false, 0, TrustTrusted}},
		{"gateway, own tools node", "gateway", true, "tools", toolHostPeer{true, true, 0, TrustPrivate}},
		{"gateway, own node that says models", "gateway", true, "models", toolHostPeer{false, false, 1, TrustPrivate}},
		// tools-node: only role tools (or the gateway's own).
		{"tools-node, both node", "tools-node", false, "both", toolHostPeer{false, false, 1, TrustTrusted}},
		{"tools-node, tools node", "tools-node", false, "tools", toolHostPeer{true, true, 0, TrustTrusted}},
		{"tools-node, own node without role", "tools-node", true, "", toolHostPeer{true, true, 1, TrustPrivate}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The fake node's peer id is only known after its key exists: make it first, then the gateway.
			var local string
			ae := setupAttach(t, func(c *Config) {
				c.ToolHost = tc.host
				if tc.local || tc.host == "gateway" {
					// A placeholder so "gateway" validates; replaced by the fake node's id below when it is local.
					c.LocalToolPeers = []string{"0000000000000000000000000000000000000000"}
				}
			})
			f := newFakeNode(t, ae)
			if tc.local {
				local = f.peer
				ae.gw.Cfg.LocalToolPeers = []string{local}
			}
			f.extraCaps = Map{"sandbox": workspaceRecord(), "workspace": Map{"max_files": 100.0, "max_bytes": 1e6,
				"max_file_bytes": 1e5, "features": []any{"workspace_sync_v1"}}}
			if tc.role != "" {
				f.extraCaps["role"] = tc.role
			}
			f.attach(enroll)
			if got := toolHostState(t, ae, f); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestToolHostModelsNodeKeepsChat(t *testing.T) {
	// A models node still serves chat; a tools node is never chosen for it.
	ae := setupAttach(t, nil)
	f := attachWithRole(t, ae, "models")
	f.run()
	defer f.shutdown()
	r := ae.call("POST", "/v1/chat/completions", ae.userKey(-1), chat("hi", nil))
	eq(t, r.status, 200, r.text)

	ae2 := setupAttach(t, nil)
	g := attachWithRole(t, ae2, "tools")
	g.run()
	defer g.shutdown()
	r = ae2.call("POST", "/v1/chat/completions", ae2.userKey(-1), chat("hi", nil))
	if r.status == 200 {
		t.Fatalf("a tools node answered chat: %s", r.text)
	}
}

func TestToolHostConfig(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.NodeListen, c.NodeKeyFile = "127.0.0.1:8090", "/tmp/k"
		return c
	}
	peer := strings.Repeat("ab", 20)
	for name, mutate := range map[string]func(*Config){
		"default any":            func(c *Config) {},
		"tools-node":             func(c *Config) { c.ToolHost = "tools-node" },
		"gateway with own peer":  func(c *Config) { c.ToolHost, c.LocalToolPeers = "gateway", []string{peer} },
		"any with a listed peer": func(c *Config) { c.LocalToolPeers = []string{peer} },
	} {
		c := base()
		mutate(&c)
		if err := c.Validate(); err != nil {
			t.Fatalf("%s: refused: %v", name, err)
		}
	}
	for name, mutate := range map[string]func(*Config){
		"unknown host":           func(c *Config) { c.ToolHost = "anywhere" },
		"gateway without peers":  func(c *Config) { c.ToolHost = "gateway" },
		"bad peer id":            func(c *Config) { c.LocalToolPeers = []string{"node-1"} },
		"upper-case not allowed": func(c *Config) { c.LocalToolPeers = []string{strings.ToUpper(peer)} },
		"too many peers": func(c *Config) {
			for i := 0; i < 17; i++ {
				c.LocalToolPeers = append(c.LocalToolPeers, peer)
			}
		},
	} {
		c := base()
		mutate(&c)
		if c.Validate() == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

func TestToolHostOwnNodeNeedsNoApproval(t *testing.T) {
	// With approval on (setup.sh --serve-nodes), the gateway's own tools node is routed at once (its peer id in
	// GATEWAY_LOCAL_TOOL_PEERS is the approval); any other node still waits for an admin.
	ae := setupAttach(t, func(c *Config) {
		c.NodeRequireApproval = true
		c.ToolHost, c.LocalToolPeers = "gateway", []string{"0000000000000000000000000000000000000000"}
	})
	own, other := newFakeNode(t, ae), newFakeNode(t, ae)
	ae.gw.Cfg.LocalToolPeers = []string{own.peer}
	own.extraCaps = Map{"role": "tools", "sandbox": workspaceRecord()}
	own.attach(enroll)
	other.attach(enroll)
	a := ae.gw.attach
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.peers[own.peer]; p == nil || p.node == nil || p.sandbox == nil || p.node.Trust() != TrustPrivate {
		t.Fatalf("own tools node not routed with its runner at private trust: %+v", p)
	}
	if p := a.peers[other.peer]; p == nil || p.node != nil {
		t.Fatal("an unapproved node was routed")
	}
}

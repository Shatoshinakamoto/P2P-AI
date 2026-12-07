package gateway

// admin_scopes_test.go — tests for NR-13 RS-2a scoped admin keys (admin_scopes.go): inert while off, observe reads
// only its allow-list, propose adds only the two dry runs, neither can change state, mint keys or chat, and path
// tricks do not match (NIST AC-6, CWE-269, CWE-22).

import (
	"testing"
)

func scopesOn(c *Config) {
	c.Fabric = defaultFabric()
	c.Fabric.AdminScopes, c.Fabric.RoutingProfiles = "on", "on"
}

func scopedAdminKey(t *testing.T, e *env, role string) string {
	t.Helper()
	r := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "dash-" + role[6:], "role": role})
	k, _ := r.json["key"].(string)
	if r.status != 201 || k == "" || r.json["role"] != role {
		t.Fatalf("%s key: %d %s", role, r.status, r.text)
	}
	return k
}

func TestAdminScopesInertWhileOff(t *testing.T) {
	e := setup(t, nil)
	k := scopedAdminKey(t, e, roleAdminObserve)
	if r := e.call("GET", "/v1/admin/usage", k, nil); r.status != 403 {
		t.Fatalf("scoped key used while off: %d", r.status)
	}
}

func TestAdminScopesObserveAndPropose(t *testing.T) {
	e := setup(t, scopesOn)
	obs, pro := scopedAdminKey(t, e, roleAdminObserve), scopedAdminKey(t, e, roleAdminPropose)
	for _, p := range []string{"/v1/status", "/v1/admin/usage", "/v1/admin/audit", "/v1/admin/jobs", "/v1/admin/fit",
		"/v1/admin/routing/profiles", "/v1/admin/config/schema"} {
		for _, k := range []string{obs, pro} {
			if r := e.call("GET", p, k, nil); r.status != 200 {
				t.Errorf("GET %s: %d %s", p, r.status, r.text)
			}
		}
	}
	preset := studioPreset("chat", map[string]string{"X-P2P-Route": "climb-up"})
	// observe: no dry runs; propose: dry runs only.
	if r := e.call("POST", presetsRoute+"/check", obs, preset); r.status != 403 {
		t.Fatalf("observe ran a dry run: %d", r.status)
	}
	if r := e.call("POST", presetsRoute+"/check", pro, preset); r.status != 200 {
		t.Fatalf("propose dry run: %d %s", r.status, r.text)
	}
	// Neither may change state, mint keys, read keys or tokens, or use the user API.
	refused := []struct {
		m, p string
		body any
	}{
		{"POST", presetsRoute + "/coding", preset},
		{"DELETE", presetsRoute + "/coding", nil},
		{"POST", "/v1/admin/keys", Map{"name": "x", "role": "admin"}},
		{"GET", "/v1/admin/keys", nil},
		{"GET", "/v1/admin/federation/tokens", nil},
		{"POST", "/v1/admin/nodes/approve", Map{}},
		{"POST", "/v1/admin/orchestrator/slots/unblock", Map{"peer_id": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"POST", "/v1/admin/orchestrator/slots/release", Map{"peer_id": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"POST", "/v1/admin/fabric/boards/roadmap", Map{"op": "add", "task": "t"}},
		{"GET", "/v1/admin/routing/profiles/../../keys", nil},
		{"GET", "/v1/admin/routing/profiles/a/b", nil},
		{"GET", "/v1/admin/routing/profiles/check", nil},
		{"POST", "/v1/chat/completions", Map{"model": "m", "messages": []Map{{"role": "user", "content": "hi"}}}},
		{"GET", "/v1/models", nil},
	}
	for _, c := range refused {
		for _, k := range []string{obs, pro} {
			if r := e.call(c.m, c.p, k, c.body); r.status != 403 && r.status != 404 {
				t.Errorf("%s %s allowed for a scoped key: %d %s", c.m, c.p, r.status, r.text)
			}
		}
	}
	// The full admin key is unchanged.
	if r := e.call("POST", presetsRoute+"/coding", adminKey, preset); r.status != 200 {
		t.Fatalf("admin store: %d", r.status)
	}
	if r := e.call("GET", presetsRoute+"/coding", obs, nil); r.status != 200 {
		t.Fatalf("observe reads a stored preset: %d", r.status)
	}
}

func TestAdminScopeAllowList(t *testing.T) {
	for _, c := range []struct {
		role, m, p string
		want       bool
	}{
		{roleAdminObserve, "GET", "/v1/admin/usage", true},
		{roleAdminObserve, "HEAD", "/v1/admin/usage", false},
		{roleAdminObserve, "POST", "/v1/admin/config/validate", false},
		{roleAdminPropose, "POST", "/v1/admin/config/validate", true},
		{roleAdminPropose, "PUT", "/v1/admin/config/validate", false},
		{roleAdminObserve, "GET", "/v1/admin/fabric/boards/roadmap", true},
		{roleAdminObserve, "GET", "/v1/admin/fabric/boards/Road%2Fmap", false},
		{roleAdminObserve, "GET", "/v1/admin/usage/", false},
		{"admin", "GET", "/v1/admin/usage", false}, // only scoped roles go through this check
		{"user", "GET", "/v1/admin/usage", false},
	} {
		if got := adminScopeAllows(c.role, c.m, c.p); got != c.want {
			t.Errorf("%s %s %s = %v", c.role, c.m, c.p, got)
		}
	}
	if err := (FabricConfig{AdminScopes: "maybe"}).validate(); err == nil {
		t.Fatal("bad GATEWAY_ADMIN_SCOPES accepted")
	}
}

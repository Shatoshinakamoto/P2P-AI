// admin_key_limits_test.go -- tests for PATCH /v1/admin/keys/{id}: editing a user key's monthly token cap and lowest
// node trust level in place (desktop app redesign R2).
//
// Security exercised: admin-only (401 without the admin key, 403 with a user key); only the two fields may be sent
// (a role change is refused, CWE-915); the trust level is allow-listed (CWE-20); admin-root and other admin keys are
// refused (NIST AC-6); the key keeps working with the same secret after the change.
package gateway

import "testing"

func TestAdminKeyLimitsEdit(t *testing.T) {
	e := setup(t, nil)
	made := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "alice", "monthly_token_cap": 1000})
	mustStatus(t, made, 201, "create")
	id, secret := made.json["id"].(string), made.json["key"].(string)
	path := "/v1/admin/keys/" + id

	// Not an admin: refused, nothing changes.
	mustStatus(t, e.call("PATCH", path, "", Map{"monthly_token_cap": 5}), 401, "no key")
	mustStatus(t, e.call("PATCH", path, secret, Map{"monthly_token_cap": 5}), 403, "user key")

	// Cap and trust change together; the answer is the public record.
	r := e.call("PATCH", path, adminKey, Map{"monthly_token_cap": 250000, "min_trust": "private"})
	mustStatus(t, r, 200, "edit")
	eq(t, r.json["monthly_cap"], float64(250000), "cap")
	eq(t, r.json["min_trust"], "private", "trust")
	eq(t, r.json["name"], "alice", "name kept")

	// Only one field: the other stays.
	r = e.call("PATCH", path, adminKey, Map{"min_trust": "public"})
	mustStatus(t, r, 200, "trust only")
	eq(t, r.json["monthly_cap"], float64(250000), "cap kept")
	eq(t, r.json["min_trust"], "public", "trust changed")

	// null cap and "" trust go back to the gateway's defaults.
	r = e.call("PATCH", path, adminKey, Map{"monthly_token_cap": nil, "min_trust": ""})
	mustStatus(t, r, 200, "defaults")
	eq(t, r.json["monthly_cap"], float64(e.gw.Cfg.DefaultMonthlyTokens), "default cap")
	eq(t, r.json["min_trust"], e.gw.Cfg.defaultMinTrustLevel().String(), "default trust")

	// The list shows the change, and the same secret still authenticates.
	var found bool
	for _, k := range e.call("GET", "/v1/admin/keys", adminKey, nil).json["keys"].([]any) {
		if k.(map[string]any)["id"] == id {
			found = true
		}
	}
	eq(t, found, true, "still listed")
	mustStatus(t, e.call("GET", "/v1/usage", secret, nil), 200, "secret still works")

	// Refused shapes.
	for name, body := range map[string]Map{
		"role change":    {"role": "admin"},
		"models change":  {"models": []string{"m"}},
		"negative cap":   {"monthly_token_cap": -1},
		"fractional cap": {"monthly_token_cap": 1.5},
		"string cap":     {"monthly_token_cap": "10"},
		"bad trust":      {"min_trust": "everyone"},
		"trust number":   {"min_trust": 3},
		"empty body":     {},
	} {
		mustStatus(t, e.call("PATCH", path, adminKey, body), 400, name)
	}
	mustStatus(t, e.call("PATCH", "/v1/admin/keys/k0000000000", adminKey, Map{"min_trust": "private"}), 404, "unknown key")
	mustStatus(t, e.call("PATCH", "/v1/admin/keys/admin-root", adminKey, Map{"min_trust": "public"}), 400, "root key")
	adm := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "ops", "role": "admin"})
	mustStatus(t, e.call("PATCH", "/v1/admin/keys/"+adm.json["id"].(string), adminKey, Map{"min_trust": "public"}), 400, "admin key")
}

// With shared state (Redis), an edit made on one replica is what every other replica enforces.
func TestAdminKeyLimitsEditShared(t *testing.T) {
	_, a, b := sharedPair(t, nil)
	made := a.call("POST", "/v1/admin/keys", adminKey, Map{"name": "bob", "monthly_token_cap": 1000})
	mustStatus(t, made, 201, "create on a")
	id := made.json["id"].(string)
	mustStatus(t, a.call("PATCH", "/v1/admin/keys/"+id, adminKey, Map{"monthly_token_cap": 42, "min_trust": "private"}), 200, "edit on a")
	var seen Map
	for _, k := range b.call("GET", "/v1/admin/keys", adminKey, nil).json["keys"].([]any) {
		if m := k.(map[string]any); m["id"] == id {
			seen = m
		}
	}
	if seen == nil {
		t.Fatal("replica b does not list the key")
	}
	eq(t, seen["monthly_cap"], float64(42), "b sees the new cap")
	eq(t, seen["min_trust"], "private", "b sees the new trust")
}

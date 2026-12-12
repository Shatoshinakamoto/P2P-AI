// node_state_peer_test.go — POST /v1/admin/nodes/state by peer_id and admin_state in GET /v1/admin/nodes/attached
// (desktop redesign quarantine/drain, 2026-12-08). Checks strict input (CWE-20), unknown peers (404), admin-only
// access (NIST AC-3) and that the override shows in the attached view and clears with "ready".
package gateway

import "testing"

func TestAdminNodeStateByPeerID(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	name := "docker-live-node-" + f.peer[:6]
	attached := func() Map {
		r := mustStatus(t, ae.call("GET", "/v1/admin/nodes/attached", adminKey, nil), 200, "attached")
		return r.json["nodes"].([]any)[0].(Map)
	}
	if n := attached(); n["admin_state"] != nil {
		t.Fatalf("fresh node has admin_state: %v", n)
	}
	for _, c := range []struct {
		body   Map
		status int
	}{
		{Map{"peer_id": "XYZ", "state": "draining"}, 400},
		{Map{"peer_id": f.peer, "node": name, "state": "draining"}, 400},
		{Map{"peer_id": f.peer, "state": "gone"}, 400},
		{Map{"peer_id": "0123456789abcdef0123456789abcdef01234567", "state": "draining"}, 404},
	} {
		if r := ae.call("POST", "/v1/admin/nodes/state", adminKey, c.body); r.status != c.status {
			t.Fatalf("%v: %d %s", c.body, r.status, r.text)
		}
	}
	// SECURITY: a user key cannot change node states.
	if r := ae.call("POST", "/v1/admin/nodes/state", ae.userKey(-1), Map{"peer_id": f.peer, "state": "draining"}); r.status != 403 && r.status != 401 {
		t.Fatalf("user key: %d", r.status)
	}
	r := mustStatus(t, ae.call("POST", "/v1/admin/nodes/state", adminKey, Map{"peer_id": f.peer, "state": "quarantined"}), 200, "quarantine")
	if r.json["node"] != name || r.json["state"] != "quarantined" {
		t.Fatalf("answer: %v", r.json)
	}
	if n := attached(); n["admin_state"] != "quarantined" {
		t.Fatalf("attached view: %v", n)
	}
	mustStatus(t, ae.call("POST", "/v1/admin/nodes/state", adminKey, Map{"peer_id": f.peer, "state": "draining"}), 200, "drain")
	if n := attached(); n["admin_state"] != "draining" {
		t.Fatalf("attached view: %v", n)
	}
	mustStatus(t, ae.call("POST", "/v1/admin/nodes/state", adminKey, Map{"peer_id": f.peer, "state": "ready"}), 200, "ready")
	if n := attached(); n["admin_state"] != nil {
		t.Fatalf("cleared view: %v", n)
	}
}

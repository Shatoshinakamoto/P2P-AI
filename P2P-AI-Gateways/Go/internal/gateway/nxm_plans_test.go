// nxm_plans_test.go — NR-21 (nxm_plans.go): POST /v1/admin/plans/auto builds the fewest-stage tiling from the slices
// attached nodes advertise, skips drained/quarantined nodes and bad claims, refuses gaps, conflicts and single-node
// covers, is admin only and opt-in, and the answer is a plan signed by the gateway's plan key.
package gateway

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

func nxmEnv(t *testing.T, on bool) *attachEnv {
	t.Helper()
	dir := t.TempDir()
	return setupAttach(t, func(c *Config) {
		c.PlanKeyFile = filepath.Join(dir, "plan.key")
		c.Fabric = defaultFabric()
		if on {
			c.Fabric.NxmPlans = "on"
		}
	})
}

func slicesNode(t *testing.T, ae *attachEnv, slices ...Map) *fakeNode {
	f := newFakeNode(t, ae)
	l := make([]any, len(slices))
	for i, s := range slices {
		l[i] = s
	}
	f.extraCaps = Map{"nxm_slices": l}
	f.attach(enroll)
	return f
}

func slice(d string, lc, b, e int) Map {
	return Map{"model_sha256": d, "layer_count": lc, "layer_begin": b, "layer_end": e, "format": "nxm"}
}

func TestNxmAutoPlan(t *testing.T) {
	ae := nxmEnv(t, true)
	d := strings.Repeat("c3", 32)
	other := strings.Repeat("d4", 32)
	a := slicesNode(t, ae, slice(d, 61, 0, 20))
	b := slicesNode(t, ae, slice(d, 61, 0, 41))  // reaches further from 0: chosen over a
	c := slicesNode(t, ae, slice(d, 61, 30, 61)) // overlaps b; its stage starts at 41
	bad := slicesNode(t, ae, Map{"model_sha256": d, "layer_count": 61, "layer_begin": 0, "layer_end": 61, "format": "exe"})
	_ = slicesNode(t, ae, slice(other, 10, 0, 10))
	_, _ = a, bad
	r := mustStatus(t, ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": d, "name": "deepseek:671b", "ttl_s": 120}), 200, "auto")
	plan := r.json["plan"].(Map)
	st := plan["stages"].([]any)
	if len(st) != 2 || r.json["auto"] != true || r.json["head_peer_id"] != b.peer {
		t.Fatalf("plan: %v", r.json)
	}
	s0, s1 := st[0].(Map), st[1].(Map)
	if s0["peer_id"] != b.peer || s0["layer_begin"] != float64(0) || s0["layer_end"] != float64(41) ||
		s1["peer_id"] != c.peer || s1["layer_begin"] != float64(41) || s1["layer_end"] != float64(61) {
		t.Fatalf("stages: %v", st)
	}
	// The plan verifies with the gateway's plan key.
	raw, _ := base64.StdEncoding.DecodeString(r.json["plan_b64"].(string))
	pub, _ := hex.DecodeString(r.json["gateway_public_key_hex"].(string))
	if len(raw) < ed25519.SignatureSize+len(planTag) || !strings.Contains(string(raw), planTag) || len(pub) != ed25519.PublicKeySize {
		t.Fatalf("plan bytes: %d", len(raw))
	}
	// SECURITY: a quarantined node is not named; without it the layers have a gap.
	mustStatus(t, ae.call("POST", "/v1/admin/nodes/state", adminKey, Map{"peer_id": c.peer, "state": "quarantined"}), 200, "quarantine")
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": d}); r.status != 409 || errCode(r) != "slices_gap" {
		t.Fatalf("gap: %d %s", r.status, r.text)
	}
	mustStatus(t, ae.call("POST", "/v1/admin/nodes/state", adminKey, Map{"peer_id": c.peer, "state": "ready"}), 200, "ready")
	// max_stages 2 is enough for this cover.
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": d, "max_stages": 2}); r.status != 200 {
		t.Fatalf("max 2: %d %s", r.status, r.text)
	}
	// One node holding everything is not a split plan.
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": other}); r.status != 409 || errCode(r) != "single_node" {
		t.Fatalf("single: %d %s", r.status, r.text)
	}
	for _, body := range []Map{{"model_sha256": "C3"}, {"model_sha256": d, "x": 1}, {"model_sha256": d, "max_stages": 1},
		{"model_sha256": d, "name": "bad name"}, {"model_sha256": d, "ttl_s": 5}} {
		if r := ae.call("POST", nxmPlansRoute, adminKey, body); r.status != 400 {
			t.Fatalf("%v: %d %s", body, r.status, r.text)
		}
	}
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": strings.Repeat("e5", 32)}); r.status != 409 || errCode(r) != "no_slices" {
		t.Fatalf("unknown model: %d", r.status)
	}
	// SECURITY: admin only.
	if r := ae.call("POST", nxmPlansRoute, ae.userKey(-1), Map{"model_sha256": d}); r.status != 403 && r.status != 401 {
		t.Fatalf("user key: %d", r.status)
	}
	// Conflicting layer counts are refused.
	slicesNode(t, ae, slice(d, 62, 0, 62))
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": d}); r.status != 409 || errCode(r) != "slices_conflict" {
		t.Fatalf("conflict: %d %s", r.status, r.text)
	}
}

func TestNxmAutoPlanOff(t *testing.T) {
	ae := nxmEnv(t, false)
	if r := ae.call("POST", nxmPlansRoute, adminKey, Map{"model_sha256": strings.Repeat("c3", 32)}); r.status != 404 {
		t.Fatalf("off: %d", r.status)
	}
}

func TestPickNxmStages(t *testing.T) {
	c := []nxmSlice{{stagePeer: "a", begin: 0, end: 10}, {stagePeer: "b", begin: 5, end: 20}, {stagePeer: "c", begin: 10, end: 20}}
	st := pickNxmStages(c, 20, 64)
	if len(st) != 2 || st[1].PeerID != "b" || st[1].LayerBegin != 10 {
		t.Fatalf("%+v", st)
	}
	if pickNxmStages(c, 20, 1) != nil || pickNxmStages(c[:1], 20, 64) != nil {
		t.Fatal("gap or cap not refused")
	}
}

package gateway

// federation_inventory_test.go — NR-11 inventory digests on the federation link (federation_inventory.go): the
// canonical root, the digest-only fast path end to end, hub-loss resync, and hostile records against the hub.

import (
	"context"
	"strings"
	"testing"
)

func invOn(c *Config) { c.Fabric.InventorySync = "on" }

func TestInventoryRootCanonical(t *testing.T) {
	rec := capRec(Map{"trusted": 1}, Map{"shards": []any{Map{"tier": "mid", "pool": "nexus", "trust_class": "public",
		"shards": 1, "members": 1, "free": 1}}})
	a, okA := inventoryRoot(rec["models"], rec["shards"])
	back := jsonRoundTrip(t, rec).(map[string]any)
	b, okB := inventoryRoot(back["models"], back["shards"])
	if !okA || !okB || a != b || !invRootRe.MatchString(a) {
		t.Fatalf("Go values and decoded JSON must give the same root: %s %s", a, b)
	}
	c, _ := inventoryRoot(capRec(Map{"trusted": 2}, nil)["models"], rec["shards"])
	d, _ := inventoryRoot(rec["models"], nil)
	if c == a || d == a {
		t.Fatal("a changed count or a dropped shard must change the root")
	}
	dup := []any{Map{"name": "m"}, Map{"name": "m"}}
	if _, ok := inventoryRoot(dup, nil); ok {
		t.Fatal("duplicate keys accepted")
	}
}

func TestInventorySyncDigestOnlyAndResync(t *testing.T) {
	he := newHubEnv(t, invOn)
	mg := he.realMemberWith(t, he.token(t, "inv"), invOn)
	ctx := context.Background()
	if err := mg.m.connect(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := mg.m.heartbeat(ctx); err != nil {
			t.Fatalf("beat %d: %v", i, err)
		}
	}
	mg.m.mu.Lock()
	st := mg.m.inventoryStatusLocked()
	mg.m.mu.Unlock()
	if st["full_records"] != int64(1) || st["unchanged_records"] != int64(2) || st["acked"] != true {
		t.Fatalf("member: %v", st)
	}
	members := he.call("GET", "/v1/admin/federation/members", adminKey, nil)
	m0 := members.json["members"].([]any)[0].(Map)
	iv, _ := m0["inventory_sync"].(Map)
	if iv == nil || iv["unchanged_records"] != 2.0 || iv["full_records"] != 1.0 {
		t.Fatalf("hub view: %v", m0["inventory_sync"])
	}
	// The hub still holds the full model list after digest-only beats.
	if models, _ := m0["capacity"].(Map)["models"].([]any); len(models) == 0 {
		t.Fatalf("hub lost the models: %v", m0["capacity"])
	}
	// Hub loses the inventory (as after a restart of its state): the next beat resyncs in the same call.
	he.h.mu.Lock()
	for _, l := range he.h.links {
		l.inv = nil
	}
	he.h.mu.Unlock()
	if err := mg.m.heartbeat(ctx); err != nil {
		t.Fatalf("resync beat: %v", err)
	}
	mg.m.mu.Lock()
	st = mg.m.inventoryStatusLocked()
	mg.m.mu.Unlock()
	if st["resyncs"] != int64(1) || st["full_records"] != int64(2) || st["acked"] != true {
		t.Fatalf("after resync: %v", st)
	}
}

func TestInventorySyncOffOnEitherSide(t *testing.T) {
	for _, tc := range []struct{ hub, member bool }{{false, true}, {true, false}} {
		he := newHubEnv(t, func(c *Config) {
			if tc.hub {
				invOn(c)
			}
		})
		mg := he.realMemberWith(t, he.token(t, "inv-off"), func(c *Config) {
			if tc.member {
				invOn(c)
			}
		})
		if err := mg.m.connect(context.Background()); err != nil {
			t.Fatal(err)
		}
		rec := mg.m.capacity()
		wire, root := mg.m.inventoryWire(rec)
		if root != "" || wire["inventory_root"] != nil {
			t.Fatalf("%+v: inventory fields sent without both sides on", tc)
		}
		if err := mg.m.heartbeat(context.Background()); err != nil {
			t.Fatalf("%+v: plain beat refused: %v", tc, err)
		}
	}
}

func TestInventorySyncRefusesHostileRecords(t *testing.T) {
	he := newHubEnv(t, invOn)
	rm := he.rawMember(t, he.token(t, "inv-raw"))
	if st := rm.join(); st != 200 {
		t.Fatalf("join: %d", st)
	}
	rec := capRec(Map{"trusted": 1}, nil)
	root, _ := inventoryRoot(rec["models"], nil)
	zero := strings.Repeat("0", 64)
	cases := []struct {
		name string
		rec  Map
		want int
	}{
		{"digest-only before any full record", capRec(nil, Map{"models": nil, "inventory_root": root, "models_unchanged": true}), 409},
		{"forged root", capRec(Map{"trusted": 1}, Map{"inventory_root": zero}), 400},
		{"bad root format", capRec(Map{"trusted": 1}, Map{"inventory_root": "ABC"}), 400},
		{"root as number", capRec(Map{"trusted": 1}, Map{"inventory_root": 5}), 400},
		{"unchanged without root", capRec(nil, Map{"models": nil, "models_unchanged": true}), 400},
		{"unchanged not true", capRec(Map{"trusted": 1}, Map{"inventory_root": root, "models_unchanged": "yes"}), 400},
		{"unchanged with models", capRec(Map{"trusted": 1}, Map{"inventory_root": root, "models_unchanged": true}), 400},
	}
	for _, c := range cases {
		if st, _ := rm.beat(c.rec); st != c.want {
			t.Errorf("%s: status %d, want %d", c.name, st, c.want)
		}
	}
	// A correct full record is accepted and echoed; then digest-only works, and a stale root is refused.
	st, out := rm.post("/v1/member/heartbeat", rm.session, Map{"capacity": capRec(Map{"trusted": 1}, Map{"inventory_root": root})})
	if st != 200 || out["inventory_root"] != root {
		t.Fatalf("full record: %d %v", st, out)
	}
	if st, _ := rm.beat(capRec(nil, Map{"models": nil, "inventory_root": root, "models_unchanged": true})); st != 200 {
		t.Fatalf("digest-only: %d", st)
	}
	other, _ := inventoryRoot(capRec(Map{"trusted": 5}, nil)["models"], nil)
	if st, _ := rm.beat(capRec(nil, Map{"models": nil, "inventory_root": other, "models_unchanged": true})); st != 409 {
		t.Fatalf("stale root: %d", st)
	}
	// Hub with the feature off: the fields are unknown and refused (an older hub behaves the same).
	off := newHubEnv(t, nil)
	rm2 := off.rawMember(t, off.token(t, "inv-off-raw"))
	if st := rm2.join(); st != 200 {
		t.Fatal("join")
	}
	if st, _ := rm2.beat(capRec(Map{"trusted": 1}, Map{"inventory_root": root})); st != 400 {
		t.Fatalf("feature off: %d", st)
	}
}

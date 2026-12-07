// File: orchestrator_swarm_test.go
// Purpose: tests for ADR-039 M6 groundwork (orchestrator_slots.go): a swarm-capable Nexus slot node holds a place in
// the swarm half of its Nexus pool (choice O9), the advert's swarm_* counts follow, and the board shows it.
// Hostile cases: forged or partial swarm records (bad key, inference false, no native lane, an Ollama node claiming a
// swarm) never reach the swarm half (CWE-345, CWE-20); the swarm half never exceeds cap/2 (CWE-770).
package gateway

import (
	"strings"
	"testing"
	"time"
)

// orchSwarmCaps is a node capability record with a valid native lane and the given swarm record.
func orchSwarmCaps(engine string, swarm Map) Map {
	native := Map{"profile_version": float64(1), "engine_version": "0.9.0"}
	if swarm != nil {
		swarm["grants_v1"] = true
		native["swarm"] = swarm
	}
	return Map{"model_engine": engine, "nexus_native": native}
}

func TestOrchSwarmCapable(t *testing.T) {
	key := strings.Repeat("ab", 32)
	if !orchSwarmCapable(orchSwarmCaps("nexus-runtime", Map{"key": key, "inference": true})) {
		t.Fatal("a valid swarm record was not recognised")
	}
	for name, caps := range map[string]Map{
		"no swarm":        orchSwarmCaps("nexus-runtime", nil),
		"inference false": orchSwarmCaps("nexus-runtime", Map{"key": key, "inference": false}),
		"inference text":  orchSwarmCaps("nexus-runtime", Map{"key": key, "inference": "true"}),
		"short key":       orchSwarmCaps("nexus-runtime", Map{"key": "ab", "inference": true}),
		"upper key":       orchSwarmCaps("nexus-runtime", Map{"key": strings.ToUpper(key), "inference": true}),
		"no native lane":  {"model_engine": "nexus-runtime", "nexus_native": Map{"swarm": Map{"grants_v1": true, "key": key, "inference": true}}},
		"no grants_v1": {"model_engine": "nexus-runtime", "nexus_native": Map{"profile_version": float64(1),
			"engine_version": "0.9.0", "swarm": Map{"key": key, "inference": true}}},
		"not a map": {"nexus_native": "swarm"},
	} {
		if orchSwarmCapable(caps) {
			t.Errorf("%s: accepted", name)
		}
	}
	ae, _ := orchSetup(t, nil)
	a := ae.gw.attach
	loaded := map[string]string{"x:671b": "d"}
	if c := a.claimOf(loaded, nil, orchSwarmCaps("nexus-runtime", Map{"key": key, "inference": true}), nil, nil); !c.Swarm || c.Pool != "big_nexus" {
		t.Fatalf("nexus swarm claim: %+v", c)
	}
	// SECURITY: an Ollama node cannot claim a swarm place, whatever its record says.
	if c := a.claimOf(loaded, nil, orchSwarmCaps("ollama", Map{"key": key, "inference": true}), nil, nil); c.Swarm {
		t.Fatalf("ollama swarm claim: %+v", c)
	}
}

func TestOrchSwarmHalfOfTheNexusPool(t *testing.T) {
	caps := defaultOrchSlots()
	caps.Pools["big_nexus"] = 5 // swarm half: 2
	b := newOrchBoard(caps)
	now := time.Unix(1800000000, 0)
	add := func(id string, c orchClaim) *orchEntry {
		e := &orchEntry{claim: c}
		if !b.placeLocked(id, e, now) {
			t.Fatalf("%s refused", id)
		}
		b.entries[id] = e
		return e
	}
	sw := orchClaim{Pool: "big_nexus", Engine: "nexus", Model: "x:671b", Swarm: true}
	single := orchClaim{Pool: "big_nexus", Engine: "nexus", Model: "x:671b"}
	if e := add("s1", sw); !e.swarm || e.pool != "big_nexus" {
		t.Fatalf("first swarm node: %+v", e)
	}
	if got := openSlots(caps, b.usedLocked()); got["swarm_big"] != int64(1) || got["big_nexus"] != int64(4) {
		t.Fatalf("open after one: %v", got)
	}
	add("s2", sw)
	// The swarm half is full: the third swarm-capable node holds its place as a single node.
	if e := add("s3", sw); e.swarm || e.pool != "big_nexus" || e.state != slotHeld {
		t.Fatalf("third swarm node: %+v", e)
	}
	add("n1", single)
	if u := b.usedLocked(); u["big_nexus"] != 4 || u["swarm_big"] != 2 {
		t.Fatalf("used: %v", u)
	}
	if got := openSlots(caps, b.usedLocked()); got["swarm_big"] != int64(0) || got["big_nexus"] != int64(1) {
		t.Fatalf("open when the half is full: %v", got)
	}
	// A swarm node that leaves frees a swarm place; re-placing resets the flag.
	delete(b.entries, "s1")
	e := b.entries["s3"]
	b.placeLocked("s3", e, now)
	if !e.swarm || b.usedLocked()["swarm_big"] != 2 {
		t.Fatalf("re-placed: %+v %v", e, b.usedLocked())
	}
	// A pool of 1 has no swarm half (1/2 = 0): a swarm-capable node is a single node there.
	one := defaultOrchSlots()
	one.Pools["small_nexus"] = 1
	b1 := newOrchBoard(one)
	e1 := &orchEntry{claim: orchClaim{Pool: "small_nexus", Engine: "nexus", Model: "m", Swarm: true}}
	if !b1.placeLocked("z", e1, now) || e1.swarm {
		t.Fatalf("pool of one: %+v", e1)
	}
	if orchSwarmKey("big_ollama") != "" || orchSwarmKey("medium_nexus") != "swarm_medium" {
		t.Fatal("orchSwarmKey")
	}
}

// TestOrchSlotSwarmGate: on a Dev-Orchestrator only slot nodes holding a measured swarm place may join a grant; the
// owner's token nodes and gateways outside slot mode follow the E10 rules alone.
func TestOrchSlotSwarmGate(t *testing.T) {
	ae, _ := orchSetup(t, nil)
	a := ae.gw.attach
	a.mu.Lock()
	defer a.mu.Unlock()
	a.peers["own"] = &attachedPeer{peerID: "own"}
	a.peers["slot"] = &attachedPeer{peerID: "slot", open: true}
	if !a.slotSwarmLocked("own") {
		t.Fatal("an owner node was gated")
	}
	if a.slotSwarmLocked("slot") {
		t.Fatal("a slot node with no entry may join")
	}
	e := &orchEntry{pool: "big_nexus", state: slotHeld, measured: true}
	a.slots.entries["slot"] = e
	if a.slotSwarmLocked("slot") {
		t.Fatal("a single-node place may join")
	}
	e.swarm = true
	if !a.slotSwarmLocked("slot") {
		t.Fatal("a measured swarm place was refused")
	}
	for name, f := range map[string]func(){
		"unmeasured": func() { e.measured = false },
		"standby":    func() { e.state = slotStandby },
		"no pool":    func() { e.pool = "" },
	} {
		e.measured, e.state, e.pool = true, slotHeld, "big_nexus"
		f()
		if a.slotSwarmLocked("slot") {
			t.Errorf("%s: may join", name)
		}
	}
	saved := a.slots
	a.slots = nil
	if !a.slotSwarmLocked("slot") {
		t.Error("outside slot mode the gate applied")
	}
	a.slots = saved
}

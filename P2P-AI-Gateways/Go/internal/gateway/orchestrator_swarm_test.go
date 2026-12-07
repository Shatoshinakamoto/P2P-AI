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

// TestOrchSwarmCountSetting: GATEWAY_ORCH_SWARM_COUNT is members (default) or head, and head needs the
// Dev-Orchestrator role (ADR-039 M6 option B).
func TestOrchSwarmCountSetting(t *testing.T) {
	for _, c := range []struct {
		role, count string
		ok          bool
	}{
		{roleGateway, "", true}, {roleGateway, "members", true}, {roleGateway, "head", false},
		{roleDevOrchestrator, "head", true}, {roleDevOrchestrator, "members", true}, {roleDevOrchestrator, "all", false},
		{roleDevOrchestrator, "HEAD ", false},
	} {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.Role, cfg.OrchSwarmCount = adminKey, c.role, c.count
		if err := cfg.validateOrchestrator(); (err == nil) != c.ok {
			t.Errorf("%s %q: %v", c.role, c.count, err)
		}
	}
}

// TestOrchSwarmHeadOnlyRun: with GATEWAY_ORCH_SWARM_COUNT=head a single node whose runtime allows own peering runs
// as head with no grant; without the setting, without own peering or above public trust nothing runs.
func TestOrchSwarmHeadOnlyRun(t *testing.T) {
	body := Map{"model": "m.gguf", "prompt": "hi", "max_tokens": 8.0}
	// Default (members): one node is not a swarm, whatever its runtime allows.
	members := setupAttach(t, func(c *Config) { c.Fabric.NexusSwarm, c.Role = "on", roleDevOrchestrator })
	newSwarmFakeOpt(t, members, 24, true)
	mk := mustStatus(t, members.call("POST", "/v1/admin/keys", adminKey, Map{"name": "pub", "min_trust": "public"}), 201, "public key").json["key"].(string)
	if r := members.call("POST", "/v1/nexus/swarm", mk, body); r.status != 503 {
		t.Fatalf("members mode: %d %s", r.status, r.text)
	}
	ae := setupAttach(t, func(c *Config) {
		c.Fabric.NexusSwarm, c.Role, c.OrchSwarmCount = "on", roleDevOrchestrator, orchSwarmHead
	})
	// Head-only runs are for public-trust requests only: a key whose minimum trust is public.
	user := mustStatus(t, ae.call("POST", "/v1/admin/keys", adminKey, Map{"name": "pub", "min_trust": "public"}), 201, "public key").json["key"].(string)
	plain := newSwarmFakeOpt(t, ae, 24, false)
	if r := ae.call("POST", "/v1/nexus/swarm", user, body); r.status != 503 {
		t.Fatalf("no own peering: %d %s", r.status, r.text)
	}
	own := newSwarmFakeOpt(t, ae, 24, true)
	// SECURITY: an owner key at the default (higher) trust never gets a head-only run.
	if r := ae.call("POST", "/v1/nexus/swarm", ae.userKey(-1), Map{"model": "m.gguf", "prompt": "hi", "stages": 2.0}); r.status != 503 {
		t.Fatalf("default-trust key: %d %s", r.status, r.text)
	}
	// Two nodes now make a normal granted swarm; ask for two stages so only the head-only path can serve.
	two := Map{"model": "m.gguf", "prompt": "hi", "max_tokens": 8.0, "stages": 2.0}
	r := ae.call("POST", "/v1/nexus/swarm", user, two)
	if r.status != 200 || r.json["mode"] != "head_only" || r.json["members"] != float64(1) || r.json["grant_id"] != nil {
		t.Fatalf("head-only: %d %s", r.status, r.text)
	}
	if plan := r.json["plan"].([]any); len(plan) != 3 {
		t.Fatalf("plan: %v", plan)
	}
	// SECURITY: no grant went anywhere, and only the own-peering node ran.
	for _, f := range []*swarmFake{plain, own} {
		f.mu.Lock()
		n := len(f.grants)
		f.mu.Unlock()
		if n != 0 {
			t.Fatal("a grant was sent for a head-only run")
		}
	}
	plain.fakeNode.mu.Lock()
	own.fakeNode.mu.Lock()
	if len(plain.runs) != 0 || len(own.runs) != 1 || own.runs[0][swarmRunField].(Map)["stages"] != float64(2) {
		t.Fatalf("runs: plain %d own %v", len(plain.runs), own.runs)
	}
	own.fakeNode.mu.Unlock()
	plain.fakeNode.mu.Unlock()
	// SECURITY: above public trust a head-only run is never picked (its stages are not hub nodes).
	groups := map[string][]swarmCandidate{"s": {{peerID: "x", ownPeering: true}}}
	if _, ok := ae.gw.swarmHeadOnlyPick(groups, TrustTrusted); ok {
		t.Fatal("head-only picked above public trust")
	}
	if c, ok := ae.gw.swarmHeadOnlyPick(groups, TrustPublic); !ok || c.peerID != "x" {
		t.Fatal("head-only not picked at public trust")
	}
}

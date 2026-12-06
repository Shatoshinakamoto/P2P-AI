// orchestrator_slots_test.go - ADR-039 M3b-M3d: Dev-Orchestrator slot enrollment, class measurement, leases and the
// standby list (orchestrator_slots.go).
//
// Security cases: a tokenless node gets no model work before its class is measured (CWE-345); a node that claims a
// bigger class than it measures, or more model than its memory holds, is blocked and cannot sign in again; full pools
// and a full standby list refuse instead of growing (CWE-770); a standby node keeps no tool record (NIST AC-6); a plain
// gateway still refuses tokenless nodes.
package gateway

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOrchClassEngineAndSizes(t *testing.T) {
	for b, want := range map[float64]string{0: "small", 29.9: "small", 30: "medium", 599: "medium", 600: "big", 671: "big"} {
		if got := orchClassOf(b); got != want {
			t.Errorf("class of %gB = %s, want %s", b, got, want)
		}
	}
	for engine, want := range map[string]string{"nexus-proxy": "nexus", "nexus-runtime": "nexus", "ollama": "ollama", "": "ollama", "x": "ollama"} {
		if got := orchEngineOf(Map{"model_engine": engine}); got != want {
			t.Errorf("engine %q = %s", engine, got)
		}
	}
	for name, want := range map[string]float64{"qwen3:235b": 235, "x:1.5b": 1.5, "m": 0, "deepseek-r1:671b-q4": 671} {
		if got := orchNameParams(name); got != want {
			t.Errorf("params of %q = %g", name, got)
		}
	}
	for _, c := range []struct {
		size string
		want float64
	}{{"70.6B", 70.6}, {"567M", 0.567}, {"1.2T", 1200}, {"", 0}, {"B", 0}} {
		got := orchParamsB(Map{"details": Map{"parameter_size": c.size}})
		if got < c.want-1e-9 || got > c.want+1e-9 {
			t.Errorf("parameter_size %q = %g, want %g", c.size, got, c.want)
		}
	}
	if got := orchParamsB(Map{"model_info": Map{"general.parameter_count": 8.03e9}, "details": Map{"parameter_size": "70B"}}); got != 8.03 {
		t.Errorf("parameter_count must win over parameter_size: %g", got)
	}
	lin := &sandboxCaps{Platform: &PlatformCaps{OS: PlatformOS{Family: "linux"}}}
	mac := &sandboxCaps{Platform: &PlatformCaps{OS: PlatformOS{Family: "darwin"}}}
	uni := &sandboxCaps{CopyKind: "universal", Platform: &PlatformCaps{OS: PlatformOS{Family: "linux"}}}
	if strings.Join(orchToolsOS(lin, nil), ",") != "linux" || strings.Join(orchToolsOS(mac, nil), ",") != "mac" ||
		strings.Join(orchToolsOS(uni, nil), ",") != "universal" || orchToolsOS(nil, nil) != nil {
		t.Fatal("sandbox OS mapping")
	}
}

// The claim uses the biggest model the catalog allows.
func TestOrchClaimPicksTheBiggestModel(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.Role, c.OrchSlots = roleDevOrchestrator, defaultOrchSlots() })
	c := ae.gw.attach.claimOf(map[string]string{"a:8b": "d1", "b:70b": "d2", "c": "d3"}, nil, Map{"model_engine": "nexus-proxy"}, nil, nil)
	if c.Model != "b:70b" || c.Digest != "d2" || c.Pool != "medium_nexus" || c.ParamsB != 70 {
		t.Fatalf("claim: %+v", c)
	}
	if c := ae.gw.attach.claimOf(nil, nil, Map{}, nil, nil); c.Pool != "" || c.Model != "" {
		t.Fatalf("no models, no pool: %+v", c)
	}
	// The size the node read from its own backend wins over the name; a bad report is ignored (CWE-20).
	sizes := reportedSizes([]any{Map{"name": "c", "params_b": 671.0}, Map{"name": "a:8b", "params_b": "8"}, Map{"name": "b:70b", "params_b": -1.0}})
	if len(sizes) != 1 || sizes["c"] != 671 {
		t.Fatalf("reported sizes: %v", sizes)
	}
	c = ae.gw.attach.claimOf(map[string]string{"a:8b": "d1", "c": "d3"}, sizes, Map{}, nil, nil)
	if c.Model != "c" || c.Pool != "big_ollama" || c.ParamsB != 671 {
		t.Fatalf("claim from reported sizes: %+v", c)
	}
}

// Places are given while free, then the standby list (up to the pool's cap), then refusal. A node offering two OSes
// takes a tools place in each; the per-OS and total caps hold.
func TestOrchBoardPlacesStandbyAndRefuses(t *testing.T) {
	caps := defaultOrchSlots()
	caps.Pools["small_ollama"], caps.Tools, caps.ToolsPerOS = 1, 2, 1
	b := newOrchBoard(caps)
	now := time.Unix(1800000000, 0)
	add := func(id string, c orchClaim) (*orchEntry, bool) {
		e := &orchEntry{claim: c}
		ok := b.placeLocked(id, e, now)
		if ok {
			b.entries[id] = e
		}
		return e, ok
	}
	small := orchClaim{Pool: "small_ollama", Engine: "ollama", Model: "m"}
	if e, ok := add("a", small); !ok || e.state != slotHeld || e.pool != "small_ollama" {
		t.Fatalf("first: %+v", e)
	}
	if e, ok := add("b", small); !ok || e.state != slotStandby || e.pool != "" {
		t.Fatalf("second goes to standby: %+v", e)
	}
	if _, ok := add("c", small); ok {
		t.Fatal("a full pool with a full standby list must refuse")
	}
	if e, ok := add("t1", orchClaim{ToolsOS: []string{"linux", "windows"}}); !ok || strings.Join(e.tools, ",") != "linux,windows" {
		t.Fatalf("multi-OS node takes a place in each OS: %+v", e)
	}
	if e, ok := add("t2", orchClaim{ToolsOS: []string{"mac"}}); !ok || e.state != slotStandby {
		t.Fatalf("the tools total (2) is used up: %+v", e)
	}
	if u := b.usedLocked(); u["tools"] != 2 || u["tools_linux"] != 1 || u["small_ollama"] != 1 {
		t.Fatalf("used: %v", u)
	}
	got := openSlots(caps, b.usedLocked())
	if got["small_ollama"] != int64(0) || got["tools_mac"] != int64(0) || got["medium_nexus"] != int64(20) {
		t.Fatalf("open_slots: %v", got)
	}
	closed := defaultOrchSlots()
	closed.Pools["big_ollama"] = 0
	if (&orchBoard{caps: closed, entries: map[string]*orchEntry{}}).placeLocked("x", &orchEntry{claim: orchClaim{Pool: "big_ollama"}}, now) {
		t.Fatal("a closed pool (cap 0) must refuse")
	}
}

// The block list is bounded and cool-downs expire.
func TestOrchBlockList(t *testing.T) {
	b := newOrchBoard(defaultOrchSlots())
	now := time.Unix(1800000000, 0)
	b.blockLocked("cool", "x", now, now.Add(orchCooldown))
	b.blockLocked("forever", "y", now, orchBlockForever)
	if b.blockedLocked("cool", now) == "" || b.blockedLocked("forever", now.Add(1000*time.Hour)) == "" {
		t.Fatal("blocked keys must be refused")
	}
	if b.blockedLocked("cool", now.Add(orchCooldown)) != "" {
		t.Fatal("a cool-down must end")
	}
	for i := 0; i < orchBlockMax+10; i++ {
		b.blockLocked(strings.Repeat("k", 1)+string(rune('a'+i%26))+time.Duration(i).String(), "z", now.Add(time.Duration(i)), orchBlockForever)
	}
	if len(b.blocked) > orchBlockMax {
		t.Fatalf("block list grew to %d", len(b.blocked))
	}
}

// A hold keeps a node out of model routing with its reason; an overflow node is ranked after every slot holder.
func TestSchedulerOrchHoldAndOverflow(t *testing.T) {
	r, _ := testRegistry(t)
	a := addTestNode(t, r, &Node{Name: "a", VRAMGB: 12, Attached: true, Models: []string{"m"}})
	b := addTestNode(t, r, &Node{Name: "b", VRAMGB: 12, Attached: true, Models: []string{"m"}})
	r.SetOrchState(a, "", true)
	if c := r.Candidates("m", 4, TrustPublic); len(c) != 2 || c[0] != b {
		t.Fatalf("an overflow node must come last: %v", c)
	}
	r.SetOrchState(b, "slot class is being measured (ADR-039 M3c)", false)
	if c := r.Candidates("m", 4, TrustPublic); len(c) != 1 || c[0] != a {
		t.Fatalf("a held node must get no work: %v", c)
	}
	ex := r.Explain("m", 4, TrustPublic)
	if xs, _ := ex["excluded"].([]Map); len(xs) != 1 || xs[0]["reason"] != "slot class is being measured (ADR-039 M3c)" {
		t.Fatalf("explain: %v", ex["excluded"])
	}
}

// orchSetup starts a Dev-Orchestrator with node attachment and a movable clock.
func orchSetup(t *testing.T, mod func(*OrchSlots)) (*attachEnv, *atomic.Int64) {
	t.Helper()
	ae := setupAttach(t, func(c *Config) {
		c.Role, c.OrchSlots = roleDevOrchestrator, defaultOrchSlots()
		if mod != nil {
			mod(&c.OrchSlots)
		}
	})
	off := &atomic.Int64{}
	ae.gw.attach.now = func() time.Time { return time.Now().Add(time.Duration(off.Load())) }
	return ae, off
}

// slotNode is a tokenless fake node that answers model_info with params parameters for its model.
func slotNode(t *testing.T, ae *attachEnv, model string, params float64, extra Map) *fakeNode {
	t.Helper()
	f := newFakeNode(t, ae)
	loaded := []Map{{"name": model, "digest": strings.Repeat("a", 64), "vram_bytes": 0}}
	f.extraCaps = Map{"features": []any{"model_info_v1"}, "loaded": loaded}
	for k, v := range extra {
		f.extraCaps[k] = v
	}
	f.hbExtra = Map{"loaded": loaded}
	in := &infoNode{f: f, reply: Map{"ok": true, "model_info": Map{"model_info": Map{"general.parameter_count": params}}}}
	f.onCmd = in.handle
	return f
}

func slotEntry(a *nodeAttach, id string) (orchEntry, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.slots.entries[id]
	if e == nil {
		return orchEntry{}, false
	}
	return *e, true
}

// End to end: a tokenless node takes a slot, is measured, then gets model work; the advert counts the place.
func TestOrchSlotEnrollAndMeasure(t *testing.T) {
	ae, _ := orchSetup(t, nil)
	f := slotNode(t, ae, "m", 7e9, nil)
	f.attach("")
	f.run()
	t.Cleanup(f.shutdown)
	a := ae.gw.attach
	waitFor(t, func() bool { e, ok := slotEntry(a, f.peer); return ok && e.measured }, "the class to be measured")
	e, _ := slotEntry(a, f.peer)
	if e.state != slotHeld || e.pool != "small_ollama" || e.measuredB != 7 {
		t.Fatalf("entry: %+v", e)
	}
	waitFor(t, func() bool { return len(ae.gw.Reg.Candidates("m", 0, TrustPublic)) == 1 }, "the measured node to be routable")
	f.mu.Lock()
	checked := len(f.runs) == 1 && strings.Contains(f.runs[0]["messages"].([]any)[0].(Map)["content"].(string), "ready")
	f.mu.Unlock()
	if !checked {
		t.Fatal("the check prompt was not sent")
	}
	if n := attachedNodes(ae.gw); len(n) != 1 || n[0].Trust() != TrustPublic {
		t.Fatal("a slot node stays at public trust")
	}
	if got := openSlots(ae.gw.Cfg.OrchSlots, a.slotFilled()); got["small_ollama"] != int64(19) {
		t.Fatalf("advert counts: %v", got)
	}
	_, m := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"loaded": f.hbExtra["loaded"]}})
	if st, _ := m["orchestrator_slot"].(Map); st["state"] != "held" || st["pool"] != "small_ollama" {
		t.Fatalf("heartbeat answer: %v", m["orchestrator_slot"])
	}
	board := a.slotBoard()
	if nodes, _ := board["nodes"].([]Map); len(nodes) != 1 || nodes[0]["peer_id"] != f.peer {
		t.Fatalf("board: %v", board)
	}
}

// A node whose model measures smaller than its name claims is blocked and cannot sign in again.
func TestOrchSlotOverClaimBlocked(t *testing.T) {
	ae, _ := orchSetup(t, nil)
	f := slotNode(t, ae, "huge:671b", 8e9, Map{"model_engine": "nexus-proxy"})
	f.attach("")
	f.run()
	a := ae.gw.attach
	waitFor(t, func() bool { _, ok := slotEntry(a, f.peer); return !ok }, "the over-claiming node to be dropped")
	f.shutdown()
	a.mu.Lock()
	why := a.slots.blockedLocked(f.peer, a.now())
	a.mu.Unlock()
	if !strings.Contains(why, "measures small but the node claimed big") {
		t.Fatalf("block reason: %q", why)
	}
	if st, _, _ := f.hello(""); st != 403 {
		t.Fatalf("a blocked key signed in again: %d", st)
	}
	if len(ae.gw.Reg.Candidates("huge:671b", 0, TrustPublic)) != 0 {
		t.Fatal("a blocked node is still routed")
	}
}

// An Ollama node must report memory for its model: 70B at 4 bits needs 35 GB, the fake node reports 16 GB.
func TestOrchSlotMemoryCheckBlocks(t *testing.T) {
	ae, _ := orchSetup(t, nil)
	f := slotNode(t, ae, "mid:70b", 70e9, nil)
	f.attach("")
	f.run()
	t.Cleanup(f.shutdown)
	a := ae.gw.attach
	waitFor(t, func() bool { _, ok := slotEntry(a, f.peer); return !ok }, "the node to be dropped")
	a.mu.Lock()
	why := a.slots.blockedLocked(f.peer, a.now())
	a.mu.Unlock()
	if !strings.Contains(why, "larger than the memory") {
		t.Fatalf("block reason: %q", why)
	}
}

// Leases: with one place, the second node waits on the standby list (with no tool record); after 30 minutes without
// work the holder goes to standby and the waiting node is promoted; a node silent for 2 minutes loses its session.
func TestOrchSlotLeasesAndStandby(t *testing.T) {
	ae, off := orchSetup(t, func(s *OrchSlots) { s.Pools["small_ollama"] = 1 })
	a := ae.gw.attach
	first := slotNode(t, ae, "m", 7e9, nil)
	first.attach("")
	first.run()
	t.Cleanup(first.shutdown)
	waitFor(t, func() bool { e, ok := slotEntry(a, first.peer); return ok && e.measured }, "the first node measured")
	sandbox := Map{"version": "1", "isolation": "container", "max_wall_s": 60, "max_steps": 4}
	second := slotNode(t, ae, "m", 7e9, Map{"sandbox": sandbox})
	second.attach("")
	second.run()
	t.Cleanup(second.shutdown)
	waitFor(t, func() bool { e, ok := slotEntry(a, second.peer); return ok && e.measured }, "the second node measured")
	if e, _ := slotEntry(a, second.peer); e.state != slotStandby {
		t.Fatalf("second node: %+v", e)
	}
	a.mu.Lock()
	noTools := a.peers[second.peer].sandbox == nil
	a.mu.Unlock()
	if !noTools {
		t.Fatal("a standby node must keep no sandbox record")
	}
	waitFor(t, func() bool {
		c := ae.gw.Reg.Candidates("m", 0, TrustPublic)
		return len(c) == 2 && c[1].orchOverflow && c[0].attachPeer == first.peer
	}, "the standby node ranked last as overflow")
	off.Store(int64(31 * time.Minute))
	time.Sleep(50 * time.Millisecond) // a heartbeat at the new time, so neither looks silent
	a.slotSweep()
	if e, _ := slotEntry(a, second.peer); e.state != slotHeld || e.pool != "small_ollama" {
		t.Fatalf("the waiting node was not promoted: %+v", e)
	}
	if e, _ := slotEntry(a, first.peer); e.state != slotStandby {
		t.Fatalf("the idle holder was not moved to standby: %+v", e)
	}
	first.shutdown()
	off.Store(int64(35 * time.Minute))
	a.slotSweep()
	if _, ok := slotEntry(a, first.peer); ok {
		t.Fatal("a node silent for 2 minutes keeps its entry")
	}
	a.mu.Lock()
	_, still := a.peers[first.peer]
	a.mu.Unlock()
	if still {
		t.Fatal("a node silent for 2 minutes keeps its session")
	}
}

// A full pool and standby list refuse at capabilities (and end the session), and a plain gateway still refuses
// tokenless nodes at hello.
func TestOrchSlotRefusesWhenFull(t *testing.T) {
	ae, _ := orchSetup(t, func(s *OrchSlots) { s.Pools["small_ollama"] = 0 })
	f := slotNode(t, ae, "m", 7e9, nil)
	st, cn, m := f.hello("")
	if st != 200 {
		t.Fatalf("hello: %d", st)
	}
	sn, _ := hex.DecodeString(m["server_nonce_hex"].(string))
	sig := ed25519.Sign(f.priv, authBytes(cn, sn, f.gwID))
	st, m = f.post("/v1/node/auth", "", Map{"peer_id": f.peer, "signature_hex": hex.EncodeToString(sig)})
	if st != 200 {
		t.Fatalf("auth: %d", st)
	}
	tok := m["session_token"].(string)
	caps := Map{"peer_id": f.peer, "node_name": "n", "cpu_cores": 4, "system_ram_bytes": 16 << 30, "loaded": f.extraCaps["loaded"]}
	if st, m = f.post("/v1/node/capabilities", tok, caps); st != 503 {
		t.Fatalf("capabilities into a closed pool = %d %v", st, m)
	}
	if st, _ = f.post("/v1/node/heartbeat", tok, Map{"status": Map{}}); st != 401 {
		t.Fatalf("the refused session still works: %d", st)
	}
	plain := setupAttach(t, nil)
	if st, _, _ := newFakeNode(t, plain).hello(""); st != 401 {
		t.Fatalf("a plain gateway admitted a tokenless node: %d", st)
	}
}

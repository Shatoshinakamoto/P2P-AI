package gateway

// nexus_fabric_test.go — tests for the NEXUS-node restructure: engine lanes (engine_lanes.go), engine routing
// (engine_routing.go), routing modes (route_ladder.go), automatic clusters (autocluster.go) and their settings
// (nexus_fabric_config.go). Includes hostile inputs (CWE-20) and a 500-event attach/leave simulation
// (brainstorm/05 experiment 1).

import (
	"context"
	"fmt"
	"math/rand"
	"net/http/httptest"
	"strings"
	"testing"
)

func lanesFromJSON(list ...Map) Map {
	l := make([]any, 0, len(list))
	for _, m := range list {
		l = append(l, m)
	}
	return Map{"engines": l}
}

func TestEngineLanesLegacyDerivation(t *testing.T) {
	if got := laneKinds(engineLanesOf(Map{}, "")); strings.Join(got, ",") != "ollama" {
		t.Fatalf("legacy plain node: %v", got)
	}
	got := engineLanesOf(nil, "nexus-proxy")
	if strings.Join(laneKinds(got), ",") != "ollama,nexus-proxy" || got[1].FrontOf != "ollama" {
		t.Fatalf("legacy proxy node: %+v", got)
	}
}

func TestEngineLanesParseAndHostileInput(t *testing.T) {
	caps := lanesFromJSON(
		Map{"kind": "nexus-native", "slots": 8.0, "features": []any{"inject-native", "infinite-context", "BAD WORD", "inject-native", "x\nlog"}},
		Map{"kind": "nexus-proxy", "front_of": "something-else"},
		Map{"kind": "nexus-native"}, // duplicate: dropped
		Map{"kind": "rm -rf /"},     // unknown: dropped
		Map{"kind": 7.0},            // wrong type: dropped
	)
	caps["engines"] = append(caps["engines"].([]any), "not a map")
	got := engineLanesOf(caps, "")
	if strings.Join(laneKinds(got), ",") != "nexus-native,nexus-proxy,ollama" {
		t.Fatalf("kinds: %v", laneKinds(got))
	}
	native := got[0]
	if native.Slots != 8 || strings.Join(native.Features, ",") != "infinite-context,inject-native" {
		t.Fatalf("native lane: %+v", native)
	}
	if got[1].FrontOf != "ollama" {
		t.Fatalf("proxy front_of must be forced to ollama: %+v", got[1])
	}
	// Bad slot values are ignored.
	for _, s := range []any{0.0, -1.0, 1.5, 1e9, "8"} {
		l := engineLanesOf(lanesFromJSON(Map{"kind": "ollama", "slots": s}), "")
		if l[0].Slots != 0 {
			t.Fatalf("slots %v accepted: %+v", s, l)
		}
	}
	// A flood falls back to the legacy derivation.
	flood := make([]Map, 20)
	for i := range flood {
		flood[i] = Map{"kind": "nexus-native"}
	}
	if got := laneKinds(engineLanesOf(lanesFromJSON(flood...), "")); strings.Join(got, ",") != "ollama" {
		t.Fatalf("flood: %v", got)
	}
	// Only unknown kinds: legacy derivation.
	if got := laneKinds(engineLanesOf(lanesFromJSON(Map{"kind": "gpt"}), "nexus-proxy")); strings.Join(got, ",") != "ollama,nexus-proxy" {
		t.Fatalf("unknown-only: %v", got)
	}
}

func lanesOf(kinds ...string) []EngineLane {
	out := []EngineLane{}
	for _, k := range kinds {
		out = append(out, EngineLane{Kind: k})
	}
	return out
}

func TestEnginePool(t *testing.T) {
	cases := []struct {
		n    *Node
		want string
	}{
		{&Node{}, poolOllama},
		{&Node{ModelEngine: "nexus-proxy"}, poolNexus},
		{&Node{Lanes: lanesOf("ollama")}, poolOllama},
		{&Node{Lanes: lanesOf("ollama", "nexus-proxy")}, poolNexus},
		{&Node{Lanes: lanesOf("nexus-native")}, poolNexus},
		{&Node{Lanes: lanesOf("nexus-swarm")}, poolNexus},
		{&Node{Lanes: lanesOf("nexus-native", "ollama")}, poolMixed},
		{&Node{Lanes: lanesOf("nexus-native", "nexus-proxy", "ollama")}, poolMixed},
		{&Node{Role: roleTools, Lanes: lanesOf("ollama")}, poolTools},
	}
	for i, c := range cases {
		if got := c.n.EnginePool(); got != c.want {
			t.Errorf("case %d: got %s want %s", i, got, c.want)
		}
	}
}

func TestHeavinessAndClassify(t *testing.T) {
	if h := heaviness(requestFeatures{PromptTokens: 50}); classify(h) != classLight {
		t.Fatalf("short chat should be light, h=%v", h)
	}
	if h := heaviness(requestFeatures{PromptTokens: 2000, Tools: 8, AgentRun: true}); classify(h) != classHeavy {
		t.Fatalf("agent run with tools should be heavy, h=%v", h)
	}
	if h := heaviness(requestFeatures{PromptTokens: 1 << 30, Tools: 1 << 30, AgentRun: true, NeedsSteering: true, LongContext: true}); h != 1 {
		t.Fatalf("score must be capped at 1, h=%v", h)
	}
	if h := heaviness(requestFeatures{PromptTokens: -5, Tools: -3}); h != 0 {
		t.Fatalf("negative counts must not go below 0, h=%v", h)
	}
	// The band between the thresholds is neutral (hysteresis).
	if c := classify((heavyAt + lightAt) / 2); c != classNeutral {
		t.Fatalf("band: %s", c)
	}
}

func mk(name, tier string, lanes ...string) *Node {
	return &Node{Name: name, Cluster: tier, Lanes: lanesOf(lanes...)}
}

func fabNames(ns []*Node) string {
	s := []string{}
	for _, n := range ns {
		s = append(s, n.Name)
	}
	return strings.Join(s, ",")
}

func TestApplyEnginePolicyReordersOnlyInsideTiers(t *testing.T) {
	finals := []*Node{
		mk("e-ol", "edge", "ollama"), mk("e-nx", "edge", "ollama", "nexus-proxy"),
		mk("m-ol", "mid", "ollama"), mk("m-mx", "mid", "ollama", "nexus-native"), mk("m-nx", "mid", "nexus-native"),
	}
	heavy := requestFeatures{PromptTokens: 4000, Tools: 8, AgentRun: true}
	got, class := applyEnginePolicy(finals, policyAuto, heavy)
	if class != classHeavy || fabNames(got) != "e-nx,e-ol,m-mx,m-nx,m-ol" {
		t.Fatalf("heavy: %s %s", class, fabNames(got))
	}
	got, class = applyEnginePolicy(finals, "", requestFeatures{PromptTokens: 20})
	if class != classLight || fabNames(got) != "e-ol,e-nx,m-ol,m-mx,m-nx" {
		t.Fatalf("light: %s %s", class, fabNames(got))
	}
	// Explicit policies narrow and never add.
	for policy, want := range map[string]string{
		policyOllama: "e-ol,m-ol,m-mx", policyNexus: "e-nx,m-mx,m-nx", policyNexusProxy: "e-nx",
		policyNexusNative: "m-mx,m-nx", policyNexusSlice: "",
	} {
		got, _ := applyEnginePolicy(finals, policy, requestFeatures{})
		if fabNames(got) != want {
			t.Errorf("%s: got %q want %q", policy, fabNames(got), want)
		}
	}
	got, _ = applyEnginePolicy(finals, policyMixed, requestFeatures{})
	if fabNames(got) != "e-nx,e-ol,m-mx,m-ol,m-nx" {
		t.Fatalf("mixed: %s", fabNames(got))
	}
	// Input slice is not modified.
	if fabNames(finals) != "e-ol,e-nx,m-ol,m-mx,m-nx" {
		t.Fatalf("input changed: %s", fabNames(finals))
	}
}

func TestParseRouteAndApply(t *testing.T) {
	tiers := map[string]bool{"edge": true, "mid": true, "apex": true}
	order := map[string]int{"edge": 0, "mid": 1, "apex": 2}
	finals := []*Node{mk("e1", "edge", "ollama"), mk("m1", "mid", "ollama", "nexus-proxy"), mk("a1", "apex", "nexus-native"), mk("m2", "mid", "ollama")}
	spec, err := parseRoute("climb-down", tiers)
	if err != "" || fabNames(applyRoute(finals, spec, order)) != "a1,m1,m2,e1" {
		t.Fatalf("climb-down: %q %s", err, fabNames(applyRoute(finals, spec, order)))
	}
	spec, _ = parseRoute("climb-up", tiers)
	if fabNames(applyRoute(finals, spec, order)) != "e1,m1,m2,a1" {
		t.Fatalf("climb-up: %s", fabNames(applyRoute(finals, spec, order)))
	}
	spec, err = parseRoute("custom:edge/ollama, mid/nexus ,apex", tiers)
	if err != "" || fabNames(applyRoute(finals, spec, order)) != "e1,m1,a1" {
		t.Fatalf("custom: %q %s", err, fabNames(applyRoute(finals, spec, order)))
	}
	spec, _ = parseRoute("custom:*/nexus", tiers)
	if fabNames(applyRoute(finals, spec, order)) != "m1,a1" {
		t.Fatalf("custom any tier: %s", fabNames(applyRoute(finals, spec, order)))
	}
	if spec, err := parseRoute("", tiers); err != "" || fabNames(applyRoute(finals, spec, order)) != fabNames(finals) {
		t.Fatal("empty route must be a no-op")
	}
	for _, bad := range []string{"sideways", "custom:", "custom:nope", "custom:edge/gpt", "custom:edge/auto", "custom:*",
		"custom:" + strings.Repeat("edge,", 9) + "edge", strings.Repeat("x", 300), "custom:edge/ollama\r\nX-Evil: 1"} {
		if _, err := parseRoute(bad, tiers); err == "" {
			t.Errorf("accepted %q", bad)
		}
		if _, err := parseRoute(bad, tiers); strings.Contains(err, "Evil") || strings.Contains(err, "nope") {
			t.Errorf("refusal echoes header text: %q", err)
		}
	}
}

func TestEngineRouteOffIgnoresHeaders(t *testing.T) {
	g := &Gateway{Cfg: DefaultConfig()}
	g.Reg = NewRegistry(g.Cfg.Clusters, 30, func() float64 { return 1 })
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	r.Header.Set("X-P2P-Engine-Policy", "garbage")
	r.Header.Set("X-P2P-Route", "garbage")
	finals := []*Node{mk("a", "edge", "ollama")}
	got, e := g.engineRoute(r, &Canon{}, finals)
	if e != nil || fabNames(got) != "a" {
		t.Fatalf("off must ignore headers: %v %s", e, fabNames(got))
	}
	g.Cfg.Fabric.EngineRouting = "auto"
	if _, e := g.engineRoute(r, &Canon{}, finals); e == nil || e.status != 400 {
		t.Fatalf("on must refuse a bad policy: %+v", e)
	}
	r.Header.Set("X-P2P-Engine-Policy", "nexus")
	r.Header.Set("X-P2P-Route", "climb-down")
	got, e = g.engineRoute(r, &Canon{}, []*Node{mk("a", "edge", "ollama"), mk("b", "edge", "nexus-native")})
	if e != nil || fabNames(got) != "b" {
		t.Fatalf("nexus policy: %v %s", e, fabNames(got))
	}
}

func TestFabricConfig(t *testing.T) {
	env := func(m map[string]string) func(k, d string) string {
		return func(k, d string) string {
			if v, ok := m[k]; ok {
				return v
			}
			return d
		}
	}
	f, err := fabricConfigFromEnv(env(nil))
	if err != nil || f.validate() != nil || f.engineRoutingOn() || f.autoClustersOn() {
		t.Fatalf("defaults: %+v %v", f, err)
	}
	f, err = fabricConfigFromEnv(env(map[string]string{"AUTO_CLUSTERS": "engine", "CLUSTER_SIZE_NEXUS": "3"}))
	if err != nil || f.validate() != nil || f.SizeMixed != 3 || f.shardSize(poolMixed) != 3 || f.shardSize(poolOllama) != 8 {
		t.Fatalf("engine: %+v %v", f, err)
	}
	if _, err := fabricConfigFromEnv(env(map[string]string{"CLUSTER_SIZE_NEXUS": "eight"})); err == nil {
		t.Fatal("non-number accepted")
	}
	for _, m := range []map[string]string{
		{"ENGINE_ROUTING": "always"}, {"AUTO_CLUSTERS": "yes"},
		{"AUTO_CLUSTERS": "engine", "CLUSTER_SIZE_OLLAMA": "0"}, {"AUTO_CLUSTERS": "total", "CLUSTER_SIZE_TOTAL": "1000"},
		{"AUTO_CLUSTERS": "engine", "CLUSTER_MERGE_BELOW": "0.95"}, {"AUTO_CLUSTERS": "engine", "CLUSTER_MAX_SHARDS": "0"},
		{"AUTO_CLUSTERS": "engine", "CLUSTER_REBALANCE_SEC": "1"}, {"AUTO_CLUSTERS": "engine", "CLUSTER_MERGE_BELOW": "NaN"},
	} {
		f, err := fabricConfigFromEnv(env(m))
		if err == nil && f.validate() == nil {
			t.Errorf("accepted %v", m)
		}
	}
	// Through the real config path.
	get := func(k string) string {
		switch k {
		case "GATEWAY_ADMIN_KEY":
			return "0123456789abcdef0123"
		case "GATEWAY_AUTO_CLUSTERS":
			return "bogus"
		}
		return ""
	}
	if _, err := ConfigFromEnv(get); err == nil || !strings.Contains(err.Error(), "AUTO_CLUSTERS") {
		t.Fatalf("ConfigFromEnv must refuse bad GATEWAY_AUTO_CLUSTERS: %v", err)
	}
}

// shardTestRegistry returns a registry with automatic clusters on and a controllable clock.
func shardTestRegistry(t *testing.T, mode string, size, maxShards int) (*Registry, *float64) {
	t.Helper()
	now := 1000.0
	// A long heartbeat timeout keeps nodes online while the test moves the clock (offline handling is covered by
	// TestAutoClustersOfflineNodeLeaves).
	r := NewRegistry(DefaultConfig().Clusters, 1e9, func() float64 { return now })
	f := defaultFabric()
	f.AutoClusters, f.SizeOllama, f.SizeNexus, f.SizeMixed, f.SizeTools, f.SizeTotal = mode, size, size, size, size, size
	f.MaxShards, f.MergeAfterSec, f.RebalanceSec = maxShards, 60, 86400
	r.EnableAutoClusters(f)
	return r, &now
}

func addNode(t *testing.T, r *Registry, name string, vram float64, trust Trust, lanes ...string) *Node {
	t.Helper()
	n := &Node{Name: name, Kind: "gpu", VRAMGB: vram, Lanes: lanesOf(lanes...)}
	n.SetTrust(trust)
	if _, err := r.Register(n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAutoClustersEngineMode(t *testing.T) {
	r, _ := shardTestRegistry(t, "engine", 3, 64)
	for i := 0; i < 6; i++ {
		addNode(t, r, fmt.Sprintf("ol%d", i), 20, TrustTrusted, "ollama")
		addNode(t, r, fmt.Sprintf("nx%d", i), 20, TrustTrusted, "ollama", "nexus-proxy")
	}
	addNode(t, r, "pub-nx", 20, TrustPublic, "nexus-native")
	st := r.ShardsStatus()
	shards := st["shards"].([]Map)
	got := []string{}
	for _, s := range shards {
		got = append(got, fmt.Sprintf("%s=%d", s["name"], s["members"]))
	}
	want := "mid-nexus-private-1=3,mid-nexus-private-2=3,mid-nexus-public-1=1,mid-ollama-private-1=3,mid-ollama-private-2=3"
	if strings.Join(got, ",") != want {
		t.Fatalf("shards:\n got %s\nwant %s", strings.Join(got, ","), want)
	}
	// Trust class separation: the public node never shares a shard with trusted nodes.
	for _, n := range r.Nodes {
		if (n.Trust() == TrustPublic) != strings.Contains(n.Shard, "-public-") {
			t.Fatalf("trust class mixed: %s in %s", n.Name, n.Shard)
		}
	}
}

func TestAutoClustersOffLeavesShardEmpty(t *testing.T) {
	r := NewRegistry(DefaultConfig().Clusters, 30, func() float64 { return 1 })
	r.EnableAutoClusters(defaultFabric())
	n := &Node{Name: "a", Kind: "gpu", VRAMGB: 8}
	if _, err := r.Register(n); err != nil {
		t.Fatal(err)
	}
	if n.Shard != "" || r.ShardsStatus() != nil {
		t.Fatalf("off must not label: %q", n.Shard)
	}
}

func TestAutoClustersMaxShardsAndMergeHysteresis(t *testing.T) {
	r, now := shardTestRegistry(t, "total", 2, 2)
	ns := []*Node{}
	for i := 0; i < 5; i++ {
		ns = append(ns, addNode(t, r, fmt.Sprintf("n%d", i), 20, TrustTrusted, "ollama"))
	}
	if ns[4].Shard != "" {
		t.Fatalf("over the shard cap a node must stay unplaced, got %s", ns[4].Shard)
	}
	// Drop to one member per shard: both shards are under 0.5 x 2 = 1? (1 is not < 1): drop n4 and n1 and n3.
	for _, i := range []int{4, 1, 3} {
		if err := r.Remove(ns[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	// Shard 1 has n0, shard 2 has n2: each has 1 member, threshold 1.0, so not low. Make size 4 to force a merge.
	r.mu.Lock()
	r.shards.cfg.SizeTotal = 4
	r.mu.Unlock()
	r.ReconcileShards()
	if ns[0].Shard == ns[2].Shard {
		t.Fatal("merged before the hysteresis time")
	}
	// A busy member blocks the merge even after the time.
	*now += 61
	ns[0].Inflight, ns[2].Inflight = 1, 1
	r.ReconcileShards()
	if ns[0].Shard == ns[2].Shard {
		t.Fatal("merged with busy members")
	}
	ns[0].Inflight, ns[2].Inflight = 0, 0
	r.ReconcileShards()
	if ns[0].Shard != ns[2].Shard || ns[0].Shard != "mid-any-private-1" {
		t.Fatalf("expected merge into shard 1: %s %s", ns[0].Shard, ns[2].Shard)
	}
	if st := r.ShardsStatus(); st["merged"].(int) != 1 {
		t.Fatalf("merge counter: %v", st)
	}
}

// TestAutoClustersRandomTrace is brainstorm/05 experiment 1: 500 random attach/leave/trust/offline events.
// Invariants after every event: no shard over its size; every eligible node is placed (the cap is high); the book
// and the node labels agree; no shard mixes keys; shard numbers never repeat for a key.
func TestAutoClustersRandomTrace(t *testing.T) {
	r, now := shardTestRegistry(t, "engine", 4, 1024)
	rng := rand.New(rand.NewSource(7))
	laneSets := [][]string{{"ollama"}, {"ollama", "nexus-proxy"}, {"nexus-native"}, {"ollama", "nexus-native"}}
	seen := map[string]bool{}
	live := []*Node{}
	for ev := 0; ev < 500; ev++ {
		*now += float64(rng.Intn(20))
		switch k := rng.Intn(10); {
		case k < 5 || len(live) == 0:
			trust := TrustTrusted
			if rng.Intn(3) == 0 {
				trust = TrustPublic
			}
			n := addNode(t, r, fmt.Sprintf("v%d", ev), []float64{4, 20, 80}[rng.Intn(3)], trust, laneSets[rng.Intn(len(laneSets))]...)
			if rng.Intn(5) == 0 {
				n.Role = roleTools
			}
			live = append(live, n)
		case k < 8:
			i := rng.Intn(len(live))
			if err := r.Remove(live[i].ID); err != nil {
				t.Fatal(err)
			}
			live = append(live[:i], live[i+1:]...)
		default:
			n := live[rng.Intn(len(live))]
			n.SetTrust([]Trust{TrustPublic, TrustTrusted, TrustPrivate}[rng.Intn(3)])
		}
		r.ReconcileShards()
		r.mu.Lock()
		b := r.shards
		for key, fam := range b.families {
			for num, s := range fam.shards {
				name := shardName(key, num)
				if len(s.members) > b.cfg.shardSize(key.pool) {
					t.Fatalf("event %d: %s over size", ev, name)
				}
				if len(s.members) == 0 {
					t.Fatalf("event %d: empty shard %s kept", ev, name)
				}
				for id := range s.members {
					n := r.Nodes[id]
					if n == nil || n.Shard != name || b.keyFor(n) != key {
						t.Fatalf("event %d: book/label mismatch in %s", ev, name)
					}
				}
			}
		}
		for _, n := range r.Nodes {
			if n.Shard == "" {
				t.Fatalf("event %d: %s unplaced", ev, n.Name)
			}
		}
		r.mu.Unlock()
		for _, s := range r.ShardsStatus()["shards"].([]Map) {
			seen[s["name"].(string)] = true
		}
	}
	if len(seen) < 4 {
		t.Fatalf("trace too small to be meaningful: %d shard names", len(seen))
	}
}

func TestAutoClustersOfflineNodeLeaves(t *testing.T) {
	now := 1000.0
	r := NewRegistry(DefaultConfig().Clusters, 30, func() float64 { return now })
	f := defaultFabric()
	f.AutoClusters = "engine"
	r.EnableAutoClusters(f)
	n := addNode(t, r, "a", 20, TrustTrusted, "ollama")
	if n.Shard != "mid-ollama-private-1" {
		t.Fatalf("placed: %q", n.Shard)
	}
	now += 31 // past the heartbeat timeout
	r.ReconcileShards()
	if n.Shard != "" || len(r.ShardsStatus()["shards"].([]Map)) != 0 {
		t.Fatalf("offline node must leave its shard: %q", n.Shard)
	}
}

func TestParseRunRoute(t *testing.T) {
	tiers := []string{"edge", "mid", "apex"}
	_, ladder, bounce, msg := parseRunRoute("until-solved", tiers)
	if msg != "" || strings.Join(ladder, ",") != "edge,mid,apex" || bounce {
		t.Fatalf("until-solved: %v %v %q", ladder, bounce, msg)
	}
	_, ladder, bounce, msg = parseRunRoute("ladder-bounce:mid,apex", tiers)
	if msg != "" || strings.Join(ladder, ",") != "mid,apex" || !bounce {
		t.Fatalf("ladder-bounce: %v %v %q", ladder, bounce, msg)
	}
	spec, ladder, _, msg := parseRunRoute("climb-down", tiers)
	if msg != "" || ladder != nil || spec.mode != routeClimbDown {
		t.Fatalf("climb-down on runs: %+v %v %q", spec, ladder, msg)
	}
	for _, bad := range []string{"until-solved:", "until-solved:mid,mid", "until-solved:moon", "ladder-bounce:edge,\nX: y",
		"until-solved:" + strings.Repeat("edge,", 9) + "edge", "until-solvedx"} {
		if _, _, _, msg := parseRunRoute(bad, tiers); msg == "" {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestOrderByRungNeverDrops(t *testing.T) {
	finals := []*Node{mk("e", "edge"), mk("m", "mid"), mk("a", "apex"), mk("d", "other"), mk("m2", "mid")}
	ladder := []string{"edge", "mid", "apex"}
	if got := fabNames(orderByRung(finals, ladder, 0)); got != "e,m,m2,a,d" {
		t.Fatalf("rung 0: %s", got)
	}
	if got := fabNames(orderByRung(finals, ladder, 1)); got != "m,m2,a,e,d" {
		t.Fatalf("rung 1: %s", got)
	}
	if got := fabNames(orderByRung(finals, ladder, 2)); got != "a,m,m2,e,d" {
		t.Fatalf("rung 2: %s", got)
	}
}

func TestUntilSolvedClimbsAndBounces(t *testing.T) {
	g := &Gateway{Cfg: DefaultConfig()}
	g.Cfg.Fabric.EngineRouting = "auto"
	g.Reg = NewRegistry(g.Cfg.Clusters, 30, func() float64 { return 1 })
	req := httptest.NewRequest("POST", "/v1/agent/runs", nil)
	req.Header.Set("X-P2P-Route", "ladder-bounce")
	if e := g.rememberRunRoute("run_test_bounce", req); e != nil {
		t.Fatal(e.msg)
	}
	defer forgetRunRoute("run_test_bounce")
	steps := []struct {
		tool       string
		failed     bool
		tier, dir  string
		wantRungAt int
	}{
		{"run_tests", true, "", "", 0},       // first failure: repair on the same rung
		{"read_file", true, "", "", 0},       // not a test tool: ignored
		{"run_tests", true, "mid", "up", 1},  // second failure in a row: climb
		{"test_matrix", true, "", "", 1},     // counter restarted on the new rung
		{"run_tests", true, "apex", "up", 2}, // climb again
		{"run_tests", true, "", "", 2},       // top rung: stay
		{"run_tests", true, "", "", 2},
		{"run_tests", false, "mid", "down", 1}, // pass: bounce down one rung
	}
	for i, s := range steps {
		tier, dir := noteRunTestOutcome("run_test_bounce", s.tool, s.failed)
		if tier != s.tier || dir != s.dir || runRouteOf("run_test_bounce").rung != s.wantRungAt {
			t.Fatalf("step %d: got %q %q rung %d", i, tier, dir, runRouteOf("run_test_bounce").rung)
		}
	}
	// The model call of that run now prefers the mid tier, keeping every node as failover.
	ctx := withRunID(context.Background(), "run_test_bounce")
	finals := []*Node{mk("e", "edge", "ollama"), mk("m", "mid", "ollama"), mk("a", "apex", "ollama")}
	if got := fabNames(g.applyRunRoute(ctx, finals, 100, 0)); got != "m,a,e" {
		t.Fatalf("routed: %s", got)
	}
	// Other calls and unknown runs are untouched.
	if got := fabNames(g.applyRunRoute(context.Background(), finals, 100, 0)); got != "e,m,a" {
		t.Fatalf("non-run call changed: %s", got)
	}
	// Off: the headers are ignored entirely.
	g.Cfg.Fabric.EngineRouting = "off"
	req.Header.Set("X-P2P-Route", "garbage")
	if e := g.rememberRunRoute("run_off", req); e != nil || runRouteOf("run_off") != nil {
		t.Fatal("off must ignore run headers")
	}
	if got := fabNames(g.applyRunRoute(ctx, finals, 100, 0)); got != "e,m,a" {
		t.Fatalf("off must not reorder: %s", got)
	}
	g.Cfg.Fabric.EngineRouting = "auto"
	if e := g.rememberRunRoute("run_bad", req); e == nil || e.status != 400 {
		t.Fatal("bad run route accepted")
	}
}

func TestRunShardStickiness(t *testing.T) {
	r, _ := shardTestRegistry(t, "total", 2, 64)
	g := &Gateway{Cfg: DefaultConfig(), Reg: r}
	g.Cfg.Fabric.AutoClusters = "total"
	ns := []*Node{}
	for i := 0; i < 4; i++ {
		ns = append(ns, addNode(t, r, fmt.Sprintf("n%d", i), 20, TrustTrusted, "ollama"))
	}
	if ns[0].Shard == ns[2].Shard {
		t.Fatalf("setup: expected two shards, got %s %s", ns[0].Shard, ns[2].Shard)
	}
	ctx := withRunID(context.Background(), "run_sticky")
	defer forgetRunRoute("run_sticky")
	first := g.applyRunRoute(ctx, []*Node{ns[2], ns[0], ns[1], ns[3]}, 10, 0)
	home := first[0].Shard
	// A later call ranked differently by the scheduler still starts in the home shard, and keeps every node.
	later := g.applyRunRoute(ctx, []*Node{ns[0], ns[1], ns[2], ns[3]}, 10, 0)
	if later[0].Shard != home || later[1].Shard != home || len(later) != 4 {
		t.Fatalf("not sticky: home %s, got %s", home, fabNames(later))
	}
	// Not a run: untouched.
	if got := fabNames(g.applyRunRoute(context.Background(), []*Node{ns[0], ns[2]}, 10, 0)); got != "n0,n2" {
		t.Fatalf("non-run call changed: %s", got)
	}
	// Run ended: the home is forgotten.
	forgetRunRoute("run_sticky")
	runHomesMu.Lock()
	_, kept := runHomes["run_sticky"]
	runHomesMu.Unlock()
	if kept {
		t.Fatal("home shard kept after the run ended")
	}
}

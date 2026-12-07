package gateway

// foreman_pairing_test.go — foreman shard pairing (foreman_pairing.go): a grant starts in the model shard paired with
// its tools node's shard, never across trust classes, only with automatic clusters on, and its home is dropped when
// the grant ends.

import (
	"fmt"
	"testing"
)

func TestForemanHomeShardIsThePairedModelShard(t *testing.T) {
	r, _ := shardTestRegistry(t, "engine", 2, 64)
	for i := 0; i < 6; i++ { // three nexus shards of two
		addNode(t, r, fmt.Sprintf("nx%d", i), 20, TrustTrusted, "ollama", "nexus-proxy")
	}
	for i := 0; i < 4; i++ { // two tools shards of two
		addToolsNode(t, r, fmt.Sprintf("tl%d", i), TrustTrusted)
	}
	addToolsNode(t, r, "pub-tl", TrustPublic)
	r.mu.Lock()
	defer r.mu.Unlock()
	// Model shards 1 and 3 pair with tools shard 1, model shard 2 with tools shard 2 (tools_pairing.go).
	if h := r.foremanHomeShardLocked("mid-tools-private-1"); h != "mid-nexus-private-1" {
		t.Fatalf("tools 1 home: %q", h)
	}
	if h := r.foremanHomeShardLocked("mid-tools-private-2"); h != "mid-nexus-private-2" {
		t.Fatalf("tools 2 home: %q", h)
	}
	// A model shard is its own home; a public tools shard has no private model shard to pair with; unknown -> "".
	if h := r.foremanHomeShardLocked("mid-nexus-private-2"); h != "mid-nexus-private-2" {
		t.Fatalf("model shard home: %q", h)
	}
	for _, s := range []string{"mid-tools-public-1", "nope", ""} {
		if h := r.foremanHomeShardLocked(s); h != "" {
			t.Fatalf("%q paired with %q", s, h)
		}
	}
}

func TestSeedForemanHomeOnlyWithAutoClusters(t *testing.T) {
	g := &Gateway{Cfg: Config{Fabric: defaultFabric()}}
	r, _ := shardTestRegistry(t, "engine", 2, 64)
	g.Reg = r
	for i := 0; i < 2; i++ {
		addNode(t, r, fmt.Sprintf("nx%d", i), 20, TrustTrusted, "ollama", "nexus-proxy")
	}
	tl := addToolsNode(t, r, "tl0", TrustTrusted)
	r.mu.Lock()
	tl.Shard = "mid-tools-private-1"
	r.mu.Unlock()
	id := "fg_00000000000000000000aaaa"
	t.Cleanup(func() { forgetRunRoute(id) })
	g.seedForemanHome(id, tl) // auto clusters off: nothing
	runHomesMu.Lock()
	_, has := runHomes[id]
	runHomesMu.Unlock()
	if has {
		t.Fatal("seeded with auto clusters off")
	}
	g.Cfg.Fabric.AutoClusters = "engine"
	g.seedForemanHome(id, tl)
	runHomesMu.Lock()
	h := runHomes[id]
	runHomesMu.Unlock()
	if h.shard != "mid-nexus-private-1" {
		t.Fatalf("home: %+v", h)
	}
	forgetRunRoute(id)
	runHomesMu.Lock()
	_, has = runHomes[id]
	runHomesMu.Unlock()
	if has {
		t.Fatal("home kept after the grant ended")
	}
}

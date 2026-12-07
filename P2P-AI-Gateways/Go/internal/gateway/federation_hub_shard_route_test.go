package gateway

// federation_hub_shard_route_test.go — hub-side routing on member shards (federation_hub_shard_route.go): members
// with a free shard of the request's trust class go first inside their tier; the hub's own nodes, other tiers and
// the candidate set never change; nothing happens with automatic clusters off.

import (
	"strings"
	"testing"
)

func TestHubShardRank(t *testing.T) {
	free := []shardAdvert{{Tier: "mid", Pool: "nexus", Trust: "public", Shards: 2, Members: 5, Free: 1}}
	full := []shardAdvert{{Tier: "mid", Pool: "nexus", Trust: "public", Shards: 2, Members: 8, Free: 0}}
	if hubShardRank(free, "public") != 0 || hubShardRank(full, "public") != 1 || hubShardRank(free, "private") != 2 ||
		hubShardRank(nil, "public") != 2 {
		t.Fatal("ranks")
	}
	// A full family and a free one of the same class: free wins.
	if hubShardRank(append(append([]shardAdvert{}, full...), free...), "public") != 0 {
		t.Fatal("free family not found after a full one")
	}
}

func TestPreferMemberShardsOrdersMembersOnly(t *testing.T) {
	g := &Gateway{Cfg: Config{Fabric: defaultFabric()}}
	adv := func(class string, free int) *hubLink {
		return &hubLink{capacity: &hubCapacity{shards: []shardAdvert{{Tier: "mid", Pool: "ollama", Trust: class, Shards: 1, Members: 2, Free: free}}}}
	}
	h := &fedHub{g: g, links: map[string]*hubLink{
		"m-none": {capacity: &hubCapacity{}}, "m-full": adv("public", 0), "m-free": adv("public", 1), "m-priv": adv("private", 3),
	}}
	n := func(name, cluster, member string) *Node {
		return &Node{Name: name, Cluster: cluster, fedMember: member}
	}
	cands := []*Node{n("own1", "mid", ""), n("none", "mid", "m-none"), n("full", "mid", "m-full"), n("own2", "mid", ""),
		n("priv", "mid", "m-priv"), n("free", "mid", "m-free"), n("big-free", "big", "m-free"), n("big-none", "big", "m-none")}
	names := func(l []*Node) string {
		s := []string{}
		for _, x := range l {
			s = append(s, x.Name)
		}
		return strings.Join(s, ",")
	}
	before := names(cands)
	if got := names(h.preferMemberShards(TrustPublic, cands)); got != before {
		t.Fatalf("auto clusters off changed the order: %s", got)
	}
	g.Cfg.Fabric.AutoClusters = "engine"
	got := names(h.preferMemberShards(TrustPublic, cands))
	// Member slots of tier mid are 1,2,4,5: free (0), full (1), then none and priv (2, stable). Own nodes stay put;
	// tier big already has the free member first.
	if want := "own1,free,full,own2,none,priv,big-free,big-none"; got != want {
		t.Fatalf("public order:\n got %s\nwant %s", got, want)
	}
	if names(cands) != before {
		t.Fatal("input slice changed")
	}
	// A private request prefers the member with a free private shard.
	if got := names(h.preferMemberShards(TrustPrivate, cands)); got != "own1,priv,none,own2,full,free,big-free,big-none" {
		t.Fatalf("private order: %s", got)
	}
}

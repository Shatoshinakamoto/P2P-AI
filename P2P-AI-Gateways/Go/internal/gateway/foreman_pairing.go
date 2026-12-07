package gateway

// foreman_pairing.go — NR-10 follow-up "shard pairing for foreman calls" (docs/restructure/NEXUS-NODES-RESTRUCTURE.md
// NR-10, NR-6): a foreman grant's model calls start in the model shard that is paired with its tools node's shard.
//
// Background: NR-6 makes an agent run's first model call fix a "home shard" (run_route.go stickToHomeShard) and pairs
// each model shard with a tools shard (tools_pairing.go pairedToolsShardLocked: model shard i of a trust class pairs
// with that class's tools shard ((i-1) mod count), same tier first). For gateway-driven agent runs the project copy
// follows the run's home. A foreman grant goes the other way: its tools node is fixed first (it holds the copy), so
// here the grant's home is seeded with the model shard whose paired tools shard is the tools node's own shard. The
// grant's model calls (keyed by the grant id, foreman.go withRunID) then prefer that shard inside each tier, and the
// pair's nodes stay warm for one another.
//
// When it applies: GATEWAY_AUTO_CLUSTERS=engine|total only, and only when the tools node has a shard label.
//   - The tools node is itself in a model or total-mode shard (a "both" node, or total mode): home = that shard.
//   - Otherwise: the paired model shards of the same trust class, same tier first, lowest number first.
//   - No candidate: nothing is seeded and the first call picks the home as before.
//
// Inputs: gateway-owned shard labels and the grant's own peer id. No node- or user-provided text is read here.
// Security controls:
//   - Ordering only (NIST AC-4): the seed feeds reorderInTiers inside stickToHomeShard, which runs after every trust,
//     approval, licence and capacity check and never adds or drops a node, nor moves one across tiers.
//   - The trust class is part of the shard key and the pairing never crosses classes, so a public tools node is
//     never paired with a private model shard (or the reverse).
//   - Bounded state: runHomes keeps its cap (maxRunRoutes) and TTL (runRouteTTL); the entry is dropped when the grant
//     ends (forgetRunRoute) (CWE-770).
// Dependencies: standard library only.

import (
	"sort"
	"time"
)

// foremanHomeShard returns the model shard a foreman whose tools node is in shard tools should start in, or "".
// Caller holds r.mu.
func (r *Registry) foremanHomeShardLocked(tools string) string {
	b := r.shards
	if b == nil || tools == "" {
		return ""
	}
	var tk shardKey
	found := false
	for k, fam := range b.families {
		for num := range fam.shards {
			if shardName(k, num) == tools {
				tk, found = k, true
			}
		}
	}
	if !found {
		return ""
	}
	if tk.pool != "tools" {
		return tools // a "both" node or a total-mode shard: the tools node's shard already holds model nodes
	}
	type cand struct {
		name     string
		sameTier bool
	}
	var list []cand
	for k, fam := range b.families {
		if k.pool == "tools" || k.pool == "any" || k.trust != tk.trust { // SECURITY: same trust class only (AC-4)
			continue
		}
		for num := range fam.shards {
			name := shardName(k, num)
			if r.pairedToolsShardLocked(name) == tools {
				list = append(list, cand{name, k.tier == tk.tier})
			}
		}
	}
	if len(list) == 0 {
		return ""
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].sameTier != list[j].sameTier {
			return list[i].sameTier
		}
		return shardNameLess(list[i].name, list[j].name)
	})
	return list[0].name
}

// seedForemanHome sets grant id's home shard from its tools node n, unless automatic clusters are off, the grant
// already has a home, or no paired shard exists. Takes Registry.mu, then runHomesMu (the order stickToHomeShard
// uses); call it with no other gateway lock held.
func (g *Gateway) seedForemanHome(id string, n *Node) {
	if !g.Cfg.Fabric.autoClustersOn() || n == nil || id == "" {
		return
	}
	g.Reg.mu.Lock()
	home := g.Reg.foremanHomeShardLocked(n.Shard)
	g.Reg.mu.Unlock()
	if home == "" {
		return
	}
	runHomesMu.Lock()
	defer runHomesMu.Unlock()
	if _, has := runHomes[id]; !has && len(runHomes) < maxRunRoutes { // SECURITY: bounded map (CWE-770)
		runHomes[id] = runHome{shard: home, created: time.Now()}
	}
}

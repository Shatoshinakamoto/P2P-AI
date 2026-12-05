package gateway

// autocluster.go — automatic clusters (brainstorm/05, ADR-042 proposed): tier x engine pool x trust class x shard.
//
// Purpose: a gateway operator says "shards of N Ollama volunteers and M NEXUS volunteers" (GATEWAY_AUTO_CLUSTERS=
// engine) or "shards of N volunteers whatever the engine" (=total). The gateway then places every node in a shard
// by itself, opens a new shard when all are full, merges shards that stay small, and evens out uneven shards. Shards
// are the unit for synchronisation fan-out, draining, federation adverts and model-replica placement (brainstorm/05
// section 5).
//
// What does NOT change: Node.Cluster (the VRAM tier) stays exactly as today, so tier ordering, the climb and tiered
// modes, the ladder (route_ladder.go) and federation tier names are untouched. The shard is a separate label,
// Node.Shard, e.g. "mid-nexus-public-2".
//
// Inputs: the registry's nodes (tier from Registry.assign, pool from the node's engine lanes or role, trust from the
// gateway-owned level). Outputs: Node.Shard and the admin status from ShardsStatus.
// Security controls:
//   - Trust class is part of the shard key, so public-trust volunteers never share a shard with trusted or private
//     nodes and an automatically created shard never lowers a request's trust floor (NIST AC-4).
//   - Shards per key are capped (GATEWAY_CLUSTER_MAX_SHARDS); a node that does not fit stays unplaced (still
//     routable by tier) and one log line is written per key, not per attach (CWE-770, CWE-400, CWE-779).
//   - Merges need the shard to stay small for GATEWAY_CLUSTER_MERGE_AFTER seconds (hysteresis), so attach/leave
//     loops cannot make shards flap (NIST SC-5).
//   - Nodes with in-flight jobs are never moved (no lost work).
//   - Log lines hold shard names and counts only, never node-provided text (CWE-117).
// Dependencies: standard library only. All methods run with Registry.mu held.

import (
	"fmt"
	"log"
	"sort"
)

// shardKey identifies a family of shards: same tier, same pool, same trust class.
type shardKey struct{ tier, pool, trust string }

// shard is one automatic cluster.
type shard struct {
	num      int
	members  map[string]float64 // node id -> joined at (registry clock)
	lowSince float64            // when the shard first dropped under the merge threshold; 0 = not low
}

// shardFamily holds the shards of one key. next only grows, so shard names stay stable in logs and adverts.
type shardFamily struct {
	shards  map[int]*shard
	next    int
	fullLog bool // the "no room" line was written for this key
}

// shardBook is the gateway's automatic-cluster state. nil on the Registry means the feature is off.
type shardBook struct {
	cfg           FabricConfig
	families      map[shardKey]*shardFamily
	placed        map[string]shardKey // node id -> key
	shardOf       map[string]int      // node id -> shard number
	lastRebalance float64
	merges, opens int // counters for the admin status
}

// EnableAutoClusters turns automatic clusters on with cfg (no-op when cfg says off). Call once at start-up,
// before nodes register.
func (r *Registry) EnableAutoClusters(cfg FabricConfig) {
	if !cfg.autoClustersOn() {
		return
	}
	r.mu.Lock()
	r.shards = &shardBook{cfg: cfg, families: map[shardKey]*shardFamily{}, placed: map[string]shardKey{}, shardOf: map[string]int{}}
	r.mu.Unlock()
}

// trustClass folds the three trust levels into the two shard classes: "public" volunteers and everyone the operator
// knows ("private"). Keeping trusted and private together is safe because routing still filters by the exact level.
func trustClass(t Trust) string {
	if t == TrustPublic {
		return "public"
	}
	return "private"
}

// keyFor returns n's shard key under the configured mode.
func (b *shardBook) keyFor(n *Node) shardKey {
	pool := n.EnginePool()
	if b.cfg.AutoClusters == "total" {
		pool = "any"
	}
	return shardKey{tier: n.Cluster, pool: pool, trust: trustClass(n.Trust())}
}

// shardName is the label shown to operators and used by later phases (sync fan-out, federation adverts).
func shardName(k shardKey, num int) string {
	return fmt.Sprintf("%s-%s-%s-%d", k.tier, k.pool, k.trust, num)
}

// eligible reports whether n takes part in automatic clusters: online, and not a distributed head (those have their
// own pipeline cluster) and not a federation member entry (a whole gateway, not a volunteer).
func (r *Registry) shardEligibleLocked(n *Node) bool {
	return n.Cluster != "distributed" && n.fedMember == "" && r.online(n)
}

// removeLocked takes node id out of its shard (if any) and clears the label.
func (b *shardBook) removeLocked(id string, n *Node, now float64) {
	k, ok := b.placed[id]
	if !ok {
		return
	}
	num := b.shardOf[id]
	delete(b.placed, id)
	delete(b.shardOf, id)
	if fam := b.families[k]; fam != nil {
		if s := fam.shards[num]; s != nil {
			delete(s.members, id)
			if len(s.members) == 0 {
				delete(fam.shards, num) // an empty shard is retired at once; its number is never reused
			}
		}
	}
	if n != nil {
		n.Shard = ""
	}
}

// placeLocked puts n into the least-filled shard of its key with room (ties: lowest number), or opens a new one.
// Returns false when the key is at GATEWAY_CLUSTER_MAX_SHARDS and every shard is full.
func (b *shardBook) placeLocked(n *Node, now float64) bool {
	k := b.keyFor(n)
	size := b.cfg.shardSize(k.pool)
	fam := b.families[k]
	if fam == nil {
		fam = &shardFamily{shards: map[int]*shard{}}
		b.families[k] = fam
	}
	var best *shard
	for _, s := range fam.shards {
		if len(s.members) >= size {
			continue
		}
		if best == nil || len(s.members) < len(best.members) || (len(s.members) == len(best.members) && s.num < best.num) {
			best = s
		}
	}
	if best == nil {
		if len(fam.shards) >= b.cfg.MaxShards {
			if !fam.fullLog {
				fam.fullLog = true
				// SECURITY: shard name parts are gateway-owned words, not node text (CWE-117).
				log.Printf("auto clusters: %s-%s-%s is at GATEWAY_CLUSTER_MAX_SHARDS (%d); new nodes stay unplaced (still routed by tier)",
					k.tier, k.pool, k.trust, b.cfg.MaxShards)
			}
			return false
		}
		fam.next++
		best = &shard{num: fam.next, members: map[string]float64{}}
		fam.shards[best.num] = best
		b.opens++
	}
	fam.fullLog = false
	best.members[n.ID] = now
	b.placed[n.ID], b.shardOf[n.ID] = k, best.num
	n.Shard = shardName(k, best.num)
	return true
}

// reconcileLocked brings the book in line with the registry: removes nodes that left or went offline, re-places
// nodes whose tier, pool or trust class changed, places new nodes, then runs merges and the periodic rebalance.
// O(nodes + shards). Caller holds r.mu.
func (r *Registry) reconcileShardsLocked(now float64) {
	b := r.shards
	if b == nil {
		return
	}
	for id := range b.placed {
		n := r.Nodes[id]
		if n == nil || !r.shardEligibleLocked(n) || b.keyFor(n) != b.placed[id] {
			b.removeLocked(id, n, now)
		}
	}
	// Place unplaced nodes in a stable order (oldest registration first, then name), so the result does not depend
	// on map iteration order.
	var todo []*Node
	for id, n := range r.Nodes {
		if _, ok := b.placed[id]; !ok && r.shardEligibleLocked(n) {
			todo = append(todo, n)
		} else if !ok {
			n.Shard = ""
		}
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].Name < todo[j].Name })
	for _, n := range todo {
		b.placeLocked(n, now)
	}
	r.mergeShardsLocked(now)
	if b.cfg.RebalanceSec > 0 && now-b.lastRebalance >= b.cfg.RebalanceSec {
		b.lastRebalance = now
		r.evenShardsLocked(now)
	}
}

// mergeShardsLocked merges every shard that has stayed under MergeBelow x size for MergeAfterSec into the smallest
// sibling with room for all its members (newest shards merge first). A shard with a busy member waits (no node with Inflight > 0 moves).
func (r *Registry) mergeShardsLocked(now float64) {
	b := r.shards
	for k, fam := range b.families {
		size := b.cfg.shardSize(k.pool)
		threshold := b.cfg.MergeBelow * float64(size)
		nums := sortedShardNums(fam)
		// Highest number first, so a newer shard folds into an older one and long-lived names survive.
		for i := len(nums) - 1; i >= 0; i-- {
			s := fam.shards[nums[i]]
			if s == nil {
				continue
			}
			if float64(len(s.members)) >= threshold || len(fam.shards) < 2 {
				s.lowSince = 0
				continue
			}
			if s.lowSince == 0 {
				s.lowSince = now
			}
			if now-s.lowSince < b.cfg.MergeAfterSec {
				continue
			}
			if r.shardBusyLocked(s) {
				continue
			}
			var dst *shard
			for _, other := range nums {
				o := fam.shards[other]
				if o == nil || o == s || len(o.members)+len(s.members) > size {
					continue
				}
				if dst == nil || len(o.members) < len(dst.members) || (len(o.members) == len(dst.members) && o.num < dst.num) {
					dst = o
				}
			}
			if dst == nil {
				continue
			}
			for id, at := range s.members {
				dst.members[id] = at
				b.shardOf[id] = dst.num
				if n := r.Nodes[id]; n != nil {
					n.Shard = shardName(k, dst.num)
				}
			}
			delete(fam.shards, s.num)
			b.merges++
			log.Printf("auto clusters: merged %s into %s", shardName(k, s.num), shardName(k, dst.num))
		}
	}
}

// evenShardsLocked moves the newest idle member of the largest shard to the smallest one while their sizes differ
// by more than 2 (brainstorm/05 section 3, "Rebalance"). Bounded to one move per family per call.
func (r *Registry) evenShardsLocked(now float64) {
	b := r.shards
	for k, fam := range b.families {
		if len(fam.shards) < 2 {
			continue
		}
		var big, small *shard
		for _, num := range sortedShardNums(fam) {
			s := fam.shards[num]
			if big == nil || len(s.members) > len(big.members) {
				big = s
			}
			if small == nil || len(s.members) < len(small.members) {
				small = s
			}
		}
		if len(big.members)-len(small.members) <= 2 {
			continue
		}
		newest, newestAt := "", -1.0
		for id, at := range big.members {
			if n := r.Nodes[id]; n != nil && n.Inflight > 0 {
				continue
			}
			if at > newestAt || (at == newestAt && id > newest) {
				newest, newestAt = id, at
			}
		}
		if newest == "" {
			continue
		}
		delete(big.members, newest)
		small.members[newest] = now
		b.shardOf[newest] = small.num
		if n := r.Nodes[newest]; n != nil {
			n.Shard = shardName(k, small.num)
		}
	}
}

// shardBusyLocked reports whether any member of s has in-flight work.
func (r *Registry) shardBusyLocked(s *shard) bool {
	for id := range s.members {
		if n := r.Nodes[id]; n != nil && n.Inflight > 0 {
			return true
		}
	}
	return false
}

func sortedShardNums(fam *shardFamily) []int {
	nums := make([]int, 0, len(fam.shards))
	for n := range fam.shards {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	return nums
}

// ReconcileShards runs reconcileShardsLocked under the lock (maintain loop, tests). No-op when the feature is off.
func (r *Registry) ReconcileShards() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reconcileShardsLocked(r.clock())
}

// ShardsStatus is the admin view: one entry per shard, sorted by name, with the mode and counters. Node names are
// listed because the admin status already shows them; nothing here is sent to clients. nil when the feature is off.
func (r *Registry) ShardsStatus() Map {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.shards
	if b == nil {
		return nil
	}
	list := []Map{}
	for k, fam := range b.families {
		size := b.cfg.shardSize(k.pool)
		for _, num := range sortedShardNums(fam) {
			s := fam.shards[num]
			names := make([]string, 0, len(s.members))
			for id := range s.members {
				if n := r.Nodes[id]; n != nil {
					names = append(names, n.Name)
				}
			}
			sort.Strings(names)
			list = append(list, Map{"name": shardName(k, num), "tier": k.tier, "pool": k.pool, "trust_class": k.trust,
				"size": size, "members": len(s.members), "free": size - len(s.members), "nodes": names, "merging": s.lowSince > 0})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["name"].(string) < list[j]["name"].(string) })
	return Map{"mode": b.cfg.AutoClusters, "shards": list, "opened": b.opens, "merged": b.merges}
}

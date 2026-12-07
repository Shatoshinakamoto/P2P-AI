package gateway

// federation_shards.go — NR-6 part 2: automatic-cluster shards in federation capacity adverts (opt-in on both sides).
// Plan: docs/restructure/NEXUS-NODES-RESTRUCTURE.md (NR-6); design: docs/brainstorm/05 section 5 ("shards are the unit
// for ... federation adverts").
//
// Protocol (an addition to the slice 7a capacity record, negotiated like trace_v1):
//   - A hub whose own GATEWAY_AUTO_CLUSTERS is engine or total adds "shards_v1" to its hello features.
//   - A member whose GATEWAY_AUTO_CLUSTERS is on, talking to such a hub, adds "shards" to its capacity record: one
//     entry per shard family (tier x pool x trust class) with the count of shards, nodes and free places:
//     {"tier":"mid","pool":"nexus","trust_class":"public","shards":2,"members":7,"free":1}
//   - The hub validates it strictly and shows it per member in GET /v1/admin/federation/members. It is a placement
//     hint: since 2026-12-07 the hub orders member entries by it (federation_hub_shard_route.go, ordering only).
//   - An older hub (no shards_v1) never receives the field, so it never refuses the record for an unknown field.
//
// Security controls:
//   - Aggregates only: no node names, ids, addresses or shard member lists leave the member network (data
//     minimisation, NIST AC-21, SC-7; CWE-200).
//   - The hub treats the field as untrusted member input: allow-listed keys, fixed pools and trust classes, tier names
//     matched against a pattern, bounded counts and at most fedMaxShardFamilies entries; any fault refuses the whole
//     record, as for every other field (CWE-20, CWE-770).
//   - The field is display/hint only: it never raises a member's trust, never adds registry entries and never changes
//     quotas (NIST AC-4, AC-6).
// Dependencies: standard library only.

import (
	"regexp"
	"sort"
)

const (
	// fedShardsFeature is the hello answer feature of a hub that takes the "shards" capacity field.
	fedShardsFeature = "shards_v1"
	// fedMaxShardFamilies caps the entries of one record (tiers x 5 pools x 2 classes is far below this).
	fedMaxShardFamilies = 64
	// maxShardsCap and maxShardSize are the largest GATEWAY_CLUSTER_MAX_SHARDS and CLUSTER_SIZE_* values
	// (nexus_fabric_config.go validate), used to bound a member's reported counts.
	maxShardsCap = 1024
	maxShardSize = 256
)

// shardTierRe is the tier-name pattern (the same shape as GATEWAY_CLUSTERS names).
var shardTierRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// shardAdvert is one shard family as a member reports it.
type shardAdvert struct {
	Tier, Pool, Trust     string
	Shards, Members, Free int
}

func (s shardAdvert) view() Map {
	return Map{"tier": s.Tier, "pool": s.Pool, "trust_class": s.Trust, "shards": s.Shards, "members": s.Members, "free": s.Free}
}

// ShardAdverts summarises this gateway's shards per family (nil when automatic clusters are off).
func (r *Registry) ShardAdverts() []shardAdvert {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.shards
	if b == nil {
		return nil
	}
	out := []shardAdvert{}
	for k, fam := range b.families {
		if len(fam.shards) == 0 {
			continue
		}
		size := b.cfg.shardSize(k.pool)
		a := shardAdvert{Tier: k.tier, Pool: k.pool, Trust: k.trust, Shards: len(fam.shards)}
		for _, s := range fam.shards {
			a.Members += len(s.members)
			a.Free += max(size-len(s.members), 0)
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tier != out[j].Tier {
			return out[i].Tier < out[j].Tier
		}
		if out[i].Pool != out[j].Pool {
			return out[i].Pool < out[j].Pool
		}
		return out[i].Trust < out[j].Trust
	})
	if len(out) > fedMaxShardFamilies {
		out = out[:fedMaxShardFamilies]
	}
	return out
}

// hubShardFeatures adds shards_v1 to a hub's hello features when the hub itself runs automatic clusters.
func (h *fedHub) hubShardFeatures(features []string) []string {
	if h.g.Cfg.Fabric.autoClustersOn() {
		features = append(features, fedShardsFeature)
	}
	return features
}

// addShardAdverts puts the "shards" field in a member's capacity record when the hub announced shards_v1 and this
// gateway runs automatic clusters.
func (m *fedMember) addShardAdverts(rec Map) {
	m.mu.Lock()
	on := m.hubShards
	m.mu.Unlock()
	if !on || !m.g.Cfg.Fabric.autoClustersOn() {
		return
	}
	list := m.g.Reg.ShardAdverts()
	views := make([]any, 0, len(list))
	for _, s := range list {
		views = append(views, s.view())
	}
	rec["shards"] = views
}

// parseShardAdverts validates the optional "shards" field of a capacity record.
//
// SECURITY: strict allow-list (CWE-20): exactly six keys per entry, known pools and trust classes only, a tier name
// pattern, whole counts in range, free and members bounded by shards x the largest allowed shard size, no duplicate
// families, at most fedMaxShardFamilies entries.
func parseShardAdverts(v any) ([]shardAdvert, bool) {
	list, ok := v.([]any)
	if !ok || len(list) > fedMaxShardFamilies {
		return nil, false
	}
	pools := map[string]bool{"ollama": true, "nexus": true, "mixed": true, "tools": true, "any": true}
	whole := func(x any, hi float64) (int, bool) {
		f, ok := x.(float64)
		return int(f), ok && f >= 0 && f <= hi && f == float64(int(f))
	}
	seen := map[shardKey]bool{}
	out := make([]shardAdvert, 0, len(list))
	for _, x := range list {
		e, ok := x.(Map)
		if !ok || len(e) != 6 {
			return nil, false
		}
		tier, _ := e["tier"].(string)
		pool, _ := e["pool"].(string)
		trust, _ := e["trust_class"].(string)
		if !shardTierRe.MatchString(tier) || !pools[pool] || (trust != "public" && trust != "private") {
			return nil, false
		}
		k := shardKey{tier, pool, trust}
		if seen[k] {
			return nil, false
		}
		seen[k] = true
		sh, ok1 := whole(e["shards"], maxShardsCap)
		mem, ok2 := whole(e["members"], float64(maxShardsCap*maxShardSize))
		free, ok3 := whole(e["free"], float64(maxShardsCap*maxShardSize))
		if !ok1 || !ok2 || !ok3 || sh < 1 || mem+free > sh*maxShardSize {
			return nil, false
		}
		out = append(out, shardAdvert{Tier: tier, Pool: pool, Trust: trust, Shards: sh, Members: mem, Free: free})
	}
	return out, true
}

// shardAdvertViews is the admin view of a member's reported shards.
func shardAdvertViews(list []shardAdvert) []Map {
	out := make([]Map, 0, len(list))
	for _, s := range list {
		out = append(out, s.view())
	}
	return out
}

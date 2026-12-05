package gateway

// tools_pairing.go — NR-6 part 2: pair a project's tools/sandbox node with the shard its agent runs' model calls
// stick to (GATEWAY_AUTO_CLUSTERS=engine|total only). Plan: docs/restructure/NEXUS-NODES-RESTRUCTURE.md (NR-6),
// design: docs/brainstorm/05 section 4 and docs/brainstorm/07 (tool-only nodes synchronised with model-only nodes).
//
// What it does: when an agent run picks its home shard (run_route.go stickToHomeShard), the project the run works on
// remembers that shard. When the project's workspace copy is (re)started (node_workspace.go startSync), the peers that
// already passed every check are ranked by how close they are to that home shard:
//
//	0  the peer's node is IN the home shard (a "both" node, or any node under GATEWAY_AUTO_CLUSTERS=total)
//	1  the peer's node is in the tools shard PAIRED with the home shard (engine mode: tools nodes form their own shards;
//	   model shard number i of a trust class pairs with that class's tools shard number ((i-1) mod count), same tier
//	   first, so model shards spread evenly over the tools shards)
//	2  any other peer
//
// The rank is a tie-break below idleness: an idle peer always beats a busy one, so pairing never queues a copy behind
// a busy runner when an idle one exists (runners take one job at a time).
//
// Inputs: shard labels (gateway-owned, autocluster.go), the run's project id (gateway-owned, agent_runs_api.go). No
// node- or user-provided text is read here.
// Security controls:
//   - Ordering only (NIST AC-4): ranking runs inside startSync's loop AFTER every approval, trust, OS, backend, size
//     and origin check, so a pairing can never place a copy on a node those checks refused; it only chooses among
//     peers that were already allowed.
//   - Trust class is part of both shard keys, so a pairing never crosses public/private (and the per-peer trust check
//     still applies on top).
//   - Bounded state: at most maxRunRoutes projects and runs remembered, each pruned after runRouteTTL (CWE-770).
//   - Off by default: with GATEWAY_AUTO_CLUSTERS=off nothing is remembered and every rank is 2 (no behaviour change).
// Dependencies: standard library only.

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	pairingMu sync.Mutex
	// runProjects maps an agent run id to the project it works on (set at run start, auto clusters on only).
	runProjects = map[string]runHome{} // runHome.shard holds the project id here
	// projectHomes maps a project id to the home shard of its most recent run.
	projectHomes = map[string]runHome{}
)

// rememberRunProject notes which project run id works on, so its home shard can be passed on. No-op when automatic
// clusters are off or the run has no project.
func (g *Gateway) rememberRunProject(runID, projectID string) {
	if !g.Cfg.Fabric.autoClustersOn() || runID == "" || projectID == "" {
		return
	}
	now := time.Now()
	pairingMu.Lock()
	defer pairingMu.Unlock()
	prunePairingLocked(runProjects, now)
	if len(runProjects) < maxRunRoutes { // SECURITY: bounded map (CWE-770); a full map only loses the preference
		runProjects[runID] = runHome{shard: projectID, created: now}
	}
}

// noteProjectHome passes a run's newly chosen home shard on to its project (called by stickToHomeShard).
func noteProjectHome(runID, shard string) {
	now := time.Now()
	pairingMu.Lock()
	defer pairingMu.Unlock()
	p, ok := runProjects[runID]
	if !ok || shard == "" {
		return
	}
	prunePairingLocked(projectHomes, now)
	if _, known := projectHomes[p.shard]; known || len(projectHomes) < maxRunRoutes {
		projectHomes[p.shard] = runHome{shard: shard, created: now}
	}
}

// forgetRunProject drops a finished run's project link (the project's home shard stays until its TTL).
func forgetRunProject(runID string) {
	pairingMu.Lock()
	delete(runProjects, runID)
	pairingMu.Unlock()
}

func prunePairingLocked(m map[string]runHome, now time.Time) {
	for k, v := range m {
		if now.Sub(v.created) > runRouteTTL {
			delete(m, k)
		}
	}
}

// projectHome returns the home shard remembered for project id, or "".
func projectHome(id string) string {
	pairingMu.Lock()
	defer pairingMu.Unlock()
	h, ok := projectHomes[id]
	if !ok || time.Since(h.created) > runRouteTTL {
		return ""
	}
	return h.shard
}

// toolsPairing is what startSync ranks peers with: every node's shard label, the project's home shard and the tools
// shard paired with it. A zero value (feature off, no home) ranks every peer 2.
type toolsPairing struct {
	labels       map[*Node]string
	home, paired string
}

// rank returns 0 (in the home shard), 1 (in the paired tools shard) or 2 (anything else) for node n.
func (tp toolsPairing) rank(n *Node) int {
	if tp.home == "" || n == nil {
		return 2
	}
	switch tp.labels[n] {
	case tp.home:
		return 0
	case "":
		return 2
	case tp.paired:
		return 1
	}
	return 2
}

// toolsPairingFor builds the ranking for project id. It takes Registry.mu only (call it before wsync.mu / a.mu so no
// new lock order is created).
func (g *Gateway) toolsPairingFor(projectID string) toolsPairing {
	if !g.Cfg.Fabric.autoClustersOn() {
		return toolsPairing{}
	}
	home := projectHome(projectID)
	if home == "" {
		return toolsPairing{}
	}
	r := g.Reg
	r.mu.Lock()
	defer r.mu.Unlock()
	tp := toolsPairing{labels: make(map[*Node]string, len(r.Nodes)), home: home}
	for _, n := range r.Nodes {
		if n.Shard != "" {
			tp.labels[n] = n.Shard
		}
	}
	tp.paired = r.pairedToolsShardLocked(home)
	return tp
}

// pairedToolsShardLocked returns the tools shard paired with model shard home, or "" (home unknown, home is itself a
// tools or total-mode shard, or no tools shard of the same trust class exists). Caller holds r.mu.
func (r *Registry) pairedToolsShardLocked(home string) string {
	b := r.shards
	if b == nil {
		return ""
	}
	var hk shardKey
	hnum := 0
	for k, fam := range b.families {
		for num := range fam.shards {
			if shardName(k, num) == home {
				hk, hnum = k, num
			}
		}
	}
	if hnum == 0 || hk.pool == "tools" || hk.pool == "any" {
		return "" // a tools or total-mode home already holds its tools nodes (rank 0)
	}
	type cand struct {
		name     string
		sameTier bool
	}
	var list []cand
	for k, fam := range b.families {
		if k.pool != "tools" || k.trust != hk.trust { // SECURITY: never pair across trust classes (NIST AC-4)
			continue
		}
		for num := range fam.shards {
			list = append(list, cand{shardName(k, num), k.tier == hk.tier})
		}
	}
	if len(list) == 0 {
		return ""
	}
	// Same tier first, then by name with the number compared as a number, so the order is stable.
	sort.Slice(list, func(i, j int) bool {
		if list[i].sameTier != list[j].sameTier {
			return list[i].sameTier
		}
		return shardNameLess(list[i].name, list[j].name)
	})
	same := 0
	for _, c := range list {
		if c.sameTier {
			same++
		}
	}
	if same > 0 {
		list = list[:same]
	}
	return list[(hnum-1)%len(list)].name
}

// shardNameLess orders "edge-tools-public-2" before "edge-tools-public-10".
func shardNameLess(a, b string) bool {
	ia, ib := strings.LastIndexByte(a, '-'), strings.LastIndexByte(b, '-')
	if ia > 0 && ib > 0 && a[:ia] == b[:ib] {
		na, ea := strconv.Atoi(a[ia+1:])
		nb, eb := strconv.Atoi(b[ib+1:])
		if ea == nil && eb == nil {
			return na < nb
		}
	}
	return a < b
}

// pairBetter reports whether peer p should replace best as the copy's node, given the existing load order: idle
// before busy, then the pairing rank, then fewer active jobs, then peer id. Used only when win is false or both
// peers have the same Windows backend rank (startSync keeps its backend order first).
func (tp toolsPairing) pairBetter(p, best *attachedPeer) bool {
	pi, bi := p.active == 0, best.active == 0
	if pi != bi {
		return pi
	}
	if rp, rb := tp.rank(p.node), tp.rank(best.node); rp != rb {
		return rp < rb
	}
	return p.active < best.active || (p.active == best.active && p.peerID < best.peerID)
}

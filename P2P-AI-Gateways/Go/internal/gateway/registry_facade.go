package gateway

// registry_facade.go — ADR-051 R-1: small Registry methods that replace direct `g.Reg.mu` use in other files.
//
// Purpose: before this file, code outside the registry took its mutex and read its node map directly (41 sites in 12
// files, 2026-12-08). Each such site has to remember the registry's invariants (lock held while reading node fields,
// the node still in the map, the clock read under the lock). These methods keep that knowledge in one place, so the
// later copy-on-write snapshot (R-2) can change how reads work without touching callers. TestRegistryMutexRatchet
// (registry_seams_test.go) stops new direct sites.
//
// Inputs / trust boundaries: none new; the methods read registry state the callers already read.
// Security controls: every method takes r.mu for the whole read or write and returns copies of scalar data or node
// pointers only (no map that escapes the lock), so a caller cannot read a node map concurrently with a writer
// (CWE-362, CWE-667). No behaviour change: each method does exactly what the replaced inline code did.
// Dependencies: standard library only.

// StaticEndpoint returns the endpoint of the static local-Ollama node; with model set, only a static node that lists
// model counts. "" when none matches. When several match, the last one in map order wins, as the inline code did.
func (r *Registry) StaticEndpoint(model string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ep := ""
	for _, n := range r.Nodes {
		if !n.IsStatic {
			continue
		}
		if model == "" {
			ep = n.Endpoint
			continue
		}
		for _, m := range n.Models {
			if m == model {
				ep = n.Endpoint
			}
		}
	}
	return ep
}

// StaticNodes lists the static local-Ollama nodes.
func (r *Registry) StaticNodes() []*Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*Node
	for _, n := range r.Nodes {
		if n.IsStatic {
			out = append(out, n)
		}
	}
	return out
}

// NodeCounts returns how many known nodes are online and how many are known in total.
func (r *Registry) NodeCounts() (online, total int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.Nodes {
		total++
		if r.online(n) {
			online++
		}
	}
	return online, total
}

// Present reports whether n is still the registered node under its id (not removed or replaced).
func (r *Registry) Present(n *Node) bool {
	if n == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Nodes[n.ID] == n
}

// TiersInOrder is tiersInOrder under the registry lock (GATEWAY_CLUSTERS order, smallest first).
func (r *Registry) TiersInOrder() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tiersInOrder()
}

// ShardsOf returns the shard label of each node (labels are written by the shard book under the lock).
func (r *Registry) ShardsOf(ns []*Node) map[*Node]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[*Node]string, len(ns))
	for _, n := range ns {
		out[n] = n.Shard
	}
	return out
}

// SetDigests replaces a node's model-digest map (static node refresh).
func (r *Registry) SetDigests(n *Node, d map[string]string) {
	r.mu.Lock()
	n.Digests = d
	r.mu.Unlock()
}

// ForemanHomeShard is foremanHomeShardLocked under the registry lock.
func (r *Registry) ForemanHomeShard(shard string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.foremanHomeShardLocked(shard)
}

// FreeNow reports whether n can start a job right now: routable (in service, under the in-flight cap and its free
// slots) and not held back by an upstream limit (ADR-039 M2).
func (r *Registry) FreeNow(n *Node) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.routableLocked(n) && upstreamReasonLocked(n) == ""
}

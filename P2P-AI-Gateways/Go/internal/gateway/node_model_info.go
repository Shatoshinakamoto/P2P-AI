package gateway

// node_model_info.go -- model metadata from attached nodes: the signed `model_info` command (NODE-SPEC 3.2
// "Model metadata"), for POST /api/show when the model lives only on contributor nodes.
//
// Purpose: clients such as chat front ends read /api/show for a model's family, size, quantization,
// capabilities (tools, vision, ...) and context length. Without a node command the gateway could answer
// only from its own Ollama and gave contributor-only models an empty answer. A node that lists the
// capabilities feature "model_info_v1" answers `model_info{request_id, model_digest, origin}` with a small,
// allow-listed record of its backend's /api/show.
//
// How it works: show (api_models.go) calls attachedModelInfo when the gateway's own Ollama does not have
// the model. It walks the routing candidates at the key's trust level, takes attached nodes that list
// the feature, checks each again (approved, online, the model loaded with a digest the catalog allows),
// queues a signed model_info for the node's next heartbeat and waits for its command_result. The
// sanitized record is cached per digest: the same digest is the same model file, so its metadata does
// not change.
//
// Inputs / trust boundaries:
//   - the model name: already checked by show (modelNameRe) and found in the key's catalog;
//   - the node's command_result: untrusted contributor data. Only allow-listed fields of allow-listed
//     shapes pass (sanitizeModelInfo); everything else is dropped.
//
// Security controls:
//   - CWE-284 / NIST AC-3: never an unapproved, offline or departed node; only nodes at or above the
//     key's trust level (Registry.Candidates); federation members are not asked.
//   - CWE-494: the node's loaded digest must still match the operator catalog's pin.
//   - CWE-20 / CWE-116: strict allow-list of keys, value types, patterns and counts, so a hostile node
//     cannot put markup, control characters, a template, a modelfile or large data in the answer.
//   - CWE-400 / CWE-770: at most maxQueuedCommands per peer, two nodes per request, a bounded wait, and a
//     cache of at most modelInfoCacheMax digests that expire after modelInfoTTL.
//   - CWE-209: nothing from a failed node reaches the client; the answer falls back to the catalog.
//
// Accepted risk: the first node to answer for a digest sets the cached metadata for modelInfoTTL. A node
// could report wrong numbers (for example a larger context length) within the allow-list; the values are
// informational and never used for routing or limits.
//
// Dependencies: Go standard library only.

import (
	"context"
	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
	"math"
	"regexp"
	"sync"
	"time"
)

const (
	// modelInfoFeature is the capabilities `features` entry of a node that answers `model_info`.
	modelInfoFeature = "model_info_v1"
	// licencePoolFeature (LIC-10) is listed by a node whose NEXUS backend honours licence_pool.exclude.
	licencePoolFeature = "licence_pool_v1"
	// modelInfoTTL is how long a digest's metadata is reused.
	modelInfoTTL = 10 * time.Minute
	// modelInfoCacheMax bounds the cache (CWE-770); when full, expired entries go first, then all.
	modelInfoCacheMax = 256
	// modelInfoMaxNodes is how many attached nodes one /api/show may ask (CWE-400).
	modelInfoMaxNodes = 2
	// modelInfoMaxEntries bounds model_info keys and families (CWE-400).
	modelInfoMaxEntries  = 16
	modelInfoMaxFamilies = 8
)

var (
	// The shapes metadata may have. Short, no spaces, no markup, no control characters (CWE-116).
	miFormatRe = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)
	miFamilyRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)
	miSizeRe   = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?$`)
	miQuantRe  = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)
	miArchRe   = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	// miKeyRe: "<arch>.<field>" where field is one of the numeric fields clients read.
	miKeyRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}\.(context_length|embedding_length|block_count|` +
		`attention\.head_count|attention\.head_count_kv|feed_forward_length|vocab_size)$`)
)

// miCapabilities are the Ollama capability words that may pass.
var miCapabilities = map[string]bool{"completion": true, "tools": true, "insert": true, "vision": true,
	"embedding": true, "thinking": true}

// modelInfoCache holds sanitized metadata by normalized digest.
type modelInfoCache struct {
	mu      sync.Mutex
	entries map[string]modelInfoEntry
}

type modelInfoEntry struct {
	meta Map
	at   time.Time
}

func (c *modelInfoCache) get(digest string, now time.Time) Map {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, has := c.entries[digest]
	if !has || now.Sub(e.at) > modelInfoTTL {
		return nil
	}
	return e.meta
}

func (c *modelInfoCache) put(digest string, meta Map, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]modelInfoEntry{}
	}
	if len(c.entries) >= modelInfoCacheMax {
		for d, e := range c.entries {
			if now.Sub(e.at) > modelInfoTTL {
				delete(c.entries, d)
			}
		}
		if len(c.entries) >= modelInfoCacheMax {
			c.entries = map[string]modelInfoEntry{} // SECURITY: a hard bound, never growth (CWE-770)
		}
	}
	c.entries[digest] = modelInfoEntry{meta: meta, at: now}
}

// attachedModelInfo asks attached nodes that serve model (at the key's trust level) for its metadata.
// It returns the sanitized record {details, model_info, capabilities} or nil.
func (g *Gateway) attachedModelInfo(ctx context.Context, k *APIKey, model string) Map {
	if g.attach == nil {
		return nil
	}
	need := TrustPublic
	if k != nil {
		need = g.Keys.TrustOf(k)
	}
	asked := 0
	// SECURITY: routing's own candidate list: in service, at or above the key's level (NIST AC-4).
	for _, n := range g.Reg.Candidates(model, 0, need) {
		if !n.Attached || !n.ModelInfo || n.fedMember != "" {
			continue
		}
		if asked >= modelInfoMaxNodes {
			break
		}
		meta, tried := g.attach.modelInfoOnAttached(ctx, n, model)
		if tried {
			asked++
		}
		if meta != nil {
			return meta
		}
	}
	return nil
}

// modelInfoOnAttached runs one model_info command on the attached node n. It returns the sanitized
// record (from the cache when the digest was asked recently) and whether a command was sent.
func (a *nodeAttach) modelInfoOnAttached(ctx context.Context, n *Node, model string) (Map, bool) {
	return a.modelInfoFrom(ctx, n, model, true)
}

// modelInfoFrom is modelInfoOnAttached with a choice of cache. useCache=false always asks the node itself,
// so the answer can be credited to that node (LIC-7b attestations, licence_attest.go); the fresh answer still
// refreshes the cache. A fresh answer from a node the operator trusts for licence attestations is recorded.
func (a *nodeAttach) modelInfoFrom(ctx context.Context, n *Node, model string, useCache bool) (Map, bool) {
	// SECURITY: defense in depth (CWE-284): never an unapproved node, even with a stale registry entry.
	if !a.approved(n.attachPeer) {
		return nil, false
	}
	offline := a.offlineAfter()
	a.mu.Lock()
	p := a.peers[n.attachPeer]
	if p == nil || p.departed || a.now().Sub(p.lastSeen) > offline {
		a.mu.Unlock()
		return nil, false
	}
	digest := digestFor(p, model)
	// SECURITY: the node's current report must still match the catalog pin (CWE-494).
	if pin, listed := a.g.Reg.catalog.PinnedDigest(model); digest == "" || !listed || (pin != "" && normDigest(digest) != pin) {
		a.mu.Unlock()
		return nil, false
	}
	key := normDigest(digest)
	if !useCache {
		// keep going: the caller needs this node's own answer
	} else if meta := a.infoCache.get(key, a.now()); meta != nil {
		a.mu.Unlock()
		return meta, false
	}
	cmd := Map{"request_id": "mi_" + randHex(8), "model_digest": digest, "origin": "public"}
	cid, ch, queued := a.enqueueLocked(p, "model_info", cmd, true)
	if !queued {
		a.mu.Unlock()
		return nil, false
	}
	peerID, sess := p.peerID, p.tokenHash
	a.mu.Unlock()
	// SECURITY: bounded wait (CWE-400): one heartbeat for the command to arrive plus the node's own
	// backend deadline.
	res, reason := a.waitResultUntil(ctx, ch, peerID, sess, cid, offline, offline+showTimeout)
	if reason != "" {
		return nil, true
	}
	if ok, _ := res["ok"].(bool); !ok {
		return nil, true
	}
	meta := sanitizeModelInfo(res["model_info"])
	if meta == nil {
		return nil, true
	}
	a.infoCache.put(key, meta, a.now())
	// LIC-7b: only a fresh answer, from this very peer, bound to the catalogue's pinned digest, can attest.
	a.g.recordLicenceAttestation(model, pinOf(a.g, model), key, peerID, meta)
	return meta, true
}

// pinOf is the catalogue's pinned digest for model ("" when unpinned or unlisted).
func pinOf(g *Gateway, model string) string {
	pin, listed := g.Reg.catalog.PinnedDigest(model)
	if !listed {
		return ""
	}
	return pin
}

// sanitizeModelInfo keeps only the allow-listed parts of a node's model_info record:
//
//	details{format, family, families[], parameter_size, quantization_level}
//	model_info{"general.architecture": string, "general.parameter_count": number, "<arch>.<field>": number}
//	capabilities[] (Ollama capability words)
//
// It returns nil when nothing usable is left. SECURITY: untrusted node output (CWE-20, CWE-116).
func sanitizeModelInfo(v any) Map {
	in, isMap := v.(Map)
	if !isMap {
		return nil
	}
	details := Map{}
	if d, isMap := in["details"].(Map); isMap {
		copyIf(details, d, "format", miFormatRe)
		copyIf(details, d, "family", miFamilyRe)
		copyIf(details, d, "parameter_size", miSizeRe)
		copyIf(details, d, "quantization_level", miQuantRe)
		if list, isList := d["families"].([]any); isList && len(list) <= modelInfoMaxFamilies {
			fams := []string{}
			for _, x := range list {
				if s, isStr := x.(string); isStr && miFamilyRe.MatchString(s) {
					fams = append(fams, s)
				}
			}
			if len(fams) > 0 {
				details["families"] = fams
			}
		}
	}
	info := Map{}
	if m, isMap := in["model_info"].(Map); isMap && len(m) <= modelInfoMaxEntries {
		for key, val := range m {
			switch {
			case key == "general.architecture":
				if s, isStr := val.(string); isStr && miArchRe.MatchString(s) {
					info[key] = s
				}
			case key == "general.parameter_count" || miKeyRe.MatchString(key):
				// SECURITY: a whole, non-negative, finite number below 2^53 (CWE-20).
				if f, isNum := val.(float64); isNum && f >= 0 && f < 1<<53 && f == math.Trunc(f) {
					info[key] = f
				}
			}
		}
	}
	caps := []string{}
	if list, isList := in["capabilities"].([]any); isList && len(list) <= modelInfoMaxEntries {
		seen := map[string]bool{}
		for _, x := range list {
			if s, isStr := x.(string); isStr && miCapabilities[s] && !seen[s] {
				seen[s] = true
				caps = append(caps, s)
			}
		}
	}
	advisory := sanitizeLicenceHint(in["licence_hint"])
	if len(details) == 0 && len(info) == 0 && len(caps) == 0 && advisory == nil {
		return nil
	}
	out := Map{"details": details, "model_info": info}
	if len(caps) > 0 {
		out["capabilities"] = caps
	}
	if advisory != nil {
		out["licence_advisory"] = advisory
	}
	return out
}

// sanitizeLicenceHint turns a node's `licence_hint` (LIC-7: the licence a NEXUS backend detected for the model) into
// an advisory record: {id, source?, conflict?, components[]{component, licence}, routes:false}. Every id must be a
// registry id (internal/licence) or `unknown` (the top-level id may also be `composite`); a record with any other id
// is dropped whole rather than partly shown. It is NEVER used for routing: the catalogue's licence stays the
// authority (page 12 §3.5), because a contributor node can report anything. SECURITY: CWE-20, CWE-116, CWE-345.
func sanitizeLicenceHint(v any) Map {
	in, isMap := v.(Map)
	if !isMap {
		return nil
	}
	id, isStr := in["id"].(string)
	if !isStr || !(licence.IsKnownId(id) || id == "composite") {
		return nil
	}
	out := Map{"id": id, "routes": false, "reported_by": "contributor node"}
	if src, isStr := in["source"].(string); isStr && licenceHintSources[src] {
		out["source"] = src
	}
	if c, isBool := in["conflict"].(bool); isBool && c {
		out["conflict"] = true
	}
	if list, isList := in["components"].([]any); isList {
		if len(list) > modelInfoMaxEntries {
			return nil
		}
		comps := []Map{}
		for _, x := range list {
			c, isMap := x.(Map)
			if !isMap {
				return nil
			}
			cid, ok1 := c["component"].(string)
			lic, ok2 := c["licence"].(string)
			if !ok1 || !ok2 || !miFamilyRe.MatchString(cid) || !licence.IsKnownId(lic) {
				return nil
			}
			comps = append(comps, Map{"component": cid, "licence": lic})
		}
		if len(comps) > 0 {
			out["components"] = comps
		}
	}
	return out
}

// licenceHintSources are the evidence classes a NEXUS backend names (nexus-engine licence_detect.rs).
var licenceHintSources = map[string]bool{"nxm_component": true, "weight_header": true, "model_card": true,
	"ollama_layer": true, "licence_file": true, "package_manifest": true}

// copyIf copies d[key] into dst when it is a string matching re.
func copyIf(dst, d Map, key string, re *regexp.Regexp) {
	if s, isStr := d[key].(string); isStr && re.MatchString(s) {
		dst[key] = s
	}
}

package gateway

// models_catalog.go -- the operator's model allow-list: model identity by SHA-256 digest, and
// safe, signed provisioning of allow-listed models onto attached nodes (MASTER-TODO section 6,
// NEXT_TODO section 4).
//
// Purpose: a model tag ("llama3.2:1b") is only a display name. Anyone who controls a node, or a
// registry, can put different weights behind the same tag. With GATEWAY_MODEL_CATALOG_FILE the
// operator pins each model the gateway may serve to one content digest, and names the registry
// hosts models may come from. Then:
//   - routing serves a catalog model only from nodes that prove they hold exactly that digest
//     (attached nodes report digests of loaded models; the local Ollama reports them in
//     /api/tags); a node with a different digest under the same tag is excluded;
//   - a model that is not in the catalog is refused (404 model_not_found);
//   - with GATEWAY_MODEL_AUTO_PROVISION=true, a request for a catalog model marked
//     "auto_provision" that no node holds makes the gateway send one approved attached node a
//     signed NODE-SPEC load_model{model:{name,digest}} command. The node pulls only if its own
//     operator allows it (allow_pull, allowed_models) and refuses the result unless the pulled
//     content has exactly that digest (ADR-005). The client gets 503 model_provisioning with
//     Retry-After and retries.
//
// Catalog file (JSON, see docs/files/model-catalog.md):
//
//	{"version": 1,
//	 "allowed_sources": ["registry.ollama.ai", "hf.co"],
//	 "models": [{"name": "llama3.2:1b", "digest": "sha256:<64 hex>", "vram_gb": 1.6, "auto_provision": true}]}
//
// Inputs / trust boundaries: the catalog file is operator configuration (trusted once its
// integrity checks pass); node digest reports are untrusted and only compared with it; command
// results from nodes are untrusted (only a bounded error code is kept).
//
// Security controls:
//   - CWE-494 (download of code without integrity check) / ADR-005: identity is the digest;
//     nodes verify it after pulling, and the gateway routes only to nodes that report it.
//   - CWE-345: tag-swap defence, a node serving other content under a catalog tag gets no work.
//   - CWE-829 / CWE-918: models may come only from allow-listed registry hosts (default
//     registry.ollama.ai only); no URL, port, IP literal or credentials can be named.
//   - CWE-732 / CWE-367: the file must not be writable by group or others, checked on the open
//     handle; at most 1 MiB and 1024 models; unknown fields and bad entries stop start-up
//     (fail closed, CWE-636).
//   - CWE-770 / NIST SC-5: at most one provisioning per node and maxProvisioning in total; a
//     node that refuses a model is not asked again for provisionBackoff.
//   - CWE-345 / NIST SC-13: load_model goes out in the existing Ed25519-signed, 60 s envelopes.
//   - NIST AU-2: every provisioning request and outcome is logged (validated names only).
//
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

const (
	// maxCatalogFileBytes and maxCatalogModels bound the catalog (CWE-770).
	maxCatalogFileBytes = 1 << 20
	maxCatalogModels    = 1024
	maxCatalogSources   = 32
	// maxProvisioning caps concurrent provisioning commands per gateway (CWE-770).
	maxProvisioning = 8
	// provisionBackoff is how long a node that refused or failed a model is not asked again.
	provisionBackoff = 10 * time.Minute
	// provisionRetryAfter is the Retry-After (seconds) sent while a model is being provisioned.
	provisionRetryAfter = 15
	// defaultModelSource is Ollama's registry: a name without a host comes from it.
	defaultModelSource = "registry.ollama.ai"
)

var (
	// catalogNameRe is an Ollama model reference: [host/][namespace/]model[:tag]. Lower-case
	// path segments as Ollama requires; no scheme, port, credentials, ".." or spaces (CWE-20).
	catalogNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}(/[a-z0-9][a-z0-9._-]{0,99}){0,2}(:[A-Za-z0-9][A-Za-z0-9._-]{0,127})?$`)
	// sourceHostRe is a DNS host name with at least one dot (CWE-20, CWE-918).
	sourceHostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
	// catalogDigestRe is a sha256 digest, with or without Ollama's "sha256:" prefix.
	catalogDigestRe = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)
)

// CatalogModel is one allow-listed model.
type CatalogModel struct {
	Name          string  `json:"name"`
	Digest        string  `json:"digest"`
	VRAMGB        float64 `json:"vram_gb,omitempty"`
	AutoProvision bool    `json:"auto_provision,omitempty"`
	// Licence is the model's declared licence id or SPDX expression (for example "apache-2.0"
	// or "Apache-2.0 OR MIT"). It is operator-declared catalogue metadata, not a node-supplied
	// claim; a node never sets it. Empty means undeclared -> the licence gate treats it as
	// "unknown" (routed only when the requirement allows unknown; page 12 §3.2). SECURITY: the
	// value is validated against the internal/licence registry at load so a typo cannot silently
	// widen or mis-state the policy (CWE-20), and it is never taken from the model's own
	// /api/show response (that field is not trusted for routing, page 12 §3.5).
	Licence string `json:"licence,omitempty"`
	// Source is the registry host the name refers to (derived, not read from the file).
	Source string `json:"-"`

	// Manifest is the per-loadable-unit licence manifest (D31, page 12 §2.5):
	// every loadable unit the run uses besides the base model artefact —
	// adapter, dataset/index shards, merged components, pool members. Empty
	// means "model only" and preserves the pre-D31 behaviour. A composite's
	// manifest is bound to the content digest, so a node or operator cannot
	// swap parts without changing the digest. It is untrusted metadata
	// (CWE-20) and is validated at load then resolved against the registry
	// like any declaration.
	Manifest []licence.ManifestUnit `json:"manifest,omitempty"`
	// UMD is the optional universal model descriptor block (Auto recommendation, models_umd.go).
	// It holds only what a recommender needs to rank and size a model: parameter counts, KV
	// shape, a quality index, operator speed priors and a suggested slot count. These are
	// operator declarations of prior numbers, never measurements a node can forge to widen
	// trust (brainstorm 02 §3/§8). An absent block leaves every entry's behaviour exactly as
	// before: the recommender uses neutral priors for that entry.
	UMD *ModelUMD `json:"umd,omitempty"`
	// Derived, populated by LoadModelCatalog (not in the on-disk file; json:"-").
	detectedLicence licence.Detection
}

// catalogFile is the on-disk format.
type catalogFile struct {
	Version        int            `json:"version"`
	AllowedSources []string       `json:"allowed_sources"`
	Models         []CatalogModel `json:"models"`
}

// ModelCatalog is the loaded, validated allow-list. Read-only after load.
type ModelCatalog struct {
	byKey   map[string]CatalogModel // modelKey(name) -> entry
	sources []string
}

// modelSource returns the registry host a model reference points at.
func modelSource(name string) string {
	first, rest, found := strings.Cut(name, "/")
	if found && strings.Contains(first, ".") && rest != "" {
		return first
	}
	return defaultModelSource
}

// normDigest strips the "sha256:" prefix; digests are compared as 64 lower-case hex.
func normDigest(d string) string { return strings.TrimPrefix(strings.ToLower(d), "sha256:") }

// LoadModelCatalog reads and validates the catalog file. An empty path means no catalog (nil,
// nil). Any problem is an error, so the gateway refuses to start (fail closed, CWE-636).
func LoadModelCatalog(path string) (*ModelCatalog, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// SECURITY: an allow-list others can change is no allow-list (CWE-732); checked on the open
	// handle, so the file checked is the file read (CWE-367). Windows: protect it with an ACL.
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s must not be writable by group or others (chmod 644 or 600)", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxCatalogFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxCatalogFileBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxCatalogFileBytes)
	}
	return parseModelCatalog(b)
}

// parseModelCatalog validates a catalog document (see LoadModelCatalog).
func parseModelCatalog(b []byte) (*ModelCatalog, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // SECURITY: a misspelt key must not silently drop a control (CWE-20)
	var d catalogFile
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("model catalog is not valid: %v", err)
	}
	if dec.More() {
		return nil, errors.New("model catalog has trailing data")
	}
	if d.Version != 1 {
		return nil, errors.New("model catalog version must be 1")
	}
	if len(d.AllowedSources) == 0 {
		d.AllowedSources = []string{defaultModelSource} // deny by default: only Ollama's registry
	}
	if len(d.AllowedSources) > maxCatalogSources {
		return nil, fmt.Errorf("model catalog allows more than %d sources", maxCatalogSources)
	}
	allowed := map[string]bool{}
	for _, s := range d.AllowedSources {
		if !sourceHostRe.MatchString(s) || len(s) > 253 {
			return nil, fmt.Errorf("model catalog source %q is not a host name", s)
		}
		allowed[s] = true
	}
	if len(d.Models) == 0 || len(d.Models) > maxCatalogModels {
		return nil, fmt.Errorf("model catalog must list 1 to %d models", maxCatalogModels)
	}
	c := &ModelCatalog{byKey: map[string]CatalogModel{}}
	for s := range allowed {
		c.sources = append(c.sources, s)
	}
	sort.Strings(c.sources)
	for i, m := range d.Models {
		if !catalogNameRe.MatchString(m.Name) || strings.Contains(m.Name, "..") {
			return nil, fmt.Errorf("model catalog entry %d: invalid name", i)
		}
		if !catalogDigestRe.MatchString(m.Digest) {
			return nil, fmt.Errorf("model catalog entry %d (%s): digest must be sha256 hex", i, m.Name)
		}
		if math.IsNaN(m.VRAMGB) || m.VRAMGB < 0 || m.VRAMGB > 4096 {
			return nil, fmt.Errorf("model catalog entry %d (%s): vram_gb must be 0..4096", i, m.Name)
		}
		if m.Licence != "" {
			// A declared licence must resolve in the registry (id or SPDX or a valid OR/AND
			// expression of known ids). An unrecognised value is refused at load so a typo cannot
			// turn into "unknown" by accident or, worse, be treated as permissive (CWE-20).
			if reason, bad := validateCatalogueLicence(m.Licence); bad {
				return nil, fmt.Errorf("model catalog entry %d (%s): licence %q %s", i, m.Name, m.Licence, reason)
			}
		}
		// SECURITY (CWE-770/CWE-20): validate a D31 runtime manifest at load so a
		// malformed catalogue fails closed instead of dropping units at routing time.
		// SECURITY (CWE-770): 256 is the catalogue-level unit bound; the licence evaluator
		// itself stops at 128 (maxLicenceEntries). Keep both fail closed, the looser
		// catalogue bound tolerates per-unit declared-length headroom (max 512) for the
		// 128 units the evaluator actually inspects.
		if len(m.Manifest) > 256 {
			return nil, fmt.Errorf("model catalog entry %d (%s): manifest has %d units, max 256", i, m.Name, len(m.Manifest))
		}
		for j, u := range m.Manifest {
			if u.ID == "" {
				return nil, fmt.Errorf("model catalog entry %d (%s) manifest unit %d: empty id", i, m.Name, j)
			}
			if len(u.Declared) > 512 {
				return nil, fmt.Errorf("model catalog entry %d (%s) manifest unit %d: declaration exceeds 512 bytes", i, m.Name, j)
			}
			if u.Scope != "" && u.Scope != "model" && u.Scope != "adapter" && u.Scope != "dataset" &&
				u.Scope != "index" && u.Scope != "merged-component" && u.Scope != "pool-member" {
				return nil, fmt.Errorf("model catalog entry %d (%s) manifest unit %d: unknown scope %q", i, m.Name, j, u.Scope)
			}
			if u.Source != "" && u.Source != "nexus-component" && u.Source != "weight-metadata" &&
				u.Source != "umd" && u.Source != "none" {
				return nil, fmt.Errorf("model catalog entry %d (%s) manifest unit %d: unknown source %q", i, m.Name, j, u.Source)
			}
		}
		// SECURITY (CWE-20/CWE-770): validate the optional UMD block at load, same as every
		// other numeric field: bounded, finite, and an ActiveB > ParamsB contradiction is an
		// error so a malformed descriptor stops start-up rather than skewing Auto picks.
		if err := validateCatalogUMD(m.UMD); err != nil {
			return nil, fmt.Errorf("model catalog entry %d (%s): %w", i, m.Name, err)
		}
		m.Source = modelSource(m.Name)
		// SECURITY: only allow-listed registries (CWE-829, CWE-918).
		if !allowed[m.Source] {
			return nil, fmt.Errorf("model catalog entry %d (%s): source %s is not in allowed_sources", i, m.Name, m.Source)
		}
		// Detection provenance for this entry (page 12 §6): the same operator-declared
		// licence string that was just validated, resolved with the fail-closed resolver
		// so the exposed "licence_detection" record cannot disagree with the gate's own
		// acceptance. A catalogue entry with no licence resolves to unknown/none, which
		// is the fail-closed answer (CWE-20).
		m.detectedLicence = catalogueDetectionResolver(m)
		m.Digest = normDigest(m.Digest)
		k := modelKey(m.Name)
		if _, dup := c.byKey[k]; dup {
			return nil, fmt.Errorf("model catalog lists %s twice", m.Name)
		}
		c.byKey[k] = m
	}
	return c, nil
}

// Lookup returns the catalog entry for a model name. A nil catalog allows nothing explicitly
// (callers check for nil first: no catalog means the catalog rules are off).
func (c *ModelCatalog) Lookup(name string) (CatalogModel, bool) {
	if c == nil {
		return CatalogModel{}, false
	}
	m, ok := c.byKey[modelKey(name)]
	return m, ok
}

// PinnedDigest is the hook other gateway code (for example the admin pull route) uses before
// signing a load_model: it returns the digest the catalog pins for name. ok is false when a
// catalog is set and does not list name (the caller must refuse). With no catalog it returns
// ("", true): nothing is pinned.
func (c *ModelCatalog) PinnedDigest(name string) (string, bool) {
	if c == nil {
		return "", true
	}
	m, ok := c.Lookup(name)
	return m.Digest, ok
}

// validateCatalogueLicence checks a catalogue declaration (id, SPDX string or an OR/AND
// expression of them). It returns "" when valid or an error phrase otherwise. It is used at load
// so a malformed declaration stops the gateway rather than being read as "unknown" (CWE-20).
func validateCatalogueLicence(s string) (string, bool) {
	e := licence.ParseExpression(s)
	if e.Unknown || len(e.Licences) == 0 {
		return "is not a known licence id or SPDX expression", true
	}
	for _, id := range e.Licences {
		if !licence.IsKnownId(id) && licence.SPDXOf(id) == "" {
			return "names unknown id " + id, true
		}
	}
	return "", false
}

// catalogueDetectionResolver computes the detection provenance for a catalogue entry's
// declared licence (page 12 §6 "Detection"). It returns the same fail-closed answer
// the gate will use at load time: an empty declaration is unknown with SourceNone
// (CWE-20); a declared id/expression is recorded with the weight-metadata source and
// the whole expression kept as evidence.
//
// SECURITY: this is a pure function of the already-validated operator declaration; it
// never guesses a licence and never reads node-supplied /api/show text. Routing still
// uses m.Licence (the expression) so the detection record cannot diverge from the
// licence decision.
func catalogueDetectionResolver(m CatalogModel) licence.Detection {
	if strings.TrimSpace(m.Licence) == "" {
		return licence.DetectOne(m.Name, licence.SourceNone, "")
	}
	return licence.DetectOne(m.Name, licence.SourceWeightMetadata, m.Licence)
}

// List returns the entries sorted by name (admin view).
func (c *ModelCatalog) List() []Map {
	if c == nil {
		return []Map{}
	}
	out := make([]Map, 0, len(c.byKey))
	for _, m := range c.byKey {
		e := Map{"name": m.Name, "digest": "sha256:" + m.Digest, "source": m.Source, "auto_provision": m.AutoProvision}
		if m.Licence != "" {
			e["licence"] = m.Licence
		}
		// Additive (same spirit as licence_detection above): the UMD block, when present, is
		// shown on the admin view so an operator can audit exactly which priors a pick used.
		if m.UMD != nil {
			e["umd"] = m.UMD
		}
		// Additive detection record (page 12 §6, NIST AU-12): the operator can see which
		// source the entry's declared licence came from and what evidence backs it. This is
		// new data alongside the existing "licence" key, not a change to the routing gate,
		// so a caller that ignores it behaves exactly as today (additive, no-op path).
		e["licence_detection"] = m.detectedLicence
		if m.VRAMGB > 0 {
			e["vram_gb"] = m.VRAMGB
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}

// VRAMGB is the operator's size for name, or 0 when the catalog does not give one.
func (c *ModelCatalog) VRAMGB(name string) float64 {
	m, _ := c.Lookup(name)
	return m.VRAMGB
}

// nodeDigestLocked is the digest n proves for model: an attached node's report of a loaded
// model, or the local Ollama's /api/tags digest. "" when n reports none. Caller holds r.mu.
func (n *Node) nodeDigestLocked(model string) string {
	k := modelKey(model)
	for _, x := range n.sched.residents {
		if x.Reported && x.Digest != "" && modelKey(x.Name) == k {
			return normDigest(x.Digest)
		}
	}
	return normDigest(n.Digests[k])
}

// catalogReasonLocked says why n may not serve model under the catalog ("" = it may).
// Caller holds r.mu.
//
// SECURITY: the digest is the model's identity (CWE-494, CWE-345): a node is used for a
// catalog model only when it proves the pinned digest.
func (r *Registry) catalogReasonLocked(n *Node, model string) string {
	if r.catalog == nil {
		return ""
	}
	m, ok := r.catalog.Lookup(model)
	if !ok {
		return "model not in the gateway catalog"
	}
	if n.Cluster == "distributed" {
		return "" // sharded workers check the digest in their signed execution plan themselves
	}
	switch d := n.nodeDigestLocked(model); {
	case d == "":
		return "node does not report the model's digest"
	case d != m.Digest:
		return "node's model digest differs from the catalog"
	}
	return ""
}

// ---- provisioning

// provisioner tracks signed load_model commands the gateway sent on its own initiative.
type provisioner struct {
	mu      sync.Mutex
	pending map[string]string    // peer id -> model key being loaded (one per node)
	refused map[string]time.Time // peer id + "\x00" + digest -> do not ask again before
	// settling holds models a node has just loaded, until it reports them (model key -> until).
	// Without it a request arriving between the node's command_result and its next heartbeat
	// would start a second, needless download (CWE-770).
	settling map[string]time.Time
}

func newProvisioner() *provisioner {
	return &provisioner{pending: map[string]string{}, refused: map[string]time.Time{}, settling: map[string]time.Time{}}
}

// inProgress reports whether model is being provisioned anywhere, or was just loaded and is
// not routable yet.
func (p *provisioner) inProgress(model string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := modelKey(model)
	for _, m := range p.pending {
		if m == k {
			return true
		}
	}
	if until, ok := p.settling[k]; ok {
		if time.Now().Before(until) {
			return true
		}
		delete(p.settling, k)
	}
	return false
}

// pickProvisionTarget chooses the attached node that should load model: at or above minTrust,
// online, approved, routable, not already provisioning, not recently refused, and with room on
// one device (idle models may be evicted). The best scorer wins. Returns nil when none
// qualifies.
//
// SECURITY: minTrust is the level of the request that asked for the model (trust.go). A node
// below it could never serve that request, so loading the model there would only spend the
// node's bandwidth and disk on a request's behalf (CWE-770) and would answer "provisioning"
// for capacity the request may not use (NIST AC-4).
func (r *Registry) pickProvisionTarget(model string, need float64, minTrust Trust, skip func(*Node) bool) *Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock()
	maxTPS, minStart := r.maxTPSLocked(), r.minStartLocked()
	var best *Node
	bestScore := math.Inf(-1)
	for _, n := range r.Nodes {
		if !n.Attached || n.relayHome != "" || n.Cluster == "distributed" || !n.Trust().Meets(minTrust) || !r.routableLocked(n) || n.sched.provisioning > 0 || skip(n) {
			continue
		}
		f := r.fitLocked(n, model, need, 0, now) // placing a model: no request context yet
		if !f.ok || f.resident != nil {
			continue
		}
		if s, _ := r.scoreLocked(n, f, maxTPS, minStart, now, false); s > bestScore || (s == bestScore && best != nil && n.Name < best.Name) {
			best, bestScore = n, s
		}
	}
	return best
}

// provision starts loading a catalog model onto one attached node at or above minTrust (the
// request's required level) when the catalog marks it auto_provision and
// GATEWAY_MODEL_AUTO_PROVISION is on. It returns true when a load is running (started now or
// earlier), so the caller answers 503 model_provisioning instead of no_capacity. A load that is
// already running counts whatever its node's level: one download per model at a time
// (CWE-770); when it is done, a request that node cannot serve gets no_eligible_node.
func (g *Gateway) provision(model string, minTrust Trust) bool {
	if g.attach == nil || g.Reg.catalog == nil || !g.Cfg.ModelAutoProvision {
		return false
	}
	m, ok := g.Reg.catalog.Lookup(model)
	if !ok || !m.AutoProvision {
		return false
	}
	pv := g.provisioner
	if pv.inProgress(m.Name) {
		return true
	}
	pv.mu.Lock()
	if len(pv.pending) >= maxProvisioning {
		pv.mu.Unlock()
		return false
	}
	now := time.Now()
	for k, until := range pv.refused {
		if now.After(until) {
			delete(pv.refused, k)
		}
	}
	refused := map[string]bool{}
	for k := range pv.refused {
		refused[k] = true
	}
	pv.mu.Unlock()
	need := ModelVRAMGB(m.Name, g.Cfg.ModelVRAMGB)
	if m.VRAMGB > 0 {
		need = m.VRAMGB
	}
	n := g.Reg.pickProvisionTarget(m.Name, need, minTrust, func(n *Node) bool { return refused[n.attachPeer+"\x00"+m.Digest] })
	if n == nil {
		return false
	}
	pv.mu.Lock()
	if _, busy := pv.pending[n.attachPeer]; busy || len(pv.pending) >= maxProvisioning {
		pv.mu.Unlock()
		return pv.inProgress(m.Name)
	}
	pv.pending[n.attachPeer] = modelKey(m.Name)
	pv.mu.Unlock()
	g.Reg.SetProvisioning(n, 1)
	log.Printf("provision: loading model %s (sha256:%s) on node %s", m.Name, m.Digest, n.Name)
	go func() {
		// The same signed load_model helper the admin POST /api/pull uses (api_pull.go). No
		// client waits on it, so it is bounded by the node timeout, not by a request context.
		okLoad, code := g.attach.loadModel(context.Background(), n.attachPeer, m.Name, m.Digest, time.Duration(g.Cfg.NodeTimeoutSec*float64(time.Second)))
		g.Reg.SetProvisioning(n, -1)
		pv.mu.Lock()
		delete(pv.pending, n.attachPeer)
		if okLoad {
			// Routable once the node's next heartbeat reports it (settleWindow).
			pv.settling[modelKey(m.Name)] = time.Now().Add(g.settleWindow())
		} else {
			pv.refused[n.attachPeer+"\x00"+m.Digest] = time.Now().Add(provisionBackoff)
		}
		pv.mu.Unlock()
		log.Printf("provision: model %s on node %s ok=%t error=%s", m.Name, n.Name, okLoad, code)
	}()
	return true
}

// settleWindow is how long a model that a node has just loaded counts as "provisioning": until
// the node's next heartbeat reports it, which takes at most two heartbeat timeouts.
func (g *Gateway) settleWindow() time.Duration {
	return time.Duration(2 * g.Cfg.HeartbeatTimeoutSec * float64(time.Second))
}

// noteAdminLoad records the outcome of a load_model an admin sent through POST /api/pull, so
// automatic provisioning agrees with it. After a success the model counts as settling until
// the node reports it, so a request in that gap does not start a second download (CWE-770),
// and an earlier refusal by that node for that digest is forgotten. A failure is not recorded
// as a refusal: an admin may retry on purpose.
func (p *provisioner) noteAdminLoad(peerID, model, digest string, ok bool, settle time.Duration) {
	if !ok {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.settling[modelKey(model)] = time.Now().Add(settle)
	delete(p.refused, peerID+"\x00"+normDigest(digest))
}

// attachedNode returns the registry node of attached peer peerID, or nil when it is not routed.
func (r *Registry) attachedNode(peerID string) *Node {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.Nodes {
		if n.Attached && n.relayHome == "" && n.attachPeer == peerID {
			return n
		}
	}
	return nil
}

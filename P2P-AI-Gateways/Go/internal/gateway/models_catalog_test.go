package gateway

// models_catalog_test.go -- tests for models_catalog.go: catalog validation (hostile and
// malformed files refused), file integrity checks, digest pinning on the local Ollama and on
// attached nodes (tag-swap defence), the 404 for unlisted models, signed auto-provisioning with
// back-off after a refusal, and the admin catalog route.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

var (
	digA = strings.Repeat("a", 64)
	digB = strings.Repeat("b", 64)
	digC = strings.Repeat("c", 64)
)

func writeCatalog(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestModelCatalogParse(t *testing.T) {
	good := `{"version":1,"allowed_sources":["registry.ollama.ai","hf.co"],"models":[
	  {"name":"llama3.2:1b","digest":"sha256:` + digA + `","vram_gb":1.6,"auto_provision":true},
	  {"name":"hf.co/org/repo:Q4_K_M","digest":"` + digB + `"}]}`
	c, err := parseModelCatalog([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := c.Lookup("llama3.2:1b")
	if !ok || m.Digest != digA || m.Source != "registry.ollama.ai" || !m.AutoProvision || m.VRAMGB != 1.6 {
		t.Fatalf("entry: %+v", m)
	}
	if m, ok := c.Lookup("hf.co/org/repo:Q4_K_M"); !ok || m.Source != "hf.co" {
		t.Fatalf("hf entry: %+v", m)
	}
	if d, ok := c.PinnedDigest("llama3.2:3b"); ok || d != "" {
		t.Fatal("a different tag must not match")
	}
	if d, ok := (*ModelCatalog)(nil).PinnedDigest("anything"); !ok || d != "" {
		t.Fatal("no catalog pins nothing and allows everything")
	}

	bad := map[string]string{
		"unknown field":       `{"version":1,"models":[{"name":"m","digest":"` + digA + `","url":"http://x"}]}`,
		"no version":          `{"models":[{"name":"m","digest":"` + digA + `"}]}`,
		"no models":           `{"version":1,"models":[]}`,
		"short digest":        `{"version":1,"models":[{"name":"m","digest":"sha256:abc"}]}`,
		"md5-length digest":   `{"version":1,"models":[{"name":"m","digest":"` + strings.Repeat("a", 32) + `"}]}`,
		"upper-case name":     `{"version":1,"models":[{"name":"Llama","digest":"` + digA + `"}]}`,
		"path traversal":      `{"version":1,"models":[{"name":"a/../b","digest":"` + digA + `"}]}`,
		"url as name":         `{"version":1,"models":[{"name":"http://evil.example/m","digest":"` + digA + `"}]}`,
		"host with port":      `{"version":1,"models":[{"name":"localhost:5000/m","digest":"` + digA + `"}]}`,
		"source not allowed":  `{"version":1,"models":[{"name":"hf.co/org/repo:q4","digest":"` + digA + `"}]}`,
		"evil source":         `{"version":1,"models":[{"name":"evil.example/org/m","digest":"` + digA + `"}],"allowed_sources":["registry.ollama.ai"]}`,
		"ip source":           `{"version":1,"allowed_sources":["10.0.0.1:80"],"models":[{"name":"m","digest":"` + digA + `"}]}`,
		"duplicate":           `{"version":1,"models":[{"name":"m","digest":"` + digA + `"},{"name":"m:latest","digest":"` + digB + `"}]}`,
		"negative vram":       `{"version":1,"models":[{"name":"m","digest":"` + digA + `","vram_gb":-1}]}`,
		"huge vram":           `{"version":1,"models":[{"name":"m","digest":"` + digA + `","vram_gb":5000}]}`,
		"trailing data":       `{"version":1,"models":[{"name":"m","digest":"` + digA + `"}]} {}`,
		"not json":            `version: 1`,
		"wrong type":          `{"version":"1","models":[]}`,
		"auto_provision type": `{"version":1,"models":[{"name":"m","digest":"` + digA + `","auto_provision":"yes"}]}`,
	}
	for name, body := range bad {
		if _, err := parseModelCatalog([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	var many strings.Builder
	many.WriteString(`{"version":1,"models":[`)
	for i := 0; i <= maxCatalogModels; i++ {
		if i > 0 {
			many.WriteString(",")
		}
		many.WriteString(`{"name":"m` + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + `:` + strings.Repeat("1", 1+i/26) + `","digest":"` + digA + `"}`)
	}
	many.WriteString(`]}`)
	if _, err := parseModelCatalog([]byte(many.String())); err == nil || !strings.Contains(err.Error(), "1 to") {
		t.Errorf("more than maxCatalogModels accepted: %v", err)
	}
}

func TestModelCatalogFileChecks(t *testing.T) {
	if c, err := LoadModelCatalog(""); c != nil || err != nil {
		t.Fatal("empty path must mean off")
	}
	if _, err := LoadModelCatalog(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("a configured but missing catalog must stop start-up")
	}
	if _, err := LoadModelCatalog(t.TempDir()); err == nil {
		t.Fatal("a directory accepted")
	}
	p := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+digA+`"}]}`)
	if _, err := LoadModelCatalog(p); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(p, 0o666); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadModelCatalog(p); err == nil || !strings.Contains(err.Error(), "writable") {
			t.Fatalf("world-writable catalog accepted: %v", err)
		}
	}
	big := writeCatalog(t, strings.Repeat(" ", maxCatalogFileBytes+1))
	if _, err := LoadModelCatalog(big); err == nil {
		t.Fatal("oversized catalog accepted")
	}
}

func TestModelCatalogConfig(t *testing.T) {
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_MODEL_AUTO_PROVISION": "true"}
	get := func(s string) string { return env[s] }
	if _, err := ConfigFromEnv(get); err == nil {
		t.Fatal("auto-provision without a catalog accepted")
	}
	env["GATEWAY_MODEL_CATALOG_FILE"] = "/etc/p2p/models.json"
	if _, err := ConfigFromEnv(get); err == nil || !strings.Contains(err.Error(), "NODE_LISTEN") {
		t.Fatalf("auto-provision without the node listener accepted: %v", err)
	}
	env["GATEWAY_MODEL_AUTO_PROVISION"] = "maybe"
	if _, err := ConfigFromEnv(get); err == nil {
		t.Fatal("bad boolean accepted")
	}
	delete(env, "GATEWAY_MODEL_AUTO_PROVISION")
	c, err := ConfigFromEnv(get)
	if err != nil || c.ModelCatalogFile != "/etc/p2p/models.json" || c.ModelAutoProvision {
		t.Fatalf("config: %v %+v", err, c)
	}
	// A broken catalog file stops the gateway (fail closed).
	cfg := DefaultConfig()
	cfg.AdminKey, cfg.EnrollToken = adminKey, enroll
	cfg.AttachmentDir, cfg.WorkspaceDir = t.TempDir(), t.TempDir()
	cfg.ModelCatalogFile = writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"bad"}]}`)
	if New(cfg).InitErr() == nil {
		t.Fatal("gateway started with an invalid catalog")
	}
}

// fakeOllama is a minimal Ollama for the gateway's built-in local node: /api/tags with digests
// and a non-streaming /api/chat.
type fakeOllama struct {
	srv    *httptest.Server
	mu     sync.Mutex
	digest string
	chats  int
}

func newFakeOllama(t *testing.T, digest string) *fakeOllama {
	f := &fakeOllama{digest: digest}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/api/tags":
			json.NewEncoder(w).Encode(Map{"models": []Map{{"name": "m:latest", "digest": f.digest}, {"name": "other:1b", "digest": "sha256:" + digC}}})
		case "/api/chat":
			f.chats++
			json.NewEncoder(w).Encode(Map{"message": Map{"role": "assistant", "content": "ok"}, "done": true, "eval_count": 2})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// SECURITY (CWE-494, CWE-345): the local Ollama serves a catalog model only while its digest
// matches; a swapped tag is excluded; an unlisted model is 404.
func TestModelCatalogPinsLocalOllama(t *testing.T) {
	ol := newFakeOllama(t, "sha256:"+digA)
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"sha256:`+digA+`"}]}`)
	e := setup(t, func(c *Config) { c.OllamaURL, c.ModelCatalogFile = ol.srv.URL, cat })
	if err := e.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	e.gw.RefreshLocal()
	k := e.userKey(-1)
	r := e.call("POST", "/v1/chat/completions", k, chat("hi", nil))
	eq(t, r.status, 200, r.text)

	b := chat("hi", nil)
	b["model"] = "other:1b" // installed on the node, but not in the catalog
	r = e.call("POST", "/v1/chat/completions", k, b)
	eq(t, r.status, 404, "unlisted model: "+r.text)

	ol.mu.Lock()
	ol.digest = "sha256:" + digB // someone replaced the weights behind the tag
	ol.mu.Unlock()
	e.gw.RefreshLocal()
	r = e.call("POST", "/v1/chat/completions", k, chat("hi", nil))
	eq(t, r.status, 503, "swapped digest must not be served: "+r.text)
	ex := e.call("POST", "/v1/admin/scheduler/explain", adminKey, Map{"model": "m"}).json
	exc := ex["excluded"].([]any)
	if len(exc) != 1 || !strings.Contains(exc[0].(Map)["reason"].(string), "differs from the catalog") {
		t.Fatalf("explain: %v", ex)
	}
	ol.mu.Lock()
	chats := ol.chats
	ol.mu.Unlock()
	eq(t, chats, 1, "only the matching request reached Ollama")
}

// HTTP-registered nodes cannot prove digests, so under a catalog they serve nothing.
func TestModelCatalogExcludesUnverifiedHTTPNodes(t *testing.T) {
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+digA+`"}]}`)
	e := setup(t, func(c *Config) { c.ModelCatalogFile = cat })
	mock := e.addNode("plain", 24, nil)
	r := e.call("POST", "/v1/chat/completions", e.userKey(-1), chat("hi", nil))
	eq(t, r.status, 503, r.text)
	eq(t, mock.hits, 0, "unverified node got work")
	ex := e.call("POST", "/v1/admin/scheduler/explain", adminKey, Map{"model": "m"}).json
	if !strings.Contains(ex["excluded"].([]any)[0].(Map)["reason"].(string), "does not report") {
		t.Fatalf("explain: %v", ex)
	}
}

// An attached node is used for a catalog model only with the pinned digest, and dispatch
// re-checks it (defense in depth).
func TestModelCatalogPinsAttachedNodes(t *testing.T) {
	for _, tc := range []struct {
		pin  string
		want int
	}{{digA, 200}, {digB, 503}} {
		cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+tc.pin+`"}]}`)
		ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
		f := newFakeNode(t, ae)
		f.attach(enroll) // reports m loaded with digest a...
		f.run()
		r := ae.call("POST", "/v1/chat/completions", ae.userKey(-1), chat("hi", nil))
		f.shutdown()
		eq(t, r.status, tc.want, "pin "+tc.pin[:4]+": "+r.text)
	}

	// Dispatch refuses a digest that no longer matches, even if the scheduler was bypassed.
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+digB+`"}]}`)
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	n := attachedNodes(ae.gw)[0]
	resp, err := ae.gw.attach.dispatch(context.Background(), n, Map{"model": "m", "messages": []any{Map{"role": "user", "content": "x"}}})
	if err != nil || resp.StatusCode != 503 {
		t.Fatalf("dispatch with a mismatched digest: %v %v", resp, err)
	}
	resp.Body.Close()
}

// provisioningNode answers load_model: ok for models in allow, refusal otherwise; a loaded model
// is reported from the next heartbeat on.
type provisioningNode struct {
	*fakeNode
	allow  map[string]bool
	mu2    sync.Mutex
	loaded []Map
	loads  []Map // load_model bodies received
}

func (p *provisioningNode) run(t *testing.T) {
	go func() {
		defer close(p.done)
		for {
			select {
			case <-p.stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			p.mu2.Lock()
			loaded := append([]Map{}, p.loaded...)
			p.mu2.Unlock()
			st, m := p.post("/v1/node/heartbeat", p.token, Map{"status": Map{"active_jobs": 0, "loaded": loaded}})
			if st != 200 {
				continue
			}
			cmds, _ := m["commands"].([]any)
			for _, c := range cmds {
				cmd, err := p.verify(c.(Map))
				if err != nil {
					t.Errorf("command signature: %v", err)
					continue
				}
				if cmd["type"] != "load_model" {
					p.exec(cmd)
					continue
				}
				model := cmd["load_model"].(Map)["model"].(Map)
				p.mu2.Lock()
				p.loads = append(p.loads, model)
				okLoad := p.allow[model["name"].(string)]
				if okLoad {
					p.loaded = append(p.loaded, Map{"name": model["name"], "digest": model["digest"], "vram_bytes": float64(1 << 30)})
				}
				p.mu2.Unlock()
				res := Map{"command_id": cmd["command_id"], "ok": okLoad}
				if !okLoad {
					res["error"] = Map{"code": "permission_denied", "message": "model_not_allowed\nfake log line"}
				}
				p.post("/v1/node/command_result", p.token, res)
			}
		}
	}()
}

// Auto-provisioning sends one signed load_model with the pinned digest, reports the node as
// provisioning, then routes to it; a refusal backs off instead of retrying on every request.
func TestModelCatalogAutoProvision(t *testing.T) {
	cat := writeCatalog(t, `{"version":1,"models":[
	  {"name":"m","digest":"`+digA+`"},
	  {"name":"new:1b","digest":"sha256:`+digC+`","auto_provision":true},
	  {"name":"nope:1b","digest":"`+digB+`","auto_provision":true},
	  {"name":"manual:1b","digest":"`+digB+`"}]}`)
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile, c.ModelAutoProvision = cat, true })
	pn := &provisioningNode{fakeNode: newFakeNode(t, ae), allow: map[string]bool{"new:1b": true},
		loaded: []Map{{"name": "m", "digest": digA, "vram_bytes": 0}}}
	pn.attach(enroll)
	pn.run(t)
	defer pn.shutdown()
	k := ae.userKey(-1)
	ask := func(model string) resp {
		b := chat("hi", nil)
		b["model"] = model
		return ae.call("POST", "/v1/chat/completions", k, b)
	}

	r := ask("new:1b")
	eq(t, r.status, 503, r.text)
	eq(t, r.json["error"].(Map)["code"], "model_provisioning", "provisioning code")
	eq(t, r.h.Get("Retry-After"), "15", "retry after")
	deadline := time.Now().Add(3 * time.Second)
	for {
		if r = ask("new:1b"); r.status == 200 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("provisioned model never became routable: %d %s", r.status, r.text)
		}
		time.Sleep(20 * time.Millisecond)
	}
	pn.mu2.Lock()
	loads := append([]Map{}, pn.loads...)
	pn.mu2.Unlock()
	if len(loads) != 1 || loads[0]["name"] != "new:1b" || loads[0]["digest"] != digC {
		t.Fatalf("load_model commands: %v", loads)
	}

	eq(t, ask("manual:1b").json["error"].(Map)["code"], "no_capacity", "no auto_provision flag: not provisioned")
	eq(t, ask("nope:1b").json["error"].(Map)["code"], "model_provisioning", "first ask starts a load")
	deadline = time.Now().Add(3 * time.Second)
	for {
		r = ask("nope:1b")
		if code, _ := r.json["error"].(Map)["code"].(string); code == "no_capacity" {
			break // refused: backed off, not retried on every request
		}
		if time.Now().After(deadline) {
			t.Fatalf("refused provisioning not backed off: %s", r.text)
		}
		time.Sleep(20 * time.Millisecond)
	}
	pn.mu2.Lock()
	n := len(pn.loads)
	pn.mu2.Unlock()
	eq(t, n, 2, "the refused model was asked for once")

	// Admin view of the catalog.
	eq(t, ae.call("GET", "/v1/admin/models/catalog", k, nil).status, 403, "catalog route needs admin")
	c := ae.call("GET", "/v1/admin/models/catalog", adminKey, nil).json
	if c["enabled"] != true || len(c["models"].([]any)) != 4 || c["models"].([]any)[0].(Map)["digest"] != "sha256:"+digA {
		t.Fatalf("catalog view: %v", c)
	}
}

// Without the auto-provision switch a catalog model nobody holds is just no_capacity.
func TestModelCatalogNoAutoProvisionByDefault(t *testing.T) {
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"new:1b","digest":"`+digC+`","auto_provision":true}]}`)
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
	pn := &provisioningNode{fakeNode: newFakeNode(t, ae), allow: map[string]bool{"new:1b": true}}
	pn.attach(enroll)
	pn.run(t)
	defer pn.shutdown()
	b := chat("hi", nil)
	b["model"] = "new:1b"
	r := ae.call("POST", "/v1/chat/completions", ae.userKey(-1), b)
	eq(t, r.json["error"].(Map)["code"], "no_capacity", r.text)
	time.Sleep(50 * time.Millisecond)
	pn.mu2.Lock()
	defer pn.mu2.Unlock()
	eq(t, len(pn.loads), 0, "no load_model without GATEWAY_MODEL_AUTO_PROVISION")
}

// SECURITY (page 12 §6, CWE-20, NIST AU-12): the admin catalog view exposes a
// detection record per entry — one registry id (or unknown), the source, and the whole
// declared expression as evidence — derived only from the operator-declared licence
// field. An unrecognised entry cannot exist (parseModelCatalog refuses it), a missing
// entry is unknown/none, and the routing gate still consumes the raw expression, so the
// detection record can never widen or narrow a route by itself.
func TestModelCatalogDetectionRecord(t *testing.T) {
	cat := writeCatalog(t, `{"version":1,"models":[
	  {"name":"allowed-apache","digest":"`+digA+`","licence":"apache-2.0"},
	  {"name":"allowed-or","digest":"`+digB+`","licence":"Apache-2.0 OR MIT"},
	  {"name":"allowed-expression","digest":"`+digC+`","licence":"MIT AND Apache-2.0"}
	]}`)
	c, err := LoadModelCatalog(cat)
	if err != nil {
		t.Fatal(err)
	}
	// In-memory List() carries the typed Detection struct (JSON-ready when marshalled).
	byName := map[string]Map{}
	for _, m := range c.List() {
		byName[m["name"].(string)] = m
	}
	ap := byName["allowed-apache"]["licence_detection"].(licence.Detection)
	if ap.ID != "apache-2.0" || ap.Source != licence.SourceWeightMetadata || ap.Unknown || ap.Declared != "apache-2.0" {
		t.Fatalf("single id detection: %+v", ap)
	}
	// A multi-id expression: ID is fail-closed to "unknown" as a single-id answer,
	// but the resolved set and the whole expression are preserved as evidence (Unknown
	// is false because the expression did resolve).
	both := byName["allowed-or"]["licence_detection"].(licence.Detection)
	if both.ID != licence.LicenceUnknown || both.Unknown || both.Declared != "Apache-2.0 OR MIT" {
		t.Fatalf("multi-id single-id answer: %+v", both)
	}
	if len(both.IDs) != 2 || both.IDs[0] != "apache-2.0" || both.IDs[1] != "mit" {
		t.Fatalf("multi-id resolved set: %+v", both.IDs)
	}
	et := byName["allowed-expression"]["licence_detection"].(licence.Detection)
	if et.ID != licence.LicenceUnknown || et.Unknown || len(et.IDs) != 2 {
		t.Fatalf("AND expression detection: %+v", et)
	}
	// The raw licence key is untouched — routing consumes this expression, not the
	// detection record (additive only).
	if byName["allowed-apache"]["licence"] != "apache-2.0" {
		t.Fatalf("licence key changed: %v", byName["allowed-apache"])
	}

	// An entry without a licence is unknown/none (fail-closed) and carries no licence key.
	c2, err := parseModelCatalog([]byte(`{"version":1,"models":[{"name":"no-licence","digest":"` + digA + `"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range c2.List() {
		d := m["licence_detection"].(licence.Detection)
		if !d.Unknown || d.Source != licence.SourceNone || d.ID != licence.LicenceUnknown {
			t.Fatalf("empty declaration must be unknown/none: %+v", d)
		}
		if _, ok := m["licence"]; ok {
			t.Fatalf("empty declaration must not add a licence key: %v", m)
		}
	}

	// End-to-end: the admin catalog route serves the records (JSON-marshalled).
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
	r := ae.call("GET", "/v1/admin/models/catalog", adminKey, nil)
	if r.status != 200 {
		t.Fatalf("catalog route: %d %s", r.status, r.text)
	}
	models := r.json["models"].([]any)
	if len(models) != 3 {
		t.Fatalf("catalog view entries: %v", models)
	}
	for _, raw := range models {
		m := raw.(Map)
		d, ok := m["licence_detection"].(Map)
		if !ok {
			t.Fatalf("missing licence_detection in admin view: %v", m)
		}
		if d["id"] == nil || d["source"] == nil {
			t.Fatalf("incomplete detection record: %v", d)
		}
	}
}

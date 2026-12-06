package gateway

// node_model_info_test.go covers /api/show metadata from attached nodes (node_model_info.go) with the fake
// node of node_attach_test.go, which verifies the gateway's signature on every command it is sent.
//
// What it checks: a node without "model_info_v1" is never asked (the minimal answer stays); with it, the
// signed command carries only request_id, model_digest and origin, and the answer holds the node's
// allow-listed metadata; a second /api/show for the same digest is served from the cache; hostile values
// (markup, control characters, templates, unknown keys, non-whole numbers, unknown capabilities, too many
// entries) are dropped; a refusal falls back to the minimal answer.

import (
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// infoNode answers model_info commands like a node with "model_info_v1".
type infoNode struct {
	f     *fakeNode
	mu    sync.Mutex
	reqs  []Map
	reply Map
}

func (in *infoNode) handle(cmd Map) {
	cid := cmd["command_id"].(string)
	if cmd["type"] != "model_info" {
		in.f.post("/v1/node/command_result", in.f.token, Map{"command_id": cid, "ok": false,
			"error": Map{"code": "invalid_argument", "message": "unknown command"}})
		return
	}
	in.mu.Lock()
	in.reqs = append(in.reqs, cmd["model_info"].(Map))
	res := Map{}
	for k, v := range in.reply {
		res[k] = v
	}
	in.mu.Unlock()
	res["command_id"] = cid
	go in.f.post("/v1/node/command_result", in.f.token, res)
}

func (in *infoNode) count() int {
	in.mu.Lock()
	defer in.mu.Unlock()
	return len(in.reqs)
}

func honestInfo() Map {
	return Map{"ok": true, "model_info": Map{
		"details": Map{"format": "gguf", "family": "llama", "families": []any{"llama"}, "parameter_size": "8.0B",
			"quantization_level": "Q4_K_M"},
		"model_info":   Map{"general.architecture": "llama", "general.parameter_count": 8.03e9, "llama.context_length": 131072.0},
		"capabilities": []any{"completion", "tools"},
	}}
}

func infoSetup(t *testing.T, features any, reply Map) (*attachEnv, *infoNode) {
	t.Helper()
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	in := &infoNode{f: f, reply: reply}
	f.onCmd = in.handle
	if features != nil {
		f.extraCaps = Map{"features": features}
	}
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	waitFor(t, func() bool { return len(attachedNodes(ae.gw)) == 1 }, "node routed")
	return ae, in
}

func TestAttachedModelInfoNeedsTheFeature(t *testing.T) {
	for _, feats := range []any{nil, []any{"embed_v1"}, "model_info_v1", Map{"model_info_v1": true}} {
		ae, in := infoSetup(t, feats, honestInfo())
		r := ae.call("POST", "/api/show", ae.userKey(-1), Map{"model": "m"})
		eq(t, r.status, 200, "show without the feature")
		eq(t, len(r.json["details"].(Map)), 0, "minimal details")
		eq(t, in.count(), 0, "no model_info sent")
	}
}

func TestAttachedModelInfoShow(t *testing.T) {
	ae, in := infoSetup(t, []any{"embed_v1", "model_info_v1"}, honestInfo())
	user := ae.userKey(-1)
	r := ae.call("POST", "/api/show", user, Map{"model": "m"})
	eq(t, r.status, 200, "show")
	d := r.json["details"].(Map)
	eq(t, d["family"], "llama", "family")
	eq(t, d["parameter_size"], "8.0B", "size")
	eq(t, d["quantization_level"], "Q4_K_M", "quant")
	eq(t, r.json["model_info"].(Map)["llama.context_length"], 131072.0, "context length")
	eq(t, r.json["capabilities"].([]any)[1], "tools", "capabilities")
	if _, has := r.json["p2p"]; !has {
		t.Fatal("p2p block missing")
	}
	eq(t, in.count(), 1, "one command")
	c := in.reqs[0]
	eq(t, c["model_digest"], strings.Repeat("a", 64), "digest")
	eq(t, c["origin"], "public", "origin")
	if !regexp.MustCompile(`^mi_[0-9a-f]{16}$`).MatchString(c["request_id"].(string)) {
		t.Fatalf("request_id %v", c["request_id"])
	}
	if len(c) != 3 {
		t.Fatalf("unexpected fields %v", c)
	}
	// The same digest again: served from the cache, no second command.
	r = ae.call("POST", "/api/show", user, Map{"name": "m"})
	eq(t, r.json["details"].(Map)["family"], "llama", "cached family")
	eq(t, in.count(), 1, "cache hit")
}

func TestAttachedModelInfoRefusalFallsBack(t *testing.T) {
	ae, in := infoSetup(t, []any{"model_info_v1"}, Map{"ok": false, "error": Map{"code": "unavailable", "message": "<b>x"}})
	r := ae.call("POST", "/api/show", ae.userKey(-1), Map{"model": "m"})
	eq(t, r.status, 200, "fallback answer")
	eq(t, len(r.json["details"].(Map)), 0, "minimal details")
	if strings.Contains(r.text, "<b>") {
		t.Fatal("node error echoed")
	}
	eq(t, in.count(), 1, "asked once")
}

func TestSanitizeModelInfo(t *testing.T) {
	hostile := Map{
		"details": Map{"format": "GGUF<script>", "family": "llama\x1b[2J", "families": []any{"ok", "bad one", 3.0},
			"parameter_size": "8B; rm", "quantization_level": "Q4_0", "extra": "x"},
		"model_info": Map{"general.architecture": "<img>", "general.parameter_count": 1.5, "llama.context_length": -1.0,
			"llama.embedding_length": 4096.0, "tokenizer.ggml.tokens": []any{"a"}, "llama.block_count": "32"},
		"capabilities": []any{"tools", "tools", "root", 1.0},
		"template":     "{{ .Prompt }}", "modelfile": "FROM /etc/passwd", "license": "x",
	}
	out := sanitizeModelInfo(hostile)
	if out == nil {
		t.Fatal("usable parts dropped")
	}
	d := out["details"].(Map)
	eq(t, len(d), 2, "only quantization_level and families pass")
	eq(t, d["quantization_level"], "Q4_0", "quant")
	eq(t, len(d["families"].([]string)), 1, "one family")
	mi := out["model_info"].(Map)
	eq(t, len(mi), 1, "only embedding_length passes")
	eq(t, mi["llama.embedding_length"], 4096.0, "embedding length")
	eq(t, len(out["capabilities"].([]string)), 1, "tools once")
	for _, k := range []string{"template", "modelfile", "license"} {
		if _, has := out[k]; has {
			t.Fatalf("%s passed", k)
		}
	}
	big := Map{}
	for i := 0; i < modelInfoMaxEntries+1; i++ {
		big["a"+strings.Repeat("x", i)+".context_length"] = 1.0
	}
	if sanitizeModelInfo(Map{"model_info": big}) != nil {
		t.Fatal("too many entries accepted")
	}
	for _, v := range []any{nil, "x", []any{}, Map{}, Map{"details": "x"}} {
		if sanitizeModelInfo(v) != nil {
			t.Fatalf("%v accepted", v)
		}
	}
}

func TestModelInfoCacheBound(t *testing.T) {
	var c modelInfoCache
	now := time.Now()
	for i := 0; i < modelInfoCacheMax+5; i++ {
		c.put(randHex(8), Map{}, now)
	}
	if len(c.entries) > modelInfoCacheMax {
		t.Fatalf("cache grew to %d", len(c.entries))
	}
	c.put("d", Map{"x": 1}, now)
	if c.get("d", now) == nil || c.get("d", now.Add(modelInfoTTL+1)) != nil {
		t.Fatal("ttl")
	}
}

// TestSanitizeLicenceHint: LIC-7 shows a node's licence report only with registry ids, always with routes:false, and
// drops the whole record when any id is not a registry id.
func TestSanitizeLicenceHint(t *testing.T) {
	out := sanitizeModelInfo(Map{"licence_hint": Map{"id": "qwen-research", "source": "model_card", "path": "/x"}})
	adv, ok := out["licence_advisory"].(Map)
	if !ok || adv["id"] != "qwen-research" || adv["routes"] != false || adv["source"] != "model_card" || adv["path"] != nil {
		t.Fatalf("advisory = %#v", out["licence_advisory"])
	}
	for _, bad := range []Map{{"id": "MIT"}, {"id": "Custom Terms"}, {"id": "composite", "components": []any{
		Map{"component": "backbone", "licence": "apache-2.0"}, Map{"component": "x", "licence": "made-up"}}}} {
		if sanitizeLicenceHint(bad) != nil {
			t.Fatalf("bad hint kept: %#v", bad)
		}
	}
	c := sanitizeLicenceHint(Map{"id": "composite", "source": "nxm_component", "components": []any{
		Map{"component": "backbone", "licence": "apache-2.0"}, Map{"component": "nc-expert", "licence": "cc-by-nc-4.0"}}})
	if cs, _ := c["components"].([]Map); len(cs) != 2 {
		t.Fatalf("composite = %#v", c)
	}
}

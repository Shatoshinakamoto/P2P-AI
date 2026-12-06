package node

// model_info_test.go — the model_info command (model_info.go, NODE-SPEC 3.2 "Model metadata") against the mock
// gateway and mock Ollama: the allow-listed record (no template, modelfile, license or tokenizer data), the
// run_inference policy (not loaded, not allowed, public network), a bad request_id, a backend error, and hostile
// backend values.

import (
	"strings"
	"testing"
)

func infoCmd(id string, body map[string]any) map[string]any {
	if body["request_id"] == nil {
		body["request_id"] = "mi_" + id
	}
	if body["model_digest"] == nil {
		body["model_digest"] = d1
	}
	return cmd(id, "model_info", body)
}

func TestModelInfoRecord(t *testing.T) {
	gw, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	cycle(t, n)
	gw.Send(infoCmd("i1", map[string]any{}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("i1") != nil })
	r := gw.Result("i1")
	if r["ok"] != true {
		t.Fatal(r)
	}
	mi := sub(r, "model_info")
	d := sub(mi, "details")
	if d["family"] != "llama" || d["parameter_size"] != "1.2B" || d["quantization_level"] != "Q8_0" || d["parent_model"] != nil {
		t.Fatal(d)
	}
	info := sub(mi, "model_info")
	if num(info, "llama.context_length") != 131072 || info["general.architecture"] != "llama" ||
		info["tokenizer.ggml.tokens"] != nil || info["general.basename"] != nil {
		t.Fatal(info)
	}
	if c, _ := mi["capabilities"].([]any); len(c) != 2 || c[1] != "tools" {
		t.Fatal(mi["capabilities"])
	}
	for _, k := range []string{"template", "modelfile", "license", "parameters"} {
		if mi[k] != nil {
			t.Fatalf("%s sent", k)
		}
	}
	ol.mu.Lock()
	defer ol.mu.Unlock()
	for _, q := range ol.Requests {
		if q["path"] == "/api/show" {
			if b, _ := q["body"].(map[string]any); b["model"] != "llama3.2:1b" || len(b) != 1 {
				t.Fatal(b)
			}
		}
	}
}

func TestModelInfoRefusals(t *testing.T) {
	gw, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	cycle(t, n)
	cases := []struct {
		id   string
		body map[string]any
		code string
	}{
		{"bad-id", map[string]any{"request_id": "has space"}, "invalid_argument"},
		{"not-loaded", map[string]any{"model_digest": d2}, "permission_denied"},
		{"not-allowed", map[string]any{"model_digest": strings.Repeat("f", 64)}, "permission_denied"},
		{"public-net", map[string]any{"origin": "public_network"}, "permission_denied"},
	}
	for _, c := range cases {
		gw.Send(infoCmd(c.id, c.body), EnvOpts{})
	}
	cycle(t, n)
	for _, c := range cases {
		waitFor(t, func() bool { return gw.Result(c.id) != nil })
		if r := gw.Result(c.id); r["ok"] == true || errCode(r) != c.code {
			t.Errorf("%s: %v", c.id, r)
		}
	}
	ol.mu.Lock()
	ol.ShowStatus = 500
	ol.mu.Unlock()
	gw.Send(infoCmd("down", map[string]any{}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("down") != nil })
	if r := gw.Result("down"); r["ok"] == true || errCode(r) != "unavailable" {
		t.Fatal(r)
	}
}

func TestReduceModelInfoHostile(t *testing.T) {
	big := map[string]any{}
	for i := 0; i < 40; i++ {
		big["a"+strings.Repeat("x", i%30)+string(rune('a'+i%26))+".context_length"] = float64(i)
	}
	out := reduceModelInfo(map[string]any{
		"details":      map[string]any{"format": "GGUF\n", "family": strings.Repeat("a", 33), "parameter_size": "1e9", "families": "llama"},
		"model_info":   big,
		"capabilities": []any{"vision", "vision", 3.0, "Tools"},
	})
	if len(sub(out, "details")) != 0 {
		t.Fatal(out["details"])
	}
	if l := len(sub(out, "model_info")); l > modelInfoMaxEntries {
		t.Fatalf("%d entries", l)
	}
	if c, _ := out["capabilities"].([]string); len(c) != 1 || c[0] != "vision" {
		t.Fatal(out["capabilities"])
	}
	half := reduceModelInfo(map[string]any{"model_info": map[string]any{"llama.context_length": 1.5, "llama.block_count": -1.0}})
	if len(sub(half, "model_info")) != 0 {
		t.Fatal(half)
	}
}

// TestReduceLicenceHint: LIC-7 keeps only registry-shaped ids, known sources and bounded components; raw text,
// paths and odd shapes are dropped.
func TestReduceLicenceHint(t *testing.T) {
	out := reduceModelInfo(map[string]any{"nexus_licence": map[string]any{
		"id": "llama3.1", "source": "model_card", "spdx": "LicenseRef-Llama-3.1-Community", "path": "/home/x/model.gguf",
	}})
	hint, ok := out["licence_hint"].(map[string]any)
	if !ok || hint["id"] != "llama3.1" || hint["source"] != "model_card" || hint["path"] != nil || hint["spdx"] != nil {
		t.Fatalf("hint = %#v", out["licence_hint"])
	}
	for _, bad := range []any{"mit", map[string]any{"id": "MIT License text"}, map[string]any{"id": "../etc"}, map[string]any{}} {
		if h := reduceModelInfo(map[string]any{"nexus_licence": bad}); h["licence_hint"] != nil {
			t.Fatalf("bad hint %#v kept: %#v", bad, h["licence_hint"])
		}
	}
	comp := reduceLicenceHint(map[string]any{"id": "composite", "source": "made-up", "components": []any{
		map[string]any{"component": "backbone", "licence": "apache-2.0"},
		map[string]any{"component": "nc expert", "licence": "cc-by-nc-4.0"},
		map[string]any{"component": "lora", "licence": "Custom Terms"},
	}})
	cs, _ := comp["components"].([]map[string]any)
	if comp["source"] != nil || len(cs) != 1 || cs[0]["licence"] != "apache-2.0" {
		t.Fatalf("composite = %#v", comp)
	}
}

// TestCheckLicencePool: LIC-10 jobs asking for a licence pool are refused until the backend can honour them.
func TestCheckLicencePool(t *testing.T) {
	if checkLicencePool(map[string]any{"messages": []any{}}) != nil {
		t.Fatal("a plain run must pass")
	}
	if checkLicencePool(map[string]any{"licence_pool": map[string]any{"exclude": []any{"nc-expert"}}}) == nil {
		t.Fatal("a licence pool run must be refused")
	}
}

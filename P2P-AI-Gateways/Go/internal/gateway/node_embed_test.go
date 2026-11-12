package gateway

// node_embed_test.go covers embeddings on attached nodes (node_embed.go) with the fake node of
// node_attach_test.go, which verifies the gateway's signature on every command it is sent.
//
// What it checks: a node without "embed_v1" gets no embed (503, catalog says no embeddings); with
// it, the three embeddings routes get the node's vectors, the signed command carries the digest and
// only the allowed fields under their NODE-SPEC names; hostile answers (wrong count, bad base64,
// wrong length, NaN, bad dims) are refused; refusals and busy answers map to the right status;
// a result larger than GATEWAY_MAX_BODY_BYTES is read while the embed is outstanding; and the
// features list is read strictly.

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// embedNode answers embed commands like a node with "embed_v1": vector i is [len(input_i), 0.5, -1]
// padded to dims (default 3), unless reply says otherwise.
type embedNode struct {
	f     *fakeNode
	mu    sync.Mutex
	reqs  []Map
	reply func(body Map) Map
}

func (en *embedNode) handle(cmd Map) {
	if cmd["type"] != "embed" {
		en.f.post("/v1/node/command_result", en.f.token, Map{"command_id": cmd["command_id"], "ok": false,
			"error": Map{"code": "invalid_argument", "message": "unknown command"}})
		return
	}
	cid := cmd["command_id"].(string)
	body := cmd["embed"].(Map)
	en.mu.Lock()
	en.reqs = append(en.reqs, body)
	reply := en.reply
	en.mu.Unlock()
	go func() {
		res := honestEmbed(body)
		if reply != nil {
			res = reply(body)
		}
		res["command_id"] = cid
		en.f.post("/v1/node/command_result", en.f.token, res)
	}()
}

func (en *embedNode) last() Map {
	en.mu.Lock()
	defer en.mu.Unlock()
	if len(en.reqs) == 0 {
		return nil
	}
	return en.reqs[len(en.reqs)-1]
}

func (en *embedNode) set(reply func(body Map) Map) {
	en.mu.Lock()
	en.reply = reply
	en.mu.Unlock()
}

// packVec encodes v as NODE-SPEC vectors_b64 does: little-endian float32, standard base64.
func packVec(v []float32) string {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return base64.StdEncoding.EncodeToString(b)
}

func honestEmbed(body Map) Map {
	dims := 3
	if d, ok := body["dimensions"].(float64); ok {
		dims = int(d)
	}
	var out []any
	for _, x := range body["input"].([]any) {
		v := make([]float32, dims)
		v[0], v[1], v[2] = float32(len(x.(string))), 0.5, -1
		out = append(out, packVec(v))
	}
	return Map{"ok": true, "embed": Map{"dims": float64(dims), "vectors_b64": out, "prompt_eval_count": 9.0}}
}

// embedSetup attaches a fake node whose capabilities carry features (nil: none).
func embedSetup(t *testing.T, features any, mod func(*Config)) (*attachEnv, *embedNode) {
	t.Helper()
	ae := setupAttach(t, mod)
	f := newFakeNode(t, ae)
	en := &embedNode{f: f}
	f.onCmd = en.handle
	if features != nil {
		f.extraCaps = Map{"features": features}
	}
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	waitFor(t, func() bool { return len(attachedNodes(ae.gw)) == 1 }, "node routed")
	return ae, en
}

func TestAttachedEmbedNeedsTheFeature(t *testing.T) {
	for _, feats := range []any{nil, []any{}, []any{"embed_v2"}, "embed_v1", []any{1.0}, Map{"embed_v1": true}} {
		ae, en := embedSetup(t, feats, nil)
		user := ae.userKey(-1)
		r := ae.call("POST", "/v1/embeddings", user, Map{"model": "m", "input": "x"})
		eq(t, r.status, 503, "no embed_v1: no embeddings")
		if !strings.Contains(r.text, "offers embeddings") {
			t.Fatalf("message: %s", r.text)
		}
		eq(t, ae.call("GET", "/v1/models/m", user, nil).json["p2p"].(Map)["embeddings"], false, "catalog without the feature")
		if en.last() != nil {
			t.Fatal("an embed went to a node without the feature")
		}
	}
}

func TestAttachedEmbedRoutes(t *testing.T) {
	ae, en := embedSetup(t, []any{"inputs_v1", "embed_v1"}, nil)
	user := ae.userKey(-1)
	eq(t, ae.call("GET", "/v1/models/m", user, nil).json["p2p"].(Map)["embeddings"], true, "catalog with the feature")

	r := ae.call("POST", "/v1/embeddings", user, Map{"model": "m", "input": []string{"abcd", "ab"}, "dimensions": 4})
	eq(t, r.status, 200, "openai embeddings on an attached node")
	data := r.json["data"].([]any)
	eq(t, len(data), 2, "two vectors")
	v0 := data[0].(Map)["embedding"].([]any)
	eq(t, len(v0), 4, "dims")
	eq(t, v0[0], 4.0, "first value is the input length")
	eq(t, v0[1], 0.5, "second value")
	eq(t, data[1].(Map)["embedding"].([]any)[0], 2.0, "second input")
	eq(t, r.json["usage"].(Map)["prompt_tokens"], 9.0, "node token count")
	c := en.last()
	eq(t, c["model_digest"], strings.Repeat("a", 64), "signed command names the digest")
	eq(t, c["dimensions"], 4.0, "dimensions passed on")
	eq(t, c["origin"], "public", "origin")
	if !regexp.MustCompile(`^em_[0-9a-f]{16}$`).MatchString(c["request_id"].(string)) {
		t.Fatalf("request_id %v", c["request_id"])
	}
	for k := range c {
		if k != "request_id" && k != "model_digest" && k != "input" && k != "dimensions" && k != "origin" {
			t.Fatalf("unexpected field %q", k)
		}
	}

	r = ae.call("POST", "/api/embed", user, Map{"model": "m", "input": "xyz", "truncate": false, "options": Map{"num_ctx": 512, "evil": 1}})
	eq(t, r.status, 200, "ollama embed")
	eq(t, len(r.json["embeddings"].([]any)), 1, "one vector")
	c = en.last()
	eq(t, c["truncate"], false, "truncate passed on")
	eq(t, c["options"].(Map)["context_tokens"], 512.0, "num_ctx sent as context_tokens")
	if len(c["options"].(Map)) != 1 {
		t.Fatalf("options %v", c["options"])
	}

	r = ae.call("POST", "/api/embeddings", user, Map{"model": "m", "prompt": "q"})
	eq(t, r.status, 200, "legacy embeddings")
	eq(t, r.json["embedding"].([]any)[0], 1.0, "legacy vector")

	r = ae.call("POST", "/v1/embeddings", user, Map{"model": "m", "input": "a", "encoding_format": "base64"})
	eq(t, r.status, 200, "base64 embeddings")
	eq(t, r.json["data"].([]any)[0].(Map)["embedding"], packVec([]float32{1, 0.5, -1}), "base64 round trip")
}

func TestAttachedEmbedHostileAnswers(t *testing.T) {
	ae, en := embedSetup(t, []any{"embed_v1"}, nil)
	good := packVec([]float32{1, 2, 3})
	nan := packVec([]float32{1, float32(math.NaN()), 3})
	for name, res := range map[string]Map{
		"one vector for two":  {"ok": true, "embed": Map{"dims": 3.0, "vectors_b64": []any{good}}},
		"bad base64":          {"ok": true, "embed": Map{"dims": 3.0, "vectors_b64": []any{good, "!!!!" + good[4:]}}},
		"short vector":        {"ok": true, "embed": Map{"dims": 3.0, "vectors_b64": []any{good, packVec([]float32{1, 2})}}},
		"NaN":                 {"ok": true, "embed": Map{"dims": 3.0, "vectors_b64": []any{good, nan}}},
		"dims 0":              {"ok": true, "embed": Map{"dims": 0.0, "vectors_b64": []any{"", ""}}},
		"dims fraction":       {"ok": true, "embed": Map{"dims": 2.5, "vectors_b64": []any{good, good}}},
		"not a string":        {"ok": true, "embed": Map{"dims": 3.0, "vectors_b64": []any{good, 1.0}}},
		"no embed object":     {"ok": true},
		"backend unavailable": {"ok": false, "error": Map{"code": "unavailable", "message": "backend unavailable"}},
	} {
		res := res
		en.set(func(Map) Map { return res })
		// A new key per call: the per-key rate limit is not what this test checks.
		r := ae.call("POST", "/v1/embeddings", ae.userKey(-1), Map{"model": "m", "input": []string{"a", "b"}})
		eq(t, r.status, 502, name)
		if strings.Contains(r.text, "backend unavailable") {
			t.Fatalf("%s: node message echoed: %s", name, r.text)
		}
	}
	for code, want := range map[string]int{"invalid_argument": 502, "resource_exhausted": 502, "permission_denied": 502} {
		code := code
		en.set(func(Map) Map { return Map{"ok": false, "error": Map{"code": code, "message": "x"}} })
		r := ae.call("POST", "/v1/embeddings", ae.userKey(-1), Map{"model": "m", "input": "a"})
		eq(t, r.status, want, code)
		msg := map[string]string{"invalid_argument": "upstream rejected", "resource_exhausted": "node busy", "permission_denied": "does not offer"}[code]
		if !strings.Contains(r.text, msg) {
			t.Fatalf("%s: %s", code, r.text)
		}
	}
}

// TestAttachedEmbedLargeResult: vectors larger than GATEWAY_MAX_BODY_BYTES still arrive, because the
// bound is raised while the peer has an embed outstanding.
func TestAttachedEmbedLargeResult(t *testing.T) {
	ae, _ := embedSetup(t, []any{"embed_v1"}, func(c *Config) { c.MaxBodyBytes = 64 << 10 })
	inputs := make([]string, 100)
	for i := range inputs {
		inputs[i] = "x"
	}
	r := ae.call("POST", "/v1/embeddings", ae.userKey(-1), Map{"model": "m", "input": inputs, "dimensions": 256})
	eq(t, r.status, 200, "large result read")
	eq(t, len(r.json["data"].([]any)), 100, "all vectors")
}

func TestNodeFeature(t *testing.T) {
	long := make([]any, maxNodeFeatures+1)
	for i := range long {
		long[i] = "embed_v1"
	}
	for _, c := range []struct {
		v    any
		want bool
	}{
		{[]any{"embed_v1"}, true}, {[]any{"x", "embed_v1"}, true}, {nil, false}, {"embed_v1", false},
		{[]any{"EMBED_V1"}, false}, {[]any{true}, false}, {long, false}, {[]string{"embed_v1"}, false},
	} {
		eq(t, nodeFeature(c.v, embedFeature), c.want, "features")
	}
}

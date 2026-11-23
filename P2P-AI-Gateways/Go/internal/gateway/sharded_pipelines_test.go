package gateway

// sharded_pipelines_test.go -- tests for sharded_pipelines.go: strict parsing of the pipelines file (malformed and
// hostile input), routing of a split model only to its head node, and a fresh, valid, gateway-signed plan on every
// request (CWE-20, CWE-294, NIST AC-3, AU-12).

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testDigest = "1194192cf2a187eb02722edcc3f77b11d21f537048ce04b67ccf8ba78863006a"

func pipelinesJSON(head string, stages string) string {
	return `{"pipelines":[{"head_node":"` + head + `","model":{"name":"qwen3-coder:30b","digest":"` + testDigest +
		`","layer_count":48},"stages":[` + stages + `],"ttl_s":120}]}`
}

const goodStages = `{"peer_id":"pc-head","device_index":0,"layer_begin":0,"layer_end":36},{"peer_id":"pc-tail","device_index":0,"layer_begin":36,"layer_end":48}`

func TestParsePipelines(t *testing.T) {
	pl, err := parsePipelines([]byte(pipelinesJSON("shard-head", goodStages)))
	if err != nil {
		t.Fatalf("good file refused: %v", err)
	}
	if p := pl["qwen3-coder:30b"]; p == nil || p.HeadNode != "shard-head" || len(p.Stages) != 2 || p.TTL != 120 {
		t.Fatalf("parsed wrong: %+v", pl)
	}
	bad := map[string]string{
		"not json":         `{`,
		"unknown field":    `{"pipelines":[],"x":1}`,
		"empty list":       `{"pipelines":[]}`,
		"trailing data":    pipelinesJSON("shard-head", goodStages) + `{}`,
		"bad head name":    pipelinesJSON("bad head;rm", goodStages),
		"gap in layers":    pipelinesJSON("h", `{"peer_id":"a","layer_begin":0,"layer_end":30},{"peer_id":"b","layer_begin":36,"layer_end":48}`),
		"short of layers":  pipelinesJSON("h", `{"peer_id":"a","layer_begin":0,"layer_end":30},{"peer_id":"b","layer_begin":30,"layer_end":40}`),
		"one stage":        pipelinesJSON("h", `{"peer_id":"a","layer_begin":0,"layer_end":48}`),
		"same peer twice":  pipelinesJSON("h", `{"peer_id":"a","layer_begin":0,"layer_end":36},{"peer_id":"a","layer_begin":36,"layer_end":48}`),
		"bad peer id":      pipelinesJSON("h", `{"peer_id":"a b","layer_begin":0,"layer_end":36},{"peer_id":"b","layer_begin":36,"layer_end":48}`),
		"bad digest":       strings.Replace(pipelinesJSON("h", goodStages), testDigest, "abc", 1),
		"ttl too long":     strings.Replace(pipelinesJSON("h", goodStages), `"ttl_s":120`, `"ttl_s":99999`, 1),
		"ttl too short":    strings.Replace(pipelinesJSON("h", goodStages), `"ttl_s":120`, `"ttl_s":5`, 1),
		"negative ttl":     strings.Replace(pipelinesJSON("h", goodStages), `"ttl_s":120`, `"ttl_s":-1`, 1),
		"model twice":      `{"pipelines":[` + strings.TrimSuffix(strings.TrimPrefix(pipelinesJSON("h", goodStages), `{"pipelines":[`), `]}`) + `,` + strings.TrimSuffix(strings.TrimPrefix(pipelinesJSON("h", goodStages), `{"pipelines":[`), `]}`) + `]}`,
		"negative layer":   pipelinesJSON("h", `{"peer_id":"a","layer_begin":-1,"layer_end":36},{"peer_id":"b","layer_begin":36,"layer_end":48}`),
		"string in number": pipelinesJSON("h", `{"peer_id":"a","layer_begin":"0","layer_end":36},{"peer_id":"b","layer_begin":36,"layer_end":48}`),
	}
	for name, raw := range bad {
		if _, err := parsePipelines([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := parsePipelines(bytes.Repeat([]byte(" "), pipelinesMaxBytes+1)); err == nil {
		t.Error("oversized file accepted")
	}
}

func TestPipelinesConfigNeedsPlanKey(t *testing.T) {
	c := &Config{ShardedPipelinesFile: "x.json"}
	if validPipelinesConfig(c) == nil {
		t.Fatal("pipelines without a plan key accepted")
	}
	c.PlanKeyFile = "plan.key"
	if validPipelinesConfig(c) != nil {
		t.Fatal("pipelines with a plan key refused")
	}
}

// decodeTestPlan parses an encoded plan's fields the test checks (layout: plan_sign.go canonicalBytes + sig).
func decodeTestPlan(t *testing.T, raw []byte) (planID, sessionID uint64, digest string, sig []byte, msg []byte) {
	t.Helper()
	r := bytes.NewReader(raw)
	str := func() string {
		var n uint32
		if binary.Read(r, binary.BigEndian, &n) != nil || int(n) > r.Len() {
			t.Fatal("bad plan string")
		}
		b := make([]byte, n)
		r.Read(b)
		return string(b)
	}
	if str() != planTag {
		t.Fatal("plan tag")
	}
	binary.Read(r, binary.BigEndian, &planID)
	binary.Read(r, binary.BigEndian, &sessionID)
	str()
	digest = str()
	sigLen := binary.BigEndian.Uint32(raw[len(raw)-4-planSigLen:])
	if sigLen != planSigLen {
		t.Fatal("signature length")
	}
	return planID, sessionID, digest, raw[len(raw)-planSigLen:], raw[:len(raw)-4-planSigLen]
}

func TestPipelineRequestsCarryFreshPlans(t *testing.T) {
	dir := t.TempDir()
	pf := filepath.Join(dir, "pipelines.json")
	if err := os.WriteFile(pf, []byte(pipelinesJSON("shard-head", goodStages)), 0o600); err != nil {
		t.Fatal(err)
	}
	e, logs := withLog(t, func(c *Config) {
		c.PlanKeyFile = filepath.Join(dir, "plan.key")
		c.GatewayID = "gw-test"
		c.ShardedPipelinesFile = pf
	})
	// Another distributed node that lists the model, and a plain GPU node: neither may get the split model.
	other := e.addNode("other-dist", 0, Map{"kind": "distributed", "models": []string{"qwen3-coder:30b"}})
	gpu := e.addNode("gpu-1", 48, Map{"models": []string{"qwen3-coder:30b"}})
	head := e.addNode("shard-head", 0, Map{"kind": "distributed", "models": []string{"qwen3-coder:30b"}})
	k := e.userKey(-1)
	pub := e.call("GET", "/v1/admin/plans/key", adminKey, nil).json["public_key_hex"].(string)
	pk, _ := hex.DecodeString(pub)
	seen := map[uint64]bool{}
	for i := 0; i < 3; i++ {
		b := chat("hello", nil)
		b["model"] = "qwen3-coder:30b"
		eq(t, e.call("POST", "/v1/chat/completions", k, b).status, 200, "split request")
		head.mu.Lock()
		planB64 := head.lastPlan
		head.mu.Unlock()
		raw, err := base64.StdEncoding.DecodeString(planB64)
		if err != nil || len(raw) == 0 {
			t.Fatalf("no plan header on request %d", i)
		}
		pid, sid, dg, sig, msg := decodeTestPlan(t, raw)
		if dg != testDigest {
			t.Fatal("plan digest")
		}
		// SECURITY: the plan verifies under the gateway's published plan key (CWE-347).
		if !ed25519.Verify(ed25519.PublicKey(pk), msg, sig) {
			t.Fatal("plan signature does not verify")
		}
		// SECURITY: a fresh plan id and session id every time (CWE-294).
		if seen[pid] || seen[sid] {
			t.Fatal("plan id or session id reused")
		}
		seen[pid], seen[sid] = true, true
	}
	eq(t, head.hits, 3, "head got every request")
	eq(t, other.hits, 0, "other distributed node got the split model")
	eq(t, gpu.hits, 0, "gpu node got the split model")
	// A model without a pipeline gets no plan header.
	gpu2 := e.addNode("gpu-2", 48, nil)
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("plain", nil)).status, 200, "plain request")
	gpu2.mu.Lock()
	if gpu2.lastPlan != "" {
		t.Fatal("plan header on a model that is not split")
	}
	gpu2.mu.Unlock()
	if !strings.Contains(logs.String(), "plan signed for request") {
		t.Fatal("no audit log line for the plan")
	}
}

func TestPipelineHeadOfflineFailsClosed(t *testing.T) {
	dir := t.TempDir()
	pf := filepath.Join(dir, "pipelines.json")
	os.WriteFile(pf, []byte(pipelinesJSON("shard-head", goodStages)), 0o600)
	e := setup(t, func(c *Config) {
		c.PlanKeyFile = filepath.Join(dir, "plan.key")
		c.GatewayID = "gw-test"
		c.ShardedPipelinesFile = pf
	})
	other := e.addNode("other-dist", 0, Map{"kind": "distributed", "models": []string{"qwen3-coder:30b"}})
	b := chat("hello", nil)
	b["model"] = "qwen3-coder:30b"
	if st := e.call("POST", "/v1/chat/completions", e.userKey(-1), b).status; st < 500 {
		t.Fatalf("split model without its head answered %d", st)
	}
	eq(t, other.hits, 0, "a non-head node got the split model")
}

func TestPipelinesFileErrorStopsStart(t *testing.T) {
	dir := t.TempDir()
	pf := filepath.Join(dir, "pipelines.json")
	os.WriteFile(pf, []byte(`{"pipelines":[]}`), 0o600)
	cfg := DefaultConfig()
	cfg.PlanKeyFile = filepath.Join(dir, "plan.key")
	cfg.GatewayID = "gw-test"
	cfg.ShardedPipelinesFile = pf
	g := New(cfg)
	if g.initErr == nil || !strings.Contains(g.initErr.Error(), "sharded pipelines") {
		t.Fatalf("bad pipelines file did not stop the start: %v", g.initErr)
	}
}

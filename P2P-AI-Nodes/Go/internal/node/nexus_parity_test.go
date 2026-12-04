package node

// nexus_parity_test.go — ADR-038 E3: the node's reader for the NEXUS Engine parity pass list.
//
// Replays the shared vectors in scripts/testdata/nexus-parity/ (the same files scripts/test_nexus_parity_gate.py and
// the gateway's tests read), checks strict parsing against malicious or malformed lists, exact matching (model,
// digest and engine version; expiry), the repository's own deploy/nexus/parity-pass-list.json, the config key, and
// the capabilities record `nexus.parity_models`.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const parityVectors = "../../../../scripts/testdata/nexus-parity"

func parityEntryJSON(mut func(m map[string]any)) map[string]any {
	m := map[string]any{"model": "llama3.2:1b", "ollama_digest": d1, "engine_version": "0.1.0",
		"nexus_ref": strings.Repeat("c", 40), "policy": "q8_0", "passed": "2026-12-02", "expires": "2027-03-02",
		"evidence": "2026-12-02_101500Z_nexus-parity_abcdef1"}
	if mut != nil {
		mut(m)
	}
	return m
}

func parityDoc(entries ...map[string]any) []byte {
	l := []any{}
	for _, e := range entries {
		l = append(l, e)
	}
	b, _ := json.Marshal(map[string]any{"format": 1, "entries": l})
	return b
}

func TestParitySharedVectors(t *testing.T) {
	valid, _ := filepath.Glob(filepath.Join(parityVectors, "valid-*.json"))
	invalid, _ := filepath.Glob(filepath.Join(parityVectors, "invalid-*.json"))
	if len(valid) < 2 || len(invalid) < 3 {
		t.Fatalf("vectors missing: %d valid, %d invalid", len(valid), len(invalid))
	}
	for _, p := range valid {
		if _, err := LoadParityList(p); err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
		}
	}
	for _, p := range invalid {
		if _, err := LoadParityList(p); err == nil {
			t.Errorf("%s: accepted", filepath.Base(p))
		}
	}
	if _, err := LoadParityList("../../../../deploy/nexus/parity-pass-list.json"); err != nil {
		t.Errorf("repository pass list: %v", err)
	}
}

func TestParityStrictParsing(t *testing.T) {
	bad := map[string][]byte{
		"not json":         []byte("nope"),
		"array":            []byte("[]"),
		"null entries":     []byte(`{"format":1,"entries":null}`),
		"no entries":       []byte(`{"format":1}`),
		"format 2":         []byte(`{"format":2,"entries":[]}`),
		"format string":    []byte(`{"format":"1","entries":[]}`),
		"unknown top":      []byte(`{"format":1,"entries":[],"trusted":true}`),
		"comment number":   []byte(`{"format":1,"comment":5,"entries":[]}`),
		"case-folded key":  parityDoc(parityEntryJSON(func(m map[string]any) { m["MODEL"] = m["model"]; delete(m, "model") })),
		"extra key":        parityDoc(parityEntryJSON(func(m map[string]any) { m["serve_public"] = true })),
		"missing key":      parityDoc(parityEntryJSON(func(m map[string]any) { delete(m, "evidence") })),
		"number value":     parityDoc(parityEntryJSON(func(m map[string]any) { m["policy"] = 8 })),
		"markup model":     parityDoc(parityEntryJSON(func(m map[string]any) { m["model"] = "<script>" })),
		"newline version":  parityDoc(parityEntryJSON(func(m map[string]any) { m["engine_version"] = "0.1\n0" })),
		"short digest":     parityDoc(parityEntryJSON(func(m map[string]any) { m["ollama_digest"] = "abc" })),
		"branch ref":       parityDoc(parityEntryJSON(func(m map[string]any) { m["nexus_ref"] = "main" })),
		"path evidence":    parityDoc(parityEntryJSON(func(m map[string]any) { m["evidence"] = "../x" })),
		"impossible date":  parityDoc(parityEntryJSON(func(m map[string]any) { m["passed"] = "2026-02-30" })),
		"expires first":    parityDoc(parityEntryJSON(func(m map[string]any) { m["expires"] = "2026-12-01" })),
		"over 180 days":    parityDoc(parityEntryJSON(func(m map[string]any) { m["expires"] = "2027-06-01" })),
		"duplicate":        parityDoc(parityEntryJSON(nil), parityEntryJSON(func(m map[string]any) { m["policy"] = "f16" })),
		"too large":        []byte(`{"format":1,"entries":[],"comment":"` + strings.Repeat("x", parityMaxBytes) + `"}`),
		"too long comment": []byte(`{"format":1,"entries":[],"comment":"` + strings.Repeat("x", 2001) + `"}`),
	}
	many := []map[string]any{}
	for i := 0; i <= parityMaxEntries; i++ {
		many = append(many, parityEntryJSON(func(m map[string]any) {
			m["model"] = "m" + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + "-" + strconv.Itoa(i)
		}))
	}
	bad["too many"] = parityDoc(many...)
	for name, data := range bad {
		if _, err := ParseParityList(data); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if l, err := ParseParityList(parityDoc(parityEntryJSON(nil))); err != nil || l.Len() != 1 {
		t.Fatalf("good list: %v", err)
	}
}

func TestParityMatchIsExact(t *testing.T) {
	l, err := ParseParityList(parityDoc(parityEntryJSON(nil)))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	if !l.Match("llama3.2:1b", d1, "0.1.0", now) || !l.Match("llama3.2:1b", "sha256:"+d1, "0.1.0", now) {
		t.Fatal("exact match refused")
	}
	for name, ok := range map[string]bool{
		"other model":    l.Match("llama3.2:3b", d1, "0.1.0", now),
		"other digest":   l.Match("llama3.2:1b", d2, "0.1.0", now),
		"other engine":   l.Match("llama3.2:1b", d1, "0.1.1", now),
		"no engine":      l.Match("llama3.2:1b", d1, "", now),
		"expired":        l.Match("llama3.2:1b", d1, "0.1.0", time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)),
		"nil list":       (*ParityList)(nil).Match("llama3.2:1b", d1, "0.1.0", now),
		"empty path nil": func() bool { x, _ := LoadParityList(""); return x.Match("llama3.2:1b", d1, "0.1.0", now) }(),
	} {
		if ok {
			t.Errorf("%s: matched", name)
		}
	}
}

func TestParityConfigKeyAndBadFileStopsStart(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "node.json")
	if err := os.WriteFile(filepath.Join(dir, "pass.json"), []byte(`{"format":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"node_name":"t","gateway_url":"https://127.0.0.1:1","gateway_id":"g",
		"gateway_public_key_hex":"`+strings.Repeat("ab", 32)+`","nexus_parity_list":"pass.json"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.NexusParityList != filepath.Join(dir, "pass.json") {
		t.Fatalf("relative path not resolved: %q", cfg.NexusParityList)
	}
	cfg.IdentityKeyFile = filepath.Join(dir, "k")
	if _, err := NewNode(cfg); err == nil || !strings.Contains(err.Error(), "format") {
		t.Fatalf("bad pass list must stop the start, got %v", err)
	}
}

func TestCapabilitiesReportParityModels(t *testing.T) {
	_, _, n := setup(t)
	l, err := ParseParityList(parityDoc(
		parityEntryJSON(nil), // llama3.2:1b, the installed digest d1: reported
		parityEntryJSON(func(m map[string]any) { m["model"] = "llama3.2:3b" }), // digest d1 != installed d2
		parityEntryJSON(func(m map[string]any) {
			m["model"], m["ollama_digest"] = "qwen2.5:7b", d3
			m["engine_version"] = "9.9.9"
		}), // other engine
		parityEntryJSON(func(m map[string]any) { m["model"] = "not-installed:1" }),
	))
	if err != nil {
		t.Fatal(err)
	}
	n.parity = l
	if _, has := n.Capabilities()["nexus"]; has {
		t.Fatal("no nexus record (and so no parity claim) without Nexus in use")
	}
	f := newFakeNexus(t)
	x, err := newNexusBackend(f.URL, TLSConfig{}, false, testNexusToken, false, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	n.Ol.SetNexus(x)
	n.handshakeNexusNow()
	rec, _ := n.Capabilities()["nexus"].(map[string]any)
	got, _ := rec["parity_models"].([]map[string]any)
	if len(got) != 1 || got[0]["model"] != "llama3.2:1b" || got[0]["digest"] != d1 {
		t.Fatalf("parity_models = %#v", rec["parity_models"])
	}
	// Without a list the key is absent, so old gateways and the E1 record are unchanged.
	n.parity = nil
	rec, _ = n.Capabilities()["nexus"].(map[string]any)
	if _, has := rec["parity_models"]; has {
		t.Fatal("parity_models without a pass list")
	}
}

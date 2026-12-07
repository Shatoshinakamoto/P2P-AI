package node

// fit_card_test.go — tests for the NR-15 fit card (fit_card.go): mapping a nexus-fit report to served tags,
// fail-closed parsing of hostile or wrong reports (CWE-20, CWE-400), no disclosure of unserved models (CWE-200),
// and a wire form the gateway's parseFitCard accepts (same keys and ranges, checked through a JSON round trip).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fitReportJSON builds a report shaped like `nexus-fit --eta 0.2 --json` output (extra keys included on purpose).
func fitReportJSON(rows ...string) []byte {
	return []byte(`{"experimental":"RTM-1..3","layout":"nexus","cores":4,"models":[` + strings.Join(rows, ",") + `],"recommended":null}`)
}

func fitRow(name string, predicted string, verdict string) string {
	return `{"model":"` + name + `","arch":"qwen2","roofline_tok_s":40.5,"predicted_tok_s":` + predicted +
		`,"fits":true,"verdict":"` + verdict + `"}`
}

func TestFitCardMapsServedModels(t *testing.T) {
	data := fitReportJSON(fitRow("a.gguf", "8.1", "recommended"), fitRow("b.gguf", "2.5", "fits-but-slow"),
		fitRow("unmapped.gguf", "99", "recommended"), fitRow("big.gguf", "1.0", "does-not-fit"))
	card, err := parseFitReport(data, map[string]string{"a.gguf": "qwen:a", "b.gguf": "qwen:b", "big.gguf": "big:1"})
	if err != nil {
		t.Fatal(err)
	}
	// Only served tags go out; big:1 does not fit, unmapped.gguf has no tag.
	w := card.wire([]string{"qwen:a", "big:1", "other"})
	raw, _ := json.Marshal(w)
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	list := back["models"].([]any)
	if len(list) != 1 {
		t.Fatalf("want only qwen:a, got %s", raw)
	}
	e := list[0].(map[string]any)
	if e["model"] != "qwen:a" || e["decode_tps"] != 8.1 || len(e) != 2 {
		t.Fatalf("entry %v", e)
	}
	// Gateway contract (parseFitCard): only model/decode_tps/prefill_tps keys, decode in (0, 100000].
	for k := range e {
		if k != "model" && k != "decode_tps" && k != "prefill_tps" {
			t.Fatalf("key %q would make the gateway drop the card", k)
		}
	}
	if card.wire([]string{"other"}) != nil {
		t.Fatal("no served model must leave the field out")
	}
	var nilCard *FitCard
	if nilCard.wire([]string{"qwen:a"}) != nil {
		t.Fatal("nil card")
	}
}

func TestFitCardRefusesBadInput(t *testing.T) {
	ok := map[string]string{"a.gguf": "qwen:a"}
	cases := map[string]struct {
		data   []byte
		models map[string]string
	}{
		"not json":         {[]byte("nope"), ok},
		"trailing data":    {append(fitReportJSON(fitRow("a.gguf", "1", "recommended")), []byte(` {}`)...), ok},
		"no prediction":    {fitReportJSON(fitRow("a.gguf", "null", "recommended")), ok},
		"zero speed":       {fitReportJSON(fitRow("a.gguf", "0", "recommended")), ok},
		"negative speed":   {fitReportJSON(fitRow("a.gguf", "-3", "recommended")), ok},
		"huge speed":       {fitReportJSON(fitRow("a.gguf", "1e9", "recommended")), ok},
		"duplicate row":    {fitReportJSON(fitRow("a.gguf", "1", "recommended"), fitRow("a.gguf", "2", "recommended")), ok},
		"missing row":      {fitReportJSON(fitRow("x.gguf", "1", "recommended")), ok},
		"too many rows":    {fitReportJSON(manyRows(fitReportMaxRows + 1)...), ok},
		"speed is string":  {fitReportJSON(`{"model":"a.gguf","predicted_tok_s":"8","verdict":"recommended"}`), ok},
		"models not array": {[]byte(`{"models":{}}`), ok},
	}
	for name, c := range cases {
		if _, err := parseFitReport(c.data, c.models); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Mapping checks run in LoadFitCard before the file is read.
	dir := t.TempDir()
	p := filepath.Join(dir, "fit.json")
	if err := os.WriteFile(p, fitReportJSON(fitRow("a.gguf", "1", "recommended")), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, m := range []map[string]string{
		{"a.gguf": "t\n<script>"}, {"../a.gguf": "t:1"}, {"a.gguf": "t:1", "b.gguf": "t:1"}, {}, manyModels(fitCardMaxModels + 1),
	} {
		if _, err := LoadFitCard(p, m); err == nil {
			t.Errorf("mapping %v accepted", m)
		}
	}
	if _, err := LoadFitCard("", ok); err == nil {
		t.Error("fit_models without fit_report accepted")
	}
	if c, err := LoadFitCard("", nil); c != nil || err != nil {
		t.Error("empty config must mean no card")
	}
	if _, err := LoadFitCard(filepath.Join(dir, "missing.json"), ok); err == nil {
		t.Error("missing file accepted")
	}
	big := filepath.Join(dir, "big.json")
	if err := os.WriteFile(big, make([]byte, fitReportMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFitCard(big, ok); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Errorf("oversized file: %v", err)
	}
	if c, err := LoadFitCard(p, ok); err != nil || c.decode["qwen:a"] != 1 {
		t.Errorf("good file: %v %v", c, err)
	}
}

func manyRows(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fitRow("r.gguf", "1", "recommended")
	}
	return rows
}

func manyModels(n int) map[string]string {
	m := map[string]string{}
	for i := 0; i < n; i++ {
		m[strings.Repeat("m", i+1)+".gguf"] = "t:" + strings.Repeat("x", i+1)
	}
	return m
}

func TestFitCardWireCapsAtGatewayLimit(t *testing.T) {
	c := &FitCard{decode: map[string]float64{}}
	served := []string{}
	for i := 0; i < fitCardMaxModels+10; i++ {
		tag := "t:" + strings.Repeat("x", i+1)
		c.order = append(c.order, tag)
		c.decode[tag] = 1
		served = append(served, tag)
	}
	if got := len(c.wire(served)["models"].([]map[string]any)); got != fitCardMaxModels {
		t.Fatalf("wire sent %d models, gateway accepts at most %d", got, fitCardMaxModels)
	}
}

// fitNode starts a node like setup() with fit_report and fit_models set; it returns NewNode's error.
func fitNode(t *testing.T, report []byte, models map[string]string) (*Node, error) {
	t.Helper()
	gw := NewMockGateway()
	ol := NewMockOllama(map[string]string{"llama3.2:1b": d1, "qwen2.5:7b": d3})
	t.Cleanup(func() { gw.Close(); ol.Close() })
	p := filepath.Join(t.TempDir(), "fit.json")
	if err := os.WriteFile(p, report, 0o600); err != nil {
		t.Fatal(err)
	}
	cfgJSON, _ := json.Marshal(map[string]any{"node_name": "t", "gateway_url": gw.URL, "gateway_id": "gw-1",
		"gateway_public_key_hex": hexStr(gw.Pub), "identity_key_file": filepath.Join(t.TempDir(), "k"), "ollama_url": ol.URL,
		"status_listen": "", "hardware": map[string]any{"cpu_cores": 4, "ram_gb": 16},
		"max_cpu_util_pct": 100, "max_ram_util_pct": 100, "fit_report": p, "fit_models": models})
	cfg, err := ParseConfig(cfgJSON)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewNode(cfg)
	if err == nil {
		t.Cleanup(n.Shutdown)
	}
	return n, err
}

func TestCapabilitiesCarryTheFitCard(t *testing.T) {
	report := fitReportJSON(fitRow("llama-1b.gguf", "12.5", "recommended"), fitRow("not-installed.gguf", "3", "recommended"))
	n, err := fitNode(t, report, map[string]string{"llama-1b.gguf": "llama3.2:1b", "not-installed.gguf": "phi:9"})
	if err != nil {
		t.Fatal(err)
	}
	fc, ok := n.Capabilities()["fit_card"].(map[string]any)
	if !ok {
		t.Fatalf("no fit_card in %v", n.Capabilities())
	}
	list := fc["models"].([]map[string]any)
	// phi:9 is mapped but not installed here, so it is not claimed.
	if len(list) != 1 || list[0]["model"] != "llama3.2:1b" || list[0]["decode_tps"] != 12.5 {
		t.Fatalf("fit_card %v", fc)
	}
	// A bad report stops the start (fail closed).
	if _, err := fitNode(t, fitReportJSON(fitRow("llama-1b.gguf", "null", "recommended")), map[string]string{"llama-1b.gguf": "llama3.2:1b"}); err == nil {
		t.Fatal("report without predictions accepted at start")
	}
}

func TestCapabilitiesWithoutFitConfigHaveNoCard(t *testing.T) {
	_, _, n := setup(t)
	if _, ok := n.Capabilities()["fit_card"]; ok {
		t.Fatal("fit_card sent without fit_report")
	}
}

// TestFitCardFromRealNexusFitReport reads a report made 2026-12-07 by nexus-engine `nexus-fit --eta 0.2 --json` on
// qwen2.5-0.5b-instruct-q4_k_m.gguf (sha256 74a4da8c...; cloud box, 4 cores), so the node follows the real format.
func TestFitCardFromRealNexusFitReport(t *testing.T) {
	card, err := LoadFitCard(filepath.Join("testdata", "fit", "nexus-fit-qwen2.5-0.5b.json"),
		map[string]string{"qwen2.5-0.5b-instruct-q4_k_m.gguf": "qwen2.5:0.5b"})
	if err != nil {
		t.Fatal(err)
	}
	w := card.wire([]string{"qwen2.5:0.5b"})
	e := w["models"].([]map[string]any)[0]
	if e["model"] != "qwen2.5:0.5b" || e["decode_tps"] != 8.41 {
		t.Fatalf("card %v", w)
	}
}

// TestFitHostID: the NR-15 host id setting. "auto" is stable on one machine and never carries the host name.
func TestFitHostID(t *testing.T) {
	if id, err := FitHostID(""); err != nil || id != "" {
		t.Fatalf("off: %q %v", id, err)
	}
	a, err := FitHostID("auto")
	b, _ := FitHostID("auto")
	if err != nil || a != b || len(a) != 32 {
		t.Fatalf("auto: %q %q %v", a, b, err)
	}
	if name, _ := os.Hostname(); name != "" && strings.Contains(a, strings.ToLower(name)) {
		t.Fatal("auto id carries the host name")
	}
	own := strings.Repeat("0f", 10)
	if id, err := FitHostID(own); err != nil || id != own {
		t.Fatalf("own id: %q %v", id, err)
	}
	for _, bad := range []string{"AUTO", "abc", strings.Repeat("A", 32), strings.Repeat("a", 65), "my-laptop"} {
		if _, err := FitHostID(bad); err == nil {
			t.Fatalf("bad setting accepted: %q", bad)
		}
	}
}

package gateway

// tool_score_gate_test.go — tool-capability item 12: the scorecard admission gate for write and exec tools.

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseToolScores(t *testing.T) {
	good := `{"version":1,"models":{"qwen2.5-coder:7b":82.5,"llama3.2:1b":31}}`
	m, err := parseToolScores([]byte(good))
	if err != nil || m["qwen2.5-coder:7b"] != 82.5 || len(m) != 2 {
		t.Fatalf("good: %v %v", m, err)
	}
	for name, bad := range map[string]string{
		"unknown key":   `{"version":1,"models":{},"extra":1}`,
		"version":       `{"version":2,"models":{}}`,
		"score > 100":   `{"version":1,"models":{"m:1b":101}}`,
		"negative":      `{"version":1,"models":{"m:1b":-1}}`,
		"bad name":      `{"version":1,"models":{"m; rm -rf":50}}`,
		"trailing data": `{"version":1,"models":{}} {}`,
		"not json":      `models: m`,
	} {
		if _, err := parseToolScores([]byte(bad)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestToolScoreGateCheck(t *testing.T) {
	read := workspaceTool{Name: "read_file"}
	write := workspaceTool{Name: "write_file", Write: true}
	exec := workspaceTool{Name: "run_command", Exec: true}
	fixed := workspaceTool{Name: "git_status", Exec: true, ExecFixed: true}
	g := &ToolScoreGate{Min: 60, Scores: map[string]float64{"strong:7b": 80, "weak:1b": 30}, Allow: map[string]bool{"pet:3b": true}}
	cases := []struct {
		model string
		tools []workspaceTool
		ok    bool
	}{
		{"weak:1b", []workspaceTool{read, fixed}, true},  // read-only and fixed programs are never gated
		{"weak:1b", []workspaceTool{read, write}, false}, // a write tool needs the minimum
		{"weak:1b", []workspaceTool{exec}, false},        // so does running code
		{"strong:7b", []workspaceTool{write, exec}, true},
		{"unscored:7b", []workspaceTool{write}, false}, // fail closed
		{"pet:3b", []workspaceTool{write}, true},       // operator override
	}
	for _, c := range cases {
		e := g.check(c.model, c.tools)
		if (e == nil) != c.ok {
			t.Errorf("%s %v: err %v, want ok=%v", c.model, c.tools, e, c.ok)
		}
		if e != nil && (e.status != 403 || e.code != "model_below_tool_score") {
			t.Errorf("refusal %+v", e)
		}
	}
	if e := (&ToolScoreGate{}).check("weak:1b", []workspaceTool{write}); e != nil {
		t.Fatalf("off gate refused: %v", e)
	}
}

func TestValidToolScoreGate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scores.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"models":{"m:7b":70}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Config{ToolScore: ToolScoreGate{Min: 50, File: path, rawAllow: "a:1b, b:2b"}}
	if err := validToolScoreGate(&c); err != nil || c.ToolScore.Scores["m:7b"] != 70 || !c.ToolScore.Allow["b:2b"] {
		t.Fatalf("valid: %v %+v", err, c.ToolScore)
	}
	for name, tg := range map[string]ToolScoreGate{
		"min > 100":    {Min: 101},
		"no file":      {Min: 10},
		"missing file": {Min: 10, File: filepath.Join(dir, "nope.json")},
		"bad allow":    {rawAllow: "ok:1b,bad name"},
	} {
		c := Config{ToolScore: tg}
		if err := validToolScoreGate(&c); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Off: the file is not read at all.
	c = Config{ToolScore: ToolScoreGate{File: filepath.Join(dir, "nope.json")}}
	if err := validToolScoreGate(&c); err != nil {
		t.Fatalf("off gate read the file: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o666); err != nil {
			t.Fatal(err)
		}
		c := Config{ToolScore: ToolScoreGate{Min: 50, File: path}}
		if err := validToolScoreGate(&c); err == nil {
			t.Fatal("group/other-writable scores file accepted")
		}
	}
}

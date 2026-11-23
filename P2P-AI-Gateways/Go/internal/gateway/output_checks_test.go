package gateway

// output_checks_test.go -- canary and duplicate checks of public nodes' output (output_checks.go, rank 9b).
// SECURITY tests: a wrong answer is a strike, duplicates go only to trusted or private nodes and only for portable
// requests, the pool file fails closed, checks never check themselves, and the knobs need reputation.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checksEnv is a gateway with reputation on, public HTTP nodes and keys that may use them.
func checksEnv(t *testing.T, mod func(*Config)) *env {
	return setup(t, func(c *Config) {
		c.NodeTrust, c.DefaultMinTrust = "public", "public"
		c.Reputation, c.DuplicateShare = true, 0.5
		if mod != nil {
			mod(c)
		}
	})
}

func nodeNamed(t *testing.T, g *Gateway, name string) *Node {
	t.Helper()
	g.Reg.mu.Lock()
	defer g.Reg.mu.Unlock()
	for _, n := range g.Reg.Nodes {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("no node %s", name)
	return nil
}

func strikes(g *Gateway, name string) int {
	g.Reg.mu.Lock()
	defer g.Reg.mu.Unlock()
	if e := g.Reg.rep[name]; e != nil {
		return e.Strikes
	}
	return 0
}

// The mock node echoes "mock:<prompt>", so a canary that expects text from the prompt passes and one that expects
// "4" for "What is 2+2?" fails.
func TestCanaryCheck(t *testing.T) {
	e := checksEnv(t, func(c *Config) { c.MetricsToken = metricsToken })
	e.addNode("pub", 24, nil)
	g := e.gw
	n := nodeNamed(t, g, "pub")
	g.canaryCheck(context.WithValue(context.Background(), noChecksKey{}, true), n, "m", canary{Prompt: "say banana", Expect: []string{"BANANA"}})
	if s := strikes(g, "pub"); s != 0 {
		t.Fatalf("a right answer was a strike (%d)", s)
	}
	g.canaryCheck(context.WithValue(context.Background(), noChecksKey{}, true), n, "m", canary{Prompt: "What is 2+2?", Expect: []string{"4", "four"}})
	if s := strikes(g, "pub"); s != 1 {
		t.Fatalf("a wrong answer: %d strikes", s)
	}
	if g.checks.canariesSent.Load() != 2 || g.checks.canaryMismatches.Load() != 1 {
		t.Fatalf("counters %d %d", g.checks.canariesSent.Load(), g.checks.canaryMismatches.Load())
	}
	// Weight 20 on a new record is enough evidence to quarantine (score 1/25 < 0.25).
	eq(t, g.Reg.State(n), StateQuarantined, "after a failed canary")
	if m := e.call("GET", "/metrics", metricsToken, nil); !strings.Contains(m.text, `p2p_gateway_output_checks_total{kind="canary",result="mismatch"} 1`) {
		t.Fatalf("metrics:\n%s", m.text)
	}
}

// SECURITY: a duplicate runs only on a trusted or private node (CWE-200); a different answer is a strike.
func TestDuplicateCheck(t *testing.T) {
	e := checksEnv(t, nil)
	e.addNode("pub", 24, nil)
	body := Map{"model": "m", "messages": []Map{{"role": "user", "content": "hello"}}, "stream": false, "options": Map{"temperature": 0.0}}
	g := e.gw
	n := nodeNamed(t, g, "pub")
	ctx := context.WithValue(context.Background(), noChecksKey{}, true)
	// Only public nodes: no reference, no verdict, nothing sent to them twice.
	g.duplicateCheck(ctx, n, body, "anything at all")
	if g.checks.duplicatesSent.Load() != 0 || strikes(g, "pub") != 0 {
		t.Fatal("a duplicate went to a public node")
	}
	ref := e.addNode("ref", 24, nil)
	nodeNamed(t, g, "ref").SetTrust(TrustTrusted)
	g.duplicateCheck(ctx, n, body, "mock:hello")
	if strikes(g, "pub") != 0 {
		t.Fatal("the same answer was a strike")
	}
	ref.mu.Lock()
	sent := ref.lastBody
	ref.mu.Unlock()
	if opts, _ := sent["options"].(Map); opts["temperature"] != 0.0 || opts["seed"] != 1.0 || sent["stream"] != false {
		t.Fatalf("the duplicate is not deterministic: %v", sent)
	}
	g.duplicateCheck(ctx, n, body, "an answer about something else entirely")
	if strikes(g, "pub") != 1 || g.checks.duplicateMismatches.Load() != 1 {
		t.Fatal("a different answer was not a strike")
	}
}

// A request through the API on a public node can start a duplicate; on a trusted node, or inside a check, nothing.
func TestAfterPublicAnswerScope(t *testing.T) {
	e := checksEnv(t, nil)
	e.addNode("pub", 24, nil)
	g := e.gw
	g.checks.dupShare = 0.5
	n := nodeNamed(t, g, "pub")
	body := Map{"model": "m", "messages": []Map{{"role": "user", "content": "x"}}, "options": Map{"temperature": 0.0}}
	g.afterPublicAnswer(context.WithValue(context.Background(), noChecksKey{}, true), n, body, Map{"message": Map{"content": "y"}})
	n.SetTrust(TrustTrusted)
	g.afterPublicAnswer(context.Background(), n, body, Map{"message": Map{"content": "y"}})
	if len(g.checks.slots) != 0 || g.checks.duplicatesSent.Load() != 0 {
		t.Fatal("a check started inside a check or for a trusted node")
	}
	// SECURITY: requests whose context is not portable are never duplicated (CWE-200).
	for _, k := range []string{"files", "workspace_id", "tools", "format"} {
		b := Map{"options": Map{"temperature": 0.0}, k: "x"}
		if duplicable(b) {
			t.Errorf("a request with %s is duplicable", k)
		}
	}
	for _, opts := range []Map{nil, {}, {"temperature": 0.7}, {"temperature": "0"}} {
		if duplicable(Map{"options": opts}) {
			t.Errorf("options %v are duplicable", opts)
		}
	}
	if !duplicable(Map{"options": Map{"temperature": 0.0}}) {
		t.Error("a temperature-0 request is not duplicable")
	}
}

func TestCanaryMatchingAndSimilarity(t *testing.T) {
	c := canary{Expect: []string{"Paris", "the  capital is paris"}}
	for ans, want := range map[string]bool{"paris.": true, "It is PARIS": true, "london": false, "": false, "The capital\nis   Paris!": true} {
		if canaryPasses(c, ans) != want {
			t.Errorf("%q: want %v", ans, want)
		}
	}
	if s := similarity("The cat sat.", "the CAT sat"); s != 1 {
		t.Errorf("same words: %v", s)
	}
	if s := similarity("a b c d", "e f g h"); s != 0 {
		t.Errorf("no common words: %v", s)
	}
	if s := similarity("", ""); s != 1 {
		t.Errorf("both empty: %v", s)
	}
	// SECURITY: bounded work on a huge answer (CWE-400).
	if w := words(strings.Repeat("word ", maxCheckWords*3)); len(w) != 1 {
		t.Errorf("%d distinct words", len(w))
	}
	if f := randFloat(); f < 0 || f >= 1 {
		t.Errorf("randFloat %v", f)
	}
}

// SECURITY: the pool file fails closed (CWE-636) and its entries are bounded (CWE-20, CWE-400).
func TestLoadCanaries(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "c.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	pool, err := loadCanaries(write(`{"version":1,"canaries":[{"prompt":"2+2?","expect":["4"]},{"prompt":"x","expect":["y"],"models":["llama3.2:1b"]}]}`))
	if err != nil || len(pool) != 2 {
		t.Fatalf("good pool: %v %v", pool, err)
	}
	oc := &outputChecks{pool: pool}
	if c, ok := oc.pickCanary("other"); !ok || c.Prompt != "2+2?" {
		t.Fatalf("a canary for another model: %v %v", c, ok)
	}
	if _, ok := (&outputChecks{pool: pool[1:]}).pickCanary("other"); ok {
		t.Fatal("a model-bound canary was picked for another model")
	}
	for name, body := range map[string]string{
		"not json":     "{",
		"version":      `{"version":2,"canaries":[{"prompt":"a","expect":["b"]}]}`,
		"empty pool":   `{"version":1,"canaries":[]}`,
		"no expect":    `{"version":1,"canaries":[{"prompt":"a","expect":[]}]}`,
		"blank expect": `{"version":1,"canaries":[{"prompt":"a","expect":["  "]}]}`,
		"blank prompt": `{"version":1,"canaries":[{"prompt":" ","expect":["b"]}]}`,
		"long prompt":  `{"version":1,"canaries":[{"prompt":"` + strings.Repeat("a", maxCanaryPrompt+1) + `","expect":["b"]}]}`,
		"bad model":    `{"version":1,"canaries":[{"prompt":"a","expect":["b"],"models":["bad model;"]}]}`,
		"too big":      `{"version":1,"canaries":[{"prompt":"a","expect":["b"]}],"pad":"` + strings.Repeat("x", maxCanaryFileBytes) + `"}`,
	} {
		if _, err := loadCanaries(write(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := loadCanaries(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("a missing pool file was accepted")
	}
}

// The checks act only through reputation, and their knobs are bounded.
func TestOutputCheckConfig(t *testing.T) {
	for name, mod := range map[string]func(*Config){
		"canary without reputation":    func(c *Config) { c.CanaryFile = "/x.json" },
		"duplicate without reputation": func(c *Config) { c.DuplicateShare = 0.1 },
		"share too high":               func(c *Config) { c.Reputation, c.DuplicateShare = true, 0.9 },
		"every too low":                func(c *Config) { c.CanaryEvery = 1 },
		"similarity zero":              func(c *Config) { c.DuplicateMinSimilarity = 0 },
	} {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		mod(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

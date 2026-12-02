package node

// Tests for extra upstream sessions (ADR-039 M1b, upstreams.go): config validation, executor keys, per-upstream
// config, and a real node serving two mock gateways (events go only to the upstream that sent the job; one upstream
// cannot cancel another's job; separate node keys; one loop per upstream under Run).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// upCfg is a valid main config with the given extra keys merged in.
func upCfg(t *testing.T, extra map[string]any) ([]byte, string) {
	t.Helper()
	dir := t.TempDir()
	m := map[string]any{"node_name": "t", "gateway_url": "https://gw1.example", "gateway_id": "gw-1",
		"gateway_public_key_hex": strings.Repeat("a", 64), "identity_key_file": filepath.Join(dir, "k"),
		"ollama_url": "http://127.0.0.1:11434"}
	for k, v := range extra {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return b, dir
}

func up2(over map[string]any) map[string]any {
	u := map[string]any{"name": "gw2", "gateway_url": "https://gw2.example", "gateway_id": "gw-2",
		"gateway_public_key_hex": strings.Repeat("b", 64)}
	for k, v := range over {
		u[k] = v
	}
	return u
}

func TestUpstreamsConfigValid(t *testing.T) {
	b, _ := upCfg(t, map[string]any{"upstreams": []any{up2(map[string]any{"weight": 3, "mode": "PRIVATE"})}, "main_weight": 2})
	c, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	u := c.Upstreams[0]
	if u.Kind != UpstreamKindGateway || u.Weight != 3 || c.MainWeight != 2 || c.HelpDevOrchestrators != HelpDevOff {
		t.Fatalf("%+v %d %q", u, c.MainWeight, c.HelpDevOrchestrators)
	}
	names, w := upstreamNames(c)
	if strings.Join(names, ",") != "main,gw2" || w["gw2"] != 3 || w["main"] != 2 {
		t.Fatal(names, w)
	}
}

func TestUpstreamsConfigRefused(t *testing.T) {
	cases := map[string]map[string]any{
		"bad name":          {"upstreams": []any{up2(map[string]any{"name": "GW 2"})}},
		"main name":         {"upstreams": []any{up2(map[string]any{"name": "main"})}},
		"traversal name":    {"upstreams": []any{up2(map[string]any{"name": "../x"})}},
		"dup name":          {"upstreams": []any{up2(nil), up2(map[string]any{"gateway_id": "gw-3", "gateway_url": "https://gw3.example"})}},
		"same gateway id":   {"upstreams": []any{up2(map[string]any{"gateway_id": "gw-1"})}},
		"same gateway url":  {"upstreams": []any{up2(map[string]any{"gateway_url": "https://GW1.example/"})}},
		"bad kind":          {"upstreams": []any{up2(map[string]any{"kind": "relay"})}},
		"dev-orch when off": {"upstreams": []any{up2(map[string]any{"kind": "dev-orchestrator"})}},
		"bad url":           {"upstreams": []any{up2(map[string]any{"gateway_url": "ftp://x"})}},
		"bad key":           {"upstreams": []any{up2(map[string]any{"gateway_public_key_hex": "zz"})}},
		"no id":             {"upstreams": []any{up2(map[string]any{"gateway_id": ""})}},
		"control id":        {"upstreams": []any{up2(map[string]any{"gateway_id": "gw\n2"})}},
		"proxy over http":   {"upstreams": []any{up2(map[string]any{"gateway_url": "http://gw2.example", "gateway_proxy": "127.0.0.1:9"})}},
		"weight 0 explicit": {"upstreams": []any{up2(map[string]any{"weight": -1})}},
		"weight too big":    {"upstreams": []any{up2(map[string]any{"weight": 101})}},
		"bad mode":          {"upstreams": []any{up2(map[string]any{"mode": "ROOT"})}},
		"too many":          {"max_upstreams": 1, "upstreams": []any{up2(nil)}},
		"main weight":       {"main_weight": 0},
		"help value":        {"help_dev_orchestrators": "yes"},
	}
	for name, extra := range cases {
		b, _ := upCfg(t, extra)
		if _, err := ParseConfig(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The owner's opt-in allows a listed Dev-Orchestrator.
	b, _ := upCfg(t, map[string]any{"help_dev_orchestrators": "ask", "upstreams": []any{up2(map[string]any{"kind": "dev-orchestrator"})}})
	if _, err := ParseConfig(b); err != nil {
		t.Fatal(err)
	}
}

func TestExecKeys(t *testing.T) {
	if k, ok := execKey(MainUpstream, "job-1"); !ok || k != "job-1" {
		t.Fatal(k)
	}
	k, ok := execKey("gw2", "job-1")
	if !ok || k != "gw2\x1fjob-1" {
		t.Fatalf("%q", k)
	}
	if u, id := splitExecKey(k); u != "gw2" || id != "job-1" {
		t.Fatal(u, id)
	}
	if u, id := splitExecKey("job-1"); u != MainUpstream || id != "job-1" {
		t.Fatal(u, id)
	}
	for _, bad := range []string{"", "a\x1fb", "a\nb", "a\x7f", strings.Repeat("x", 257)} {
		if _, ok := execKey("gw2", bad); ok {
			t.Errorf("%q accepted", bad)
		}
		if _, ok := execKey(MainUpstream, bad); ok {
			t.Errorf("main %q accepted", bad)
		}
	}
}

func TestUpstreamConfigDerived(t *testing.T) {
	b, dir := upCfg(t, map[string]any{"upstreams": []any{up2(map[string]any{"mode": "PRIVATE"})}, "sandbox_socket": "/run/x.sock",
		"status_listen": "127.0.0.1:8081"})
	c, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	d := upstreamConfig(c, c.Upstreams[0], "/w")
	if d.GatewayID != "gw-2" || d.Mode != "PRIVATE" || d.IdentityKeyFile != filepath.Join(dir, "k")+".gw2" ||
		d.WorkspaceRoot != filepath.Join("/w.upstreams", "gw2") || d.SandboxSocket != "" || d.StatusListen != "" ||
		d.Discovery != "off" || d.Upstreams != nil || d.EnrollTokenValue != "" {
		t.Fatalf("%+v", d)
	}
	f := false
	c.SeparateNodeKeys = &f
	if d := upstreamConfig(c, c.Upstreams[0], "/w"); d.IdentityKeyFile != c.IdentityKeyFile {
		t.Fatal("shared key expected")
	}
}

// TestExecutorKeepsUpstreamsApart: the same gateway job id from two upstreams is two jobs; cancelling one leaves the
// other running, and events reach only the session of the upstream that sent the job.
func TestExecutorKeepsUpstreamsApart(t *testing.T) {
	cfg := Defaults()
	cfg.MaxConcurrentJobs = 2
	cfg.UpstreamMode = UpstreamParallel // main-first would (rightly) keep gw2 waiting while main runs
	var mainEv, gw2Ev []string
	e := NewExecutor(cfg, nil, func(id string, _ map[string]any) { mainEv = append(mainEv, id) }, MainUpstream, "gw2")
	e.RegisterEmit("gw2", func(id string, _ map[string]any) { gw2Ev = append(gw2Ev, id) })
	k2, _ := execKey("gw2", "j")
	if e.AdmitFrom(MainUpstream, "j") != "" || e.AdmitFrom("gw2", k2) != "" {
		t.Fatal("admit")
	}
	e.Cancel("j") // the main gateway cancels its own "j"
	if e.stopCode("j") != "cancelled" || e.stopCode(k2) != "" {
		t.Fatal("cancel crossed upstreams")
	}
	e.send(k2, map[string]any{"type": "scheduled"})
	e.send("j", map[string]any{"type": "scheduled"})
	e.send("gw9\x1fj", map[string]any{"type": "scheduled"}) // no session: dropped, never sent to main
	if strings.Join(mainEv, ",") != "j" || strings.Join(gw2Ev, ",") != "j" {
		t.Fatal(mainEv, gw2Ev)
	}
	e.Release("j")
	e.Release(k2)
	if e.ActiveJobs() != 0 || e.Sched.Running() != 0 {
		t.Fatal("slots leaked")
	}
}

// setupTwo builds a node with a main mock gateway and one extra upstream mock gateway.
func setupTwo(t *testing.T, extra map[string]any) (*MockGateway, *MockGateway, *MockOllama, *Node, *Node) {
	t.Helper()
	gw1, gw2 := NewMockGateway(), NewMockGateway()
	gw2.ID, gw2.GatewayIDRep = "gw-2", "gw-2"
	ol := NewMockOllama(map[string]string{"llama3.2:1b": d1})
	t.Cleanup(func() { gw1.Close(); gw2.Close(); ol.Close() })
	m := map[string]any{"node_name": "t", "gateway_url": gw1.URL, "gateway_id": "gw-1",
		"gateway_public_key_hex": hexStr(gw1.Pub), "identity_key_file": filepath.Join(t.TempDir(), "k"), "ollama_url": ol.URL,
		"status_listen": "", "hardware": map[string]any{"cpu_cores": 4, "ram_gb": 16}, "max_cpu_util_pct": 100,
		"max_ram_util_pct": 100, "workspace_root": t.TempDir(), "max_concurrent_jobs": 2,
		"upstreams": []any{map[string]any{"name": "gw2", "gateway_url": gw2.URL, "gateway_id": "gw-2", "gateway_public_key_hex": hexStr(gw2.Pub)}}}
	for k, v := range extra {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	cfg, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewNode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Shutdown)
	if len(n.Sessions()) != 1 {
		t.Fatal("no extra session")
	}
	return gw1, gw2, ol, n, n.Sessions()[0]
}

func TestTwoUpstreamsInference(t *testing.T) {
	gw1, gw2, ol, n, s := setupTwo(t, map[string]any{"upstream_mode": "parallel"})
	cycle(t, n)
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	// Separate node keys by default: the two gateways see two different peers.
	if n.Ident.PeerID == s.Ident.PeerID {
		t.Fatal("same node key on both upstreams")
	}
	if _, err := os.Stat(n.Cfg.IdentityKeyFile + ".gw2"); err != nil {
		t.Fatal(err)
	}
	if !gw1.AuthOK || !gw2.AuthOK {
		t.Fatal("both upstreams must sign in")
	}
	ol.setLoaded("llama3.2:1b")
	// The same job id from both gateways: two separate jobs, each answered only to its own gateway.
	for _, g := range []*MockGateway{gw1, gw2} {
		g.Send(cmd("r1", "run_inference", map[string]any{"job_id": "j1", "model_digest": d1, "prompt": "hi " + g.ID,
			"options": map[string]any{"max_tokens": 8}}), EnvOpts{})
	}
	cycle(t, n)
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return completed(gw1.EventsFor("j1")) && completed(gw2.EventsFor("j1")) })
	for _, g := range []*MockGateway{gw1, gw2} {
		if r := g.Result("r1"); r["ok"] != true {
			t.Fatalf("%s: %v", g.ID, r)
		}
		n := 0
		for _, e := range g.EventsFor("j1") {
			if e["type"] == "completed" {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%s got %d completed events (a job's events leaked to the other gateway?)", g.ID, n)
		}
	}
	// The extra session's heartbeat carries the scheduler fields for its own upstream.
	gw2.mu.Lock()
	hb := gw2.Heartbeats[len(gw2.Heartbeats)-1]
	gw2.mu.Unlock()
	st := sub(hb, "status")
	if _, ok := st["standby"]; !ok {
		t.Fatalf("no standby field: %v", st)
	}
	if _, ok := st["available_slots"]; !ok {
		t.Fatalf("no available_slots: %v", st)
	}
}

// TestMainFirstStandbyWaitsForMain: in main-first mode a standby job sent while main is busy is queued, and runs
// once the main job is done (main_idle_s 0 here, so it need not wait longer).
func TestMainFirstStandbyWaitsForMain(t *testing.T) {
	gw1, gw2, ol, n, s := setupTwo(t, map[string]any{"main_idle_s": 0, "max_concurrent_jobs": 1})
	cycle(t, n)
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	ol.setLoaded("llama3.2:1b")
	// Hold the main job's slot directly, as a long main job would.
	if n.Exec.AdmitFrom(MainUpstream, "held") != "" {
		t.Fatal("admit main")
	}
	gw2.Send(cmd("r1", "run_inference", map[string]any{"job_id": "j2", "model_digest": d1, "prompt": "x",
		"options": map[string]any{"max_tokens": 8}}), EnvOpts{})
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return gw2.Result("r1") != nil })
	if r := gw2.Result("r1"); r["ok"] != true {
		t.Fatal(r)
	}
	if ev := gw2.EventsFor("j2"); len(ev) != 1 || ev[0]["type"] != "queued" {
		t.Fatalf("standby job should wait: %v", ev)
	}
	// A standby model load is refused while main is busy.
	gw2.Send(cmd("r2", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:1b", "digest": d1}}), EnvOpts{})
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return gw2.Result("r2") != nil })
	if r := gw2.Result("r2"); r["ok"] != false || errCode(r) != "resource_exhausted" {
		t.Fatal(r)
	}
	n.Exec.Release("held")
	waitFor(t, func() bool { return completed(gw2.EventsFor("j2")) })
	if len(gw1.EventsFor("j2")) != 0 {
		t.Fatal("standby job's events reached the main gateway")
	}
}

func TestUpstreamRefusesControlCharJobID(t *testing.T) {
	_, gw2, ol, _, s := setupTwo(t, nil)
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	ol.setLoaded("llama3.2:1b")
	gw2.Send(cmd("r1", "run_inference", map[string]any{"job_id": "a\x1fb", "model_digest": d1, "prompt": "x"}), EnvOpts{})
	if err := s.Cycle(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return gw2.Result("r1") != nil })
	if r := gw2.Result("r1"); r["ok"] != false || errCode(r) != "invalid_argument" {
		t.Fatal(r)
	}
}

// TestRunServesEveryUpstream: Run starts one loop per upstream; Shutdown stops them all and Run returns.
func TestRunServesEveryUpstream(t *testing.T) {
	gw1, gw2, _, n, _ := setupTwo(t, map[string]any{"heartbeat_interval_s": 0.2})
	done := make(chan int, 1)
	go func() { done <- n.Run(false) }()
	waitFor(t, func() bool {
		gw1.mu.Lock()
		a := len(gw1.Heartbeats)
		gw1.mu.Unlock()
		gw2.mu.Lock()
		b := len(gw2.Heartbeats)
		gw2.mu.Unlock()
		return a > 0 && b > 0
	})
	n.Shutdown()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after Shutdown")
	}
}

// TestUpstreamCopiesOutsideMainRoot: the main gateway's workspace ids cannot reach an extra upstream's copies, and
// the main session's prune never sees them.
func TestUpstreamCopiesOutsideMainRoot(t *testing.T) {
	_, _, _, n, s := setupTwo(t, nil)
	mainRoot, _ := filepath.Abs(n.Cfg.WorkspaceRoot)
	subRoot, _ := filepath.Abs(s.Cfg.WorkspaceRoot)
	rel, err := filepath.Rel(mainRoot, subRoot)
	if err != nil || !strings.HasPrefix(rel, "..") {
		t.Fatalf("extra upstream root %s is inside the main root %s", subRoot, mainRoot)
	}
	if filepath.Base(filepath.Dir(subRoot)) != filepath.Base(mainRoot)+".upstreams" {
		t.Fatal(subRoot)
	}
}

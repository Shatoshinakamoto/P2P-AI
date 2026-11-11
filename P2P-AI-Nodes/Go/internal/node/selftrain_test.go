package node

// selftrain_test.go — tests of the idle-time self-training block (ADR-023 slice S2a): config ranges and defaults,
// time windows incl. midnight wrap, every blocking condition of the idle detector, the settling period, the daily
// budget roll-over, the Linux power-supply reading, the capabilities summary, the heartbeat fields and the refusal gate.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const stBase = `{"node_name":"n","gateway_url":"http://x","gateway_id":"g","gateway_public_key_hex":"` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `"`

func TestSelfTrainingConfigDefaultsOff(t *testing.T) {
	c, err := ParseConfig([]byte(stBase + `}`))
	if err != nil {
		t.Fatal(err)
	}
	s := c.SelfTraining
	if s.Enabled || len(s.Kinds) != 1 || s.Kinds[0] != "eval" || s.IdleAfterS != 600 || s.MaxMinutesPerDay != 180 || s.MaxDiskGB != 20 ||
		s.MaxGPUUtilPct != 10 || !s.RequireNoUserInput || !s.NeverOnBattery || s.PreemptS != 10 || len(s.Windows) != 0 {
		t.Fatalf("defaults: %+v", s)
	}
	// Enabling with only the switch keeps every default cap.
	c, err = ParseConfig([]byte(stBase + `,"self_training":{"enabled":true}}`))
	if err != nil || !c.SelfTraining.Enabled || c.SelfTraining.IdleAfterS != 600 || c.SelfTraining.Kinds[0] != "eval" {
		t.Fatalf("enabled with defaults: %+v %v", c.SelfTraining, err)
	}
}

func TestSelfTrainingConfigRanges(t *testing.T) {
	good := []string{
		`{"enabled":true,"kinds":["eval","train"],"idle_after_s":60,"windows":["22:00-07:00","12:30-13:00"],"max_minutes_per_day":1440,"max_disk_gb":0,"max_gpu_util_pct":100,"preempt_s":120}`,
		`{"enabled":false,"kinds":[]}`, // disabled may list nothing
		`{"enabled":true,"never_on_battery":false,"require_no_user_input":false}`,
	}
	for _, g := range good {
		if _, err := ParseConfig([]byte(stBase + `,"self_training":` + g + `}`)); err != nil {
			t.Errorf("good block refused: %s: %v", g, err)
		}
	}
	bad := []string{
		`{"enabled":true,"kinds":[]}`, `{"kinds":["eval","eval"]}`, `{"kinds":["lora"]}`, `{"kinds":"eval"}`,
		`{"idle_after_s":59}`, `{"idle_after_s":86401}`, `{"idle_after_s":"600"}`,
		`{"windows":["22:00"]}`, `{"windows":["22:00-22:00"]}`, `{"windows":["24:00-01:00"]}`, `{"windows":["9:00-10:00"]}`, `{"windows":["09:60-10:00"]}`,
		`{"windows":["01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00","01:00-02:00"]}`,
		`{"max_minutes_per_day":0}`, `{"max_minutes_per_day":1441}`, `{"max_disk_gb":-1}`, `{"max_disk_gb":1e9}`,
		`{"max_gpu_util_pct":101}`, `{"max_gpu_util_pct":-0.1}`, `{"preempt_s":0}`, `{"preempt_s":121}`, `{"enabled":"yes"}`,
	}
	for _, b := range bad {
		if _, err := ParseConfig([]byte(stBase + `,"self_training":` + b + `}`)); err == nil {
			t.Errorf("bad block accepted: %s", b)
		}
	}
}

func TestInWindowsWrapsMidnight(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 11, h, m, 0, 0, time.Local) }
	w := []string{"22:00-07:00"}
	for _, tc := range []struct {
		h, m int
		in   bool
	}{{22, 0, true}, {23, 59, true}, {0, 0, true}, {6, 59, true}, {7, 0, false}, {12, 0, false}, {21, 59, false}} {
		if got := inWindows(w, at(tc.h, tc.m)); got != tc.in {
			t.Errorf("%02d:%02d in 22:00-07:00 = %v, want %v", tc.h, tc.m, got, tc.in)
		}
	}
	if !inWindows(nil, at(3, 0)) || inWindows([]string{"09:00-10:00"}, at(10, 0)) || !inWindows([]string{"09:00-10:00"}, at(9, 0)) {
		t.Error("plain window edges")
	}
}

func idleCfg() Config {
	c := Defaults()
	c.MaxCPUUtilPct, c.MaxRAMUtilPct, c.MaxTempC = 95, 95, 85
	c.SelfTraining.Enabled = true
	return c
}

func quietProbe() IdleProbe {
	return IdleProbe{GPUKnown: true, OnBattery: TriNo, UserInputAge: 10000, UserInputOK: true, Now: time.Date(2026, 11, 11, 3, 0, 0, 0, time.Local)}
}

func TestIdleBlockersEachCondition(t *testing.T) {
	c := idleCfg()
	if b := IdleBlockers(c, quietProbe()); len(b) != 0 {
		t.Fatalf("quiet probe blocked: %v", b)
	}
	cases := map[string]func(*Config, *IdleProbe){
		"disabled":                 func(c *Config, p *IdleProbe) { c.SelfTraining.Enabled = false },
		"active_jobs":              func(c *Config, p *IdleProbe) { p.ActiveJobs = 1 },
		"sandbox_busy":             func(c *Config, p *IdleProbe) { p.SandboxBusy = true },
		"auto_load":                func(c *Config, p *IdleProbe) { p.AutoLoadBusy = true },
		"cpu_util":                 func(c *Config, p *IdleProbe) { p.CPUUtilPct = 95 },
		"ram_util":                 func(c *Config, p *IdleProbe) { p.RAMUtilPct = 96 },
		"gpu_util":                 func(c *Config, p *IdleProbe) { p.GPUUtilPct = 11 },
		"gpu_unknown_model_loaded": func(c *Config, p *IdleProbe) { p.GPUKnown, p.LoadedModels = false, 1 },
		"temperature":              func(c *Config, p *IdleProbe) { p.TempC = 85 },
		"outside_windows":          func(c *Config, p *IdleProbe) { c.SelfTraining.Windows = []string{"09:00-17:00"} },
		"on_battery":               func(c *Config, p *IdleProbe) { p.OnBattery = TriYes },
		"battery_unknown":          func(c *Config, p *IdleProbe) { p.OnBattery = TriUnknown },
		"user_input":               func(c *Config, p *IdleProbe) { p.UserInputAge = 30 },
		"minutes_budget":           func(c *Config, p *IdleProbe) { p.MinutesUsed = 180 },
		"disk_budget":              func(c *Config, p *IdleProbe) { p.DiskUsedGB = 20 },
	}
	for want, mut := range cases {
		cc, p := idleCfg(), quietProbe()
		mut(&cc, &p)
		b := IdleBlockers(cc, p)
		if len(b) != 1 || b[0] != want {
			t.Errorf("%s: got %v", want, b)
		}
	}
	// Opt-outs of the fail-closed rules.
	cc, p := idleCfg(), quietProbe()
	cc.SelfTraining.NeverOnBattery, p.OnBattery = false, TriUnknown
	cc.SelfTraining.RequireNoUserInput, p.UserInputAge = false, 1
	cc.SelfTraining.AllowGPUWithLoadedModels, p.GPUKnown, p.LoadedModels = true, false, 2
	cc.MaxRAMUtilPct, p.RAMUtilPct = 100, 99
	if b := IdleBlockers(cc, p); len(b) != 0 {
		t.Errorf("opt-outs: %v", b)
	}
	// A host that cannot report user input is not blocked by that rule.
	cc, p = idleCfg(), quietProbe()
	p.UserInputOK, p.UserInputAge = false, 0
	if b := IdleBlockers(cc, p); len(b) != 0 {
		t.Errorf("unknown input age blocked: %v", b)
	}
	// Disk budget 0 means no idle-work files at all.
	cc, p = idleCfg(), quietProbe()
	cc.SelfTraining.MaxDiskGB, p.DiskUsedGB = 0, 0.001
	if b := IdleBlockers(cc, p); len(b) != 1 || b[0] != "disk_budget" {
		t.Errorf("disk budget 0: %v", b)
	}
}

func TestIdleTrackerSettlesAndRollsTheDay(t *testing.T) {
	c := idleCfg()
	c.SelfTraining.IdleAfterS = 600
	tr := &idleTracker{}
	p := quietProbe()
	t0 := p.Now
	if ready, b := tr.observe(c, p); ready || len(b) != 1 || b[0] != "settling" {
		t.Fatalf("first quiet observation must settle: %v %v", ready, b)
	}
	p.Now = t0.Add(599 * time.Second)
	if ready, _ := tr.observe(c, p); ready {
		t.Fatal("ready before idle_after_s")
	}
	p.Now = t0.Add(600 * time.Second)
	if ready, b := tr.observe(c, p); !ready || len(b) != 0 {
		t.Fatalf("ready at idle_after_s: %v %v", ready, b)
	}
	// One job resets the clock.
	p.Now, p.ActiveJobs = t0.Add(601*time.Second), 1
	if ready, b := tr.observe(c, p); ready || b[0] != "active_jobs" {
		t.Fatalf("job must block: %v %v", ready, b)
	}
	p.Now, p.ActiveJobs = t0.Add(602*time.Second), 0
	if ready, _ := tr.observe(c, p); ready {
		t.Fatal("must settle again after a job")
	}
	// Daily budget: spent minutes block until the local date changes.
	tr.spend(p.Now, 180*time.Minute)
	p.Now = t0.Add(2000 * time.Second)
	if _, b := tr.observe(c, p); len(b) != 1 || b[0] != "minutes_budget" {
		t.Fatalf("budget: %v", b)
	}
	p.Now = t0.Add(24 * time.Hour)
	if _, b := tr.observe(c, p); len(b) != 1 || b[0] != "settling" {
		t.Fatalf("new day must reset the budget: %v", b)
	}
	if _, _, m := tr.snapshot(); m != 0 {
		t.Fatalf("minutes after roll-over: %v", m)
	}
}

func TestLinuxOnBatteryFixtures(t *testing.T) {
	write := func(root string, files map[string]string) {
		for p, v := range files {
			full := filepath.Join(root, p)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(v+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		files map[string]string
		want  Tri
	}{
		"desktop no battery": {map[string]string{"AC/type": "Mains", "AC/online": "1"}, TriNo},
		"empty dir":          {map[string]string{}, TriNo},
		"laptop plugged":     {map[string]string{"AC/type": "Mains", "AC/online": "1", "BAT0/type": "Battery", "BAT0/status": "Charging"}, TriNo},
		"laptop unplugged":   {map[string]string{"AC/type": "Mains", "AC/online": "0", "BAT0/type": "Battery", "BAT0/status": "Discharging"}, TriYes},
		"battery full":       {map[string]string{"BAT0/type": "Battery", "BAT0/status": "Full"}, TriNo},
	} {
		root := t.TempDir()
		write(root, tc.files)
		if got := linuxOnBattery(root); got != tc.want {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
	if linuxOnBattery(filepath.Join(t.TempDir(), "missing")) != TriUnknown {
		t.Error("unreadable directory must be unknown")
	}
}

func TestSelfTrainingCapabilitiesHeartbeatAndRefusal(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	caps := n.Capabilities()
	if st, _ := caps["self_training"].(map[string]any); st == nil || st["enabled"] != false || st["kinds"] != nil {
		t.Fatalf("disabled node must report only enabled=false: %v", caps["self_training"])
	}
	if _, ok := sub(gw.Heartbeats[len(gw.Heartbeats)-1], "status")["idle_ready"]; ok {
		t.Fatal("disabled node must not report idle_ready")
	}
	// Refusal gate: eval_job and train_job are refused before any handler while disabled; other commands are untouched.
	gw.Send(cmd("st1", "eval_job", map[string]any{"job_id": "e1"}), EnvOpts{})
	gw.Send(cmd("st2", "train_job", map[string]any{"job_id": "t1"}), EnvOpts{})
	cycle(t, n)
	for _, id := range []string{"st1", "st2"} {
		r := gw.Result(id)
		if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "self_training_disabled" {
			t.Fatalf("%s must be refused while disabled: %v", id, r)
		}
	}
	// Opted in for eval only: train_job still refused; eval_job passes the gate (and, with no worker yet, ends as unknown_op).
	n.Cfg.SelfTraining.Enabled = true
	gw.Send(cmd("st3", "train_job", map[string]any{"job_id": "t2"}), EnvOpts{})
	gw.Send(cmd("st4", "eval_job", map[string]any{"job_id": "e2"}), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("st3"); errMsg(r) != "self_training_disabled" {
		t.Fatalf("train_job must be refused when only eval is listed: %v", r)
	}
	if r := gw.Result("st4"); r["ok"] != false || errMsg(r) == "self_training_disabled" {
		t.Fatalf("eval_job must pass the gate: %v", r)
	}
	caps = n.Capabilities()
	st, _ := caps["self_training"].(map[string]any)
	if st["enabled"] != true || len(st["kinds"].([]string)) != 1 || st["preempt_s"] != 10 || st["max_minutes_per_day"] != 180 {
		t.Fatalf("enabled summary: %v", st)
	}
	hb := sub(gw.Heartbeats[len(gw.Heartbeats)-1], "status")
	if _, ok := hb["idle_ready"]; !ok {
		t.Fatal("enabled node must report idle_ready")
	}
	if hb["idle_ready"] != false {
		t.Fatal("a node that just enabled the feature cannot be ready yet (settling)")
	}
	blocked, _ := hb["idle_blocked_by"].([]any) // the heartbeat body went through JSON
	if len(blocked) == 0 {
		t.Fatalf("idle_blocked_by must name a reason: %v", hb)
	}
	for _, b := range blocked {
		if s, _ := b.(string); s == "" || strings.ContainsAny(s, " \n") {
			t.Fatalf("reasons are fixed tokens: %q", b)
		}
	}
	status := n.Status()["self_training"].(map[string]any)
	if status["enabled"] != true || status["idle_ready"] != false {
		t.Fatalf("status view: %v", status)
	}
}

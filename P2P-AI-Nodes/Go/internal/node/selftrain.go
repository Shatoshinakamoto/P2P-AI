package node

// selftrain.go — node side of idle-time self-training, slice S2a (docs/features/network-self-training.md, ADR-023):
// the `self_training` config block, the idle detector and the refusal gate for idle-work commands.
//
// Inputs: the operator's node.json block, the node's own resource readings (jobs in flight, CPU, RAM, GPU, temperature,
// power source, user input age) and the clock. Outputs: `idle_ready` and `idle_blocked_by` in the heartbeat status and
// on the loopback status server, a `self_training` summary in the capabilities message, and a refusal for `eval_job`
// and `train_job` commands the operator did not opt in to. Nothing here runs any idle work yet: the workers arrive
// with later slices; this slice only makes a node able to say, truthfully and under its own caps, when it is idle.
//
// Security: opt-in, off by default, fails closed (NIST SP 800-53 AC-6, CM-7; CWE-636). Every reading is the node's own,
// never the gateway's (ADR-006, NODE-SPEC section 4). Ranges are validated at start-up so a typo cannot lift a cap
// (CWE-1287, CWE-770). Unknown power state counts as on battery. No new dependency: standard library only.

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SelfTrainingConfig is the `self_training` block of node.json (NODE-SPEC section 10). Defaults are the limits.
type SelfTrainingConfig struct {
	// Enabled (default false) is the operator's opt-in. With false the node never reports idle_ready and refuses
	// every eval_job and train_job before any handler.
	Enabled bool `json:"enabled"`
	// Kinds lists the idle job kinds the node accepts: "eval" (scorecard, canaries) and "train" (adapters, later).
	// Default ["eval"]; an empty list with enabled=true is a config error (nothing could ever run).
	Kinds []string `json:"kinds"`
	// IdleAfterS is how long every idle condition must hold before idle_ready turns true (60..86400, default 600).
	IdleAfterS int `json:"idle_after_s"`
	// Windows are local-time ranges "HH:MM-HH:MM" (at most 8; a range may wrap midnight). Empty = always.
	Windows []string `json:"windows"`
	// MaxMinutesPerDay bounds idle work per local day (1..1440, default 180).
	MaxMinutesPerDay int `json:"max_minutes_per_day"`
	// MaxDiskGB bounds datasets, checkpoints and adapters on disk (0..MaxModelDiskGB, default 20; 0 = none).
	MaxDiskGB float64 `json:"max_disk_gb"`
	// MaxGPUUtilPct is the GPU utilisation above which the node is not idle (0..100, default 10).
	MaxGPUUtilPct float64 `json:"max_gpu_util_pct"`
	// AllowGPUWithLoadedModels (default false): when the GPU reports no utilisation figure, idle work is allowed
	// only while Ollama has no model loaded, unless this is true.
	AllowGPUWithLoadedModels bool `json:"allow_gpu_with_loaded_models"`
	// RequireNoUserInput (default true): on hosts that report it (Windows), a person using the machine within
	// idle_after_s blocks idle work. Hosts that cannot report it are not blocked by this rule.
	RequireNoUserInput bool `json:"require_no_user_input"`
	// NeverOnBattery (default true): a machine on battery, or whose power source is unknown, is never idle.
	NeverOnBattery bool `json:"never_on_battery"`
	// PreemptS is how long an idle job may take to stop when real work arrives (1..120, default 10).
	PreemptS int `json:"preempt_s"`
}

// defaultSelfTraining is the block with every default applied; Enabled stays false.
func defaultSelfTraining() SelfTrainingConfig {
	return SelfTrainingConfig{Kinds: []string{"eval"}, IdleAfterS: 600, MaxMinutesPerDay: 180, MaxDiskGB: 20, MaxGPUUtilPct: 10,
		RequireNoUserInput: true, NeverOnBattery: true, PreemptS: 10}
}

var selfTrainingKinds = map[string]bool{"eval": true, "train": true}

// validateSelfTraining checks the block whether or not it is enabled, so turning it on later never meets a surprise.
// SECURITY: every range is closed at both ends; a value outside it is a config error (exit 2), never clamped, so a
// typo cannot disable a cap silently (CWE-1287, CWE-770).
func validateSelfTraining(s SelfTrainingConfig) error {
	seen := map[string]bool{}
	for _, k := range s.Kinds {
		if !selfTrainingKinds[k] || seen[k] {
			return cfgErr("self_training.kinds: unknown or repeated kind %q (eval, train)", k)
		}
		seen[k] = true
	}
	if s.Enabled && len(s.Kinds) == 0 {
		return cfgErr("self_training.kinds must list eval or train when enabled")
	}
	if s.IdleAfterS < 60 || s.IdleAfterS > 86400 {
		return cfgErr("self_training.idle_after_s must be a whole number from 60 to 86400")
	}
	if len(s.Windows) > 8 {
		return cfgErr("self_training.windows: at most 8 ranges")
	}
	for _, w := range s.Windows {
		if _, _, err := parseWindow(w); err != nil {
			return cfgErr("self_training.windows: %v", err)
		}
	}
	if s.MaxMinutesPerDay < 1 || s.MaxMinutesPerDay > 1440 {
		return cfgErr("self_training.max_minutes_per_day must be a whole number from 1 to 1440")
	}
	if !(s.MaxDiskGB >= 0 && s.MaxDiskGB <= MaxModelDiskGB) {
		return cfgErr("self_training.max_disk_gb must be a number from 0 to %d", MaxModelDiskGB)
	}
	if !(s.MaxGPUUtilPct >= 0 && s.MaxGPUUtilPct <= 100) {
		return cfgErr("self_training.max_gpu_util_pct must be a number from 0 to 100")
	}
	if s.PreemptS < 1 || s.PreemptS > 120 {
		return cfgErr("self_training.preempt_s must be a whole number from 1 to 120")
	}
	return nil
}

// parseWindow turns "HH:MM-HH:MM" into minutes after local midnight. start == end is refused (an empty or a
// whole-day range is ambiguous; an empty list already means "always").
// SECURITY: each part is exactly two ASCII digits. strconv.Atoi alone also takes a sign, so "+1:00" would silently
// become 01:00 (CWE-20; shared vectors self_training.config).
func parseWindow(w string) (start, end int, err error) {
	parts := strings.Split(w, "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("%q is not HH:MM-HH:MM", w)
	}
	digits := func(s string) bool {
		return len(s) == 2 && s[0] >= '0' && s[0] <= '9' && s[1] >= '0' && s[1] <= '9'
	}
	hm := func(s string) (int, error) {
		f := strings.Split(s, ":")
		if len(f) != 2 || !digits(f[0]) || !digits(f[1]) {
			return 0, fmt.Errorf("%q is not HH:MM", s)
		}
		h, err1 := strconv.Atoi(f[0])
		m, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
			return 0, fmt.Errorf("%q is not HH:MM", s)
		}
		return h*60 + m, nil
	}
	if start, err = hm(parts[0]); err != nil {
		return 0, 0, err
	}
	if end, err = hm(parts[1]); err != nil {
		return 0, 0, err
	}
	if start == end {
		return 0, 0, fmt.Errorf("%q has the same start and end", w)
	}
	return start, end, nil
}

// inWindows reports whether the local time of now falls inside any configured range. A range whose end is before its
// start wraps midnight ("22:00-07:00"). An empty list means always.
func inWindows(windows []string, now time.Time) bool {
	if len(windows) == 0 {
		return true
	}
	m := now.Hour()*60 + now.Minute()
	for _, w := range windows {
		s, e, err := parseWindow(w)
		if err != nil {
			continue // validated at start-up; never reached
		}
		if (s < e && m >= s && m < e) || (s > e && (m >= s || m < e)) {
			return true
		}
	}
	return false
}

// Tri is a three-valued reading for facts the host may not be able to report.
type Tri int8

const (
	TriUnknown Tri = iota
	TriYes
	TriNo
)

// IdleProbe is one set of readings the idle detector judges. Every value is the node's own measurement.
type IdleProbe struct {
	ActiveJobs   int
	SandboxBusy  bool
	AutoLoadBusy bool
	IdleWorkBusy bool // an idle job (eval_job) is running right now: its own load must not look like idleness
	CPUUtilPct   float64
	RAMUtilPct   float64 // 0 when unknown
	GPUUtilPct   float64
	GPUKnown     bool // false when no GPU figure is available (CPU node, or the vendor tool is missing)
	LoadedModels int
	TempC        float64 // 0 when unknown
	OnBattery    Tri
	UserInputAge float64 // seconds since the last keyboard or mouse input
	UserInputOK  bool    // false when the host cannot report user input
	MinutesUsed  float64 // idle work already spent today
	DiskUsedGB   float64 // idle-work files on disk
	Now          time.Time
}

// IdleBlockers lists why the node is not idle under cfg; an empty list means every idle condition holds right now.
// Reasons are fixed tokens (shown to the operator; never free text from outside, CWE-117).
func IdleBlockers(cfg Config, p IdleProbe) []string {
	s := cfg.SelfTraining
	var out []string
	add := func(r string) { out = append(out, r) }
	if !s.Enabled {
		add("disabled")
	}
	if p.ActiveJobs > 0 {
		add("active_jobs")
	}
	if p.SandboxBusy {
		add("sandbox_busy")
	}
	if p.AutoLoadBusy {
		add("auto_load")
	}
	if p.IdleWorkBusy {
		// One idle job at a time; it also restarts the settling period, which spaces idle jobs by idle_after_s.
		add("idle_work")
	}
	if p.CPUUtilPct >= cfg.MaxCPUUtilPct {
		add("cpu_util")
	}
	// 100 turns the RAM check off, as for the admission policy (NODE-SPEC section 4).
	if cfg.MaxRAMUtilPct < 100 && p.RAMUtilPct >= cfg.MaxRAMUtilPct {
		add("ram_util")
	}
	if p.GPUKnown {
		if p.GPUUtilPct > s.MaxGPUUtilPct {
			add("gpu_util")
		}
	} else if p.LoadedModels > 0 && !s.AllowGPUWithLoadedModels {
		add("gpu_unknown_model_loaded")
	}
	if p.TempC > 0 && cfg.MaxTempC > 0 && p.TempC >= cfg.MaxTempC {
		add("temperature")
	}
	if !inWindows(s.Windows, p.Now) {
		add("outside_windows")
	}
	if s.NeverOnBattery {
		switch p.OnBattery {
		case TriYes:
			add("on_battery")
		case TriUnknown:
			// SECURITY: fail closed; a laptop whose power source cannot be read is treated as unplugged.
			add("battery_unknown")
		}
	}
	if s.RequireNoUserInput && p.UserInputOK && p.UserInputAge < float64(s.IdleAfterS) {
		add("user_input")
	}
	if p.MinutesUsed >= float64(s.MaxMinutesPerDay) {
		add("minutes_budget")
	}
	if s.MaxDiskGB > 0 && p.DiskUsedGB >= s.MaxDiskGB || s.MaxDiskGB == 0 && p.DiskUsedGB > 0 {
		add("disk_budget")
	}
	return out
}

// idleTracker remembers since when every condition has held, and the minutes of idle work spent today.
type idleTracker struct {
	mu         sync.Mutex
	quietSince time.Time // zero while some condition blocks
	day        string    // local date of minutesUsed
	minutes    float64
	ready      bool
	blockers   []string
}

// observe judges one probe. ready is true when no condition blocks and that has been so for idle_after_s.
func (t *idleTracker) observe(cfg Config, p IdleProbe) (ready bool, blockers []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rollDay(p.Now)
	p.MinutesUsed = t.minutes
	blockers = IdleBlockers(cfg, p)
	if len(blockers) > 0 {
		t.quietSince = time.Time{}
		ready = false
	} else {
		if t.quietSince.IsZero() {
			t.quietSince = p.Now
		}
		ready = p.Now.Sub(t.quietSince) >= time.Duration(cfg.SelfTraining.IdleAfterS)*time.Second
		if !ready {
			blockers = []string{"settling"}
		}
	}
	t.ready, t.blockers = ready, blockers
	return ready, blockers
}

// spend records idle work done (for the daily budget); workers of later slices call it.
func (t *idleTracker) spend(now time.Time, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rollDay(now)
	t.minutes += d.Minutes()
}

func (t *idleTracker) rollDay(now time.Time) {
	if d := now.Format("2006-01-02"); d != t.day {
		t.day, t.minutes = d, 0
	}
}

// snapshot is the operator-facing state for Status() and the heartbeat.
func (t *idleTracker) snapshot() (ready bool, blockers []string, minutes float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ready, append([]string(nil), t.blockers...), t.minutes
}

// idleProbe gathers the node's own readings. GPU figures come from the vendor tools already used for admission.
func (n *Node) idleProbe(now time.Time) IdleProbe {
	u, t, _, gpus := n.liveGPUs()
	ramPct, _ := ramStatus(int64(n.HW.RAMGB * gb))
	onBat, age, ageOK := hostIdleReadings()
	p := IdleProbe{ActiveJobs: n.Exec.ActiveJobs(), SandboxBusy: n.sandboxBusy.Load(), AutoLoadBusy: n.autoLoadBusy.Load() || n.modelBusy.Load(),
		IdleWorkBusy: n.evalBusy.Load(), CPUUtilPct: cpuUtilPct(), RAMUtilPct: ramPct, GPUUtilPct: u, GPUKnown: len(gpus) > 0,
		LoadedModels: len(n.loaded()), TempC: t, OnBattery: onBat, UserInputAge: age, UserInputOK: ageOK, Now: now}
	if n.probeHook != nil {
		n.probeHook(&p) // tests only: replaces host readings (load average, power source) with fixed values
	}
	return p
}

// selfTrainingCaps is the capabilities summary: the gateway sends idle work only to a node that reports enabled=true
// and lists the kind (the same shape of promise as serve_public_network).
func (n *Node) selfTrainingCaps() map[string]any {
	s := n.Cfg.SelfTraining
	if !s.Enabled {
		return map[string]any{"enabled": false}
	}
	return map[string]any{"enabled": true, "kinds": append([]string{}, s.Kinds...), "windows": append([]string{}, s.Windows...),
		"max_minutes_per_day": s.MaxMinutesPerDay, "max_gpu_util_pct": s.MaxGPUUtilPct, "preempt_s": s.PreemptS}
}

// idleWorkKinds maps the idle-work command types to the kind the operator must have listed.
var idleWorkKinds = map[string]string{"eval_job": "eval", "train_job": "train"}

// idleWorkAllowed is the refusal gate for idle-work commands: false unless the operator enabled self_training and
// listed the command's kind. Called before any handler, like the public-network gate.
func (n *Node) idleWorkAllowed(typ string) (isIdleWork, allowed bool) {
	kind, ok := idleWorkKinds[typ]
	if !ok {
		return false, true
	}
	s := n.Cfg.SelfTraining
	if !s.Enabled {
		return true, false
	}
	for _, k := range s.Kinds {
		if k == kind {
			return true, true
		}
	}
	return true, false
}

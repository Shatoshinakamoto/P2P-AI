package node

// selftrain_vectors_test.go — the Go node against the shared cross-language cases of idle-time self-training
// (spec/vectors.json "self_training"; ADR-023 slice S2b). Every node language runs the same cases, so the opt-in
// block, the idle detector and the limits of the eval worker cannot drift apart between implementations.
//
// What is covered: the defaults, the config block (accepted and refused texts), time windows, every blocking
// condition and the order of the tokens, the settling period with the daily budget, eval_job body validation, the
// answer cap, why a running eval stops, and the probe interval. The Linux power-supply cases are in
// idle_other_test.go (linuxOnBattery exists only in non-Windows builds).
//
// Inputs: the vectors file only; no network, no host readings.
// SECURITY: these cases pin the fail-closed rules (unknown power source blocks, a value outside a range is refused,
// an invalid eval_job never becomes work): CWE-636, CWE-1287, CWE-770.

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
	"time"
)

// stProbeVec is the probe of a "blockers" case.
type stProbeVec struct {
	ActiveJobs     int     `json:"active_jobs"`
	SandboxBusy    bool    `json:"sandbox_busy"`
	AutoLoadBusy   bool    `json:"auto_load_busy"`
	IdleWorkBusy   bool    `json:"idle_work_busy"`
	CPUUtilPct     float64 `json:"cpu_util_pct"`
	RAMUtilPct     float64 `json:"ram_util_pct"`
	GPUUtilPct     float64 `json:"gpu_util_pct"`
	GPUKnown       bool    `json:"gpu_known"`
	LoadedModels   int     `json:"loaded_models"`
	TempC          float64 `json:"temp_c"`
	OnBattery      string  `json:"on_battery"`
	UserInputAgeS  float64 `json:"user_input_age_s"`
	UserInputKnown bool    `json:"user_input_known"`
	MinutesUsed    float64 `json:"minutes_used"`
	DiskUsedGB     float64 `json:"disk_used_gb"`
	Minute         int     `json:"minute"`
}

// stVectors mirrors spec/vectors.json "self_training".
type stVectors struct {
	Defaults SelfTrainingConfig `json:"defaults"`
	Config   []struct {
		Name string `json:"name"`
		JSON string `json:"json"`
		OK   bool   `json:"ok"`
	} `json:"config"`
	Windows []struct {
		Name    string   `json:"name"`
		Windows []string `json:"windows"`
		Minute  int      `json:"minute"`
		Expect  bool     `json:"expect"`
	} `json:"windows"`
	Blockers []struct {
		Name string `json:"name"`
		Node struct {
			CPU  float64 `json:"max_cpu_util_pct"`
			RAM  float64 `json:"max_ram_util_pct"`
			Temp float64 `json:"max_temp_c"`
		} `json:"node"`
		SelfTraining SelfTrainingConfig `json:"self_training"`
		Probe        stProbeVec         `json:"probe"`
		Expect       []string           `json:"expect"`
	} `json:"blockers"`
	Tracker []struct {
		Name         string             `json:"name"`
		Start        string             `json:"start"`
		SelfTraining SelfTrainingConfig `json:"self_training"`
		Steps        []struct {
			AtS         int      `json:"at_s"`
			ActiveJobs  int      `json:"active_jobs"`
			SpendMin    *float64 `json:"spend_min"`
			Ready       bool     `json:"ready"`
			BlockedBy   []string `json:"blocked_by"`
			MinutesUsed float64  `json:"minutes_used"`
		} `json:"steps"`
	} `json:"tracker"`
	EvalJob []struct {
		Name string         `json:"name"`
		Body map[string]any `json:"body"`
		OK   bool           `json:"ok"`
	} `json:"eval_job"`
	EvalLimits struct {
		MaxTasks       int     `json:"max_tasks"`
		MaxPromptBytes int     `json:"max_prompt_bytes"`
		MaxTokens      int     `json:"max_tokens"`
		MaxAnswerBytes int     `json:"max_answer_bytes"`
		TaskTimeoutS   float64 `json:"task_timeout_s"`
		PreemptPollMs  float64 `json:"preempt_poll_ms"`
	} `json:"eval_limits"`
	EvalAnswer []struct {
		Name   string `json:"name"`
		Text   string `json:"text"`
		Expect string `json:"expect"`
	} `json:"eval_answer"`
	EvalStop []struct {
		Name     string   `json:"name"`
		Blockers []string `json:"blockers"`
		Expect   string   `json:"expect"`
	} `json:"eval_stop"`
	EvalProbe []struct {
		PreemptS int     `json:"preempt_s"`
		EveryMs  float64 `json:"every_ms"`
	} `json:"eval_probe"`
	PowerSupply []struct {
		Name     string                        `json:"name"`
		Supplies *map[string]map[string]string `json:"supplies"`
		Expect   string                        `json:"expect"`
	} `json:"power_supply"`
}

// loadSTVectors reads the "self_training" section of the shared vectors.
func loadSTVectors(t *testing.T) stVectors {
	t.Helper()
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		ST stVectors `json:"self_training"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.ST.Config) == 0 || len(v.ST.Blockers) == 0 || len(v.ST.Tracker) == 0 || len(v.ST.EvalJob) == 0 ||
		len(v.ST.EvalAnswer) == 0 || len(v.ST.EvalStop) == 0 || len(v.ST.EvalProbe) == 0 || len(v.ST.Windows) == 0 || len(v.ST.PowerSupply) == 0 {
		t.Fatal("self_training vectors are missing a section")
	}
	return v.ST
}

// triOf maps the vectors' "yes" | "no" | "unknown" to the node's Tri.
func triOf(s string) Tri {
	switch s {
	case "yes":
		return TriYes
	case "no":
		return TriNo
	}
	return TriUnknown
}

// atMinute is a local time at the given minutes after midnight.
func atMinute(m int) time.Time { return time.Date(2026, 11, 11, m/60, m%60, 0, 0, time.Local) }

// sameTokens compares two token lists, treating nil and empty as the same.
func sameTokens(a, b []string) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func TestSelfTrainingVectorsDefaultsAndConfig(t *testing.T) {
	v := loadSTVectors(t)
	if d := defaultSelfTraining(); !reflect.DeepEqual(d.Kinds, v.Defaults.Kinds) || d.Enabled != v.Defaults.Enabled || d.IdleAfterS != v.Defaults.IdleAfterS ||
		len(d.Windows) != len(v.Defaults.Windows) || d.MaxMinutesPerDay != v.Defaults.MaxMinutesPerDay || d.MaxDiskGB != v.Defaults.MaxDiskGB ||
		d.MaxGPUUtilPct != v.Defaults.MaxGPUUtilPct || d.AllowGPUWithLoadedModels != v.Defaults.AllowGPUWithLoadedModels ||
		d.RequireNoUserInput != v.Defaults.RequireNoUserInput || d.NeverOnBattery != v.Defaults.NeverOnBattery || d.PreemptS != v.Defaults.PreemptS {
		t.Fatalf("defaults differ from the shared vectors: %+v vs %+v", d, v.Defaults)
	}
	for _, c := range v.Config {
		_, err := ParseConfig([]byte(stBase + `,"self_training":` + c.JSON + `}`))
		if (err == nil) != c.OK {
			t.Errorf("%s: ok=%v, got error %v", c.Name, c.OK, err)
		}
	}
}

func TestSelfTrainingVectorsWindows(t *testing.T) {
	for _, c := range loadSTVectors(t).Windows {
		if got := inWindows(c.Windows, atMinute(c.Minute)); got != c.Expect {
			t.Errorf("%s: got %v want %v", c.Name, got, c.Expect)
		}
	}
}

func TestSelfTrainingVectorsBlockers(t *testing.T) {
	for _, c := range loadSTVectors(t).Blockers {
		cfg := Defaults()
		cfg.MaxCPUUtilPct, cfg.MaxRAMUtilPct, cfg.MaxTempC, cfg.SelfTraining = c.Node.CPU, c.Node.RAM, c.Node.Temp, c.SelfTraining
		p := IdleProbe{ActiveJobs: c.Probe.ActiveJobs, SandboxBusy: c.Probe.SandboxBusy, AutoLoadBusy: c.Probe.AutoLoadBusy,
			IdleWorkBusy: c.Probe.IdleWorkBusy, CPUUtilPct: c.Probe.CPUUtilPct, RAMUtilPct: c.Probe.RAMUtilPct, GPUUtilPct: c.Probe.GPUUtilPct,
			GPUKnown: c.Probe.GPUKnown, LoadedModels: c.Probe.LoadedModels, TempC: c.Probe.TempC, OnBattery: triOf(c.Probe.OnBattery),
			UserInputAge: c.Probe.UserInputAgeS, UserInputOK: c.Probe.UserInputKnown, MinutesUsed: c.Probe.MinutesUsed,
			DiskUsedGB: c.Probe.DiskUsedGB, Now: atMinute(c.Probe.Minute)}
		if got := IdleBlockers(cfg, p); !sameTokens(got, c.Expect) {
			t.Errorf("%s: got %v want %v", c.Name, got, c.Expect)
		}
	}
}

func TestSelfTrainingVectorsTracker(t *testing.T) {
	for _, c := range loadSTVectors(t).Tracker {
		start, err := time.ParseInLocation("2006-01-02T15:04:05", c.Start, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		cfg := Defaults()
		cfg.MaxCPUUtilPct, cfg.MaxRAMUtilPct, cfg.MaxTempC, cfg.SelfTraining = 95, 95, 85, c.SelfTraining
		tr := &idleTracker{}
		for i, s := range c.Steps {
			now := start.Add(time.Duration(s.AtS) * time.Second)
			if s.SpendMin != nil {
				tr.spend(now, time.Duration(*s.SpendMin*float64(time.Minute)))
			}
			p := IdleProbe{ActiveJobs: s.ActiveJobs, GPUKnown: true, OnBattery: TriNo, UserInputAge: 10000, UserInputOK: true, Now: now}
			ready, blocked := tr.observe(cfg, p)
			if ready != s.Ready || !sameTokens(blocked, s.BlockedBy) {
				t.Errorf("%s step %d: got ready=%v %v, want ready=%v %v", c.Name, i, ready, blocked, s.Ready, s.BlockedBy)
			}
			if _, _, m := tr.snapshot(); math.Abs(m-s.MinutesUsed) > 1e-9 {
				t.Errorf("%s step %d: minutes used %v, want %v", c.Name, i, m, s.MinutesUsed)
			}
		}
	}
}

func TestSelfTrainingVectorsEvalJob(t *testing.T) {
	v := loadSTVectors(t)
	if evalMaxTasks != v.EvalLimits.MaxTasks || evalMaxPromptBytes != v.EvalLimits.MaxPromptBytes || evalMaxTokens != v.EvalLimits.MaxTokens ||
		evalMaxAnswerBytes != v.EvalLimits.MaxAnswerBytes || evalTaskTimeout.Seconds() != v.EvalLimits.TaskTimeoutS ||
		float64(evalPreemptPoll.Milliseconds()) != v.EvalLimits.PreemptPollMs {
		t.Fatalf("eval limits differ from the shared vectors: %+v", v.EvalLimits)
	}
	for _, c := range v.EvalJob {
		digest, work, maxTok, ok := parseEvalJob(c.Body)
		if ok != c.OK {
			t.Errorf("%s: ok=%v want %v", c.Name, ok, c.OK)
			continue
		}
		if ok {
			tasks, _ := c.Body["tasks"].([]any)
			if digest != str(c.Body, "model_digest") || len(work) != len(tasks) || float64(maxTok) != num(c.Body, "max_tokens") {
				t.Errorf("%s: parsed %q, %d tasks, %d tokens", c.Name, digest, len(work), maxTok)
			}
		}
	}
	// A body that is not an object at all reaches the handler as an empty map (sub) and is refused.
	if _, _, _, ok := parseEvalJob(map[string]any{}); ok {
		t.Error("an empty body must be refused")
	}
}

func TestSelfTrainingVectorsEvalAnswerStopAndProbe(t *testing.T) {
	v := loadSTVectors(t)
	for _, c := range v.EvalAnswer {
		if got := capAnswer(c.Text); got != c.Expect || len(got) > evalMaxAnswerBytes {
			t.Errorf("%s: got %d bytes %q", c.Name, len(got), got)
		}
	}
	for _, c := range v.EvalStop {
		if got := evalStopReason(c.Blockers); got != c.Expect {
			t.Errorf("%s: got %q want %q", c.Name, got, c.Expect)
		}
	}
	for _, c := range v.EvalProbe {
		if got := float64(evalProbeEvery(c.PreemptS).Milliseconds()); got != c.EveryMs {
			t.Errorf("preempt_s %d: every %v ms, want %v", c.PreemptS, got, c.EveryMs)
		}
	}
}

package node

// model_class_test.go - ADR-039 M3 (model_class.go): the node reads its models' sizes from its own backend and
// reports params_b and model_class, so its owner configures no class. Security cases: hostile or odd sizes are dropped
// (CWE-20); the heartbeat never waits for the backend.

import (
	"math"
	"testing"
	"time"
)

func TestModelClassAndSizes(t *testing.T) {
	for b, want := range map[float64]string{1.2: "small", 29.99: "small", 30: "medium", 599.9: "medium", 600: "big"} {
		if got := ModelClass(b); got != want {
			t.Errorf("ModelClass(%g) = %s, want %s", b, got, want)
		}
	}
	for _, c := range []struct {
		rec  map[string]any
		want float64
	}{
		{map[string]any{"model_info": map[string]any{"general.parameter_count": 70.6e9}}, 70.6},
		{map[string]any{"details": map[string]any{"parameter_size": "8.0B"}}, 8},
		{map[string]any{"details": map[string]any{"parameter_size": "567M"}}, 0.567},
		{map[string]any{"details": map[string]any{"parameter_size": "1.2T"}}, 1200},
		{map[string]any{"details": map[string]any{"parameter_size": "huge"}}, 0},
		{map[string]any{"model_info": map[string]any{"general.parameter_count": -5.0}}, 0},
		{map[string]any{"details": map[string]any{"parameter_size": "999999T"}}, 0},
		{nil, 0},
	} {
		if got := paramsFromInfo(c.rec); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("paramsFromInfo(%v) = %g, want %g", c.rec, got, c.want)
		}
	}
}

// Capabilities carry each loaded model's size and the node's class, read from the backend with no setting.
func TestCapabilitiesReportModelClass(t *testing.T) {
	modelSizes.mu.Lock()
	modelSizes.sizes, modelSizes.failed, modelSizes.class = map[string]float64{}, map[string]time.Time{}, ""
	modelSizes.mu.Unlock()
	_, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	caps := n.Capabilities()
	l, _ := caps["loaded"].([]map[string]any)
	if len(l) != 1 || l[0]["params_b"] != 1.236 {
		t.Fatalf("loaded: %v", caps["loaded"])
	}
	mc, _ := caps["model_class"].(map[string]any)
	if mc["class"] != "small" || mc["model"] != "llama3.2:1b" || mc["params_b"] != 1.236 {
		t.Fatalf("model_class: %v", caps["model_class"])
	}
	// The heartbeat status uses the cache: the size is there without another backend read.
	st := n.workerStatus()
	if hl, _ := st["loaded"].([]map[string]any); len(hl) != 1 || hl[0]["params_b"] != 1.236 {
		t.Fatalf("heartbeat loaded: %v", st["loaded"])
	}
}

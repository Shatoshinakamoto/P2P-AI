package node

// Tests for the Windows CPU utilisation math (NODE-SPEC 8.1), driven by spec/vectors.json "cpu_util_windows".

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

func TestCPUUtilWindowsVectors(t *testing.T) {
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cases []struct {
			Name   string                              `json:"name"`
			P      struct{ Idle, Kernel, User uint64 } `json:"prev"`
			C      struct{ Idle, Kernel, User uint64 } `json:"cur"`
			Expect float64                             `json:"expect"`
		} `json:"cpu_util_windows"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Cases) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	for _, c := range v.Cases {
		got := cpuUtilFromTimes(cpuTimes(c.P), cpuTimes(c.C))
		if math.Abs(got-c.Expect) > 1e-9 {
			t.Errorf("%s: got %v want %v", c.Name, got, c.Expect)
		}
	}
}

func TestCPUSamplerKeepsLastAndThrottles(t *testing.T) {
	seq := []cpuTimes{{0, 0, 0}, {50, 80, 20}, {40, 90, 20}, {90, 190, 20}}
	i := 0
	s := &cpuSampler{read: func() (cpuTimes, bool) { t := seq[i]; i++; return t, true }}
	t0 := time.Unix(1000, 0)
	s.prime(t0)
	if got := s.pct(t0.Add(100 * time.Millisecond)); got != 0 || i != 1 {
		t.Fatalf("too-soon call must not sample: got %v reads %d", got, i)
	}
	if got := s.pct(t0.Add(2 * time.Second)); got != 50 {
		t.Fatalf("want 50 got %v", got)
	}
	if got := s.pct(t0.Add(4 * time.Second)); got != 50 {
		t.Fatalf("backwards counter must keep last value, got %v", got)
	}
	if got := s.pct(t0.Add(6 * time.Second)); got != 50 { // (90-40)/(100+0)=50% idle -> 50
		t.Fatalf("want 50 got %v", got)
	}
}

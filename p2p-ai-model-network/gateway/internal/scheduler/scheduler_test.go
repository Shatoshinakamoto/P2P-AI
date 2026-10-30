package scheduler

import (
	"errors"
	"testing"
)

const gib = uint64(1) << 30

func allow(d ...string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, x := range d {
		m[x] = struct{}{}
	}
	return m
}

func base(id string) Worker {
	return Worker{ID: id, Online: true, Backend: "cuda", FreeVRAMBytes: 24 * gib, FreeRAMBytes: 64 * gib,
		MaxLoadedModels: 2, AllowedDigests: allow("m1", "m2", "m3"), TokensPerSecond: 50}
}

var job = Job{ID: "j", ModelDigest: "m1", ModelVRAMBytes: 10 * gib, Backend: "cuda"}

func TestAffinityBeatsSlightlyFasterWorker(t *testing.T) {
	a := base("a")
	a.Loaded = []LoadedModel{{"m1", 10 * gib}}
	b := base("b")
	b.TokensPerSecond = 60
	p, err := Place(job, []Worker{b, a})
	if err != nil || p.WorkerID != "a" || p.NeedsLoad {
		t.Fatalf("got %+v err=%v", p, err)
	}
}

func TestEvictsWhenAtModelCap(t *testing.T) {
	a := base("a")
	a.Loaded = []LoadedModel{{"m2", 9 * gib}, {"m3", 8 * gib}}
	p, err := Place(job, []Worker{a})
	if err != nil || !p.NeedsLoad || p.EvictDigest != "m3" {
		t.Fatalf("got %+v err=%v", p, err)
	}
}

func TestIneligibleCases(t *testing.T) {
	off := base("off")
	off.Online = false
	wrongBackend := base("wb")
	wrongBackend.Backend = "cpu"
	notAllowed := base("na")
	notAllowed.AllowedDigests = allow("other")
	lowRAM := base("lr")
	lowRAM.FreeRAMBytes = 1
	j := job
	j.MinRAMBytes = 8 * gib
	for _, w := range []Worker{off, wrongBackend, notAllowed, lowRAM} {
		if _, err := Place(j, []Worker{w}); !errors.Is(err, ErrNoWorker) {
			t.Fatalf("worker %s should be ineligible, err=%v", w.ID, err)
		}
	}
}

func TestNoVictimMakesItFit(t *testing.T) {
	a := base("a")
	a.FreeVRAMBytes = 1 * gib
	a.Loaded = []LoadedModel{{"m2", 2 * gib}, {"m3", 2 * gib}}
	if _, err := Place(job, []Worker{a}); !errors.Is(err, ErrNoWorker) {
		t.Fatalf("expected ErrNoWorker, got %v", err)
	}
}

func TestInvalidJobAndDeterministicTieBreak(t *testing.T) {
	if _, err := Place(Job{}, nil); !errors.Is(err, ErrInvalidJob) {
		t.Fatalf("expected ErrInvalidJob, got %v", err)
	}
	p, err := Place(job, []Worker{base("b"), base("a")})
	if err != nil || p.WorkerID != "a" {
		t.Fatalf("tie-break should pick lowest id, got %+v err=%v", p, err)
	}
}

func TestQueueAndLatencyReduceScore(t *testing.T) {
	a := base("a")
	a.QueueDepth = 10
	b := base("b")
	b.LatencyMs = 20
	c := base("c")
	p, _ := Place(job, []Worker{a, b, c})
	if p.WorkerID != "c" {
		t.Fatalf("expected c, got %+v", p)
	}
}

package node

// Tests for the upstream scheduler (scheduler.go, ADR-039 M1a): the single-upstream path is the pre-M1 behaviour,
// main-first keeps main first and standby work off main's slots, parallel shares fairly, every queue is bounded and
// times out, the global cap is never passed (also under concurrent use, run with -race), and the model-load guard
// blocks standby loads while main is busy. Security focus: overload (CWE-400, CWE-770, NIST SC-5).

import (
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is a settable clock for main_idle_s.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func newTestSched(pol SchedPolicy, ups ...string) (*Scheduler, *fakeClock) {
	s := NewScheduler(pol, ups, nil)
	c := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	s.now = c.now
	return s, c
}

// rec records start/expire callbacks of queued jobs.
type rec struct {
	mu      sync.Mutex
	started []string
	expired []string
}

func (r *rec) start(job string) func() {
	return func() { r.mu.Lock(); r.started = append(r.started, job); r.mu.Unlock() }
}
func (r *rec) expire(job string) func() {
	return func() { r.mu.Lock(); r.expired = append(r.expired, job); r.mu.Unlock() }
}
func (r *rec) get() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.started...), append([]string(nil), r.expired...)
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatal("condition not met in time")
}

var basePol = SchedPolicy{Mode: UpstreamMainFirst, MaxConcurrent: 2, QueueDepth: 2, QueueWait: time.Minute,
	MainIdle: 30 * time.Second, ReserveForMain: 1}

func TestSchedSingleUpstreamNeverQueues(t *testing.T) {
	s, _ := newTestSched(basePol, "main")
	r := &rec{}
	if s.Submit("main", "a", r.start("a"), r.expire("a")) != "run" || s.Submit("main", "b", r.start("b"), r.expire("b")) != "run" {
		t.Fatal("two slots")
	}
	// Full: refused at once, as before M1 (queue_depth is forced to 0 with one upstream).
	if got := s.Submit("main", "c", r.start("c"), r.expire("c")); got != "resource_exhausted" {
		t.Fatalf("full single upstream: %s", got)
	}
	if s.Load("main").Queued != 0 || s.Load("main").Available != 0 {
		t.Fatalf("load %+v", s.Load("main"))
	}
	s.Done("main")
	if got := s.TryStart("main"); got != "run" {
		t.Fatalf("after done: %s", got)
	}
}

func TestSchedUnknownUpstreamRefused(t *testing.T) {
	s, _ := newTestSched(basePol, "main", "g2")
	if s.Submit("evil", "x", func() {}, func() {}) != "unavailable" || s.TryStart("evil") != "unavailable" {
		t.Fatal("unknown upstream must be refused, never given a queue")
	}
	if s.AllowLoad("evil") {
		t.Fatal("unknown upstream may not load")
	}
}

func TestSchedMainFirstStandbyWaitsForMainIdle(t *testing.T) {
	pol := basePol
	pol.MaxConcurrent = 3
	s, clk := newTestSched(pol, "main", "g2")
	r := &rec{}
	// Main sends a job: it runs.
	if s.Submit("main", "m1", r.start("m1"), r.expire("m1")) != "run" {
		t.Fatal("main runs")
	}
	// Standby job while main was just active: queued, not run, although slots are free.
	if got := s.Submit("g2", "s1", r.start("s1"), r.expire("s1")); got != "queued" {
		t.Fatalf("standby while main active: %s", got)
	}
	if ld := s.Load("g2"); !ld.Standby || ld.Available != 0 || ld.Queued != 1 {
		t.Fatalf("standby load %+v", ld)
	}
	if s.AllowLoad("g2") {
		t.Fatal("model-load guard: standby may not load while main is active")
	}
	// Main stays quiet past main_idle_s: the next kick starts the standby job.
	clk.add(31 * time.Second)
	s.Kick()
	waitUntil(t, func() bool { st, _ := r.get(); return len(st) == 1 && st[0] == "s1" })
	if s.AllowLoad("g2") {
		t.Fatal("standby may not load while a main job still runs")
	}
	if s.Running() != 2 {
		t.Fatalf("running %d", s.Running())
	}
	s.Done("main") // the main job ends: main runs nothing, queues nothing and has been quiet
	if !s.AllowLoad("g2") {
		t.Fatal("standby may load once main is idle")
	}
}

func TestSchedReserveForMain(t *testing.T) {
	s, clk := newTestSched(basePol, "main", "g2") // cap 2, reserve 1
	clk.add(time.Hour)                            // main idle
	if s.Submit("g2", "s1", func() {}, func() {}) != "run" {
		t.Fatal("standby takes the free slot")
	}
	// The last slot is kept for main: a second standby job queues.
	if got := s.Submit("g2", "s2", func() {}, func() {}); got != "queued" {
		t.Fatalf("reserve: %s", got)
	}
	if ld := s.Load("g2"); ld.Available != 0 {
		t.Fatalf("standby sees reserved slot as available: %+v", ld)
	}
	// Main gets the reserved slot at once.
	if s.Submit("main", "m1", func() {}, func() {}) != "run" {
		t.Fatal("main uses the reserved slot")
	}
	if s.Running() != 2 {
		t.Fatal("cap")
	}
}

func TestSchedMainQueuedFirst(t *testing.T) {
	s, clk := newTestSched(basePol, "main", "g2")
	clk.add(time.Hour)
	r := &rec{}
	s.Submit("g2", "s1", r.start("s1"), r.expire("s1"))   // runs (main idle)
	s.Submit("main", "m1", r.start("m1"), r.expire("m1")) // runs
	// Both slots busy. A standby job, then a main job, queue.
	if s.Submit("g2", "s2", r.start("s2"), r.expire("s2")) != "queued" || s.Submit("main", "m2", r.start("m2"), r.expire("m2")) != "queued" {
		t.Fatal("both queue when full")
	}
	// A slot frees: main's queued job goes first even though the standby one queued earlier.
	s.Done("g2")
	waitUntil(t, func() bool { st, _ := r.get(); return len(st) == 1 })
	if st, _ := r.get(); st[0] != "m2" {
		t.Fatalf("main first: started %v", st)
	}
}

func TestSchedQueueBoundedAndExpires(t *testing.T) {
	pol := basePol
	pol.QueueWait = 50 * time.Millisecond
	s, _ := newTestSched(pol, "main", "g2")
	r := &rec{}
	s.Submit("main", "m1", r.start("m1"), r.expire("m1"))
	s.Submit("main", "m2", r.start("m2"), r.expire("m2"))
	// queue_depth 2: two wait, the third is refused at once.
	if s.Submit("main", "m3", r.start("m3"), r.expire("m3")) != "queued" || s.Submit("main", "m4", r.start("m4"), r.expire("m4")) != "queued" {
		t.Fatal("queue two")
	}
	if got := s.Submit("main", "m5", r.start("m5"), r.expire("m5")); got != "resource_exhausted" {
		t.Fatalf("depth bound: %s", got)
	}
	// Nothing frees: both queued jobs expire after queue_wait_s, never start.
	waitUntil(t, func() bool { _, ex := r.get(); return len(ex) == 2 })
	if st, _ := r.get(); len(st) != 0 {
		t.Fatalf("expired jobs must not start: %v", st)
	}
	if s.Load("main").Queued != 0 {
		t.Fatal("queue emptied")
	}
}

func TestSchedMainOfflineLetsStandbyRun(t *testing.T) {
	s, _ := newTestSched(basePol, "main", "g2")
	s.Submit("main", "m1", func() {}, func() {})
	s.Done("main") // main just active
	if s.Submit("g2", "s1", func() {}, func() {}) != "queued" {
		t.Fatal("standby waits while main active")
	}
	r := &rec{}
	s.Cancel("g2", "s1")
	s.SetOnline("main", false)
	if got := s.Submit("g2", "s2", r.start("s2"), r.expire("s2")); got != "run" {
		t.Fatalf("main offline: %s", got)
	}
	if !s.AllowLoad("g2") {
		t.Fatal("standby may load while main is offline")
	}
}

func TestSchedParallelFairShare(t *testing.T) {
	pol := basePol
	pol.Mode = UpstreamParallel
	pol.MaxConcurrent = 4
	s, _ := newTestSched(pol, "a", "b")
	r := &rec{}
	// a alone may use every slot while nobody else waits.
	for _, j := range []string{"a1", "a2", "a3", "a4"} {
		if s.Submit("a", j, r.start(j), r.expire(j)) != "run" {
			t.Fatalf("a uses idle capacity: %s", j)
		}
	}
	// b waits; a's next job also waits behind b because a is over its share (2 of 4).
	if s.Submit("b", "b1", r.start("b1"), r.expire("b1")) != "queued" || s.Submit("a", "a5", r.start("a5"), r.expire("a5")) != "queued" {
		t.Fatal("full")
	}
	s.Done("a")
	waitUntil(t, func() bool { st, _ := r.get(); return len(st) == 1 })
	if st, _ := r.get(); st[0] != "b1" {
		t.Fatalf("b under its share goes first: %v", st)
	}
	if !s.AllowLoad("b") || !s.AllowLoad("a") {
		t.Fatal("parallel: every upstream may load")
	}
}

func TestSchedCancelAndClose(t *testing.T) {
	s, _ := newTestSched(basePol, "main", "g2")
	r := &rec{}
	s.Submit("main", "m1", r.start("m1"), r.expire("m1"))
	s.Submit("main", "m2", r.start("m2"), r.expire("m2"))
	s.Submit("main", "m3", r.start("m3"), r.expire("m3"))
	s.Submit("main", "m4", r.start("m4"), r.expire("m4"))
	if !s.Cancel("main", "m3") || s.Cancel("main", "nope") {
		t.Fatal("cancel queued")
	}
	s.Close()
	waitUntil(t, func() bool { _, ex := r.get(); return len(ex) == 1 })
	if _, ex := r.get(); ex[0] != "m4" {
		t.Fatalf("close expires the queued job (not the cancelled one): %v", ex)
	}
	if s.Submit("main", "m5", nil, nil) != "unavailable" || s.TryStart("main") != "unavailable" {
		t.Fatal("closed scheduler refuses")
	}
}

// TestSchedNeverPassesCap runs many goroutines submitting and finishing jobs for three upstreams in both modes; the
// number of running jobs must never exceed the cap, and every queued job ends exactly once (start or expire).
func TestSchedNeverPassesCap(t *testing.T) {
	for _, mode := range []string{UpstreamMainFirst, UpstreamParallel} {
		pol := SchedPolicy{Mode: mode, MaxConcurrent: 3, QueueDepth: 3, QueueWait: 20 * time.Millisecond, MainIdle: time.Millisecond, ReserveForMain: 1}
		s := NewScheduler(pol, []string{"a", "b", "c"}, map[string]int{"a": 2})
		var running, peak, ended, queued atomic.Int64
		run := func(up string) {
			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(time.Duration(rand.Intn(3)) * time.Millisecond)
			running.Add(-1)
			s.Done(up)
		}
		var wg sync.WaitGroup
		for g := range 12 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				up := []string{"a", "b", "c"}[g%3]
				for range 60 {
					switch s.Submit(up, "j", func() { ended.Add(1); run(up) }, func() { ended.Add(1) }) {
					case "run":
						run(up)
					case "queued":
						queued.Add(1)
					}
				}
			}()
		}
		wg.Wait()
		waitUntil(t, func() bool { return ended.Load() == queued.Load() && running.Load() == 0 })
		if peak.Load() > 3 {
			t.Fatalf("%s: %d jobs ran at once, cap 3", mode, peak.Load())
		}
		if s.Running() != 0 {
			t.Fatalf("%s: %d slots leaked", mode, s.Running())
		}
	}
}

func TestValidateUpstreamPolicy(t *testing.T) {
	ok := Defaults()
	if err := validateUpstreamPolicy(ok); err != nil {
		t.Fatal(err)
	}
	bad := []func(*Config){
		func(c *Config) { c.UpstreamMode = "random" },
		func(c *Config) { c.MaxUpstreams = 0 },
		func(c *Config) { c.MaxUpstreams = 9 },
		func(c *Config) { c.QueueDepth = -1 },
		func(c *Config) { c.QueueDepth = 17 },
		func(c *Config) { c.QueueWaitS = 0 },
		func(c *Config) { c.QueueWaitS = 301 },
		func(c *Config) { c.MainIdleS = -1 },
		func(c *Config) { c.MainIdleS = 3601 },
		func(c *Config) { c.ReserveForMain = -1 },
	}
	for i, f := range bad {
		c := Defaults()
		f(&c)
		if validateUpstreamPolicy(c) == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

// TestSchedStatesListsEveryUpstreamInOrder checks the loopback status view (ADR-039 M4): main first, then the extras,
// with online, running, queued, free slots and standby as the scheduler sees them.
func TestSchedStatesListsEveryUpstreamInOrder(t *testing.T) {
	s, _ := newTestSched(basePol, "main", "orch")
	s.SetOnline("main", true)
	s.SetOnline("orch", true)
	r := &rec{}
	if got := s.Submit("main", "a", r.start("a"), r.expire("a")); got != "run" {
		t.Fatalf("main job: %s", got)
	}
	st := s.States()
	if len(st) != 2 || st[0].Name != "main" || st[1].Name != "orch" {
		t.Fatalf("order %+v", st)
	}
	if !st[0].Online || st[0].Running != 1 || st[0].Standby {
		t.Fatalf("main %+v", st[0])
	}
	// Main just sent work, so the extra is on standby in main-first mode.
	if !st[1].Online || st[1].Running != 0 || !st[1].Standby {
		t.Fatalf("orch %+v", st[1])
	}
	s.SetOnline("orch", false)
	if s.States()[1].Online {
		t.Fatal("offline not shown")
	}
}

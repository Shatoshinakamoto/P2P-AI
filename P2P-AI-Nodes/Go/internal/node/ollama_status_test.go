package node

// ollama_status_test.go -- bounded Ollama status reads (ollama.go Tags, Ps, statusCache): /api/tags and /api/ps run on
// the heartbeat loop and before a job is acknowledged, so a slow backend may hold them up for at most StatusTimeout,
// after which the last good answer (at most StatusStale old) is used. Found by the first real-model load runs of
// 2026-11-17, where a busy node's heartbeats came about 20 s late and the gateway failed its jobs (busy keep-alive).
// Security: bounded waits (CWE-400); a stale answer is only the node's own earlier reading and expires; a read
// timeout does not open the backend breaker, and a dead backend still fails fast.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func slowOllama(t *testing.T) (*Ollama, *atomic.Int64) {
	t.Helper()
	var delayMs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(time.Duration(delayMs.Load()) * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"m:1b","digest":"` + strings.Repeat("a", 64) + `","size":10,"size_vram":5}]}`))
	}))
	t.Cleanup(srv.Close)
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	oldT, oldS, oldC := StatusTimeout, StatusStale, StatusColdTimeout
	StatusTimeout, StatusStale, StatusColdTimeout = 300*time.Millisecond, 1500*time.Millisecond, time.Second
	t.Cleanup(func() { StatusTimeout, StatusStale, StatusColdTimeout = oldT, oldS, oldC })
	return o, &delayMs
}

func TestSlowStatusReadReturnsTheLastGoodAnswerFast(t *testing.T) {
	o, delay := slowOllama(t)
	if tags, err := o.Tags(); err != nil || len(tags) != 1 || tags[0].Name != "m:1b" {
		t.Fatalf("tags = %v %v", tags, err)
	}
	if ps, err := o.Ps(); err != nil || len(ps) != 1 {
		t.Fatalf("ps = %v %v", ps, err)
	}
	delay.Store(2000) // the backend is busy: every status read would take 2 s
	start := time.Now()
	tags, err1 := o.Tags()
	ps, err2 := o.Ps()
	took := time.Since(start)
	if err1 != nil || err2 != nil || len(tags) != 1 || len(ps) != 1 || ps[0].Name != "m:1b" {
		t.Fatalf("cached answers = %v %v / %v %v", tags, err1, ps, err2)
	}
	if took > 1500*time.Millisecond {
		t.Fatalf("a slow backend held the status reads up for %v", took)
	}
	if o.c.breaker != nil && o.c.breaker.open() {
		t.Fatal("a read timeout opened the backend breaker")
	}
}

func TestStaleStatusAnswerExpires(t *testing.T) {
	o, delay := slowOllama(t)
	if _, err := o.Ps(); err != nil {
		t.Fatal(err)
	}
	delay.Store(2000)
	time.Sleep(1600 * time.Millisecond) // past StatusStale
	if _, err := o.Ps(); err == nil {
		t.Fatal("an answer older than StatusStale was used")
	}
}

// TestFirstStatusReadSlowerThanStatusTimeoutStillSucceeds: PC re-run 2026-11-21, /api/tags took about 2.3 s (54
// models) against the 2 s limit, so no read ever finished and the node never advertised a model. With nothing cached
// the read gets StatusColdTimeout.
func TestFirstStatusReadSlowerThanStatusTimeoutStillSucceeds(t *testing.T) {
	o, delay := slowOllama(t)
	delay.Store(600) // slower than StatusTimeout (300 ms), faster than StatusColdTimeout (1 s)
	if tags, err := o.Tags(); err != nil || len(tags) != 1 {
		t.Fatalf("first tags read = %v %v", tags, err)
	}
	if ps, err := o.Ps(); err != nil || len(ps) != 1 {
		t.Fatalf("first ps read = %v %v", ps, err)
	}
	start := time.Now()
	if tags, err := o.Tags(); err != nil || len(tags) != 1 {
		t.Fatalf("cached tags = %v %v", tags, err)
	}
	if took := time.Since(start); took > 550*time.Millisecond {
		t.Fatalf("a read with a cached answer waited %v; StatusTimeout is 300 ms", took)
	}
}

func TestNoCachedStatusMeansTheTimeoutIsReturned(t *testing.T) {
	o, delay := slowOllama(t)
	delay.Store(2000)
	start := time.Now()
	if _, err := o.Tags(); err == nil {
		t.Fatal("a timed-out read without a cached answer succeeded")
	}
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Fatalf("the read waited %v; StatusColdTimeout is 1 s", took)
	}
}

func TestAfterATimeoutTheCachedStatusIsUsedWithoutWaitingAgain(t *testing.T) {
	o, delay := slowOllama(t)
	if _, err := o.Tags(); err != nil {
		t.Fatal(err)
	}
	delay.Store(2000)
	if _, err := o.Tags(); err != nil { // times out once (300 ms) and answers from the cache
		t.Fatal(err)
	}
	start := time.Now()
	if tags, err := o.Tags(); err != nil || len(tags) != 1 {
		t.Fatalf("tags = %v %v", tags, err)
	}
	if took := time.Since(start); took > 100*time.Millisecond {
		t.Fatalf("a read right after a timeout waited %v for the slow backend again", took)
	}
}

// countingOllama is a backend that counts the reads of each path and answers after delay.
func countingOllama(t *testing.T, delay time.Duration, status int) (*Ollama, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var ps, gen atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			ps.Add(1)
		case "/api/generate":
			gen.Add(1)
		}
		time.Sleep(delay)
		if status != 200 && r.URL.Path == "/api/ps" {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"m:1b","digest":"` + strings.Repeat("a", 64) + `","size":10,"size_vram":5}]}`))
	}))
	t.Cleanup(srv.Close)
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	old := StatusFresh
	StatusFresh = 500 * time.Millisecond
	t.Cleanup(func() { StatusFresh = old })
	return o, &ps, &gen
}

// TestConcurrentStatusReadsShareOneRead: PC run 2026-11-21, the Go nodes' /api/ps reads came in bursts above
// ollama-guard's 20 a second and the guard refused chat calls too. Callers that arrive together now share one read,
// and a fresh answer is reused for StatusFresh.
func TestConcurrentStatusReadsShareOneRead(t *testing.T) {
	o, ps, _ := countingOllama(t, 100*time.Millisecond, 200)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l, err := o.Ps(); err != nil || len(l) != 1 {
				t.Errorf("ps = %v %v", l, err)
			}
		}()
	}
	wg.Wait()
	if got := ps.Load(); got != 1 {
		t.Fatalf("20 concurrent callers sent %d reads, want 1", got)
	}
	if _, err := o.Ps(); err != nil || ps.Load() != 1 {
		t.Fatalf("a read within StatusFresh went to the backend (%d reads)", ps.Load())
	}
	time.Sleep(550 * time.Millisecond)
	if _, err := o.Ps(); err != nil || ps.Load() != 2 {
		t.Fatalf("after StatusFresh the answer was not read again (%d reads)", ps.Load())
	}
}

// TestModelChangeDropsTheFreshAnswer: after the node loads or unloads a model it reads the backend again at once.
func TestModelChangeDropsTheFreshAnswer(t *testing.T) {
	o, ps, _ := countingOllama(t, 0, 200)
	if _, err := o.Ps(); err != nil {
		t.Fatal(err)
	}
	if err := o.Load("m:1b"); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Ps(); err != nil || ps.Load() != 2 {
		t.Fatalf("a read right after a load used the old answer (%d reads)", ps.Load())
	}
}

// TestGivenUpStatusReadsDoNotPileUp: PC run 2026-11-22, ollama-guard refused status reads for "too many requests in
// flight" because reads the node had stopped waiting for kept running there and new ones were started every few
// seconds. A path now has at most one read in flight; callers that give up leave it running and later callers join it.
func TestGivenUpStatusReadsDoNotPileUp(t *testing.T) {
	var inFlight, maxInFlight, reads atomic.Int64
	var delayMs atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		n := inFlight.Add(1)
		for {
			m := maxInFlight.Load()
			if n <= m || maxInFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(time.Duration(delayMs.Load()) * time.Millisecond)
		inFlight.Add(-1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"m:1b","digest":"` + strings.Repeat("a", 64) + `","size":10}]}`))
	}))
	t.Cleanup(srv.Close)
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	oldT := StatusTimeout
	StatusTimeout = 200 * time.Millisecond
	t.Cleanup(func() { StatusTimeout = oldT })
	if _, err := o.Tags(); err != nil {
		t.Fatal(err)
	}
	delayMs.Store(1500) // the backend is slow now: every read outlasts StatusTimeout
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		start := time.Now()
		if tags, err := o.Tags(); err != nil || len(tags) != 1 {
			t.Fatalf("tags = %v %v", tags, err)
		}
		if d := time.Since(start); d > 400*time.Millisecond {
			t.Fatalf("a caller with a cached answer waited %v", d)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if m := maxInFlight.Load(); m != 1 {
		t.Fatalf("%d reads of one path were in flight at once, want 1", m)
	}
	if n := reads.Load(); n > 3 {
		t.Fatalf("%d reads in 2 s against a backend that needs 1.5 s each", n)
	}
}

// TestRefusedStatusReadUsesTheLastReading: a 429 or 503 from ollama-guard or Ollama is load, not an outage, so the
// last good reading stands in, as for a timeout; other statuses are still returned.
func TestRefusedStatusReadUsesTheLastReading(t *testing.T) {
	var status atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := status.Load(); s != 0 {
			w.WriteHeader(int(s))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"m:1b","digest":"` + strings.Repeat("a", 64) + `","size":10,"size_vram":5}]}`))
	}))
	t.Cleanup(srv.Close)
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.Ps(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []int64{429, 503} {
		status.Store(s)
		if l, err := o.Ps(); err != nil || len(l) != 1 {
			t.Fatalf("status %d: ps = %v %v, want the last reading", s, l, err)
		}
	}
	status.Store(500)
	if _, err := o.Ps(); err == nil {
		t.Fatal("a 500 was hidden behind the cached reading")
	}
}

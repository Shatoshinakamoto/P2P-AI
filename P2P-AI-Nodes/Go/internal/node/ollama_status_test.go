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

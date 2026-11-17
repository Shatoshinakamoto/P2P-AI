package node

// backend_breaker.go -- a circuit breaker for the provider Ollama connection.
//
// Purpose: when the backend container dies, its Compose name stops resolving, and on Docker Desktop every lookup of
// it then takes about 4 s before it fails (measured 2026-11-14/15 on the PC: 4.0 s per lookup from inside the stack's
// network). A node makes several backend calls per heartbeat and per job (loaded models, tags, then the generation),
// so jobs sent right after a backend crash waited 10 to 30 s before the gateway could fail over (chaos load runs
// 2026-11-14). With the breaker the first failed call marks the backend down; until a background probe reaches it
// again, every backend call fails at once with errBackendDown, the heartbeat reports no loaded model (so the gateway
// stops routing here), and run_inference is refused with "unavailable" (so the gateway fails over at once).
//
// Security: a bounded, fail-fast reaction to an unreachable backend (NIST SC-5, CWE-400). Only transport errors trip
// it (no answer at all); an HTTP error status from a live backend does not. The probe is a fixed GET /api/version
// through the same client, so it goes only where the address policy allows (CWE-918).

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// errBackendDown is returned at once for every backend call while the breaker is open.
var errBackendDown = errors.New("backend unreachable")

// breakerProbeEvery is how often an open breaker probes the backend, in nanoseconds. Atomic so a test can shorten it
// while a prober started by an earlier test still reads it (a data race under -race before 2026-11-17, CWE-362).
var breakerProbeEvery atomic.Int64

func init() { breakerProbeEvery.Store(int64(time.Second)) }

type backendBreaker struct {
	mu      sync.Mutex
	down    bool
	probing bool
	probe   func() error // one request that bypasses the breaker; nil error = the backend answers
}

// open reports whether backend calls must fail at once.
func (b *backendBreaker) open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.down
}

// report records the outcome of one backend request. err == nil closes the breaker; a transport error opens it and
// starts the single prober.
func (b *backendBreaker) report(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err == nil {
		b.down = false
		return
	}
	b.down = true
	if !b.probing && b.probe != nil {
		b.probing = true
		go b.loop()
	}
}

// loop probes until the backend answers, then closes the breaker.
func (b *backendBreaker) loop() {
	for {
		time.Sleep(time.Duration(breakerProbeEvery.Load()))
		if b.probe() == nil {
			b.mu.Lock()
			b.down, b.probing = false, false
			b.mu.Unlock()
			return
		}
	}
}

// withBreaker gives the provider-Ollama clients one shared breaker whose probe is GET /api/version through c.
func withBreaker(c, pc *Client) {
	b := &backendBreaker{}
	b.probe = func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", c.base+"/api/version", nil)
		if err != nil {
			return err
		}
		res, err := c.hc.Do(req)
		if err != nil {
			return err
		}
		_ = res.Body.Close()
		return nil
	}
	c.breaker, pc.breaker = b, b
}

// Down reports whether the node currently treats its backend as unreachable.
func (o *Ollama) Down() bool { return o.c.breaker != nil && o.c.breaker.open() }

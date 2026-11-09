// shared_sched_test.go: scheduler state shared by two gateway replicas on one Redis
// (miniredis, in-process). Proves that (1) two replicas cannot together promise a shared
// node's GPU more memory than it has, while one model used through both counts once,
// (2) reservations of a crashed replica expire and context memory adds up, (3) a Redis
// outage or a corrupt reservation falls back to the replica's own ledger (still limited),
// and (4) drain, quarantine and clear set through one replica reach the other, and an
// operator change that Redis cannot store answers 503 and changes nothing.
package gateway

import (
	"strings"
	"testing"
	"time"
)

// sharedSchedPair is sharedPair with two 6 GB models, "m" and "m2".
func sharedSchedPair(t *testing.T) (*env, *env, func()) {
	t.Helper()
	mr, a, b := sharedPair(t, func(c *Config) {
		c.ModelVRAMGB = map[string]float64{"m": 6, "m2": 6}
		c.MetricsToken = metricsToken
	})
	return a, b, mr.Close
}

// registerShared registers a 10 GB node serving m and m2 through e and returns its ID.
func registerShared(t *testing.T, e *env, name, endpoint string) string {
	t.Helper()
	r := e.call("POST", "/v1/nodes/register", enroll, Map{"name": name, "kind": "gpu", "vram_gb": 10, "endpoint": endpoint, "models": []string{"m", "m2"}})
	if r.status != 201 {
		t.Fatalf("register %s: %d %s", name, r.status, r.text)
	}
	return r.json["node_id"].(string)
}

func TestSharedVRAMAcrossReplicas(t *testing.T) {
	a, b, _ := sharedSchedPair(t)
	checkSharedVRAMAcrossReplicas(t, a, b)
}

// checkSharedVRAMAcrossReplicas runs the two-replica memory scenario on replicas a and b,
// which share one Redis (miniredis here, a real server in shared_sched_redis_test.go) and
// use the sharedSchedPair config (models m and m2 of 6 GB, MetricsToken set).
func checkSharedVRAMAcrossReplicas(t *testing.T, a, b *env) {
	t.Helper()
	mock := newMock(t)
	id := registerShared(t, a, "n1", mock.srv.URL)
	if err := b.gw.Reg.Sync(); err != nil {
		t.Fatal(err)
	}
	mock.mu.Lock()
	mock.block, mock.arrived = make(chan struct{}), make(chan struct{}, 4)
	mock.mu.Unlock()
	release := func() {
		mock.mu.Lock()
		if mock.block != nil {
			close(mock.block)
			mock.block = nil
		}
		mock.mu.Unlock()
	}
	defer release()

	// A request for m (6 GB) runs through replica A.
	first := a.chatAsync(adminKey, chat("hi", nil))
	waitArrived(t, mock.arrived, release)
	held, leases, err := a.gw.shared.vramHeld(id, 0)
	if err != nil || held != 6 || leases != 1 {
		t.Fatalf("held after one request: %v GB, %d leases, %v", held, leases, err)
	}
	// Replica B's own ledger is empty, but m2 (6 GB) next to m (6 GB) does not fit 10 GB.
	r := b.call("POST", "/v1/chat/completions", adminKey, chat("hi", Map{"model": "m2"}))
	eq(t, r.status, 503, "a second model through the other replica over-commits the GPU")
	if !strings.Contains(r.text, "no_capacity") {
		t.Fatalf("want no_capacity, got %s", r.text)
	}
	// The same model through B shares the loaded weights: still 6 GB, two reservations.
	second := b.chatAsync(adminKey, chat("hi", nil))
	waitArrived(t, mock.arrived, release)
	held, leases, _ = a.gw.shared.vramHeld(id, 0)
	if held != 6 || leases != 2 {
		t.Fatalf("held with the same model twice: %v GB, %d leases", held, leases)
	}
	release()
	eq(t, within(t, first, release, "first request").status, 200, "first request")
	eq(t, within(t, second, release, "second request").status, 200, "second request")
	// Released on both replicas: m2 now fits through B.
	held, leases, _ = a.gw.shared.vramHeld(id, 0)
	if held != 0 || leases != 0 {
		t.Fatalf("held after release: %v GB, %d leases", held, leases)
	}
	// (B's ledger still has m as an idle resident; it evicts it for m2, as Ollama would.)
	eq(t, b.call("POST", "/v1/chat/completions", adminKey, chat("hi", Map{"model": "m2"})).status, 200, "m2 after the GPU is free")
	text := b.call("GET", "/metrics", metricsToken, nil).text
	if !strings.Contains(text, `p2p_gateway_scheduler_shared_reservations_total{result="no_room"} 1`) {
		t.Fatalf("no_room counter missing from metrics:\n%s", grepLines(text, "shared_reservations"))
	}
	if strings.Contains(text, "n1") {
		t.Fatal("node name in the metrics scrape")
	}
}

// waitArrived waits up to 3 s for a request to reach a held mock node; on timeout it
// releases the node and fails, so a regression fails the test instead of hanging it.
func waitArrived(t *testing.T, arrived <-chan struct{}, release func()) {
	t.Helper()
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		release()
		t.Fatal("timed out waiting for the request to reach the node")
	}
}

// grepLines returns the lines of text that contain sub (test diagnostics).
func grepLines(text, sub string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestSharedVRAMContextAddsUpAndExpires(t *testing.T) {
	mr, a, _ := sharedPair(t, nil)
	s := a.gw.shared
	id := "0123456789abcdef"
	now := time.Now()
	mr.SetTime(now)
	// Same model three times: the weights (6) count once, context memory adds up (2 + 2).
	l1, ok, err := s.AcquireVRAM(id, 0, "m", 6, 2, 10)
	if err != nil || !ok {
		t.Fatalf("first: %v %v", ok, err)
	}
	l2, ok, _ := s.AcquireVRAM(id, 0, "m:latest", 6, 2, 10) // same model as "m"
	if !ok {
		t.Fatal("6 + 2 + 2 = 10 GB fits a 10 GB device")
	}
	if _, ok, _ := s.AcquireVRAM(id, 0, "m", 6, 0.001, 10); ok {
		t.Fatal("one more milli-GB of context does not fit")
	}
	if _, ok, _ := s.AcquireVRAM(id, 1, "m2", 6, 0, 10); !ok {
		t.Fatal("another device of the same node is accounted separately")
	}
	l2.Release()
	if _, ok, _ := s.AcquireVRAM(id, 0, "m", 6, 2, 10); !ok {
		t.Fatal("released context memory is free again")
	}
	// A replica that crashed stops renewing: its reservations expire on the Redis clock.
	mr.SetTime(now.Add(leaseTTL + time.Second))
	held, leases, err := s.vramHeld(id, 0)
	if err != nil || held != 0 || leases != 0 {
		t.Fatalf("after expiry: %v GB, %d leases, %v", held, leases, err)
	}
	if _, ok, _ := s.AcquireVRAM(id, 0, "m2", 10, 0, 10); !ok {
		t.Fatal("expired reservations no longer hold the device")
	}
	l1.Release()
	// The reservation names neither the node ID nor the model in clear (CWE-74).
	for _, k := range mr.Keys() {
		if strings.Contains(k, id) {
			t.Fatalf("node id in a Redis key name: %s", k)
		}
		if strings.HasPrefix(k, "test:vram:") {
			members, _ := mr.ZMembers(k)
			for _, m := range members {
				if strings.Contains(m, "m2") {
					t.Fatalf("model name in a reservation: %s", m)
				}
			}
		}
	}
	// The cap bounds one device's reservations (CWE-770).
	key := s.vramSet("fedcba9876543210", 0)
	for i := 0; i < maxVRAMLeases; i++ {
		mr.ZAdd(key, float64(now.Add(time.Hour).UnixMilli()), randHex(16)+"|"+modelHash("m")+"|0|0")
	}
	if _, ok, err := s.AcquireVRAM("fedcba9876543210", 0, "m", 1, 0, 10); ok || err != nil {
		t.Fatalf("over the reservation cap: ok=%v err=%v", ok, err)
	}
}

func TestSharedVRAMOutageAndCorruptFallBackToLocalLedger(t *testing.T) {
	mr, a, _ := sharedPair(t, func(c *Config) { c.ModelVRAMGB = map[string]float64{"m": 6, "m2": 6} })
	mock := newMock(t)
	id := registerShared(t, a, "n1", mock.srv.URL)
	n := a.gw.Reg.Nodes[id]

	// A reservation Redis cannot parse: the shared total is unknown, so the replica's own
	// ledger decides (it still refuses a second model that does not fit).
	mr.ZAdd(a.gw.shared.vramSet(id, 0), float64(time.Now().Add(time.Hour).UnixMilli()), "garbage")
	if _, _, err := a.gw.shared.AcquireVRAM(id, 0, "m", 6, 0, 10); err != ErrSharedVRAMCorrupt {
		t.Fatalf("corrupt reservation: %v", err)
	}
	l, ok := a.gw.Reg.Acquire(n, "m", 6)
	if !ok || l.shared != nil {
		t.Fatalf("local ledger should place the request without a shared reservation: ok=%v", ok)
	}
	if _, ok := a.gw.Reg.Acquire(n, "m2", 6); ok {
		t.Fatal("the local ledger still limits the node")
	}
	a.gw.Reg.Release(l, Outcome{})

	// Redis down: same rule, and the outage is counted.
	mr.Close()
	l, ok = a.gw.Reg.Acquire(n, "m", 6)
	if !ok {
		t.Fatal("routing continues on this replica's ledger during an outage")
	}
	a.gw.Reg.Release(l, Outcome{})
	a.gw.Reg.mu.Lock()
	unavailable := a.gw.Reg.sharedUnavailable
	a.gw.Reg.mu.Unlock()
	if unavailable != 2 {
		t.Fatalf("unavailable placements: got %d want 2", unavailable)
	}
}

func TestSharedAdminStateAcrossReplicas(t *testing.T) {
	mr, a, b := sharedPair(t, nil)
	mock := newMock(t)
	id, _ := registerNode(t, a, "n1", mock.srv.URL)
	sync := func(e *env) {
		t.Helper()
		if err := e.gw.Reg.Sync(); err != nil {
			t.Fatal(err)
		}
	}
	state := func(e *env) string {
		e.gw.Reg.mu.Lock()
		n := e.gw.Reg.Nodes[id]
		e.gw.Reg.mu.Unlock()
		return e.gw.Reg.State(n)
	}
	set := func(e *env, st string) resp {
		return e.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": st})
	}
	sync(b)

	// Drain through A reaches B on its next refresh.
	eq(t, set(a, StateDraining).status, 200, "drain on A")
	eq(t, state(a), StateDraining, "A drained at once")
	sync(b)
	eq(t, state(b), StateDraining, "B drained after refresh")
	eq(t, b.call("POST", "/v1/chat/completions", adminKey, chat("hi", nil)).status, 503, "B sends no work to a drained node")

	// Quarantine through B replaces the drain on A.
	eq(t, set(b, StateQuarantined).status, 200, "quarantine on B")
	sync(a)
	eq(t, state(a), StateQuarantined, "A quarantined after refresh")

	// Clear through A: both replicas take the node back, and B's automatic quarantine
	// (its own failure observations) is cleared too.
	b.gw.Reg.mu.Lock()
	b.gw.Reg.sched.QuarantineSec = 3600
	b.gw.Reg.mu.Unlock()
	for i := 0; i < failureThreshold; i++ {
		b.gw.Reg.AddFailure(b.gw.Reg.Nodes[id])
	}
	eq(t, set(a, StateReady).status, 200, "clear on A")
	eq(t, state(a), StateReady, "A ready at once")
	sync(b)
	eq(t, state(b), StateReady, "B's override and automatic quarantine cleared")
	eq(t, b.call("POST", "/v1/chat/completions", adminKey, chat("hi", nil)).status, 200, "B routes again")

	// A clear is applied once: a later automatic quarantine on B stays until it expires.
	for i := 0; i < failureThreshold; i++ {
		b.gw.Reg.AddFailure(b.gw.Reg.Nodes[id])
	}
	sync(b)
	eq(t, state(b), StateQuarantined, "an old clear does not lift a new quarantine")

	// Tampered entries in Redis are skipped, never applied.
	mr.HSet("test:nodeadmin", "n1", "evil|1")
	mr.HSet("test:nodeadmin", "bad name!", "draining|1")
	marks, skipped, err := a.gw.shared.AdminStates()
	if err != nil || skipped != 2 || len(marks) != 0 {
		t.Fatalf("tampered marks: %v skipped=%d err=%v", marks, skipped, err)
	}
	sync(a)
	eq(t, state(a), StateReady, "a tampered entry is not a drain")

	// Unknown node and bad state: unchanged answers.
	eq(t, a.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "nope", "state": StateDraining}).status, 404, "unknown node")
	eq(t, a.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": "bogus"}).status, 400, "bad state")

	// Redis down: the change cannot reach the other replicas, so it is refused (503) and
	// nothing changes locally either.
	mr.Close()
	r := set(a, StateDraining)
	eq(t, r.status, 503, "drain during an outage")
	if !strings.Contains(r.text, "shared_state_unavailable") || strings.Contains(r.text, "127.0.0.1") {
		t.Fatalf("outage answer: %s", r.text)
	}
	eq(t, state(a), StateReady, "nothing changed locally")
}

func TestSharedAdminStateRefreshDoesNotUndoNewerChange(t *testing.T) {
	_, a, _ := sharedPair(t, nil)
	mock := newMock(t)
	id, _ := registerNode(t, a, "n1", mock.srv.URL)
	// Sync reads Redis without the lock. A local operator change bumps adminGen, and Sync
	// skips applying a view it read before such a change (the next refresh applies it).
	a.gw.Reg.mu.Lock()
	before := a.gw.Reg.adminGen
	a.gw.Reg.mu.Unlock()
	eq(t, a.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": StateDraining}).status, 200, "drain")
	a.gw.Reg.mu.Lock()
	after := a.gw.Reg.adminGen
	a.gw.Reg.mu.Unlock()
	if after == before {
		t.Fatal("a local operator change must bump adminGen")
	}
	if err := a.gw.Reg.Sync(); err != nil {
		t.Fatal(err)
	}
	eq(t, a.gw.Reg.State(a.gw.Reg.Nodes[id]), StateDraining, "a fresh refresh keeps the drain Redis holds")
}

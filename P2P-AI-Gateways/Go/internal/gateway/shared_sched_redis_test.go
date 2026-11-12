// shared_sched_redis_test.go: the shared scheduler state (shared_sched.go) against a real
// Redis server, not miniredis. miniredis runs the Lua scripts in its own interpreter, so
// this file proves the same scripts on the server production uses: the pattern matching
// of reservations, the Redis clock (TIME inside a writing script, allowed from Redis 5 on),
// expiry, renewal, the caps, and the operator-state hash.
//
// Inputs: P2P_TEST_REDIS_URL, a redis:// URL of a disposable test server, for example
//
//	redis-server --port 6391 --bind 127.0.0.1 --save "" --appendonly no &
//	P2P_TEST_REDIS_URL=redis://127.0.0.1:6391/0 go test -run RealRedis ./internal/gateway/
//
// Without it every test here is skipped, so `go test ./...` needs no Redis.
// P2P_TEST_REDIS_MODE (single, sentinel or cluster; default single) runs the same tests
// through Redis Sentinel or Redis Cluster; scripts/redis_modes_e2e.sh starts both locally.
//
// Security of the test itself: every key it writes is under a fresh random prefix
// ("p2ptest<16 hex>"), and the cleanup deletes only keys under that prefix (SCAN with
// that pattern), so pointing it at a shared Redis cannot touch other data. The URL is
// never logged (it may carry a password, CWE-532). Use a throwaway server anyway.
package gateway

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// realRedis returns a SharedState on P2P_TEST_REDIS_URL under a fresh prefix, or skips.
// The keys under the prefix are deleted when the test ends.
func realRedis(t *testing.T) (*SharedState, string) {
	t.Helper()
	url := os.Getenv("P2P_TEST_REDIS_URL")
	if url == "" {
		t.Skip("P2P_TEST_REDIS_URL is not set (real Redis test)")
	}
	prefix := "p2ptest" + randHex(8)
	s, err := NewSharedState(url, os.Getenv("P2P_TEST_REDIS_MODE"), prefix)
	if err != nil {
		t.Fatalf("real Redis: %v", err) // NewSharedState never echoes the URL
	}
	// Registered first, so it runs last: after the gateways (and their clients) are closed.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// SECURITY: delete only this test's own keys (its random prefix), never FLUSHDB.
		for _, k := range ownKeys(ctx, s) {
			_ = s.c.Del(ctx, k).Err()
		}
		_ = s.Close()
	})
	return s, prefix
}

// ownKeys lists the keys under s's prefix (the hash-tagged one in cluster mode). A cluster
// client's SCAN reaches one node only, so in cluster mode every master is scanned.
func ownKeys(ctx context.Context, s *SharedState) []string {
	var (
		mu   sync.Mutex
		keys []string
	)
	scan := func(ctx context.Context, c redis.Cmdable) error {
		// "{" and "}" of the cluster hash tag are not glob characters in SCAN MATCH.
		iter := c.Scan(ctx, 0, s.prefix+":*", 500).Iterator()
		for iter.Next(ctx) {
			mu.Lock()
			keys = append(keys, iter.Val())
			mu.Unlock()
		}
		return iter.Err()
	}
	if cc, isCluster := s.c.(*redis.ClusterClient); isCluster {
		_ = cc.ForEachMaster(ctx, func(ctx context.Context, c *redis.Client) error { return scan(ctx, c) })
	} else {
		_ = scan(ctx, s.c)
	}
	return keys
}

// realRedisPair is sharedSchedPair on a real Redis: two replicas, each with its own client.
func realRedisPair(t *testing.T) (*SharedState, *env, *env) {
	t.Helper()
	return realRedisPairWith(t, func(c *Config) {
		c.ModelVRAMGB = map[string]float64{"m": 6, "m2": 6}
		c.MetricsToken = metricsToken
	})
}

// realRedisPairWith is realRedisPair with the gateway config changed by mod.
func realRedisPairWith(t *testing.T, mod func(*Config)) (*SharedState, *env, *env) {
	t.Helper()
	s, prefix := realRedis(t)
	url := os.Getenv("P2P_TEST_REDIS_URL")
	mk := func() *env {
		e := setup(t, mod)
		rs, err := NewSharedState(url, os.Getenv("P2P_TEST_REDIS_MODE"), prefix)
		if err != nil {
			t.Fatalf("real Redis: %v", err)
		}
		if err := e.gw.UseSharedState(rs); err != nil { // gw.Close closes rs
			t.Fatal(err)
		}
		return e
	}
	return s, mk(), mk()
}

// redisNowMs is the Redis server clock in ms, the clock the scripts use.
func redisNowMs(t *testing.T, s *SharedState) int64 {
	t.Helper()
	ctx, cancel := s.ctx()
	defer cancel()
	tm, err := s.c.Time(ctx).Result()
	if err != nil {
		t.Fatal(err)
	}
	return tm.UnixMilli()
}

func TestRealRedisSharedVRAMAcrossReplicas(t *testing.T) {
	_, a, b := realRedisPair(t)
	checkSharedVRAMAcrossReplicas(t, a, b)
}

func TestRealRedisVRAMScript(t *testing.T) {
	s, _ := realRedis(t)
	ctx := context.Background()
	id := "0123456789abcdef"

	// Weights count once per model per device ("m" and "m:latest" are one model), context adds up.
	l1, ok, err := s.AcquireVRAM(id, 0, "m", 6, 2, 10)
	if err != nil || !ok {
		t.Fatalf("first: %v %v", ok, err)
	}
	l2, ok, err := s.AcquireVRAM(id, 0, "m:latest", 6, 2, 10)
	if err != nil || !ok {
		t.Fatalf("6 + 2 + 2 = 10 GB fits a 10 GB device: %v %v", ok, err)
	}
	if _, ok, err := s.AcquireVRAM(id, 0, "m", 6, 0.001, 10); ok || err != nil {
		t.Fatalf("one more milli-GB of context must not fit: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.AcquireVRAM(id, 0, "m2", 0.001, 0, 10); ok || err != nil {
		t.Fatalf("a second model on a full device must not fit: ok=%v err=%v", ok, err)
	}
	if held, n, err := s.vramHeld(id, 0); err != nil || held != 10 || n != 2 {
		t.Fatalf("held: %v GB, %d leases, %v", held, n, err)
	}
	l3, ok, _ := s.AcquireVRAM(id, 1, "m2", 6, 0, 10)
	if !ok {
		t.Fatal("another device of the same node is accounted separately")
	}
	l3.Release()

	// Expiry and renewal use the Redis clock: the reservation's score is now + leaseTTL,
	// the set itself expires after twice that, and the renew script moves the score on.
	set := s.vramSet(id, 0)
	now := redisNowMs(t, s)
	score, err := s.c.ZScore(ctx, set, l1.id).Result()
	if err != nil || int64(score) < now+leaseTTL.Milliseconds()-2000 || int64(score) > now+leaseTTL.Milliseconds()+2000 {
		t.Fatalf("reservation expiry %v, Redis now %d, err %v", score, now, err)
	}
	if pttl, err := s.c.PTTL(ctx, set).Result(); err != nil || pttl <= leaseTTL || pttl > 2*leaseTTL {
		t.Fatalf("set TTL %v, err %v", pttl, err)
	}
	time.Sleep(20 * time.Millisecond)
	if got, err := leaseRenewLua.Run(ctx, s.c, []string{set}, l1.id, leaseTTL.Milliseconds()).Int(); err != nil || got != 1 {
		t.Fatalf("renew: %d %v", got, err)
	}
	if again, _ := s.c.ZScore(ctx, set, l1.id).Result(); again <= score {
		t.Fatalf("renew did not move the expiry: %v -> %v", score, again)
	}
	// The renew script never re-creates a released reservation (ZADD XX).
	l2.Release()
	if got, err := leaseRenewLua.Run(ctx, s.c, []string{set}, l2.id, leaseTTL.Milliseconds()).Int(); err != nil || got != 0 {
		t.Fatalf("renew of a released reservation: %d %v (want 0)", got, err)
	}
	if _, err := s.c.ZScore(ctx, set, l2.id).Result(); err != redis.Nil {
		t.Fatalf("a released reservation came back: %v", err)
	}

	// A reservation of a crashed replica that has expired no longer holds memory, and the
	// script drops it.
	l1.Release()
	dead := randHex(16) + "|" + modelHash("big") + "|10000|0"
	if err := s.c.ZAdd(ctx, set, redis.Z{Score: float64(redisNowMs(t, s) - 1), Member: dead}).Err(); err != nil {
		t.Fatal(err)
	}
	l4, ok, err := s.AcquireVRAM(id, 0, "m2", 10, 0, 10)
	if err != nil || !ok {
		t.Fatalf("an expired 10 GB reservation must not block the device: %v %v", ok, err)
	}
	if _, err := s.c.ZScore(ctx, set, dead).Result(); err != redis.Nil {
		t.Fatalf("the expired reservation was not dropped: %v", err)
	}
	l4.Release()

	// A member the script cannot parse makes the total unknown: error, nothing added.
	future := float64(redisNowMs(t, s) + time.Hour.Milliseconds())
	for _, bad := range []string{"garbage", "ab|cd|12|x", "ab|cd|-1|0", "ab|cd|1|2|3", "ab|zz|1|0"} {
		_ = s.c.Del(ctx, set).Err()
		if err := s.c.ZAdd(ctx, set, redis.Z{Score: future, Member: bad}).Err(); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := s.AcquireVRAM(id, 0, "m", 1, 0, 10); ok || err != ErrSharedVRAMCorrupt {
			t.Fatalf("corrupt member %q: ok=%v err=%v", bad, ok, err)
		}
		if n, _ := s.c.ZCard(ctx, set).Result(); n != 1 {
			t.Fatalf("corrupt member %q: %d members after a refused acquire", bad, n)
		}
	}
	_ = s.c.Del(ctx, set).Err()

	// The cap bounds one device's reservations (CWE-770), even with room left.
	capSet := s.vramSet("fedcba9876543210", 0)
	pipe := s.c.Pipeline()
	for i := 0; i < maxVRAMLeases; i++ {
		pipe.ZAdd(ctx, capSet, redis.Z{Score: future, Member: randHex(16) + "|" + modelHash("m") + "|0|0"})
	}
	if _, err := pipe.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.AcquireVRAM("fedcba9876543210", 0, "m", 1, 0, 10); ok || err != nil {
		t.Fatalf("over the reservation cap: ok=%v err=%v", ok, err)
	}

	// Key names and members carry neither the node ID nor the model name (CWE-74).
	for _, k := range ownKeys(ctx, s) {
		if strings.Contains(k, id) {
			t.Fatalf("node id in a key name: %s", k)
		}
	}
}

func TestRealRedisAdminStates(t *testing.T) {
	s, a, b := realRedisPair(t)
	ctx := context.Background()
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
	set := func(e *env, st string) int {
		return e.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": st}).status
	}
	sync(b)

	// Drain through A reaches B; clear through B reaches A.
	eq(t, set(a, StateDraining), 200, "drain on A")
	sync(b)
	eq(t, state(b), StateDraining, "B drained after refresh")
	eq(t, b.call("POST", "/v1/chat/completions", adminKey, chat("hi", nil)).status, 503, "B sends no work to a drained node")
	eq(t, set(b, StateReady), 200, "clear on B")
	sync(a)
	eq(t, state(a), StateReady, "A ready after refresh")
	eq(t, a.call("POST", "/v1/chat/completions", adminKey, chat("hi", nil)).status, 200, "A routes again")

	// The stored value is "<state>|<Redis ms>" on the Redis clock.
	v, err := s.c.HGet(ctx, s.adminHash(), "n1").Result()
	if err != nil || !adminMarkRe.MatchString(v) || !strings.HasPrefix(v, StateReady+"|") {
		t.Fatalf("stored mark %q, err %v", v, err)
	}
	at, _ := strconv.ParseInt(strings.TrimPrefix(v, StateReady+"|"), 10, 64)
	if now := redisNowMs(t, s); at > now || at < now-60_000 {
		t.Fatalf("mark time %d is not the Redis clock (now %d)", at, now)
	}

	// The next write prunes ready marks older than adminReadyKeep and values it cannot
	// parse, and keeps a recent ready mark and an old drain.
	old := strconv.FormatInt(redisNowMs(t, s)-adminReadyKeep.Milliseconds()-1000, 10)
	if err := s.c.HSet(ctx, s.adminHash(), "stale", "ready|"+old, "junk", "evil", "olddrain", "draining|"+old).Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.SetAdminState("other", StateQuarantined); err != nil || !ok {
		t.Fatalf("set: %v %v", ok, err)
	}
	all, _ := s.c.HGetAll(ctx, s.adminHash()).Result()
	for _, gone := range []string{"stale", "junk"} {
		if _, has := all[gone]; has {
			t.Fatalf("%s was not pruned: %v", gone, all)
		}
	}
	for _, kept := range []string{"n1", "olddrain", "other"} {
		if _, has := all[kept]; !has {
			t.Fatalf("%s was pruned: %v", kept, all)
		}
	}

	// The hash is capped (CWE-770): a new name is refused once it is full; a known one is not.
	pipe := s.c.Pipeline()
	for i := len(all); i < maxAdminStates; i++ {
		pipe.HSet(ctx, s.adminHash(), "fill"+strconv.Itoa(i), "draining|1")
	}
	if _, err := pipe.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.SetAdminState("newnode", StateDraining); ok || err != nil {
		t.Fatalf("a new name past the cap: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.SetAdminState("n1", StateDraining); !ok || err != nil {
		t.Fatalf("a known name at the cap: ok=%v err=%v", ok, err)
	}
	// Above the cap (filled out of band), a replica refuses to load the states at all.
	_ = s.c.HSet(ctx, s.adminHash(), "overflow", "draining|1").Err()
	if _, _, err := s.AdminStates(); err == nil {
		t.Fatal("more than maxAdminStates states must not be loaded")
	}
}

// The replica checks of shared_test.go, on a real Redis in the mode under test. In cluster
// mode these prove the multi-key Lua scripts and MULTI pipelines stay inside one hash slot
// (Redis Cluster answers CROSSSLOT otherwise); in sentinel mode they run on the elected master.

func TestRealRedisKeysUsageAndQuota(t *testing.T) {
	_, a, b := realRedisPairWith(t, nil)
	checkSharedKeysUsageAndQuota(t, a, b)
}

func TestRealRedisRateLimit(t *testing.T) {
	_, a, b := realRedisPairWith(t, sharedRateConfig)
	checkSharedRateLimit(t, a, b)
}

func TestRealRedisRegistry(t *testing.T) {
	s, a, b := realRedisPairWith(t, nil)
	tok, tok2 := checkSharedRegistry(t, a, b)
	// SECURITY: no node token in any key name (CWE-256); values are checked by the miniredis test.
	for _, k := range ownKeys(context.Background(), s) {
		if strings.Contains(k, tok) || strings.Contains(k, tok2) {
			t.Fatal("node token used in a Redis key name")
		}
	}
}

func TestRealRedisJobStatus(t *testing.T) {
	_, a, b := realRedisPairWith(t, nil)
	checkSharedJobStatus(t, a, b)
}

func TestRealRedisConcurrency(t *testing.T) {
	_, a, b := realRedisPairWith(t, sharedConcurrencyConfig)
	checkSharedConcurrency(t, a, b)
}

// TestRealRedisModeKeyNames: in cluster mode every key carries the "{prefix}" hash tag, so
// all of them map to one slot; in the other modes the names are unchanged.
func TestRealRedisModeKeyNames(t *testing.T) {
	s, prefix := realRedis(t)
	if _, _, err := s.AllowRate("ip", "198.51.100.7", 1, 5); err != nil {
		t.Fatal(err)
	}
	want := prefix + ":"
	if os.Getenv("P2P_TEST_REDIS_MODE") == redisModeCluster {
		want = "{" + prefix + "}:"
	}
	keys := ownKeys(context.Background(), s)
	if len(keys) == 0 {
		t.Fatal("no keys written")
	}
	for _, k := range keys {
		if !strings.HasPrefix(k, want) {
			t.Fatalf("key %q does not start with %q", k, want)
		}
	}
}

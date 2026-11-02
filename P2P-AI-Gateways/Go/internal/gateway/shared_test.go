// shared_test.go: two gateway replicas sharing one Redis (miniredis, in-process).
// Proves that rate limits, monthly quotas, usage reports and API keys are enforced
// across replicas, and that a Redis outage degrades safely: rate limits fall back to the
// local limiter (never unlimited) while key lookups and quota checks fail closed.
package gateway

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// sharedPair starts miniredis and two gateways (A, B) attached to it.
func sharedPair(t *testing.T, mod func(*Config)) (*miniredis.Miniredis, *env, *env) {
	t.Helper()
	mr := miniredis.RunT(t)
	mk := func() *env {
		e := setup(t, mod)
		c := redis.NewClient(&redis.Options{Addr: mr.Addr(), ReadTimeout: sharedOpTimeout, WriteTimeout: sharedOpTimeout, MaxRetries: -1})
		t.Cleanup(func() { _ = c.Close() })
		if err := e.gw.UseSharedState(newSharedStateFromClient(c, "test")); err != nil {
			t.Fatal(err)
		}
		return e
	}
	return mr, mk(), mk()
}

func TestSharedKeysUsageAndQuota(t *testing.T) {
	_, a, b := sharedPair(t, nil)
	a.addNode("n1", 24, nil)
	b.addNode("n1", 24, nil)

	k := a.userKey(10) // created on A
	eq(t, b.call("GET", "/v1/usage", k, nil).status, 200, "key from A authenticates on B")
	eq(t, b.call("POST", "/v1/chat/completions", k, chat("a", nil)).status, 200, "first call on B")
	// Usage recorded by B is what A sees, so A enforces the same monthly cap.
	if tot := a.call("GET", "/v1/usage", k, nil).json["total_tokens"]; tot == nil || tot.(float64) <= 0 {
		t.Fatalf("A does not see B's usage: %v", tot)
	}
	eq(t, a.call("POST", "/v1/chat/completions", k, chat("a", nil)).status, 429, "quota shared across replicas")

	// Both replicas list the key; deleting on B revokes it on A immediately.
	id := b.call("GET", "/v1/usage", k, nil).json["key_id"].(string)
	if !strings.Contains(a.call("GET", "/v1/admin/keys", adminKey, nil).text, id) {
		t.Fatal("key missing from A's admin list")
	}
	eq(t, b.call("DELETE", "/v1/admin/keys/"+id, adminKey, nil).status, 200, "delete on B")
	eq(t, a.call("GET", "/v1/usage", k, nil).status, 401, "deleted key rejected on A")
}

func TestSharedRateLimitAcrossReplicas(t *testing.T) {
	_, a, b := sharedPair(t, func(c *Config) { c.KeyRateRPS, c.KeyRateBurst = 0.01, 2 })
	a.addNode("n1", 24, nil)
	b.addNode("n1", 24, nil)
	k := a.userKey(1000000)
	// Burst 2 for the whole deployment: one call on each replica, then the third is limited.
	eq(t, a.call("POST", "/v1/chat/completions", k, chat("a", nil)).status, 200, "A uses token 1")
	eq(t, b.call("POST", "/v1/chat/completions", k, chat("a", nil)).status, 200, "B uses token 2")
	r := a.call("POST", "/v1/chat/completions", k, chat("a", nil))
	eq(t, r.status, 429, "bucket shared, third call limited")
	if r.h.Get("Retry-After") == "" {
		t.Fatal("Retry-After missing")
	}
}

func TestSharedBucketRefillUsesRedisClock(t *testing.T) {
	mr := miniredis.RunT(t)
	c := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer c.Close()
	s := newSharedStateFromClient(c, "t")
	now := time.Unix(1_800_000_000, 0)
	mr.SetTime(now)
	for i := 0; i < 2; i++ {
		if ok, _, err := s.AllowRate("key", "k1", 1, 2); err != nil || !ok {
			t.Fatalf("token %d: ok=%v err=%v", i, ok, err)
		}
	}
	ok, retry, err := s.AllowRate("key", "k1", 1, 2)
	if err != nil || ok || retry <= 0 || retry > 1 {
		t.Fatalf("empty bucket: ok=%v retry=%v err=%v", ok, retry, err)
	}
	mr.SetTime(now.Add(1500 * time.Millisecond)) // 1.5 tokens refilled
	if ok, _, _ := s.AllowRate("key", "k1", 1, 2); !ok {
		t.Fatal("bucket did not refill on the Redis clock")
	}
	// Request-derived IDs are hashed into key names, never used verbatim (CWE-74).
	for _, k := range mr.Keys() {
		if strings.Contains(k, "k1") {
			t.Fatalf("raw id in redis key %q", k)
		}
	}
}

func TestSharedOutageFailsSafe(t *testing.T) {
	mr, a, _ := sharedPair(t, func(c *Config) { c.KeyRateRPS, c.KeyRateBurst = 0.01, 2 })
	a.addNode("n1", 24, nil)
	k := a.userKey(1000000)
	mr.Close() // Redis goes away

	// Created keys live in Redis, so they cannot be verified: fail closed.
	eq(t, a.call("POST", "/v1/chat/completions", k, chat("a", nil)).status, 401, "unverifiable key denied")
	// admin-root is local (from GATEWAY_ADMIN_KEY) and keeps working for recovery.
	eq(t, a.call("GET", "/v1/admin/keys", adminKey, nil).status, 200, "admin still works")
	// Rate limiting degrades to the local limiter, it is never switched off.
	limited := false
	for i := 0; i < 5; i++ {
		if ok, _ := a.gw.keyLimit.Allow("some-key", 0.01, 2); !ok {
			limited = true
		}
	}
	if !limited {
		t.Fatal("rate limit disappeared during Redis outage")
	}
	// Quota cannot be proven during an outage: enforce() denies with 503.
	cap := int64(100)
	if e := a.gw.enforce(&APIKey{ID: "kx", Role: "user", MonthlyCap: &cap}); e == nil || e.status != 503 {
		t.Fatalf("quota check during outage: %+v", e)
	}
	// Creating a key that other replicas could not see is refused.
	if _, _, err := a.gw.Keys.Create("new", "user", nil, nil); err == nil {
		t.Fatal("key created without shared state")
	}
}

func TestSharedImportsLocalStateFile(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	e := setup(t, func(c *Config) { c.StateFile = state })
	_, secret, err := e.gw.Keys.Create("old", "user", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.gw.Keys.Save()

	mr := miniredis.RunT(t)
	e2 := setup(t, func(c *Config) { c.StateFile = state }) // loads the file
	c := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer c.Close()
	if err := e2.gw.UseSharedState(newSharedStateFromClient(c, "test")); err != nil {
		t.Fatal(err)
	}
	eq(t, e2.call("GET", "/v1/usage", secret, nil).status, 200, "file key imported into Redis")
	// The secret itself never reaches Redis, only its SHA-256 digest (CWE-256).
	fields, _ := mr.HKeys("test:keys")
	if len(fields) != 1 {
		t.Fatalf("expected 1 imported key, got %d", len(fields))
	}
	for _, f := range fields {
		if v := mr.HGet("test:keys", f); strings.Contains(v, secret) {
			t.Fatal("secret stored in Redis")
		}
	}
}

func TestRedisConfigValidation(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey = adminKey
		return c
	}
	cases := []struct {
		url, prefix string
		insecure    bool
		ok          bool
	}{
		{"redis://127.0.0.1:6379/0", "p2pgw", false, true},
		{"redis://localhost:6379", "p2pgw", false, true},
		{"rediss://user:s3cret@redis.example:6380/0", "p2pgw", false, true},
		{"redis://user:s3cret@redis.example:6379", "p2pgw", false, false}, // plaintext over the network
		{"redis://redis:6379", "p2pgw", true, true},                       // dev compose
		{"http://redis:6379", "p2pgw", true, false},
		{"redis://", "p2pgw", true, false},
		{"redis://127.0.0.1:6379", "bad prefix!", false, false},
		{"redis://127.0.0.1:6379", "", false, false},
	}
	for _, tc := range cases {
		c := base()
		c.RedisURL, c.RedisPrefix, c.AllowInsecureHTTP = tc.url, tc.prefix, tc.insecure
		err := c.Validate()
		if (err == nil) != tc.ok {
			t.Fatalf("%s prefix=%q insecure=%v: err=%v", tc.url, tc.prefix, tc.insecure, err)
		}
		if err != nil && strings.Contains(err.Error(), "s3cret") {
			t.Fatal("validation error leaks the Redis password")
		}
	}
	// Unreachable Redis at start-up: the gateway refuses to serve (no silent per-replica fallback).
	c := base()
	c.RedisURL = "redis://127.0.0.1:1"
	if g := New(c); g.InitErr() == nil {
		t.Fatal("expected start-up error for unreachable Redis")
	}
}

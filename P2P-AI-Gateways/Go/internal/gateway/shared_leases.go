// shared_leases.go: per-API-key concurrency limits shared by every gateway replica.
//
// Purpose: GATEWAY_MAX_CONCURRENT_PER_KEY caps how many requests one API key may run at the
// same time. Each replica used to count only its own requests, so a key could run N times its
// limit across N replicas. With GATEWAY_REDIS_URL set, every in-flight request of a non-admin
// key now holds a lease in Redis, and a new request is admitted only while the key holds fewer
// leases than the limit, deployment-wide.
//
// How it works: one sorted set per key (name hashed, see SharedState.name) whose members are
// random lease IDs scored by their expiry time on the Redis clock. Acquire is one atomic Lua
// script: drop expired leases, count, add. A request renews its lease every leaseTTL/3 and
// removes it when it ends. A replica that crashes or loses Redis mid-request stops renewing,
// so its leases expire after leaseTTL and the slots come back without operator action.
//
// Trust boundaries: Redis is trusted storage. The key ID only becomes a hashed key name
// (CWE-74), and lease IDs are random, so a client cannot address or release another
// request's lease.
//
// Security controls:
//   - CWE-770 / NIST SC-5: one deployment-wide concurrency budget per key.
//   - CWE-362: check-and-add is a single Lua script, so replicas cannot race past the limit.
//   - CWE-636 / fail closed: if Redis cannot answer, the request is refused with 503
//     (the same rule as quota checks and key lookups), never admitted unlimited.
//   - Expiry on the Redis clock (not replica clocks), so skewed replicas agree.
//
// The global limit (GATEWAY_MAX_CONCURRENT_GLOBAL) intentionally stays per replica: it protects
// this process's own memory, sockets and goroutines, which other replicas do not share.
package gateway

import (
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// leaseTTL is how long a lease survives without renewal. Renewal runs every leaseTTL/3, so a
// healthy request never loses its lease; a crashed replica's leases free up within leaseTTL.
const leaseTTL = 30 * time.Second

// leaseAcquireLua: KEYS[1] lease set; ARGV[1] limit; ARGV[2] lease ID; ARGV[3] TTL in ms.
// Returns 1 when the lease was added, 0 when the key is at its limit.
var leaseAcquireLua = redis.NewScript(`
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then return 0 end
local ttl = tonumber(ARGV[3])
redis.call('ZADD', KEYS[1], now + ttl, ARGV[2])
redis.call('PEXPIRE', KEYS[1], ttl * 2)
return 1
`)

// leaseRenewLua: KEYS[1] lease set; ARGV[1] lease ID; ARGV[2] TTL in ms.
// Returns 1 when renewed, 0 when the lease no longer exists (it expired).
var leaseRenewLua = redis.NewScript(`
if redis.call('ZSCORE', KEYS[1], ARGV[1]) == false then return 0 end
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local ttl = tonumber(ARGV[2])
redis.call('ZADD', KEYS[1], 'XX', now + ttl, ARGV[1])
redis.call('PEXPIRE', KEYS[1], ttl * 2)
return 1
`)

// Lease is one admitted request's slot in a shared concurrency budget.
type Lease struct {
	s       *SharedState
	set, id string
	what    string // for the renewal warning: "concurrency lease" or "memory reservation"
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

func (s *SharedState) leaseSet(scope, id string) string { return s.name("lease:"+scope, id) }

// AcquireLease takes one of `limit` deployment-wide slots for (scope, id). It returns
// (nil, false, nil) when all slots are taken, and an error when Redis cannot answer, which
// callers must treat as "not admitted" (fail closed). A non-nil lease renews itself in the
// background until Release is called.
func (s *SharedState) AcquireLease(scope, id string, limit int) (*Lease, bool, error) {
	if limit <= 0 {
		return nil, false, nil // a limit of 0 admits nothing (deny by default)
	}
	set := s.leaseSet(scope, id)
	lid := randHex(16) // SECURITY: unguessable, so no one can renew or release another request's lease
	ctx, cancel := s.ctx()
	defer cancel()
	got, err := leaseAcquireLua.Run(ctx, s.c, []string{set}, limit, lid, leaseTTL.Milliseconds()).Int()
	if err != nil {
		return nil, false, err
	}
	if got != 1 {
		return nil, false, nil
	}
	l := &Lease{s: s, set: set, id: lid, what: "concurrency lease", stop: make(chan struct{}), done: make(chan struct{})}
	go l.renew()
	return l, true, nil
}

// renew keeps the lease alive while the request runs. A failed or lost renewal is logged
// once; the request itself is not interrupted (its slot then frees up after leaseTTL).
func (l *Lease) renew() {
	defer close(l.done)
	tick := time.NewTicker(leaseTTL / 3)
	defer tick.Stop()
	warned := false
	for {
		select {
		case <-l.stop:
			return
		case <-tick.C:
			ctx, cancel := l.s.ctx()
			ok, err := leaseRenewLua.Run(ctx, l.s.c, []string{l.set}, l.id, leaseTTL.Milliseconds()).Int()
			cancel()
			if (err != nil || ok != 1) && !warned {
				warned = true
				reason := "lease expired"
				if err != nil {
					reason = sanitizeRedisErr(err)
				}
				// No IDs, keys or model names in the line (CWE-532): only what kind of lease and why.
				log.Printf("gateway: %s renewal failed (%s); it is freed after %s", l.what, reason, leaseTTL)
			}
		}
	}
}

// Release stops renewal and removes the lease. Safe to call more than once and on nil.
func (l *Lease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		close(l.stop)
		<-l.done
		ctx, cancel := l.s.ctx()
		defer cancel()
		if err := l.s.c.ZRem(ctx, l.set, l.id).Err(); err != nil {
			// Not fatal: the lease expires on its own after leaseTTL.
			log.Printf("gateway: concurrency lease release failed (%s); it expires after %s", sanitizeRedisErr(err), leaseTTL)
		}
	})
}

// leaseCount reports the live leases for (scope, id) on the Redis clock (tests and status).
func (s *SharedState) leaseCount(scope, id string) (int, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	t, err := s.c.Time(ctx).Result()
	if err != nil {
		return 0, err
	}
	n, err := s.c.ZCount(ctx, s.leaseSet(scope, id), "("+strconv.FormatInt(t.UnixMilli(), 10), "+inf").Result()
	return int(n), err
}

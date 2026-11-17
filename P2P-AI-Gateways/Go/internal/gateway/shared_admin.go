// shared_admin.go: the admin audit trail and usage history in Redis, so that with GATEWAY_REDIS_URL every
// replica's admin page shows one trail and one chart for the whole deployment (admin_observe.go).
//
// Redis layout (P = the configured prefix; names are fixed, never request-derived):
//
//	P:audit:change, P:audit:denied, P:audit:fed   LIST  JSON audit events, newest first, trimmed to the ring size,
//	                                              expiring after the retention (GATEWAY_ADMIN_HISTORY_DAYS)
//	P:usagehist:<hour>                            HASH  t = tokens, r = requests, k:<key id> = tokens; expires after
//	                                              the 7 day window plus a day
//
// Security controls:
//   - Same content rules as the local trail: method, path, key id, address, status; never bodies or secrets (CWE-532).
//   - Bounded: lists are trimmed on every push, hashes hold at most usageKeysPerHr key fields plus "other" (a Lua
//     script enforces it), everything expires (CWE-770, NIST AU-4).
//   - Everything read back is decoded strictly, size-capped and clipped, and unknown kinds are dropped, so a
//     tampered record cannot crash the page or smuggle markup (the page writes it with textContent anyway; CWE-20).
//   - A Redis error never fails a request: writes are logged (at most once a minute) and the local rings stay the
//     source for the page until Redis answers again.
package gateway

import (
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	auditRecordMaxBytes = 2 << 10
	usageHistTTL        = (usageHours/24 + 1) * 24 * time.Hour
)

func (s *SharedState) auditList(kind string) string { return s.prefix + ":audit:" + kind }

var auditKinds = map[string]string{"change": "change", "denied": "denied", "federation": "fed"}

// PushAudit adds one event to its list, trims the list to max and sets its expiry to ttl.
func (s *SharedState) PushAudit(ev auditEvent, max int, ttl time.Duration) error {
	list, known := auditKinds[ev.Kind]
	if !known {
		return errors.New("unknown audit kind")
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	ctx, cancel := s.ctx()
	defer cancel()
	key := s.auditList(list)
	pipe := s.c.Pipeline()
	pipe.LPush(ctx, key, b)
	pipe.LTrim(ctx, key, 0, int64(max)-1)
	pipe.Expire(ctx, key, ttl)
	_, err = pipe.Exec(ctx)
	return err
}

// ListAudit returns up to n events from all three lists, newest first, dropping events older than oldest (unix s).
func (s *SharedState) ListAudit(n int, oldest int64) ([]auditEvent, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	var all []auditEvent
	for _, list := range []string{"change", "denied", "fed"} {
		raw, err := s.c.LRange(ctx, s.auditList(list), 0, int64(n)-1).Result()
		if err != nil {
			return nil, err
		}
		for _, r := range raw {
			if len(r) > auditRecordMaxBytes {
				continue
			}
			var e auditEvent
			if json.Unmarshal([]byte(r), &e) != nil || e.At < oldest {
				continue
			}
			if _, known := auditKinds[e.Kind]; !known {
				continue
			}
			e.Path, e.KeyID, e.IP, e.Method, e.Replica, e.Subject = clip(e.Path, auditPathMax), clip(e.KeyID, 64), clip(e.IP, 64), clip(e.Method, 16), clip(e.Replica, 128), clip(e.Subject, 64)
			all = append(all, e)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At > all[j].At })
	if len(all) > n {
		all = all[:n]
	}
	return all, nil
}

func (s *SharedState) usageHistKey(hour int64) string {
	return s.prefix + ":usagehist:" + strconv.FormatInt(hour, 10)
}

// usageAddLua adds one hour's deltas. ARGV: tokens, requests, max key fields, ttl seconds, then (key id, tokens) pairs.
// A key id that is new when the hash already holds the maximum is counted as "other".
var usageAddLua = redis.NewScript(`
redis.call('HINCRBY', KEYS[1], 't', ARGV[1])
redis.call('HINCRBY', KEYS[1], 'r', ARGV[2])
for i = 5, #ARGV, 2 do
  local f = 'k:' .. ARGV[i]
  if redis.call('HEXISTS', KEYS[1], f) == 0 and redis.call('HLEN', KEYS[1]) >= tonumber(ARGV[3]) + 3 then f = 'k:other' end
  redis.call('HINCRBY', KEYS[1], f, ARGV[i + 1])
end
redis.call('EXPIRE', KEYS[1], ARGV[4])
return 1`)

// AddUsage adds the given hourly deltas.
func (s *SharedState) AddUsage(deltas map[int64]*usageBucket) error {
	ctx, cancel := s.ctx()
	defer cancel()
	for hour, b := range deltas {
		args := []any{b.tokens, b.requests, usageKeysPerHr, int64(usageHistTTL / time.Second)}
		for k, v := range b.byKey {
			args = append(args, k, v)
		}
		if err := usageAddLua.Run(ctx, s.c, []string{s.usageHistKey(hour)}, args...).Err(); err != nil {
			return err
		}
		if len(b.byModel) == 0 {
			continue
		}
		// Per-model totals in their own hash (same script, its own cap); its 't' and 'r' fields are not read.
		margs := []any{b.tokens, b.requests, usageModelsPerHr, int64(usageHistTTL / time.Second)}
		for m, v := range b.byModel {
			margs = append(margs, m, v)
		}
		if err := usageAddLua.Run(ctx, s.c, []string{s.usageHistKey(hour) + ":m"}, margs...).Err(); err != nil {
			return err
		}
	}
	return nil
}

// UsageWindow reads the last hours hourly buckets (hour start -> totals).
func (s *SharedState) UsageWindow(hours int) (map[int64]*usageBucket, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	now := time.Now().Unix() / 3600 * 3600
	pipe := s.c.Pipeline()
	cmds := make(map[int64]*redis.MapStringStringCmd, hours)
	mcmds := make(map[int64]*redis.MapStringStringCmd, hours)
	for i := 0; i < hours; i++ {
		t := now - int64(i)*3600
		cmds[t] = pipe.HGetAll(ctx, s.usageHistKey(t))
		mcmds[t] = pipe.HGetAll(ctx, s.usageHistKey(t)+":m")
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	out := make(map[int64]*usageBucket, hours)
	for t, c := range cmds {
		m, err := c.Result()
		if err != nil || len(m) == 0 || len(m) > usageKeysPerHr+4 {
			continue
		}
		b := &usageBucket{byKey: map[string]int64{}}
		b.tokens, _ = strconv.ParseInt(m["t"], 10, 64)
		b.requests, _ = strconv.ParseInt(m["r"], 10, 64)
		for f, v := range m {
			if id, ok := strings.CutPrefix(f, "k:"); ok {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
					b.byKey[clip(id, 64)] = n
				}
			}
		}
		// SECURITY: model names from Redis are checked like new ones; a bloated hash is skipped (CWE-20, CWE-400).
		if mm, err := mcmds[t].Result(); err == nil && len(mm) > 0 && len(mm) <= usageModelsPerHr+4 {
			for f, v := range mm {
				name, ok := strings.CutPrefix(f, "k:")
				if !ok || (name != "other" && !explainModelRe.MatchString(name)) {
					continue
				}
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
					mergeModels(b, map[string]int64{name: n})
				}
			}
		}
		out[t] = b
	}
	return out, nil
}

// usageHistoryView is the history for the admin page: every replica's with shared state, otherwise (or when Redis
// cannot answer) this replica's.
func (g *Gateway) usageHistoryView(hours int) Map {
	if g.shared == nil {
		return g.usageHist.view(hours)
	}
	win, err := g.shared.UsageWindow(max(1, min(hours, usageHours)))
	if err != nil {
		g.sharedAdminLog("usage history read", err)
		return g.usageHist.view(hours)
	}
	g.usageHist.mu.Lock() // add this replica's deltas that are not in Redis yet
	for t, p := range g.usageHist.pending {
		b := win[t]
		if b == nil {
			b = &usageBucket{byKey: map[string]int64{}}
			win[t] = b
		}
		b.tokens += p.tokens
		b.requests += p.requests
		for k, v := range p.byKey {
			b.byKey[k] += v
		}
		mergeModels(b, p.byModel)
	}
	g.usageHist.mu.Unlock()
	return buildUsageView(hours, win, false)
}

// flushUsageHistory writes this replica's new usage deltas to Redis (maintenance tick and shutdown).
func (g *Gateway) flushUsageHistory() {
	if g.shared == nil {
		return
	}
	p := g.usageHist.takePending()
	if len(p) == 0 {
		return
	}
	if err := g.shared.AddUsage(p); err != nil {
		g.usageHist.restorePending(p)
		g.sharedAdminLog("usage history write", err)
	}
}

// auditAdd records an event locally and, with shared state, in Redis (best effort, off the request path).
func (g *Gateway) auditAdd(ev auditEvent) {
	if g.shared != nil {
		ev.Replica = g.Cfg.GatewayID
		ring := auditChangesMax
		if ev.Kind != "change" {
			ring = auditDeniedMax
		}
		ttl := time.Duration(g.historyDays()) * 24 * time.Hour
		s := g.shared
		go func() {
			if err := s.PushAudit(ev, ring, ttl); err != nil {
				g.sharedAdminLog("audit write", err)
			}
		}()
	}
	g.audit.add(ev)
}

// auditView is the trail for the admin page: every replica's with shared state, otherwise this replica's.
// The second result says the trail is this replica's only.
func (g *Gateway) auditView(n int) ([]auditEvent, bool) {
	if g.shared != nil {
		ev, err := g.shared.ListAudit(n, time.Now().Unix()-g.historyDays()*86400)
		if err == nil {
			return ev, false
		}
		g.sharedAdminLog("audit read", err)
	}
	return g.audit.view(n), true
}

// sharedAdminLog logs a Redis problem with the admin history at most once a minute.
func (g *Gateway) sharedAdminLog(what string, err error) {
	now := time.Now().UnixNano()
	if last := g.adminLogAt.Load(); now-last < int64(time.Minute) || !g.adminLogAt.CompareAndSwap(last, now) {
		return
	}
	log.Printf("gateway: %s failed (%s); the admin page shows this replica only until Redis answers", what, sanitizeRedisErr(err))
}

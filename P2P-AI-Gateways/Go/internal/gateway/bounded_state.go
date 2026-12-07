package gateway

// bounded_state.go -- helpers for bounded maps that hold security state (rate limits, lockouts, pacing, quotas):
// ADR-053 step 4, the Go side of findings P7-S1..S3 (built in TypeScript on 2026-12-03).
//
// Rule (ADR-053): a bounded map of rate, pacing or quota state may EVICT entries that no longer matter, or the
// least recently used ones, and may REFUSE new keys (fail closed). It may never CLEAR, because a clear lets one
// client that sprays fresh keys (addresses) reset every other client's budget or lockout at once.
//
// Inputs / trust boundaries: map keys are derived from client addresses (attacker-chosen within the address
// space they control). Nothing here reads request data directly.
//
// Security:
//   - evictOldest drops only the least recently used share of a full map (CWE-770 memory bound kept, NIST SC-5
//     availability kept, no global reset; NIST AC-7 lockouts survive floods).
//   - rateKey counts an IPv6 address by its /64, so one subscriber or VPS (2^64 addresses) is one source for
//     per-source limits and lockouts, as in the TypeScript directory's rateKey (CWE-770, NIST SC-5). Exact-address
//     checks (own-address, allow-lists, logs) keep using the full address.
//   - Eviction runs only when a map is full and removes 1/evictShare of it at once, so its O(n log n) cost is paid
//     at most once per n/evictShare new keys (amortised O(log n) per insert; no CPU amplification, CWE-400).
// Dependencies: Go standard library only (net/netip, sort).

import (
	"net/netip"
	"sort"
)

// evictShare is the part of a full map that evictOldest frees in one go (1/8).
const evictShare = 8

// evictOldest removes the least recently used 1/evictShare of m (at least one entry), judged by lastUse.
// m: the full map; lastUse: returns an entry's last-use time in any monotonic unit (bigger = more recent).
// Returns how many entries were removed. Caller holds the map's lock.
// Security: ADR-053 -- evicts the stalest entries only; the most recently active clients keep their state.
func evictOldest[K comparable, V any](m map[K]V, lastUse func(V) float64) int {
	n := len(m) / evictShare
	if n < 1 {
		n = 1
	}
	if len(m) == 0 {
		return 0
	}
	ages := make([]float64, 0, len(m))
	for _, v := range m {
		ages = append(ages, lastUse(v))
	}
	sort.Float64s(ages)
	cutoff := ages[n-1] // the n-th smallest last-use time
	removed := 0
	for k, v := range m {
		// Ties at the cutoff are removed only until n entries are gone, so the share stays bounded.
		if removed < n && lastUse(v) <= cutoff {
			delete(m, k)
			removed++
		}
	}
	return removed
}

// rateKey is the key per-source limits and lockouts count against.
// ip: a client address as clientIP returns it. Returns an IPv4 address unchanged; for IPv6, its /64 prefix in
// canonical form ("2001:db8:1:2::/64"); anything that is not an address unchanged (it then only ever matches itself).
// Security: see the file header (ADR-053 rule 2).
func rateKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("") // SECURITY: a zone must not make one host look like many (CWE-770)
	if a.Is4() {
		return a.String()
	}
	p, err := a.Prefix(64)
	if err != nil {
		return ip
	}
	return p.String()
}

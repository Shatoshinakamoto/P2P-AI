package gateway

// enroll_limits.go -- daily limits on new open-enrolled nodes per address and per address range (rank 9c of the
// roadmap; design docs/public-network.md section 5 "Enrollment limits"; docs/features/open-enrollment.md section 2.1).
//
// Purpose: open enrollment (GATEWAY_NODE_OPEN_ENROLLMENT) lets strangers attach nodes without the token, capped at
// GATEWAY_NODE_OPEN_MAX at once. That cap alone lets one party fill every open slot with fresh keys. These limits
// make fake identities cost addresses: each source address, and each address range, may bring only a few NEW node
// keys a day.
//
//	address  IPv4 /32, IPv6 /64 (one household or host)   GATEWAY_NODE_OPEN_PER_ADDRESS_DAY   default 3
//	range    IPv4 /24, IPv6 /56 (one provider block)       GATEWAY_NODE_OPEN_PER_RANGE_DAY     default 10
//
// A key already counted in the window (a node reconnecting) never counts again. Each window lasts 24 hours from its
// first key. Token holders are not limited (they hold the operator's secret).
//
// Inputs / trust boundaries: the source address is the connection's (or, behind a trusted proxy, the address the
// gateway's client-IP rule accepted); the peer id is the hash of a key the node proved it holds.
//
// Security controls:
//   - Sybil cost (design 5), NIST SC-5, CWE-770: new keys per address and per range per day are bounded.
//   - CWE-400: at most maxEnrollWindows windows and maxEnrollKeys keys in each; expired windows are pruned on use,
//     and when the table is full a new address is refused (fail closed) rather than an old window dropped.
//   - CWE-20: an address that does not parse is refused.
//
// Limits: an attacker with many addresses or ranges is slowed, not stopped (design 11); contributor accounts with
// MFA raise the cost further once they are bound to node keys.
//
// Dependencies: Go standard library only.

import (
	"net/netip"
	"time"
)

const (
	enrollWindow     = 24 * time.Hour
	maxEnrollWindows = 20000
	maxEnrollKeys    = 1000
)

// enrollWin is one address's or range's window: when it started and the keys counted in it.
type enrollWin struct {
	start time.Time
	keys  map[string]bool
}

// enrollLimiter counts new open-enrolled keys per address and per range. Guarded by nodeAttach.mu.
type enrollLimiter struct {
	perAddr, perRange int
	wins              map[netip.Prefix]*enrollWin
}

func newEnrollLimiter(perAddr, perRange int) *enrollLimiter {
	return &enrollLimiter{perAddr: perAddr, perRange: perRange, wins: map[netip.Prefix]*enrollWin{}}
}

// enrollPrefixes returns the address (IPv4 /32, IPv6 /64) and range (IPv4 /24, IPv6 /56) prefixes of ip.
func enrollPrefixes(ip string) (addr, rng netip.Prefix, ok bool) {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return netip.Prefix{}, netip.Prefix{}, false
	}
	a = a.Unmap()
	if a.Is4() {
		addr, _ = a.Prefix(32)
		rng, _ = a.Prefix(24)
	} else {
		addr, _ = a.Prefix(64)
		rng, _ = a.Prefix(56)
	}
	return addr, rng, true
}

// win returns p's live window, starting a new one when there is none or it expired. nil when the table is full.
func (l *enrollLimiter) win(p netip.Prefix, now time.Time) *enrollWin {
	if w := l.wins[p]; w != nil && now.Sub(w.start) < enrollWindow {
		return w
	}
	delete(l.wins, p)
	if len(l.wins) >= maxEnrollWindows {
		for k, w := range l.wins {
			if now.Sub(w.start) >= enrollWindow {
				delete(l.wins, k)
			}
		}
		if len(l.wins) >= maxEnrollWindows {
			return nil
		}
	}
	w := &enrollWin{start: now, keys: map[string]bool{}}
	l.wins[p] = w
	return w
}

// admit reports whether peer id pid may enroll openly from ip now, and counts it when it may. reason is a fixed
// word for the log when it may not ("address", "range", "full", "bad_address"). Caller holds nodeAttach.mu.
func (l *enrollLimiter) admit(ip, pid string, now time.Time) (ok bool, reason string) {
	ap, rp, valid := enrollPrefixes(ip)
	if !valid {
		return false, "bad_address"
	}
	aw, rw := l.win(ap, now), l.win(rp, now)
	if aw == nil || rw == nil {
		return false, "full"
	}
	if aw.keys[pid] && rw.keys[pid] {
		return true, "" // this key was counted already: a reconnect
	}
	switch {
	case !aw.keys[pid] && len(aw.keys) >= min(l.perAddr, maxEnrollKeys):
		return false, "address"
	case !rw.keys[pid] && len(rw.keys) >= min(l.perRange, maxEnrollKeys):
		return false, "range"
	}
	aw.keys[pid], rw.keys[pid] = true, true
	return true, ""
}

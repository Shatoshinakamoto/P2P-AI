package reach

// responder.go: a STUN Binding responder for rendezvous services and hubs (decision Q2, 2026-11-16: our own
// rendezvous and hubs answer STUN themselves, public servers are optional).
//
// Purpose: answer "what address do you see me at?" so agents can run the NAT check without telling a third party
// their address.
//
// Inputs / trust boundaries: every datagram is untrusted, from anywhere on the internet.
// Outputs: one Binding success per accepted request, sent back to the datagram's source address only.
//
// Security controls:
//   - CWE-406 (UDP amplification): only well-formed 20-byte Binding requests with no attributes are answered,
//     and the answer is at most 44 bytes, so the reply-to-request ratio is at most 2.2 and bounded by the rate
//     limits below. Anything else is dropped silently (no error replies to spoofed sources).
//   - CWE-400, CWE-770, NIST SC-5: a per-source budget (keyed by /24 for IPv4 and /56 for IPv6, so one host
//     cannot dodge it by changing its port or the last bits of its address) and a global budget per second; the
//     source table is bounded and reset every window.
//   - CWE-532: no address is logged; Stats gives counts only.
//
// Dependencies: Go standard library only.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

// ResponderConfig sets the responder's limits. Zero values take the defaults.
type ResponderConfig struct {
	PerSourcePerSec int // answers per source prefix per second (default 10)
	GlobalPerSec    int // answers per second in total (default 2000)
	MaxSources      int // distinct source prefixes tracked per window (default 65536)
}

// ResponderStats counts what the responder did since it started.
type ResponderStats struct {
	Answered, Dropped, Limited uint64
}

// Responder answers STUN Binding requests on one PacketConn.
type Responder struct {
	cfg                        ResponderConfig
	answered, dropped, limited atomic.Uint64
}

// NewResponder returns a responder with cfg's limits (defaults filled in).
func NewResponder(cfg ResponderConfig) *Responder {
	if cfg.PerSourcePerSec <= 0 {
		cfg.PerSourcePerSec = 10
	}
	if cfg.GlobalPerSec <= 0 {
		cfg.GlobalPerSec = 2000
	}
	if cfg.MaxSources <= 0 {
		cfg.MaxSources = 65536
	}
	return &Responder{cfg: cfg}
}

// Stats returns the counters.
func (r *Responder) Stats() ResponderStats {
	return ResponderStats{Answered: r.answered.Load(), Dropped: r.dropped.Load(), Limited: r.limited.Load()}
}

// sourceKey is the rate-limit bucket of an address: its /24 (IPv4) or /56 (IPv6).
func sourceKey(a netip.Addr) netip.Prefix {
	a = a.Unmap()
	bits := 24
	if a.Is6() {
		bits = 56
	}
	p, _ := a.Prefix(bits)
	return p
}

// Serve answers requests on conn until ctx ends or conn fails. It closes nothing; the caller owns conn.
func (r *Responder) Serve(ctx context.Context, conn net.PacketConn) error {
	go func() { <-ctx.Done(); _ = conn.SetReadDeadline(time.Now()) }()
	buf := make([]byte, MaxMessage+1)
	window := time.Now()
	perSource := make(map[netip.Prefix]int)
	global := 0
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		ua, ok := from.(*net.UDPAddr)
		if !ok {
			r.dropped.Add(1)
			continue
		}
		// SECURITY: answer only an exact 20-byte Binding request without attributes (CWE-406, CWE-20).
		id, isReq := IsBindingRequest(buf[:n])
		if !isReq || n != headerLen {
			r.dropped.Add(1)
			continue
		}
		if now := time.Now(); now.Sub(window) >= time.Second {
			window, global = now, 0
			clear(perSource)
		}
		src := ua.AddrPort()
		key := sourceKey(src.Addr())
		// SECURITY: per-source and global budgets; the table cannot grow without bound (CWE-770).
		if global >= r.cfg.GlobalPerSec || perSource[key] >= r.cfg.PerSourcePerSec ||
			(perSource[key] == 0 && len(perSource) >= r.cfg.MaxSources) {
			r.limited.Add(1)
			continue
		}
		global++
		perSource[key]++
		if _, err := conn.WriteTo(BuildBindingSuccess(id, src), from); err == nil {
			r.answered.Add(1)
		}
	}
}

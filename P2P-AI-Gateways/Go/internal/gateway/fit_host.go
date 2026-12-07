// fit_host.go - NR-15 host bandwidth budget (arena-nexus-engine P2P-AI/08: "sum B_e * r_e <= eta * BW" per host).
//
// Purpose: decode is memory-bandwidth bound. When Ollama and NEXUS run on the same machine as two nodes (or one node
// with both engines), every job in flight on that machine shares the same memory bandwidth, so a node's predicted
// completion time must count the work in flight on its whole host, not only its own. A node says which host it is on
// with an optional `host` field in its fit card: an opaque id (16-64 lower-case hex, for example a hash of the
// `nexus-fit` machine card). The gateway groups nodes by that id AND the address they signed in from, then
// fit routing uses
//
//	wait = host_inflight * out_tokens / decode_rate      (host_inflight = jobs in flight on every node of the host)
//
// which is the per-host budget written as a queue: k concurrent decodes on one bus each get about 1/(k+1) of it.
//
// Inputs / trust boundaries: the host id is an untrusted node claim; the sign-in address is the gateway's own view
// (clientIP, trusted-proxy rule). Outputs: only the order of nodes inside one tier.
//
// Security controls:
//   - A claim can only slow the claimer: it adds other nodes' work to its own wait. To make a victim look busier an
//     attacker would have to claim the victim's id AND sign in from the victim's address, which already means
//     sharing the victim's network (NIST AC-4, CWE-345 limited by the address binding).
//   - Strict shape (hex, length), a bad id is ignored rather than trusted (CWE-20); it grants nothing and changes no
//     trust or licence filter (NIST AC-6). Neither the id nor the address is logged or shown (CWE-200).
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/sha256"
	"encoding/hex"
)

// fitHostID reads the optional card field "host". "" when absent or malformed (never an error: the card is optional).
func fitHostID(card map[string]any) string {
	h, ok := card["host"].(string)
	if !ok || len(h) < 16 || len(h) > 64 {
		return ""
	}
	for _, c := range h {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return ""
		}
	}
	return h
}

// fitHostKey binds a host id to the sign-in address: sha256(id NUL address), hex. "" when either is missing.
func fitHostKey(id, addr string) string {
	if id == "" || addr == "" {
		return ""
	}
	s := sha256.Sum256([]byte(id + "\x00" + addr))
	return hex.EncodeToString(s[:16])
}

// fitHostInflight sums Inflight per host key over every registry node. Caller holds r.mu.
func fitHostInflight(nodes map[string]*Node) map[string]int {
	out := map[string]int{}
	for _, n := range nodes {
		if n.FitHost != "" {
			out[n.FitHost] += n.Inflight
		}
	}
	return out
}

// fitInflightOf is the in-flight count fitTime uses for n: the host's total when n names a host, else its own.
func fitInflightOf(n *Node, host map[string]int) int {
	if n.FitHost != "" && host != nil {
		if v, ok := host[n.FitHost]; ok && v >= n.Inflight {
			return v
		}
	}
	return n.Inflight
}

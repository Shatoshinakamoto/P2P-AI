// settings_shares.go -- opt-in relay for NEXUS settings share codes (GATEWAY_SETTINGS_SHARES, 2026-12-07).
//
// Purpose: a NEXUS settings share code is 16 (or 32) hex digits. It is too short to hold settings, so NEXUS
// encrypts the settings end to end and stores the ciphertext under a lookup id derived one-way from the code
// (nexus-engine claude-rust/core/src/settings_share.rs). This file lets a P2P-AI gateway be that store, so a code
// made on one computer opens on another computer that uses the same gateway.
//
// Protocol (version 1, the same as settings_share.rs):
//
//	PUT    /v1/settings-shares/{id}  body = envelope (<= 256 KiB). Headers X-Share-Expires (unix seconds, at most
//	                                 30 days ahead), X-Share-Max-Uses (0 = until expiry), X-Share-Revoke-Hash (64 hex).
//	                                 201 created, 409 id taken, 413 too large, 507 store full.
//	GET    /v1/settings-shares/{id}  200 envelope (counts one use), 404 unknown / expired / used up.
//	DELETE /v1/settings-shares/{id}  header X-Share-Revoke-Token (32 hex): 204 removed, 403 wrong token, 404.
//
// Modes: off (default, 404 for every share route), open (no API key needed; for a home or LAN gateway) and keys (an
// API key of this gateway is needed for every share route).
//
// Inputs: untrusted requests. Outputs: stored ciphertext; nothing is ever decrypted here.
// Trust boundaries: the gateway never sees the code, the key or the passphrase: only a 128-bit id and ciphertext
// (end-to-end encryption, NIST SC-8/SC-28). Anyone who can read this process's memory learns only ciphertext.
//
// Security controls:
//   - CWE-20: ids must be 32 lower-case hex, the revoke hash 64 hex, numbers in range; bodies capped (CWE-400).
//   - CWE-770 / NIST SC-5: at most GATEWAY_SETTINGS_SHARES_MAX shares and 64 MiB in total; requests already passed
//     the gateway's per-IP limiter and lock-out; at most 30 PUTs per address per hour in open mode.
//   - CWE-640 / CWE-208: revoking needs the token whose SHA-256 was stored; compared in constant time.
//   - NIST SI-12: expired and used-up shares are deleted on access and by a sweep; kept in memory only, so a
//     restart forgets every share (documented: shares are short-lived by design).
//   - CWE-532: ids and envelopes are never logged.
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	shareMaxBody      = 256 * 1024
	shareMaxTotal     = 64 * 1024 * 1024
	shareMaxLife      = 30 * 24 * time.Hour
	sharePutsPerHour  = 30
	settingsSharePath = "/v1/settings-shares/"
)

var (
	shareIDRe     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	shareHashRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	shareRevokeRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

type settingsShare struct {
	blob       []byte
	expires    time.Time
	maxUses    int
	uses       int
	revokeHash [32]byte
}

// settingsShares is the in-memory store. now is injectable for tests.
type settingsShares struct {
	mu     sync.Mutex
	items  map[string]*settingsShare
	total  int
	max    int
	puts   map[string][]time.Time // per client address, open mode
	now    func() time.Time
	sweepN int
}

func newSettingsShares(max int) *settingsShares {
	return &settingsShares{items: map[string]*settingsShare{}, puts: map[string][]time.Time{}, max: max, now: time.Now}
}

func (s *settingsShares) dropLocked(id string) {
	if it, ok := s.items[id]; ok {
		s.total -= len(it.blob)
		delete(s.items, id)
	}
}

// sweepLocked deletes expired shares (every 64 calls, and when the store is full).
func (s *settingsShares) sweepLocked(force bool) {
	s.sweepN++
	if !force && s.sweepN%64 != 0 {
		return
	}
	now := s.now()
	for id, it := range s.items {
		if !now.Before(it.expires) {
			s.dropLocked(id)
		}
	}
	for ip, ts := range s.puts {
		keep := ts[:0]
		for _, t := range ts {
			if now.Sub(t) < time.Hour {
				keep = append(keep, t)
			}
		}
		if len(keep) == 0 {
			delete(s.puts, ip)
		} else {
			s.puts[ip] = keep
		}
	}
}

// settingsShareRoute serves /v1/settings-shares/{id}; mode is "open" or "keys".
func (g *Gateway) settingsShareRoute(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if g.shares == nil {
		return newErr(404, "not found", "not_found")
	}
	if g.Cfg.SettingsShares == "keys" {
		if _, e := g.auth(ip, r, false); e != nil {
			return e
		}
	}
	id := strings.TrimPrefix(r.URL.Path, settingsSharePath)
	if !shareIDRe.MatchString(id) {
		return newErr(400, "invalid share id", "invalid_request")
	}
	s := g.shares
	switch r.Method {
	case http.MethodPut:
		exp, err1 := strconv.ParseInt(r.Header.Get("X-Share-Expires"), 10, 64)
		uses, err2 := strconv.Atoi(r.Header.Get("X-Share-Max-Uses"))
		rh := r.Header.Get("X-Share-Revoke-Hash")
		now := s.now()
		expires := time.Unix(exp, 0)
		if err1 != nil || err2 != nil || uses < 0 || uses > 1000 || !shareHashRe.MatchString(rh) ||
			!expires.After(now) || expires.Sub(now) > shareMaxLife+time.Minute {
			return newErr(400, "invalid share headers", "invalid_request")
		}
		// SECURITY: read at most shareMaxBody+1 bytes (CWE-400).
		body, err := io.ReadAll(io.LimitReader(r.Body, shareMaxBody+1))
		if err != nil {
			return newErr(400, "could not read body", "invalid_request")
		}
		if len(body) > shareMaxBody {
			return newErr(413, "share too large", "too_large")
		}
		if len(body) < 40 || string(body[:3]) != "NXE" {
			// Only NEXUS envelopes are kept (magic "NXE"), so the relay is not a general file drop.
			return newErr(400, "not a settings envelope", "invalid_request")
		}
		var h [32]byte
		hb, _ := hex.DecodeString(rh)
		copy(h[:], hb)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.sweepLocked(false)
		if g.Cfg.SettingsShares == "open" {
			// SECURITY: per-address PUT budget in open mode (NIST SC-5).
			if len(s.puts[ip]) >= sharePutsPerHour {
				s.sweepLocked(true)
				if len(s.puts[ip]) >= sharePutsPerHour {
					return newErr(429, "too many shares from this address", "rate_limit_exceeded")
				}
			}
		}
		if _, taken := s.items[id]; taken {
			return newErr(409, "share id taken", "conflict")
		}
		if len(s.items) >= s.max || s.total+len(body) > shareMaxTotal {
			s.sweepLocked(true)
			if len(s.items) >= s.max || s.total+len(body) > shareMaxTotal {
				return newErr(507, "share store full", "insufficient_storage")
			}
		}
		s.items[id] = &settingsShare{blob: body, expires: expires, maxUses: uses, revokeHash: h}
		s.total += len(body)
		if g.Cfg.SettingsShares == "open" {
			s.puts[ip] = append(s.puts[ip], now)
		}
		w.WriteHeader(http.StatusCreated)
		return nil
	case http.MethodGet:
		s.mu.Lock()
		it, found := s.items[id]
		if found && (!s.now().Before(it.expires) || (it.maxUses > 0 && it.uses >= it.maxUses)) {
			s.dropLocked(id)
			found = false
		}
		var blob []byte
		if found {
			it.uses++
			blob = it.blob
			if it.maxUses > 0 && it.uses >= it.maxUses {
				s.dropLocked(id)
			}
		}
		s.mu.Unlock()
		if !found {
			return newErr(404, "no such share", "not_found")
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(blob)
		return nil
	case http.MethodDelete:
		tok := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Share-Revoke-Token")))
		if !shareRevokeRe.MatchString(tok) {
			return newErr(400, "invalid revoke token", "invalid_request")
		}
		sum := sha256.Sum256([]byte(tok))
		s.mu.Lock()
		defer s.mu.Unlock()
		it, found := s.items[id]
		if !found {
			return newErr(404, "no such share", "not_found")
		}
		// SECURITY: constant-time comparison of the stored hash (CWE-208).
		if subtle.ConstantTimeCompare(sum[:], it.revokeHash[:]) != 1 {
			g.fails.Failure(ip)
			return newErr(403, "wrong revoke token", "forbidden")
		}
		s.dropLocked(id)
		w.WriteHeader(http.StatusNoContent)
		return nil
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
}

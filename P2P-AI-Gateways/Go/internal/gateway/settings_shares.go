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
//   - NIST SI-12: expired and used-up shares are deleted on access and by a sweep. Memory only by default (a restart
//     forgets every share); with GATEWAY_SETTINGS_SHARES_DIR each share is also kept as two owner-only files
//     (<id>.nxe ciphertext, <id>.json expiry/uses/revoke hash) in a 0700 folder, written atomically, so shares
//     survive a restart. Files hold nothing the gateway could decrypt (NIST SC-28). A share whose use count cannot
//     be saved is deleted rather than served again after a restart (fail closed, CWE-636).
//   - CWE-532: ids and envelopes are never logged.
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	dir    string // "" = memory only
}

// shareMeta is the <id>.json file next to <id>.nxe (only with GATEWAY_SETTINGS_SHARES_DIR).
type shareMeta struct {
	V          int    `json:"v"`
	Expires    int64  `json:"expiresAt"`
	MaxUses    int    `json:"maxUses"`
	Uses       int    `json:"uses"`
	RevokeHash string `json:"revokeHash"`
}

// openDir turns on the disk copy: creates the folder owner-only, loads every valid share and deletes expired,
// used-up, damaged or over-cap ones. Returns how many shares were loaded.
func (s *settingsShares) openDir(dir string) (int, error) {
	// SECURITY: owner-only folder (CWE-732); refuse a symlink in place of it (CWE-59).
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return 0, errors.New("not a folder")
	}
	_ = os.Chmod(dir, 0o700)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir = dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	now := s.now()
	for _, e := range entries {
		name := e.Name()
		id, isMeta := strings.CutSuffix(name, ".json")
		if !isMeta {
			// Leftover temporary files from an interrupted write, and .nxe files without metadata, go.
			if base, ok := strings.CutSuffix(name, ".nxe"); ok && shareIDRe.MatchString(base) {
				if _, err := os.Stat(filepath.Join(dir, base+".json")); err == nil {
					continue
				}
			}
			if strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".nxe") {
				_ = os.Remove(filepath.Join(dir, name))
			}
			continue
		}
		if !shareIDRe.MatchString(id) || !e.Type().IsRegular() {
			continue
		}
		it, ok := s.readShareLocked(id)
		if !ok || !now.Before(it.expires) || (it.maxUses > 0 && it.uses >= it.maxUses) ||
			len(s.items) >= s.max || s.total+len(it.blob) > shareMaxTotal {
			s.removeFilesLocked(id)
			continue
		}
		s.items[id] = it
		s.total += len(it.blob)
	}
	return len(s.items), nil
}

// readShareLocked reads one share's two files with size caps and the same checks as a PUT.
func (s *settingsShares) readShareLocked(id string) (*settingsShare, bool) {
	mb, err := readShareFileCapped(filepath.Join(s.dir, id+".json"), 4096)
	if err != nil {
		return nil, false
	}
	var m shareMeta
	if json.Unmarshal(mb, &m) != nil || m.V != 1 || m.MaxUses < 0 || m.MaxUses > 1000 || m.Uses < 0 ||
		!shareHashRe.MatchString(m.RevokeHash) {
		return nil, false
	}
	blob, err := readShareFileCapped(filepath.Join(s.dir, id+".nxe"), shareMaxBody)
	if err != nil || len(blob) < 40 || string(blob[:3]) != "NXE" {
		return nil, false
	}
	var h [32]byte
	hb, _ := hex.DecodeString(m.RevokeHash)
	copy(h[:], hb)
	return &settingsShare{blob: blob, expires: time.Unix(m.Expires, 0), maxUses: m.MaxUses, uses: m.Uses, revokeHash: h}, true
}

// readShareFileCapped reads a regular file (not a link) of at most max bytes (CWE-59, CWE-400).
func readShareFileCapped(path string, max int64) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > max {
		return nil, errors.New("bad file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, errors.New("bad file")
	}
	return b, nil
}

// saveMetaLocked writes <id>.json (expiry, uses, revoke hash) atomically.
func (s *settingsShares) saveMetaLocked(id string, it *settingsShare) error {
	b, _ := json.Marshal(shareMeta{V: 1, Expires: it.expires.Unix(), MaxUses: it.maxUses, Uses: it.uses,
		RevokeHash: hex.EncodeToString(it.revokeHash[:])})
	return writeFileAtomic(filepath.Join(s.dir, id+".json"), b)
}

// saveLocked writes a new share: ciphertext first, then the metadata that makes it count on load.
func (s *settingsShares) saveLocked(id string, it *settingsShare) error {
	if s.dir == "" {
		return nil
	}
	if err := writeFileAtomic(filepath.Join(s.dir, id+".nxe"), it.blob); err != nil {
		return err
	}
	if err := s.saveMetaLocked(id, it); err != nil {
		_ = os.Remove(filepath.Join(s.dir, id+".nxe"))
		return err
	}
	return nil
}

// removeFilesLocked deletes a share's files (metadata first, so a half-deleted share never loads).
func (s *settingsShares) removeFilesLocked(id string) {
	if s.dir == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.dir, id+".json"))
	_ = os.Remove(filepath.Join(s.dir, id+".nxe"))
}

func newSettingsShares(max int) *settingsShares {
	return &settingsShares{items: map[string]*settingsShare{}, puts: map[string][]time.Time{}, max: max, now: time.Now}
}

func (s *settingsShares) dropLocked(id string) {
	if it, ok := s.items[id]; ok {
		s.total -= len(it.blob)
		delete(s.items, id)
	}
	s.removeFilesLocked(id)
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
		it := &settingsShare{blob: body, expires: expires, maxUses: uses, revokeHash: h}
		if err := s.saveLocked(id, it); err != nil {
			s.removeFilesLocked(id)
			return newErr(507, "share could not be stored", "insufficient_storage")
		}
		s.items[id] = it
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
			} else if it.maxUses > 0 && s.dir != "" && s.saveMetaLocked(id, it) != nil {
				// SECURITY: if the use count cannot be saved, a restart could serve the share again; delete it now
				// (this fetch still gets it) rather than exceed the use limit (fail closed, CWE-636).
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

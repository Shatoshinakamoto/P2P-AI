// File: accounts_accept.go — the Go gateway accepts universal account tokens (ADR-030 phase A2a,
// docs/features/gateway-universal-accounts.md).
//
// A person signs in once at an account service (cmd/p2p-accounts, the "home"). Their app asks the
// home for a 5-minute access token whose audience is this gateway's GATEWAY_ID and sends it as the
// Bearer credential. This file checks that token and turns the account into an ordinary user key
// on this gateway, so rate limits, monthly caps, usage, model scopes, trust levels and project
// ownership work exactly as for a key an operator issued.
//
// Inputs: Bearer tokens from the internet (untrusted); GATEWAY_ACCOUNTS_* settings (operator).
// Outputs: an *APIKey (role user) or a refusal.
// Trust boundary: only homes the operator pinned in GATEWAY_ACCOUNTS_HOMES are trusted, each with its
// Ed25519 public key. Phase A2b will also take homes from the federation hub's signed identity.
// Security controls:
//   - Off by default (GATEWAY_ACCOUNTS_ACCEPT=off), deny by default (NIST CM-7, AC-3).
//   - Token checked by accounts.Verify: Ed25519 signature first, fixed header, closed claims, issuer =
//     the pinned home, audience = exactly this gateway, 5-minute lifetime (CWE-347, CWE-294, CWE-613).
//   - A unique, non-default GATEWAY_ID is required, so a token for one gateway cannot be replayed at
//     another that kept the default id.
//   - Scopes are enforced per route; routes not listed (admin, node, federation, anything new) refuse
//     account tokens, so a new route is never opened to them by accident (least privilege, NIST AC-6,
//     CWE-862). Account keys are always role "user" (CWE-269).
//   - Each account's key secret is HMAC-SHA-256(GATEWAY_ACCOUNTS_KEY, issuer, subject): it is never
//     sent anywhere, and a stolen state file still does not reveal it (only its SHA-256 is stored).
//   - Failed tokens count toward the per-IP lockout like failed keys (CWE-307).
//
// Dependencies: internal/accounts (token format and verifier, Go standard library only).
package gateway

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/accounts"
)

// acctHome is one trusted account service.
type acctHome struct {
	issuer string
	keys   map[string]ed25519.PublicKey
}

const maxAccountHomes = 8

// parseAccountHomes reads GATEWAY_ACCOUNTS_HOMES entries "issuer|key".
func parseAccountHomes(list []string) ([]acctHome, error) {
	if len(list) > maxAccountHomes {
		return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: at most %d homes", maxAccountHomes)
	}
	out := []acctHome{}
	seen := map[string]bool{}
	for _, e := range list {
		iss, key, ok := strings.Cut(e, "|")
		iss = strings.TrimRight(strings.TrimSpace(iss), "/")
		if !ok || iss == "" {
			return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: %q is not url|key", e)
		}
		u, err := url.Parse(iss)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: %q is not a URL", iss)
		}
		if u.Scheme != "https" {
			// SECURITY-WARNING: http is accepted only for a home on this machine (tests and
			// development, INSECURE — DEV ONLY); a remote home must use https (CWE-319).
			ip := net.ParseIP(u.Hostname())
			if u.Scheme != "http" || ip == nil || !ip.IsLoopback() {
				return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: %q must be https", iss)
			}
		}
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(key), "="))
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: the key for %q must be 32 bytes, base64url (the x value of its /v1/keys)", iss)
		}
		if seen[iss] {
			return nil, fmt.Errorf("GATEWAY_ACCOUNTS_HOMES: %q is listed twice", iss)
		}
		seen[iss] = true
		pub := ed25519.PublicKey(raw)
		out = append(out, acctHome{issuer: iss, keys: map[string]ed25519.PublicKey{accounts.KeyIDOf(pub): pub}})
	}
	return out, nil
}

// validAccountsConfig checks the GATEWAY_ACCOUNTS_* settings.
func validAccountsConfig(c *Config) error {
	switch c.AccountsAccept {
	case "off":
		return nil
	case "on":
	default:
		return errors.New("GATEWAY_ACCOUNTS_ACCEPT must be off or on")
	}
	homes, err := parseAccountHomes(c.AccountsHomes)
	if err != nil {
		return err
	}
	switch {
	case len(homes) == 0:
		return errors.New("GATEWAY_ACCOUNTS_ACCEPT=on needs at least one entry in GATEWAY_ACCOUNTS_HOMES")
	case len(c.AccountsKey) < 32:
		return errors.New("GATEWAY_ACCOUNTS_ACCEPT=on needs GATEWAY_ACCOUNTS_KEY (or _FILE) of at least 32 characters")
	// SECURITY: one secret, one purpose (NIST SP 800-57, CWE-321).
	case SafeEqual(c.AccountsKey, c.AdminKey) || (c.EnrollToken != "" && SafeEqual(c.AccountsKey, c.EnrollToken)):
		return errors.New("GATEWAY_ACCOUNTS_KEY must differ from the admin key and the enrollment token")
	// SECURITY: tokens name this gateway by id; the shipped default would be shared by many gateways.
	case c.GatewayID == "" || c.GatewayID == DefaultConfig().GatewayID:
		return errors.New("GATEWAY_ACCOUNTS_ACCEPT=on needs a unique GATEWAY_ID (not the default)")
	case !accounts.ValidAudience(c.GatewayID, ""):
		return errors.New("GATEWAY_ID must be 3-128 characters of a-z, 0-9, '.', '_', ':' and '-' to accept account tokens")
	}
	return nil
}

// looksLikeAccountToken reports whether tok has the shape of a JWT (three base64url parts, header
// starting with '{"'). Gateway keys ("p2p-...") and the admin key never have that shape in practice;
// they are tried first anyway.
func looksLikeAccountToken(tok string) bool {
	return len(tok) <= accounts.MaxTokenBytes && strings.Count(tok, ".") == 2 && strings.HasPrefix(tok, "eyJ")
}

// accountRouteScope returns the scope a route needs from an account token, or "" when account tokens
// may not use it at all.
func accountRouteScope(method, p string) string {
	read := method == http.MethodGet || method == http.MethodHead
	switch {
	case p == "/v1/chat/completions", p == "/v1/completions", p == "/v1/embeddings",
		p == "/api/chat", p == "/api/generate", p == "/api/embed", p == "/api/embeddings", p == "/api/show":
		return "chat"
	case read && (p == "/v1/models" || strings.HasPrefix(p, "/v1/models/") || p == "/api/tags" || p == "/api/ps" ||
		p == "/api/version" || p == "/v1/usage" || p == "/v1/toolkits" || p == "/v1/toolkits/stats" ||
		p == "/v1/peers/capabilities" || jobIDRe.MatchString(p)):
		return "chat"
	case p == "/v1/agents/runs" || strings.HasPrefix(p, "/v1/agents/runs/") || p == "/v1/agents/bundles" || p == "/v1/runs":
		return "missions"
	case p == "/v1/projects" || strings.HasPrefix(p, "/v1/projects/") || strings.HasPrefix(p, "/v1/sessions/") ||
		p == "/v1/files" || strings.HasPrefix(p, "/v1/files/") || p == "/v1/uploads" || strings.HasPrefix(p, "/v1/uploads/") ||
		p == "/v1/artifacts" || strings.HasPrefix(p, "/v1/artifacts/") || jobFilesPathRe.MatchString(p) ||
		p == "/v1/exports" || p == "/v1/workspaces" || strings.HasPrefix(p, "/v1/workspaces/"):
		if read {
			return "projects:read"
		}
		return "projects:write"
	}
	return ""
}

// accountAuth checks an account token for request r. handled is false when the token is not an
// account token (or accounts are off), so the caller answers as for a wrong key.
func (g *Gateway) accountAuth(tok string, r *http.Request) (key *APIKey, e *apiErr, handled bool) {
	if g.Cfg.AccountsAccept != "on" || len(g.acctHomes) == 0 || !looksLikeAccountToken(tok) {
		return nil, nil, false
	}
	now := time.Now()
	var claims *accounts.Claims
	var home string
	for _, h := range g.acctHomes {
		if c, err := accounts.Verify(tok, h.keys, h.issuer, g.Cfg.GatewayID, now); err == nil {
			claims, home = c, h.issuer
			break
		}
	}
	if claims == nil {
		return nil, newErr(401, "invalid or expired account token", "unauthenticated"), true
	}
	need := accountRouteScope(r.Method, r.URL.Path)
	if need == "" {
		return nil, newErr(403, "this route needs an API key, not an account sign-in", "forbidden"), true
	}
	if !claims.HasScope(need) {
		return nil, newErr(403, "the sign-in was not granted "+need, "insufficient_scope"), true
	}
	m := hmac.New(sha256.New, []byte(g.Cfg.AccountsKey))
	m.Write([]byte(home))
	m.Write([]byte{0})
	m.Write([]byte(claims.Sub))
	secret := "p2pacct-" + hex.EncodeToString(m.Sum(nil))
	k, err := g.Keys.EnsureFromSecret("acct "+claims.Sub, secret)
	if err != nil {
		log.Printf("gateway: account key unavailable (%v)", err)
		// SECURITY: cannot map the account to its key, so deny (fail closed, CWE-636).
		ae := newErr(503, "account keys unavailable", "accounts_unavailable")
		ae.retry = 5
		return nil, ae, true
	}
	return k, nil, true
}

package gateway

// discovery_advertise.go -- opt-in gateway discovery, advertising side (platform roadmap, ADR-021,
// docs/features/decentralized-network-design.md section 3; phase 1c, docs/features/discovery-advertise.md).
//
// With GATEWAY_DISCOVERY_ADVERTISE=on the gateway (1) signs a small advertisement about itself and
// publishes it to the directories the operator listed, every GATEWAY_DISCOVERY_INTERVAL_SEC seconds,
// and (2) answers GET /v1/probe?nonce=... with a signature so a node can measure latency itself.
// It is off by default. Nothing is published and /v1/probe answers 404 when it is off.
//
// Inputs: operator settings (config.go) and, on /v1/probe, an unauthenticated query. Outputs: HTTPS
// POSTs to the listed directories and the probe answer. Trust boundary: the directories and probers
// are untrusted; a directory answer is only logged as a status code.
//
// Security controls:
//   - a dedicated Ed25519 key (GATEWAY_DISCOVERY_KEY_FILE, 0600, key separation from the node, plan,
//     federation and hub keys, NIST SP 800-57, CWE-321); the advertised gateway id is derived from it;
//   - HTTPS only to directories, no redirects, bounded answer size and time (CWE-319, CWE-918, CWE-400);
//   - the advertisement holds counts and names only, never node ids, addresses or users (NIST AC-4, CWE-200);
//   - seq is the issue time in seconds (and always above the last one), so a restart never replays (CWE-294);
//   - the probe signs only a 32-hex nonce, does one signature, and is behind the pre-auth IP limit
//     (NIST SC-5, CWE-400); it never signs caller-chosen free text (CWE-347 signing oracle);
//   - the byte format matches decentralized/protocol (canonical JSON), proven by the shared vectors test.
// Dependencies: Go standard library only.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	discoverySigPrefix   = "P2PAD-V1\n"
	discoveryProbePrefix = "P2PPROBE-V1\n"
	discoveryTTLSec      = 3600
	discoveryMaxAnswer   = 4096
	discoveryMaxDirs     = 8
	discoveryMaxModels   = 64
)

// ------------------------------------------------------------------ canonical JSON (matches protocol/src/canonical.ts)

// canonJSON writes v (nil, bool, int, int64, string, []string, []any, map[string]any) as canonical
// JSON: keys sorted by UTF-8 bytes, no whitespace, JSON string escapes identical to JavaScript's
// JSON.stringify (so TypeScript and Go sign the same bytes). Floats are not supported on purpose.
func canonJSON(v any) (string, error) {
	var b strings.Builder
	if err := canonWrite(&b, v, 0); err != nil {
		return "", err
	}
	return b.String(), nil
}

func canonWrite(b *strings.Builder, v any, depth int) error {
	if depth > 6 {
		return errors.New("too deep")
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.FormatInt(int64(x), 10))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case string:
		canonString(b, x)
	case []any:
		// Parsed adverts hold arrays as []any (public_offer.go verifies received adverts).
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := canonWrite(b, e, depth+1); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case []string:
		b.WriteByte('[')
		for i, s := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			canonString(b, s)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go compares strings bytewise, which is UTF-8 byte order
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			canonString(b, k)
			b.WriteByte(':')
			if err := canonWrite(b, x[k], depth+1); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("unsupported type %T", v)
	}
	return nil
}

// canonString escapes like JSON.stringify: \" \\ \b \f \n \r \t, other controls < 0x20 as \u00XX,
// everything else (including <, >, & and U+2028) literally. Invalid UTF-8 is replaced by U+FFFD.
func canonString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			fmt.Fprintf(b, `\u%04x`, r)
		case r == utf8.RuneError:
			b.WriteString("�")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// ------------------------------------------------------------------ endpoint rules (matches protocol/src/endpoint.ts)

// validAdvertURL accepts an https URL without user info or fragment whose host is not localhost, a
// private, loopback, link-local or metadata IPv4 literal, or an IPv6 literal (fail closed, CWE-918).
// A hostname that resolves to a private address is not caught here; clients check at connect time.
func validAdvertURL(raw string) (string, bool) {
	if raw == "" || len(raw) > 256 || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	h := strings.ToLower(u.Hostname())
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") || strings.Contains(raw, "[") {
		return "", false
	}
	if ip := net.ParseIP(h); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
			ip.IsUnspecified() || ip.To4() == nil || ip.Equal(net.IPv4bcast) {
			return "", false
		}
		if v4 := ip.To4(); v4[0] == 100 && v4[1]&0xc0 == 64 || v4[0] == 192 && v4[1] == 0 && v4[2] == 0 || v4[0] == 198 && v4[1]&0xfe == 18 || v4[0] >= 240 {
			return "", false
		}
	} else if strings.Trim(h, "0123456789.") == "" {
		return "", false // odd numeric forms (decimal, short, octal)
	}
	return u.String(), true
}

// ------------------------------------------------------------------ settings check

// reachSuffix is the relay name suffix of ADR-026: https://<gateway_id>.reach.p2p-ai.invalid/ means "through a relay".
const reachSuffix = ".reach.p2p-ai.invalid"

// isReachHost is true when the URL's host is a relay name of any gateway id.
func isReachHost(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.HasSuffix(strings.ToLower(u.Hostname()), reachSuffix)
}

// reachAdvertised reports whether the advert carries a reach object: relays, or (rendezvous-only, 2026-12-07)
// rendezvous services. Its endpoints then name the relay host <gateway_id>.reach.p2p-ai.invalid.
func reachAdvertised(c *Config) bool {
	return len(c.DiscoveryReachRelays) > 0 || len(c.DiscoveryReachRendezvous) > 0
}

// advertStunRe is a STUN server as the advert lists it: host:port (decentralized/protocol validStunServer).
var advertStunRe = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?):([0-9]{1,5})$`)

// validAdvertStun checks one reach.stun entry: the format above, a port 1-65535 and a public host (the endpoint
// rules: no localhost, .local, private, metadata or odd numeric hosts), so a node is never sent to a LAN target.
func validAdvertStun(s string) bool {
	m := advertStunRe.FindStringSubmatch(s)
	if len(s) > 260 || m == nil {
		return false
	}
	if p, err := strconv.Atoi(m[2]); err != nil || p < 1 || p > 65535 {
		return false
	}
	_, ok := validAdvertURL("https://" + m[1] + "/")
	return ok
}

// validReachConfig checks GATEWAY_DISCOVERY_REACH_RELAYS (0-4), _RENDEZVOUS (0-4) and _STUN (0-4): public https URLs
// (never a relay name) and public host:port STUN servers, no duplicates; the same rules every node applies to the
// advert (CWE-918, CWE-20). Either relays, or (rendezvous-only, 2026-12-07) rendezvous services and STUN servers;
// STUN servers alone mean nothing and are refused (CWE-1188).
func validReachConfig(c *Config) error {
	if len(c.DiscoveryReachRelays) == 0 && len(c.DiscoveryReachRendezvous) > 0 && len(c.DiscoveryReachSTUN) == 0 {
		return errors.New("GATEWAY_DISCOVERY_REACH_RENDEZVOUS without relays needs GATEWAY_DISCOVERY_REACH_STUN (nodes then punch and need STUN servers)")
	}
	if len(c.DiscoveryReachSTUN) > 0 && !reachAdvertised(c) {
		return errors.New("GATEWAY_DISCOVERY_REACH_STUN needs GATEWAY_DISCOVERY_REACH_RELAYS or _RENDEZVOUS")
	}
	for name, list := range map[string][]string{"GATEWAY_DISCOVERY_REACH_RELAYS": c.DiscoveryReachRelays, "GATEWAY_DISCOVERY_REACH_RENDEZVOUS": c.DiscoveryReachRendezvous, "GATEWAY_DISCOVERY_REACH_STUN": c.DiscoveryReachSTUN} {
		if len(list) > 4 {
			return errors.New(name + " lists at most 4 entries")
		}
		seen := map[string]bool{}
		for _, u := range list {
			ok := false
			if name == "GATEWAY_DISCOVERY_REACH_STUN" {
				ok = validAdvertStun(u)
			} else {
				_, ok = validAdvertURL(u)
				ok = ok && !isReachHost(u)
			}
			if !ok || seen[u] {
				if name == "GATEWAY_DISCOVERY_REACH_STUN" {
					return errors.New(name + " entries must be distinct public HOST:PORT STUN servers")
				}
				return errors.New(name + " entries must be distinct public https:// URLs")
			}
			seen[u] = true
		}
	}
	return nil
}

// validDiscoveryConfig checks the GATEWAY_DISCOVERY_* settings. Off needs nothing.
func validDiscoveryConfig(c *Config) error {
	switch c.DiscoveryClientAccess {
	case "", "off", "key", "signup":
	default:
		return errors.New("GATEWAY_DISCOVERY_CLIENT_ACCESS must be off, key or signup")
	}
	// ADR-026 option B: LAN discovery (discovery_lan.go) needs the signed advert, so it runs the same checks; alone
	// (advertise off) it is a LAN-only gateway: no directories, and its URLs may be LAN addresses.
	lanOnly := false
	if err := validLANConfig(c); err != nil {
		return err
	}
	switch c.DiscoveryAdvertise {
	case "off":
		if clientAccessOn(c) {
			return errors.New("GATEWAY_DISCOVERY_CLIENT_ACCESS needs GATEWAY_DISCOVERY_ADVERTISE=on")
		}
		if c.DiscoveryLAN != "on" {
			return nil
		}
		lanOnly = true
		// SECURITY: a LAN-only advert is never published, so directories and hub offers have no meaning here and
		// are refused rather than silently ignored (CWE-1188).
		if len(c.DiscoveryDirectories) > 0 || c.DiscoveryHubURL != "" || len(c.DiscoveryReachRelays) > 0 || c.DiscoveryOperator == "on" {
			return errors.New("GATEWAY_DISCOVERY_LAN=on alone (advertise off) takes no directories, hub URL, reach relays or operator sign-in")
		}
	case "on":
	default:
		return errors.New("GATEWAY_DISCOVERY_ADVERTISE must be off or on")
	}
	// A LAN-only gateway lists no directories (checked above).
	if !lanOnly && (len(c.DiscoveryDirectories) < 1 || len(c.DiscoveryDirectories) > discoveryMaxDirs) {
		return fmt.Errorf("GATEWAY_DISCOVERY_DIRECTORIES must list 1-%d https:// directory URLs", discoveryMaxDirs)
	}
	for _, d := range c.DiscoveryDirectories {
		if _, ok := validAdvertURL(d); !ok {
			return errors.New("GATEWAY_DISCOVERY_DIRECTORIES entries must be public https:// URLs without user info or fragment")
		}
	}
	if err := validReachConfig(c); err != nil {
		return err
	}
	for name, v := range map[string]string{"GATEWAY_DISCOVERY_PUBLIC_URL": c.DiscoveryPublicURL, "GATEWAY_DISCOVERY_ATTACH_URL": c.DiscoveryAttachURL} {
		if v == "" && reachAdvertised(c) {
			continue // ADR-026: reached through a relay; the advert names the relay host instead
		}
		if lanOnly {
			if !validLANAdvertURL(v) {
				return errors.New(name + " must be this gateway's https:// URL on the LAN (GATEWAY_DISCOVERY_LAN=on alone)")
			}
			continue
		}
		if _, ok := validAdvertURL(v); !ok || isReachHost(v) {
			return errors.New(name + " must be this gateway's public https:// URL (not localhost or a private address)")
		}
	}
	// The advertisement tells nodes which identity to pin when they attach, so the node port must be on.
	if c.NodeListen == "" || c.NodeKeyFile == "" {
		return errors.New("GATEWAY_DISCOVERY_ADVERTISE needs the node port (GATEWAY_NODE_LISTEN and GATEWAY_NODE_KEY_FILE): the advertisement carries the node identity")
	}
	if c.DiscoveryKeyFile == "" {
		return errors.New("GATEWAY_DISCOVERY_ADVERTISE needs GATEWAY_DISCOVERY_KEY_FILE (its own key, created on first start)")
	}
	kf := filepath.Clean(c.DiscoveryKeyFile)
	for _, other := range []string{c.NodeKeyFile, c.PlanKeyFile, c.FederationKeyFile, c.FederationHubKeyFile, c.FederationTokenFile} {
		if other != "" && filepath.Clean(other) == kf {
			return errors.New("GATEWAY_DISCOVERY_KEY_FILE must differ from the node, plan, federation and hub key files")
		}
	}
	// SECURITY: offers_public is true only for a real open hub whose address is advertised, and the
	// address is only advertised for one (CWE-451): the advertisement never promises a door that is shut.
	switch {
	case c.DiscoveryHubURL != "" && (c.FederationHub != "on" || !c.FederationHubOpen):
		return errors.New("GATEWAY_DISCOVERY_HUB_URL needs GATEWAY_FEDERATION_HUB=on and GATEWAY_FEDERATION_HUB_OPEN=true")
	case c.DiscoveryHubURL == "" && c.FederationHub == "on" && c.FederationHubOpen && !lanOnly:
		return errors.New("an open federation hub needs GATEWAY_DISCOVERY_HUB_URL when the gateway advertises")
	case c.DiscoveryHubURL != "":
		if _, ok := validAdvertURL(c.DiscoveryHubURL); !ok {
			return errors.New("GATEWAY_DISCOVERY_HUB_URL must be a public https URL")
		}
	}
	switch c.DiscoveryEnrollment {
	case "closed":
	case "approval":
		if !c.NodeRequireApproval {
			return errors.New("GATEWAY_DISCOVERY_ENROLLMENT=approval needs GATEWAY_NODE_REQUIRE_APPROVAL=true")
		}
	case "open":
		if !c.NodeOpenEnrollment {
			return errors.New("GATEWAY_DISCOVERY_ENROLLMENT=open needs GATEWAY_NODE_OPEN_ENROLLMENT=true")
		}
	default:
		return errors.New("GATEWAY_DISCOVERY_ENROLLMENT must be closed, approval or open")
	}
	// SECURITY: never advertise a weaker door than the real one, or a stronger one (CWE-451).
	if c.NodeOpenEnrollment != (c.DiscoveryEnrollment == "open") {
		return errors.New("GATEWAY_NODE_OPEN_ENROLLMENT and GATEWAY_DISCOVERY_ENROLLMENT=open must be set together")
	}
	// ADR-037 P4: the pin comes from the certificate the gateway serves, never from a typed value, so it cannot drift
	// from the real certificate by a typo (CWE-295). Auto without a certificate is refused, not ignored (CWE-1188).
	switch c.DiscoveryTLSPin {
	case "", "off":
	case "auto":
		if c.TLSCert == "" {
			return errors.New("GATEWAY_DISCOVERY_TLS_PIN=auto needs GATEWAY_TLS_CERT (the pin is that certificate's fingerprint)")
		}
	default:
		return errors.New("GATEWAY_DISCOVERY_TLS_PIN must be off or auto")
	}
	if c.DiscoveryIntervalSec < 60 || c.DiscoveryIntervalSec > discoveryTTLSec/2 {
		return fmt.Errorf("GATEWAY_DISCOVERY_INTERVAL_SEC must be 60-%d", discoveryTTLSec/2)
	}
	if len(c.DiscoveryRegion) > 32 || len(c.DiscoveryContact) > 128 || strings.ContainsAny(c.DiscoveryRegion+c.DiscoveryContact, "\x00\r\n\t") {
		return errors.New("GATEWAY_DISCOVERY_REGION (32) and GATEWAY_DISCOVERY_CONTACT (128) must be short single-line text")
	}
	if c.DiscoveryTermsURL != "" {
		if _, ok := validAdvertURL(c.DiscoveryTermsURL); !ok {
			return errors.New("GATEWAY_DISCOVERY_TERMS_URL must be a public https:// URL")
		}
	}
	return validClientAccess(c)
}

// clientAccessOn reports whether the operator lists this gateway for users (GATEWAY_DISCOVERY_CLIENT_ACCESS).
func clientAccessOn(c *Config) bool {
	return c.DiscoveryClientAccess == "key" || c.DiscoveryClientAccess == "signup"
}

// clientAPIURL is the API address users are told to use: GATEWAY_DISCOVERY_CLIENT_API_URL, else the public URL.
func clientAPIURL(c *Config) string {
	if c.DiscoveryClientAPIURL != "" {
		return c.DiscoveryClientAPIURL
	}
	if c.DiscoveryPublicURL == "" {
		return ""
	}
	return strings.TrimRight(c.DiscoveryPublicURL, "/") + "/"
}

// clientFeatureOrder is the fixed order features are advertised in (so the signed bytes do not depend on how the
// operator listed them).
var clientFeatureOrder = []string{"chat", "openai_api", "agent_runs"}

// validClientAccess checks the client_access settings (ADR-028 client side).
//
// SECURITY: the advert must never promise a door that is shut (CWE-451): agent_runs only with GATEWAY_AGENT_RUNS on,
// a sign-up page only in signup mode, and the prompt-logging statement is required, never assumed. Every URL must be
// public https and never a relay name, because a user's client dials it directly (CWE-918, CWE-319).
func validClientAccess(c *Config) error {
	if !clientAccessOn(c) {
		if c.DiscoveryClientSignupURL != "" || c.DiscoveryClientAPIURL != "" || c.DiscoveryClientTermsURL != "" {
			return errors.New("GATEWAY_DISCOVERY_CLIENT_* addresses need GATEWAY_DISCOVERY_CLIENT_ACCESS=key or signup")
		}
		return nil
	}
	url := func(name, u string) error {
		if v, ok := validAdvertURL(u); !ok || v == "" || isReachHost(u) || len(u) > 256 {
			return errors.New(name + " must be a public https:// URL (not a relay name)")
		}
		return nil
	}
	if err := url("GATEWAY_DISCOVERY_CLIENT_API_URL (or GATEWAY_DISCOVERY_PUBLIC_URL)", clientAPIURL(c)); err != nil {
		return err
	}
	switch {
	case c.DiscoveryClientAccess == "signup" && c.DiscoveryClientSignupURL == "":
		return errors.New("GATEWAY_DISCOVERY_CLIENT_ACCESS=signup needs GATEWAY_DISCOVERY_CLIENT_SIGNUP_URL")
	case c.DiscoveryClientAccess == "key" && c.DiscoveryClientSignupURL != "":
		return errors.New("GATEWAY_DISCOVERY_CLIENT_SIGNUP_URL is only for GATEWAY_DISCOVERY_CLIENT_ACCESS=signup")
	case c.DiscoveryClientSignupURL != "":
		if err := url("GATEWAY_DISCOVERY_CLIENT_SIGNUP_URL", c.DiscoveryClientSignupURL); err != nil {
			return err
		}
	}
	if c.DiscoveryClientTermsURL != "" {
		if err := url("GATEWAY_DISCOVERY_CLIENT_TERMS_URL", c.DiscoveryClientTermsURL); err != nil {
			return err
		}
	}
	if len(c.DiscoveryClientFeatures) == 0 {
		return errors.New("GATEWAY_DISCOVERY_CLIENT_FEATURES must list chat, openai_api and/or agent_runs")
	}
	seen := map[string]bool{}
	for _, f := range c.DiscoveryClientFeatures {
		known := false
		for _, k := range clientFeatureOrder {
			known = known || f == k
		}
		if !known || seen[f] {
			return errors.New("GATEWAY_DISCOVERY_CLIENT_FEATURES must list chat, openai_api and/or agent_runs, each once")
		}
		seen[f] = true
	}
	if seen["agent_runs"] && !c.AgentRuns {
		return errors.New("GATEWAY_DISCOVERY_CLIENT_FEATURES=agent_runs needs GATEWAY_AGENT_RUNS=true")
	}
	switch c.DiscoveryClientLogsPrompts {
	case "true":
	case "false":
		if c.DiscoveryClientRetentionDays != 0 {
			return errors.New("GATEWAY_DISCOVERY_CLIENT_RETENTION_DAYS must be 0 when prompts are not logged")
		}
	default:
		return errors.New("GATEWAY_DISCOVERY_CLIENT_LOGS_PROMPTS must be set to true or false: users see this statement")
	}
	if c.DiscoveryClientRetentionDays < 0 || c.DiscoveryClientRetentionDays > 3650 {
		return errors.New("GATEWAY_DISCOVERY_CLIENT_RETENTION_DAYS must be 0-3650")
	}
	return nil
}

// clientAccessBody is the signed client_access object for the advert (nil when client access is off).
func clientAccessBody(c *Config) map[string]any {
	if !clientAccessOn(c) {
		return nil
	}
	feats := []string{}
	for _, k := range clientFeatureOrder {
		for _, f := range c.DiscoveryClientFeatures {
			if f == k {
				feats = append(feats, k)
			}
		}
	}
	return map[string]any{
		"mode": c.DiscoveryClientAccess, "api_url": clientAPIURL(c), "signup_url": c.DiscoveryClientSignupURL,
		"features": feats, "terms_url": c.DiscoveryClientTermsURL, "logs_prompts": c.DiscoveryClientLogsPrompts == "true",
		"retention_days": c.DiscoveryClientRetentionDays,
	}
}

// ------------------------------------------------------------------ advertiser

type discoveryDirState struct {
	URL      string `json:"url"`
	LastAt   int64  `json:"last_attempt_unix"`
	LastCode int    `json:"last_status"` // 0 = no answer
	LastOK   int64  `json:"last_ok_unix"`
}

type discovery struct {
	g      *Gateway
	priv   ed25519.PrivateKey
	pub    ed25519.PublicKey
	id     string
	client *http.Client
	now    func() time.Time
	op     *operatorSigner // NR-18: nil unless GATEWAY_DISCOVERY_OPERATOR=on (discovery_operator.go)

	mu      sync.Mutex
	lastSeq int64
	dirs    []*discoveryDirState
	done    chan struct{}
	wg      sync.WaitGroup
}

func newDiscovery(g *Gateway) (*discovery, error) {
	priv, err := loadOrCreateSeedKey(g.Cfg.DiscoveryKeyFile, "discovery key file")
	if err != nil {
		return nil, err
	}
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	d := &discovery{g: g, priv: priv, pub: pub, id: hex.EncodeToString(sum[:])[:40], now: time.Now, done: make(chan struct{})}
	d.client = &http.Client{
		Timeout: 10 * time.Second,
		// SECURITY: never follow a redirect: a directory must not steer the POST elsewhere (CWE-918, CWE-601).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, u := range g.Cfg.DiscoveryDirectories {
		d.dirs = append(d.dirs, &discoveryDirState{URL: strings.TrimRight(u, "/")})
	}
	if g.Cfg.DiscoveryOperator == "on" {
		d.op = g.sharedOperatorSigner() // NR-18; shared with federation hellos (one refresh-token writer)
	}
	return d, nil
}

// summary builds the coarse, self-reported numbers: model names and node counts per level. Names
// only, never node ids or addresses. Counts are the largest provider count of any model per level.
func (d *discovery) summary() (models []string, nodes map[string]any) {
	levels := []Trust{TrustPrivate, TrustTrusted, TrustPublic}
	cum := map[Trust]int{}
	seen := map[string]bool{}
	for _, lvl := range levels {
		k := &APIKey{ID: "discovery", Role: "user", MinTrust: lvl.String()}
		for _, c := range d.g.catalog(k) {
			if c.Providers == 0 {
				continue // ADR-039 M2: only nodes on standby serve it now; not advertised as capacity
			}
			cum[lvl] = max(cum[lvl], c.Providers)
			seen[c.ID] = true
		}
	}
	for m := range seen {
		models = append(models, m)
	}
	sort.Strings(models)
	if len(models) > discoveryMaxModels {
		models = models[:discoveryMaxModels]
	}
	nodes = map[string]any{"private": cum[TrustPrivate], "trusted": cum[TrustTrusted] - cum[TrustPrivate], "public": cum[TrustPublic] - cum[TrustTrusted]}
	return
}

// nodeListenPort returns the port of GATEWAY_NODE_LISTEN (8090 when it has none).
func nodeListenPort(listen string) string {
	if _, p, err := net.SplitHostPort(listen); err == nil && p != "" {
		return p
	}
	return "8090"
}

// toAny copies a string list into []any for canonJSON (an empty list stays [] rather than null).
func toAny(list []string) []any {
	out := make([]any, 0, len(list))
	for _, s := range list {
		out = append(out, s)
	}
	return out
}

// advertText builds and signs the advertisement for issue time `now` (unix seconds). The sequence
// number is the issue time, raised above the last one when two are made in the same second.
func (d *discovery) advertText(now int64, models []string, nodes map[string]any) (string, error) {
	nodeID, nodePub := d.g.Cfg.GatewayID, d.g.NodePublicKeyHex()
	d.mu.Lock()
	seq := now
	if seq <= d.lastSeq {
		seq = d.lastSeq + 1
	}
	d.lastSeq = seq
	d.mu.Unlock()
	return d.buildAdvert(seq, now, nodeID, nodePub, models, nodes)
}

// buildAdvert signs an advertisement with an explicit sequence number (the shared vectors use seq 1).
func (d *discovery) buildAdvert(seq, now int64, nodeID, nodePub string, models []string, nodes map[string]any) (string, error) {
	c := d.g.Cfg
	base := strings.TrimRight(c.DiscoveryPublicURL, "/")
	hubURL, hubKey := "", ""
	if d.g.hub != nil && c.DiscoveryHubURL != "" {
		hubURL, hubKey = strings.TrimRight(c.DiscoveryHubURL, "/")+"/", hex.EncodeToString(d.g.hub.pub)
	}
	if models == nil {
		models = []string{}
	}
	attach := strings.TrimRight(c.DiscoveryAttachURL, "/")
	// ADR-026: a gateway reached through a relay names its relay host; the relay forwards by that name (SNI).
	relayHost := "https://" + d.id + reachSuffix
	if base == "" && reachAdvertised(&c) {
		base = relayHost
	}
	if attach == "" && reachAdvertised(&c) {
		attach = relayHost + ":" + nodeListenPort(c.NodeListen)
	}
	body := map[string]any{
		"v": 1, "gateway_id": d.id, "public_key": base64.StdEncoding.EncodeToString(d.pub),
		"endpoints": map[string]any{"api": base + "/", "attach": attach + "/", "probe": base + "/v1/probe"},
		"seq":       seq, "issued_at": now, "expires_at": now + discoveryTTLSec,
		"node_gateway_id": nodeID, "node_public_key": nodePub,
		"enrollment": c.DiscoveryEnrollment, "offers_public": hubURL != "", "hub_url": hubURL, "hub_public_key": hubKey,
		"summary":   map[string]any{"models": models, "nodes": nodes, "region": c.DiscoveryRegion},
		"terms_url": c.DiscoveryTermsURL, "contact": c.DiscoveryContact,
	}
	if reachAdvertised(&c) {
		reach := map[string]any{"relays": toAny(c.DiscoveryReachRelays), "rendezvous": toAny(c.DiscoveryReachRendezvous)}
		// 2026-12-07: reach.stun only when set, so adverts without it keep their exact bytes (older parsers refuse
		// the key; a rendezvous-only advert needs it and is new anyway).
		if len(c.DiscoveryReachSTUN) > 0 {
			reach["stun"] = toAny(c.DiscoveryReachSTUN)
		}
		body["reach"] = reach
	}
	if ca := clientAccessBody(&c); ca != nil {
		body["client_access"] = ca
	}
	// ADR-039 M3a: a Dev-Orchestrator says so and lists its free slot places (counts only; orchestrator.go). Emitted
	// only in that mode, so a plain gateway's advert is byte-for-byte unchanged.
	if c.Role == roleDevOrchestrator {
		body["role"] = roleDevOrchestrator
		body["open_slots"] = openSlots(c.OrchSlots, d.g.attach.slotFilled()) // places held now (orchestrator_slots.go)
	}
	// ADR-037 P3c: say so when this gateway runs its own sandbox (GATEWAY_SANDBOX=local or its own tools nodes), so a
	// node with only models can pick it for toolkits. Emitted only when true: parsers before 2026-12-01 refuse the
	// field, and its absence already means "no sandbox offered".
	if c.Sandbox == sandboxLocal || len(c.LocalToolPeers) > 0 {
		body["offers"] = map[string]any{"sandbox": true}
	}
	// ADR-037 P4: the TLS leaf's fingerprint, read from the certificate file for every advert so a renewed certificate
	// is advertised on the next publication. SECURITY: an unreadable certificate stops this advert (fail closed) rather
	// than publishing one without the pin that nodes would then join unchecked (CWE-636, CWE-295).
	if c.DiscoveryTLSPin == "auto" {
		pin, err := leafPinSHA256(c.TLSCert)
		if err != nil {
			return "", err
		}
		body["tls_pin_sha256"] = pin
	}
	text, err := canonJSON(body)
	if err != nil {
		return "", err
	}
	body["sig"] = base64.StdEncoding.EncodeToString(ed25519.Sign(d.priv, []byte(discoverySigPrefix+text)))
	return canonJSON(body)
}

// leafPinSHA256 returns the SHA-256 (64 lowercase hex) of the first certificate in a PEM file: the leaf the gateway
// serves, hashed over its DER bytes exactly as a node's tls.pin_sha256 check hashes the served leaf.
// Errors when the file cannot be read or holds no CERTIFICATE block.
// Security: reads only the operator-configured path; the private key file is never touched (CWE-200).
func leafPinSHA256(certFile string) (string, error) {
	raw, err := os.ReadFile(certFile)
	if err != nil {
		return "", errors.New("discovery: cannot read GATEWAY_TLS_CERT for the advertised pin")
	}
	for {
		var b *pem.Block
		b, raw = pem.Decode(raw)
		if b == nil {
			return "", errors.New("discovery: GATEWAY_TLS_CERT holds no certificate for the advertised pin")
		}
		if b.Type == "CERTIFICATE" {
			sum := sha256.Sum256(b.Bytes)
			return hex.EncodeToString(sum[:]), nil
		}
	}
}

// publishOnce signs a fresh advertisement and POSTs it to every directory. Only status codes are kept.
func (d *discovery) publishOnce(ctx context.Context) {
	if d.g.NodePublicKeyHex() == "" {
		log.Printf("discovery: not published, the node port is not up yet")
		return
	}
	models, nodes := d.summary()
	text, err := d.advertText(d.now().Unix(), models, nodes)
	if err != nil || len(text) > 4096 {
		log.Printf("discovery: advertisement not published (%v, %d bytes)", err, len(text))
		return
	}
	// NR-18: one operator token per round, for every listed directory (each directory uses it once).
	// SECURITY: fail closed, no publish without the identity once it is switched on (CWE-636); the token is never logged.
	opToken := ""
	if d.op != nil {
		t, err := d.op.token(ctx)
		if err != nil {
			log.Printf("discovery: not published, operator sign-in: %v", err)
			return
		}
		opToken = t
	}
	for _, st := range d.dirs {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, st.URL+"/v1/adverts", strings.NewReader(text))
		req.Header.Set("Content-Type", "application/json")
		if opToken != "" {
			req.Header.Set("X-P2P-Operator", opToken)
		}
		code := 0
		if resp, err := d.client.Do(req); err == nil {
			code = resp.StatusCode
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, discoveryMaxAnswer)) // the answer body is never used
			resp.Body.Close()
		}
		d.mu.Lock()
		st.LastAt, st.LastCode = d.now().Unix(), code
		if code == http.StatusOK {
			st.LastOK = st.LastAt
		}
		d.mu.Unlock()
		if code != http.StatusOK {
			log.Printf("discovery: directory %s answered %d", st.URL, code) // host and status only, no record text (CWE-532)
		}
	}
}

func (d *discovery) start() {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		t := time.NewTicker(time.Duration(d.g.Cfg.DiscoveryIntervalSec) * time.Second)
		defer t.Stop()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			d.publishOnce(ctx)
			cancel()
			select {
			case <-d.done:
				return
			case <-t.C:
			}
		}
	}()
}

func (d *discovery) close() {
	select {
	case <-d.done:
	default:
		close(d.done)
	}
	d.wg.Wait()
}

// probe answers GET /v1/probe?nonce=: 32 lowercase hex characters only, signed with the discovery
// key together with the time and gateway id, so the node can time the round trip itself.
func (d *discovery) probe(nonce string) (Map, *apiErr) {
	if len(nonce) != 32 || strings.Trim(nonce, "0123456789abcdef") != "" {
		return nil, newErr(400, "nonce must be 32 lowercase hex characters", "invalid_request")
	}
	ts := d.now().Unix()
	sig := ed25519.Sign(d.priv, []byte(fmt.Sprintf("%s%s\n%d\n%s", discoveryProbePrefix, nonce, ts, d.id)))
	return Map{"gateway_id": d.id, "nonce": nonce, "ts": ts, "sig": base64.StdEncoding.EncodeToString(sig)}, nil
}

// status is the admin view: key, settings summary and the last result per directory (no record text).
func (d *discovery) status() Map {
	d.mu.Lock()
	defer d.mu.Unlock()
	dirs := make([]discoveryDirState, 0, len(d.dirs))
	for _, s := range d.dirs {
		dirs = append(dirs, *s)
	}
	return Map{"enabled": true, "gateway_id": d.id, "public_key": base64.StdEncoding.EncodeToString(d.pub),
		"enrollment": d.g.Cfg.DiscoveryEnrollment, "last_seq": d.lastSeq, "directories": dirs, "operator": d.op.status()}
}

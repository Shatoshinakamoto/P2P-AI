// joinfile.go — check a gateway's join file (`p2p-join/1`) and print it as key=value lines for the volunteer setup
// (ADR-039 M1c, `setup.sh --also-join FILE`; `p2pnode --join-check`).
//
// Purpose: a gateway operator hands a volunteer one join file (the format the desktop app's
// P2P-AI-Desktop/core/src/join.rs reads). The volunteer setup has no JSON parser, so for each extra upstream it runs
// `p2pnode --join-check` in a container with no network and the file on stdin; this prints the checked values as
// key=value lines that setup.sh checks again against its own patterns.
//
// Trust boundary: the file comes from another person over some channel, so every field is untrusted (CWE-20).
//
// Security controls (the same rules as join.rs, kept in step by the shared test cases in joinfile_test.go):
//   - Size cap 64 KiB (CWE-400); unknown fields refused; fixed shapes for every field (CWE-20).
//   - https:// only (NIST SC-8, CWE-319); 1-4 pins (CWE-295); a CA must be one PEM certificate, never a key
//     (NIST SC-12); expiry at most 30 days after creation, expired files refused.
//   - Output lines carry only checked values: no value may contain a newline or "=" in its key, so a hostile file
//     cannot add lines (CWE-93). The CA certificate is printed base64 on one line.
//   - role (ADR-039 M4): "gateway" (default) or "dev-orchestrator". Only a Dev-Orchestrator's file may leave out the
//     enrollment token: such a file invites a slot node (public trust, measured before it gets work), so it grants
//     nothing a token would (NIST AC-6). The node still serves it only when its owner opted in
//     (help_dev_orchestrators, checked by setup.sh and again by the node).
//   - The enrollment token is printed once on stdout for setup.sh to write into an owner-only secret file; it never
//     goes to stderr, a log or an error message (CWE-532). Errors name the field, never its value (CWE-117).
//
// Dependencies: Go standard library only.
package node

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// JoinFormat is the only join file format read here.
const JoinFormat = "p2p-join/1"

const (
	joinMaxBytes    = 64 << 10
	joinMaxValidity = 30 * 24 * time.Hour
)

var (
	joinIDRe      = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._-]{0,63}$`)
	joinHostRe    = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`)
	joinTokenRe   = regexp.MustCompile(`^[\x21-\x7e]{16,512}$`)
	joinPEMBodyRe = regexp.MustCompile(`^[A-Za-z0-9+/=\r\n]+$`)
	joinReachRe   = regexp.MustCompile(`^[0-9a-f]{40}\.reach\.p2p-ai\.invalid$`)
)

type joinRaw struct {
	Format          string    `json:"format"`
	GatewayID       string    `json:"gateway_id"`
	GatewayURL      string    `json:"gateway_url"`
	GatewayPubkey   string    `json:"gateway_pubkey_hex"`
	TLSPins         []string  `json:"tls_pins"`
	CAPEM           *string   `json:"ca_pem"`
	ReachRelays     *[]string `json:"reach_relays"`
	ReachRendezvous *[]string `json:"reach_rendezvous"`
	EnrollToken     *string   `json:"enroll_token"`
	Role            *string   `json:"role"`
	Created         string    `json:"created"`
	Expires         string    `json:"expires"`
}

// JoinFile is a checked join file.
type JoinFile struct {
	GatewayID, GatewayURL, GatewayPubkey string
	// Role: "gateway" or "dev-orchestrator" (ADR-039 M4); a dev-orchestrator file may carry no token (slot invitation).
	Role                         string
	TLSPins                      []string
	CAPEM                        string
	ReachRelays, ReachRendezvous []string
	Expires                      time.Time
	token                        string
}

// joinHTTPSURL reports whether s is https://host[:port][/] with an allow-listed host and a port 1-65535, and returns
// the host.
func joinHTTPSURL(s string) (string, bool) {
	rest, ok := strings.CutPrefix(s, "https://")
	if !ok {
		return "", false
	}
	rest = strings.TrimSuffix(rest, "/")
	host, port := rest, ""
	if i := strings.LastIndexByte(rest, ':'); i >= 0 {
		host, port = rest[:i], rest[i+1:]
		n, err := strconv.Atoi(port)
		if err != nil || len(port) > 5 || n < 1 || n > 65535 || strings.TrimLeft(port, "0123456789") != "" {
			return "", false
		}
	}
	return host, joinHostRe.MatchString(host)
}

func joinURLList(list []string) bool {
	if len(list) == 0 || len(list) > 4 {
		return false
	}
	for _, u := range list {
		h, ok := joinHTTPSURL(u)
		if !ok || joinReachRe.MatchString(h) {
			return false
		}
	}
	return true
}

// joinSingleCert reports whether s is one PEM certificate and nothing else (no key, no second block).
func joinSingleCert(s string) bool {
	const begin, end = "-----BEGIN CERTIFICATE-----", "-----END CERTIFICATE-----"
	t := strings.TrimSpace(s)
	if len(t) > 16<<10 || !strings.HasPrefix(t, begin) || !strings.HasSuffix(t, end) || strings.Count(t, "-----BEGIN") != 1 {
		return false
	}
	body := strings.TrimSpace(t[len(begin) : len(t)-len(end)])
	return body != "" && joinPEMBodyRe.MatchString(body)
}

// ParseJoinFile checks a join file read from r at time now. Errors name the field only.
func ParseJoinFile(r io.Reader, now time.Time) (*JoinFile, error) {
	data, err := io.ReadAll(io.LimitReader(r, joinMaxBytes+1))
	if err != nil {
		return nil, errors.New("the join file could not be read")
	}
	if len(data) > joinMaxBytes {
		return nil, errors.New("the join file is larger than 64 KiB")
	}
	var raw joinRaw
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil || dec.More() {
		return nil, errors.New("the file is not a join file")
	}
	if raw.Format != JoinFormat {
		return nil, errors.New("the join file has another format than " + JoinFormat)
	}
	field := func(name string) error { return fmt.Errorf("the join file's %s is not valid", name) }
	if !joinIDRe.MatchString(raw.GatewayID) {
		return nil, field("gateway id")
	}
	host, ok := joinHTTPSURL(raw.GatewayURL)
	if !ok {
		return nil, field("gateway URL")
	}
	if !hex64.MatchString(raw.GatewayPubkey) || strings.ToLower(raw.GatewayPubkey) != raw.GatewayPubkey {
		return nil, field("gateway public key")
	}
	if len(raw.TLSPins) == 0 || len(raw.TLSPins) > 4 {
		return nil, field("TLS pins")
	}
	for _, p := range raw.TLSPins {
		if !hex64.MatchString(p) || strings.ToLower(p) != p {
			return nil, field("TLS pins")
		}
	}
	jf := &JoinFile{GatewayID: raw.GatewayID, GatewayURL: raw.GatewayURL, GatewayPubkey: raw.GatewayPubkey, TLSPins: raw.TLSPins}
	if raw.CAPEM != nil {
		if !joinSingleCert(*raw.CAPEM) {
			return nil, field("CA certificate")
		}
		jf.CAPEM = strings.TrimSpace(*raw.CAPEM)
	}
	// SECURITY: relays only with a relay-name URL and a relay-name URL only with relays (CWE-20, CWE-918).
	relayed := joinReachRe.MatchString(host)
	if raw.ReachRelays != nil {
		if !joinURLList(*raw.ReachRelays) {
			return nil, field("gateway relays")
		}
		jf.ReachRelays = *raw.ReachRelays
	}
	if relayed != (len(jf.ReachRelays) > 0) {
		return nil, field("gateway relays")
	}
	if raw.ReachRendezvous != nil {
		if len(jf.ReachRelays) == 0 || !joinURLList(*raw.ReachRendezvous) {
			return nil, field("gateway rendezvous")
		}
		jf.ReachRendezvous = *raw.ReachRendezvous
	}
	// SECURITY: the role is allow-listed; only a Dev-Orchestrator's slot invitation may omit the token, and a token,
	// when present, must have the strict form (CWE-20, NIST AC-6).
	jf.Role = "gateway"
	if raw.Role != nil {
		if *raw.Role != "gateway" && *raw.Role != "dev-orchestrator" {
			return nil, field("role")
		}
		jf.Role = *raw.Role
	}
	token := ""
	if raw.EnrollToken != nil {
		token = *raw.EnrollToken
		if !joinTokenRe.MatchString(token) {
			return nil, field("enrollment token")
		}
	} else if jf.Role != "dev-orchestrator" {
		return nil, field("enrollment token")
	}
	created, err1 := time.Parse("2006-01-02T15:04:05Z", raw.Created)
	expires, err2 := time.Parse("2006-01-02T15:04:05Z", raw.Expires)
	if err1 != nil || created.Format("2006-01-02T15:04:05Z") != raw.Created {
		return nil, field("creation time")
	}
	if err2 != nil || expires.Format("2006-01-02T15:04:05Z") != raw.Expires || !expires.After(created) || expires.Sub(created) > joinMaxValidity {
		return nil, field("expiry")
	}
	if !now.Before(expires) {
		return nil, errors.New("the join file has expired; ask the gateway operator for a new one")
	}
	jf.Expires, jf.token = expires, token
	return jf, nil
}

// JoinCheckLines prints a checked join file as key=value lines for setup.sh: gateway_url, gateway_id, public_key,
// tls_pins (comma separated), ca_pem_b64 (empty when none), relays, rendezvous, expires, role, enroll_token (empty for a
// Dev-Orchestrator's slot invitation).
// SECURITY: every value was checked above and holds no newline (CWE-93); the token is the last line, printed only
// here (CWE-532).
func (j *JoinFile) JoinCheckLines() string {
	ca := ""
	if j.CAPEM != "" {
		ca = base64.StdEncoding.EncodeToString([]byte(j.CAPEM + "\n"))
	}
	return fmt.Sprintf("gateway_url=%s\ngateway_id=%s\npublic_key=%s\ntls_pins=%s\nca_pem_b64=%s\nrelays=%s\nrendezvous=%s\nexpires=%s\nrole=%s\nenroll_token=%s\n",
		strings.TrimSuffix(j.GatewayURL, "/"), j.GatewayID, j.GatewayPubkey, strings.Join(j.TLSPins, ","), ca,
		strings.Join(j.ReachRelays, ","), strings.Join(j.ReachRendezvous, ","), j.Expires.UTC().Format("2006-01-02T15:04:05Z"), j.Role, j.token)
}

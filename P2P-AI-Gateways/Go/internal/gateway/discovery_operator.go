// discovery_operator.go - NR-18 (docs/brainstorm/21-public-gateway-identity-limits-and-master-hosting.md): the
// gateway names the signed-in person who runs it when it publishes its advert.
//
// Purpose: public directories and the master registry can require a universal-account identity on every advert
// (DIRECTORY_OPERATOR=on) and cap how many gateways and Dev-Orchestrators one person lists. With
// GATEWAY_DISCOVERY_OPERATOR=on this gateway, before each publish round, trades its stored refresh token at the account
// service (ADR-030) for a 5-minute access token with scope "operate" and the directories' audience, and sends it as
// the header X-P2P-Operator next to the signed advert. The person signs in once (desktop app or p2pai CLI, scope
// "operate") and puts the refresh token in GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE.
//
// Settings (all needed when on; off by default):
//
//	GATEWAY_DISCOVERY_OPERATOR               off | on
//	GATEWAY_DISCOVERY_OPERATOR_ISSUER        the account service's issuer URL (https only); its token endpoint is <issuer>/token
//	GATEWAY_DISCOVERY_OPERATOR_CLIENT        the client the person signed in with (p2p-desktop, p2pai-cli, ...)
//	GATEWAY_DISCOVERY_OPERATOR_AUDIENCE      the directories' audience (for example p2p-ai-directory)
//	GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE  0600 file holding the refresh token; rewritten in place on every rotation
//
// Inputs / trust boundaries: the refresh file (owner's secret), the account service's answer (trusted issuer, still
// size-capped and shape-checked). Outputs: the access token in one header to each listed directory, and the rotated
// refresh token written back to its file.
//
// Security controls:
//   - Secrets: the refresh token lives in a 0600 file (readSecretFile refuses group/other access, CWE-732) and is
//     never logged; the access token is never logged or stored (CWE-532, NIST SC-28).
//   - Rotation: the account service rotates refresh tokens and ends the whole session if an old one is replayed, so
//     the new token is written to disk (temporary file, fsync, rename) before the access token is used, and a failed
//     write stops publishing (fail closed, CWE-636). One refresh at a time (mutex).
//   - TLS: https only, certificate checks on, no redirects (CWE-295, CWE-319, CWE-601); answers capped at 64 KiB and
//     10 s (CWE-400).
//   - Fail closed: when the token cannot be fetched the round is skipped; the advert is never published without the
//     identity once this is on, and the old advert simply ages out (CWE-636).
//   - Least privilege: the token is asked for with exactly one scope, "operate", for the directories' audience only
//     (NIST AC-6). A gateway or chat token is never sent to a directory.
//
// Dependencies: Go standard library only.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// operatorMaxAnswer caps the account service's token answer.
const operatorMaxAnswer = 64 << 10

var (
	operatorClientRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
	operatorAudienceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]{2,127}$`)
	// refresh tokens made by the account service: "p2prt_" + base64url, at most 100 characters (service.go Refresh).
	operatorRefreshRe = regexp.MustCompile(`^p2prt_[A-Za-z0-9_-]{20,94}$`)
)

// operatorConfigFromEnv reads the NR-18 settings. g is the GATEWAY_-prefixed getter of ConfigFromEnv.
func operatorConfigFromEnv(c *Config, g func(key, def string) string) {
	c.DiscoveryOperator = strings.ToLower(strings.TrimSpace(g("DISCOVERY_OPERATOR", "off")))
	c.DiscoveryOperatorIssuer = strings.TrimSpace(g("DISCOVERY_OPERATOR_ISSUER", ""))
	c.DiscoveryOperatorClient = strings.TrimSpace(g("DISCOVERY_OPERATOR_CLIENT", ""))
	c.DiscoveryOperatorAudience = strings.TrimSpace(g("DISCOVERY_OPERATOR_AUDIENCE", ""))
	c.DiscoveryOperatorRefreshFile = strings.TrimSpace(g("DISCOVERY_OPERATOR_REFRESH_FILE", ""))
}

// validDiscoveryOperator checks the NR-18 settings (CWE-20). Off needs nothing; on needs advertising on and every
// setting, with an https issuer.
func validDiscoveryOperator(c *Config) error {
	switch c.DiscoveryOperator {
	case "", "off":
		return nil
	case "on":
	default:
		return errors.New("GATEWAY_DISCOVERY_OPERATOR must be off or on")
	}
	if c.DiscoveryAdvertise != "on" {
		return errors.New("GATEWAY_DISCOVERY_OPERATOR=on needs GATEWAY_DISCOVERY_ADVERTISE=on")
	}
	if err := validOperatorAccount(c, "GATEWAY_DISCOVERY_OPERATOR=on"); err != nil {
		return err
	}
	if !operatorAudienceRe.MatchString(c.DiscoveryOperatorAudience) {
		return errors.New("GATEWAY_DISCOVERY_OPERATOR_AUDIENCE must be 3-128 characters of a-z 0-9 . _ : -")
	}
	return nil
}

// validOperatorAccount checks the sign-in settings shared by discovery publishing and federation hellos: an https
// issuer, the client id and the refresh file. who names the setting that needs them, for the error text.
func validOperatorAccount(c *Config, who string) error {
	// SECURITY: https only, no user info, query or fragment: the refresh token goes nowhere else (CWE-319, CWE-918).
	if !httpsIssuer(c.DiscoveryOperatorIssuer) {
		return errors.New(who + " needs GATEWAY_DISCOVERY_OPERATOR_ISSUER, the account service's https issuer URL")
	}
	if !operatorClientRe.MatchString(c.DiscoveryOperatorClient) {
		return errors.New(who + " needs GATEWAY_DISCOVERY_OPERATOR_CLIENT, the client id the operator signed in with")
	}
	if c.DiscoveryOperatorRefreshFile == "" {
		return errors.New(who + " needs GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE")
	}
	return nil
}

// operatorSigner fetches operator access tokens for the discovery publisher.
type operatorSigner struct {
	cfg    *Config
	client *http.Client
	mu     sync.Mutex // one refresh at a time
	smu    sync.Mutex // guards lastErr, so the admin status never waits on a refresh in flight
	// lastErr is a fixed, secret-free reason for the admin status ("" after a success).
	lastErr string
}

// token trades the stored refresh token for an access token with scope "operate" for the directories' audience.
func (o *operatorSigner) token(ctx context.Context) (string, error) {
	return o.tokenFor(ctx, o.cfg.DiscoveryOperatorAudience)
}

// tokenFor trades the stored refresh token for an access token with scope "operate" for audience (the directories'
// or a federation hub's; sharedOperatorSigner keeps one signer per gateway so rotation has one writer).
//
// Returns the access token, or an error with a fixed message (never token text). On success the rotated refresh token
// is already on disk.
func (o *operatorSigner) tokenFor(ctx context.Context, audience string) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	tok, err := o.fetch(ctx, audience)
	o.smu.Lock()
	defer o.smu.Unlock()
	if err != nil {
		o.lastErr = err.Error()
		return "", err
	}
	o.lastErr = ""
	return tok, nil
}

func (o *operatorSigner) fetch(ctx context.Context, audience string) (string, error) {
	rt, err := readSecretFile(o.cfg.DiscoveryOperatorRefreshFile, "GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE")
	if err != nil {
		return "", err
	}
	if !operatorRefreshRe.MatchString(rt) {
		return "", errors.New("the operator refresh file does not hold a refresh token; sign in again")
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}, "client_id": {o.cfg.DiscoveryOperatorClient},
		"resource": {audience}, "scope": {"operate"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.cfg.DiscoveryOperatorIssuer, "/")+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("bad operator issuer URL")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := o.client.Do(req)
	if err != nil {
		return "", errors.New("the account service did not answer")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, operatorMaxAnswer+1))
	if err != nil || len(body) > operatorMaxAnswer {
		return "", errors.New("the account service's answer was too large")
	}
	var out struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Scope   string `json:"scope"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(body, &out)
	if resp.StatusCode != http.StatusOK {
		// The error code is a fixed word from the service (for example invalid_grant = signed out); kept short.
		if operatorClientRe.MatchString(strings.ReplaceAll(out.Error, "_", "-")) {
			return "", errors.New("the account service refused the operator sign-in: " + out.Error)
		}
		return "", errors.New("the account service refused the operator sign-in")
	}
	// SECURITY: the new refresh token is saved before the access token is used; the old one is dead now, and a
	// replayed old one would end the whole sign-in (CWE-636).
	if operatorRefreshRe.MatchString(out.Refresh) {
		if err := writeFileAtomic(o.cfg.DiscoveryOperatorRefreshFile, []byte(out.Refresh+"\n")); err != nil {
			return "", errors.New("could not save the rotated operator refresh token")
		}
	} else {
		return "", errors.New("the account service's answer had no refresh token")
	}
	if out.Access == "" || len(out.Access) > 4096 || strings.Count(out.Access, ".") != 2 || out.Scope != "operate" {
		return "", errors.New("the account service's answer had no operate token")
	}
	return out.Access, nil
}

// status is the admin view: on/off and the last failure reason (fixed text, no secrets).
func (o *operatorSigner) status() Map {
	if o == nil {
		return Map{"on": false}
	}
	o.smu.Lock()
	defer o.smu.Unlock()
	return Map{"on": true, "audience": o.cfg.DiscoveryOperatorAudience, "last_error": o.lastErr}
}

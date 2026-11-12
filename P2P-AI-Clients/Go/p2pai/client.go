// Package p2pai is the Go client of a P2P AI gateway (docs/features/client-sdk-go.md).
//
// Purpose: one small, dependency-free library that applications and the p2pai CLI use to call a
// gateway's public API (docs/api/gateway.md): models, chat (whole or streamed), embeddings, usage,
// job progress, files, projects and sandbox runs. It speaks the same wire format as any OpenAI
// client, plus the gateway's own routes.
//
// Inputs / trust boundaries: the gateway URL, API key and request values come from the calling
// program; every response comes from the network and is untrusted. The client is the trust
// boundary between the two: it checks what it sends (URL, key, ids) and bounds what it reads.
//
// Security controls:
//   - CWE-319, NIST SC-8: https is required, except for a loopback gateway (127.0.0.0/8, ::1,
//     localhost); plain http elsewhere needs Options.AllowInsecureHTTP, marked DEV ONLY.
//   - CWE-295, NIST SC-13: TLS 1.2 or newer with certificate verification always on; an optional
//     CA file replaces the system roots for a private CA. There is no option to skip verification.
//   - CWE-601, CWE-200: redirects are never followed, so the key is never sent to another URL.
//   - CWE-113, CWE-93: the key is checked for control characters before it goes into a header.
//   - CWE-22, CWE-74: ids that go into a path are allow-listed and path-escaped.
//   - CWE-400, CWE-770: every response body is capped (Options.MaxResponseBytes, 16 MiB by
//     default; downloads have their own cap) and SSE lines are bounded.
//   - CWE-209, CWE-532: errors carry the gateway's status, code, message and request id, never
//     the key or the request body; Client has no exported field that holds the key.
//
// Dependencies: Go standard library only (net/http, crypto/tls, encoding/json).
package p2pai

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Version is the client's version, sent in the User-Agent header.
const Version = "0.1.0"

const (
	defaultMaxResponse = 16 << 20 // the gateway's own request cap; no JSON answer is larger
	defaultMaxDownload = 1 << 30
	defaultTimeout     = 5 * time.Minute
	maxKeyLen          = 512
	maxErrorBody       = 64 << 10
)

// Options configures a Client. The zero value is a safe default.
type Options struct {
	// CAFile is a PEM file of the CA certificates that sign the gateway's certificate. When set it
	// replaces the system roots (a private CA). Empty: the system roots.
	CAFile string
	// Timeout bounds every call that is not a stream (default 5 minutes; a chat answer can take
	// that long on a busy network). Streams run until the caller's context ends.
	Timeout time.Duration
	// MaxResponseBytes caps every JSON response (default 16 MiB).
	MaxResponseBytes int64
	// MaxDownloadBytes caps a file download (default 1 GiB).
	MaxDownloadBytes int64
	// Trust raises the trust level of every request to "trusted" or "private" (header
	// X-P2P-Trust; it can only raise the key's own level). Empty: the key's level.
	Trust string
	// AllowInsecureHTTP permits plain http to a gateway that is not on loopback.
	// SECURITY-WARNING: INSECURE — DEV ONLY. The key and every prompt cross the network in clear
	// text (CWE-319).
	AllowInsecureHTTP bool
	// HTTPClient replaces the client's own HTTP client (tests). Its redirect policy and TLS
	// settings are the caller's responsibility; CAFile is ignored.
	HTTPClient *http.Client
	// UserAgent is added before the client's own User-Agent (for example "myapp/1.2").
	UserAgent string
}

// Client calls one gateway with one API key. It is safe for concurrent use.
type Client struct {
	base        *url.URL
	key         string // SECURITY: unexported, never printed or put in an error (CWE-532)
	hc          *http.Client
	timeout     time.Duration
	maxResp     int64
	maxDownload int64
	trust       string
	ua          string
}

// APIError is a non-2xx answer from the gateway, in the gateway's error format
// {"error":{"message","type","code"}}.
type APIError struct {
	Status    int    // HTTP status
	Code      string // the gateway's error code, such as "unauthenticated" or "quota_exceeded"
	Type      string // the error type, when the gateway sent one
	Message   string // the gateway's message (it holds no secret)
	RequestID string // X-Request-Id: quote it when reporting a problem
	// RetryAfter is the Retry-After header in seconds, 0 when absent.
	RetryAfter int
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "gateway answered %d", e.Status)
	if e.Code != "" {
		fmt.Fprintf(&b, " (%s)", e.Code)
	}
	if e.Message != "" {
		fmt.Fprintf(&b, ": %s", e.Message)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " [request %s]", e.RequestID)
	}
	return b.String()
}

// ErrInvalidID is returned before any request when an id has characters an id never has.
var ErrInvalidID = errors.New("p2pai: invalid id")

// idRe allow-lists the ids the client puts into a path (file, project, job and run ids are
// letters, digits, "-" and "_"; model names add ".", ":" and "/" and use modelRe).
var (
	idRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
	modelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)
)

// New returns a client of the gateway at baseURL (for example "https://gw.example:8080") with
// API key key.
//
// Errors: the URL is not absolute, has user info, a query or a fragment, is http to a host that
// is not loopback without AllowInsecureHTTP, the key is empty, too long or holds control
// characters, the CA file cannot be read or holds no certificate, or Trust is not an allowed level.
//
// SECURITY: the checks run before any connection, so a bad setting never sends the key.
func New(baseURL, key string, o Options) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("p2pai: the gateway URL must be an absolute http(s) URL")
	}
	// SECURITY: no credentials in the URL (they would end up in logs, CWE-598), no query or
	// fragment that would be glued onto every path.
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("p2pai: the gateway URL must not hold user info, a query or a fragment")
	}
	// SECURITY: plain http only to loopback, unless the caller opts in (CWE-319).
	if u.Scheme == "http" && !isLoopback(u.Hostname()) && !o.AllowInsecureHTTP {
		return nil, errors.New("p2pai: plain http is allowed only to a loopback gateway; use https")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	if err := checkKey(key); err != nil {
		return nil, err
	}
	switch o.Trust {
	case "", "public", "trusted", "private":
	default:
		return nil, errors.New(`p2pai: Trust must be "public", "trusted" or "private"`)
	}
	c := &Client{base: u, key: key, timeout: o.Timeout, maxResp: o.MaxResponseBytes,
		maxDownload: o.MaxDownloadBytes, trust: o.Trust, ua: "p2pai-go/" + Version}
	if c.timeout <= 0 {
		c.timeout = defaultTimeout
	}
	if c.maxResp <= 0 {
		c.maxResp = defaultMaxResponse
	}
	if c.maxDownload <= 0 {
		c.maxDownload = defaultMaxDownload
	}
	if ua := strings.TrimSpace(o.UserAgent); ua != "" {
		if strings.ContainsFunc(ua, isCtl) || len(ua) > 200 {
			return nil, errors.New("p2pai: invalid UserAgent")
		}
		c.ua = ua + " " + c.ua
	}
	if o.HTTPClient != nil {
		c.hc = o.HTTPClient
		return c, nil
	}
	// SECURITY: TLS 1.2 minimum, verification on, Go's default (AEAD) cipher suites (NIST
	// SP 800-52r2, CWE-327).
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if o.CAFile != "" {
		pem, err := os.ReadFile(o.CAFile)
		if err != nil {
			return nil, errors.New("p2pai: the CA file cannot be read")
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("p2pai: the CA file holds no PEM certificate")
		}
		tc.RootCAs = pool
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tc,
		TLSHandshakeTimeout:   15 * time.Second,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       90 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	c.hc = &http.Client{Transport: tr,
		// SECURITY: never follow a redirect; the key must not reach another URL (CWE-601).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return c, nil
}

// BaseURL returns the gateway URL the client calls (it never holds the key).
func (c *Client) BaseURL() string { return c.base.String() }

// String describes the client without the key, so printing a Client never leaks it (CWE-532).
func (c *Client) String() string { return "p2pai.Client{" + c.base.String() + "}" }

func isCtl(r rune) bool { return r < 0x20 || r == 0x7f }

// checkKey rejects a key that cannot be sent safely in a header.
//
// SECURITY: control characters (CR, LF) would split the header (CWE-113); spaces never occur in
// gateway keys. The message never echoes the key.
func checkKey(key string) error {
	if key == "" {
		return errors.New("p2pai: an API key is required")
	}
	if len(key) > maxKeyLen || strings.ContainsFunc(key, func(r rune) bool { return isCtl(r) || r == ' ' || r > 0x7e }) {
		return errors.New("p2pai: the API key has an invalid format")
	}
	return nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// checkID returns ErrInvalidID unless id matches the id allow-list.
func checkID(id string) error {
	if !idRe.MatchString(id) {
		return ErrInvalidID
	}
	return nil
}

// endpoint joins the base path and p (which starts with "/" and holds only escaped parts).
func (c *Client) endpoint(p string, q url.Values) string {
	u := *c.base
	u.Path = c.base.Path + p
	if len(q) > 0 {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// newRequest builds an authenticated request. body may be nil, an io.Reader (sent as is with
// contentType) or a value marshalled as JSON.
func (c *Client) newRequest(ctx context.Context, method, p string, q url.Values, body any, contentType string) (*http.Request, error) {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case io.Reader:
		rd = b
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			return nil, fmt.Errorf("p2pai: encode request: %w", err)
		}
		rd, contentType = bytes.NewReader(buf), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(p, q), rd)
	if err != nil {
		return nil, errors.New("p2pai: cannot build the request")
	}
	// SECURITY: the key goes only into this header, to the URL fixed in New (CWE-522).
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.trust != "" {
		req.Header.Set("X-P2P-Trust", c.trust)
	}
	return req, nil
}

// send runs req and returns the response when its status is 2xx; any other status becomes an
// *APIError (and a 3xx, which is never followed, too).
func (c *Client) send(req *http.Request) (*http.Response, error) {
	res, err := c.hc.Do(req)
	if err != nil {
		// SECURITY: url.Error holds the URL, never the header with the key.
		return nil, fmt.Errorf("p2pai: %s %s: %w", req.Method, req.URL.Path, unwrapURLError(err))
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	return nil, parseAPIError(res)
}

func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// parseAPIError reads at most 64 KiB of an error answer and turns it into an *APIError.
func parseAPIError(res *http.Response) *APIError {
	e := &APIError{Status: res.StatusCode, RequestID: res.Header.Get("X-Request-Id")}
	if s := res.Header.Get("Retry-After"); s != "" {
		var n int
		if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n > 0 && n < 86400 {
			e.RetryAfter = n
		}
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
	var env struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &env) == nil && len(env.Error) > 0 {
		var obj struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		}
		var s string
		if json.Unmarshal(env.Error, &obj) == nil {
			e.Message, e.Type = obj.Message, obj.Type
			if cs, ok := obj.Code.(string); ok {
				e.Code = cs
			}
		} else if json.Unmarshal(env.Error, &s) == nil {
			e.Message = s // the older {"error": "text"} form
		}
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 && e.Message == "" {
		e.Message = "redirect refused"
	}
	e.Message = clean(e.Message, 500)
	e.Code = clean(e.Code, 64)
	e.Type = clean(e.Type, 64)
	e.RequestID = clean(e.RequestID, 64)
	return e
}

// clean drops control characters and cuts s to n bytes, so a hostile answer cannot forge lines
// in the caller's log or terminal (CWE-117, CWE-150).
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if isCtl(r) || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

// withTimeout applies Options.Timeout unless ctx already has a deadline.
func (c *Client) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, has := ctx.Deadline(); has {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

// doJSON sends a request and decodes a JSON answer into out (when out is not nil).
func (c *Client) doJSON(ctx context.Context, method, p string, q url.Values, body, out any) error {
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req, err := c.newRequest(ctx, method, p, q, body, "")
	if err != nil {
		return err
	}
	return c.decode(req, out)
}

func (c *Client) decode(req *http.Request, out any) error {
	res, err := c.send(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// SECURITY: read at most maxResp+1 bytes; a larger answer is refused, not truncated (CWE-400).
	raw, err := io.ReadAll(io.LimitReader(res.Body, c.maxResp+1))
	if err != nil {
		return fmt.Errorf("p2pai: read response: %w", err)
	}
	if int64(len(raw)) > c.maxResp {
		return errors.New("p2pai: the response is larger than MaxResponseBytes")
	}
	if out == nil || res.StatusCode == http.StatusNoContent || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("p2pai: the gateway's answer is not valid JSON for this call")
	}
	return nil
}

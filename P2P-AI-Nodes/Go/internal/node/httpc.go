package node

// HTTP client with optional mTLS / SHA-256 certificate pin; size-capped responses (CWE-770); NDJSON streaming. Redirects are disabled to prevent credential and prompt forwarding.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"
)

const maxResponse = 64 << 20

type HTTPError struct{ Status int }

func (e *HTTPError) Error() string { return fmt.Sprintf("http %d", e.Status) }

type Client struct {
	base string
	hc   *http.Client
}

func NewClient(base string, t TLSConfig, timeout time.Duration) (*Client, error) {
	return newClient(base, t, timeout, nil)
}

// newClient builds the client; control, when non-nil, is installed as the dialer's Control hook so every
// resolved address is checked right before connect (NODE-SPEC 10.1 ollama_url policy, CWE-918).
func newClient(base string, t TLSConfig, timeout time.Duration, control func(string, string, syscall.RawConn) error) (*Client, error) {
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, errors.New("endpoint URL must use http or https")
	}
	if err := validateTLSConfig(base, t); err != nil {
		return nil, err
	}
	tr := &http.Transport{}
	if control != nil {
		// SECURITY: no proxy (Transport.Proxy stays nil) and a policy-checked dialer for the provider Ollama.
		d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: control}
		tr.DialContext = d.DialContext
	}
	if strings.HasPrefix(base, "https://") {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12} // SECURITY: verification stays on (CWE-295)
		if t.CAFile != "" {
			pem, err := os.ReadFile(t.CAFile)
			if err != nil {
				return nil, err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, errors.New("bad ca_file")
			}
			cfg.RootCAs = pool
		}
		if t.ClientCertFile != "" {
			key := t.ClientKeyFile
			if key == "" {
				key = t.ClientCertFile
			}
			cert, err := tls.LoadX509KeyPair(t.ClientCertFile, key)
			if err != nil {
				return nil, err
			}
			cfg.Certificates = []tls.Certificate{cert}
		}
		if pin := strings.ToLower(strings.ReplaceAll(t.PinSHA256, ":", "")); pin != "" {
			cfg.VerifyPeerCertificate = func(raw [][]byte, _ [][]*x509.Certificate) error {
				if len(raw) == 0 {
					return errors.New("no certificate")
				}
				s := sha256.Sum256(raw[0])
				if hex.EncodeToString(s[:]) != pin {
					return errors.New("certificate pin mismatch")
				}
				return nil
			}
		}
		tr.TLSClientConfig = cfg
	}
	return &Client{base: strings.TrimRight(base, "/"), hc: &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) do(method, path string, body any, headers map[string]string) (*http.Response, error) {
	return c.doCtx(context.Background(), method, path, body, headers)
}

func (c *Client) doCtx(ctx context.Context, method, path string, body any, headers map[string]string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return c.hc.Do(req)
}

// errBadResponse is a backend answer that is unreadable, not JSON or larger than maxResponse.
var errBadResponse = errors.New("bad or oversized response")

// JSON performs a request and decodes a JSON object response.
func (c *Client) JSON(method, path string, body any, headers map[string]string) (map[string]any, error) {
	return c.JSONCtx(context.Background(), method, path, body, headers)
}

// JSONCtx is JSON with a context, so a long request (a heartbeat the gateway holds open) can be cut short.
func (c *Client) JSONCtx(ctx context.Context, method, path string, body any, headers map[string]string) (map[string]any, error) {
	res, err := c.doCtx(ctx, method, path, body, headers)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return nil, errors.New("bad or oversized response")
	}
	if res.StatusCode >= 300 {
		return nil, &HTTPError{res.StatusCode}
	}
	out := map[string]any{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Stream calls fn for each NDJSON line until EOF or fn returns false.
func (c *Client) Stream(method, path string, body any, fn func(map[string]any) bool) error {
	return c.stream(context.Background(), method, path, body, fn)
}

// StreamIdle is Stream with an idle limit instead of the client's whole-request timeout: it fails when no line
// arrives for idle. Use it on a client built with timeout 0. A model download can take hours, but a stalled one must
// not hold the node's model lock forever (NODE-SPEC 4.1; CWE-400).
func (c *Client) StreamIdle(method, path string, body any, idle time.Duration, fn func(map[string]any) bool) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t := time.AfterFunc(idle, cancel) // SECURITY: a silent backend is cut off after idle
	defer t.Stop()
	return c.stream(ctx, method, path, body, func(m map[string]any) bool {
		t.Reset(idle)
		return fn(m)
	})
}

func (c *Client) stream(ctx context.Context, method, path string, body any, fn func(map[string]any) bool) error {
	res, err := c.doCtx(ctx, method, path, body, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return &HTTPError{res.StatusCode}
	}
	r := bufio.NewReaderSize(res.Body, 64<<10)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > maxResponse {
			return errors.New("line too large")
		}
		if t := bytes.TrimSpace(line); len(t) > 0 {
			m := map[string]any{}
			if json.Unmarshal(t, &m) != nil {
				return errors.New("bad ndjson")
			}
			if !fn(m) {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

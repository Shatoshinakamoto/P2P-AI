package shard

// register.go -- keeps p2pshard registered with the gateway as a "distributed" node for its one model.
//
// Purpose: POST /v1/nodes/register (enrollment token) once, then POST /v1/nodes/heartbeat (node token) at the
//   interval the gateway asks for; register again when the gateway forgets the node (401); DELETE the
//   registration on shutdown.
// Inputs / trust boundaries: the gateway's answers (JSON, size-capped and strictly typed). The enrollment token
//   and node token are secrets: they only go in the Authorization header to the configured gateway URL.
// Security controls: TLS verification always on, optional private CA pin (gateway_ca; NIST SC-8, SC-23,
//   CWE-295); redirects refused so a token is never sent to another host (CWE-601); response bodies capped
//   (CWE-400); tokens never logged (CWE-532); request timeouts and capped back-off (NIST SC-5).
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var nodeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Registrar talks to the gateway's node API.
type Registrar struct {
	cfg    *Config
	enroll string
	hc     *http.Client
	log    *slog.Logger

	id, token string
	interval  time.Duration
}

// NewRegistrar builds the client. caPEM is the gateway CA bundle (nil = system roots).
func NewRegistrar(cfg *Config, enrollToken string, caPEM []byte, log *slog.Logger) (*Registrar, error) {
	tcfg := &tls.Config{MinVersion: tls.VersionTLS12} // SECURITY: TLS 1.2 minimum, verification on (CWE-295)
	if len(caPEM) > 0 {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("gateway_ca holds no PEM certificate")
		}
		tcfg.RootCAs = pool
	}
	tr := &http.Transport{TLSClientConfig: tcfg, Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 15 * time.Second}
	hc := &http.Client{Transport: tr, Timeout: 20 * time.Second,
		// SECURITY: never follow a redirect with the bearer token (CWE-601, CWE-522).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Registrar{cfg: cfg, enroll: enrollToken, hc: hc, log: log, interval: 10 * time.Second}, nil
}

type statusErr int

func (s statusErr) Error() string { return fmt.Sprintf("gateway answered %d", int(s)) }

func (r *Registrar) call(ctx context.Context, method, path, bearer string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.cfg.GatewayURL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := r.hc.Do(req)
	if err != nil {
		return errors.New("gateway unreachable")
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10)) // SECURITY: capped (CWE-400)
	if resp.StatusCode/100 != 2 {
		return statusErr(resp.StatusCode)
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		return errors.New("gateway answer is not the expected JSON")
	}
	return nil
}

// Register enrolls the node. SECURITY: kind is fixed to "distributed" and the models list to the one configured
// model; the gateway assigns trust itself (it never reads it from the body).
func (r *Registrar) Register(ctx context.Context) error {
	var out struct {
		NodeID   string  `json:"node_id"`
		Token    string  `json:"node_token"`
		Interval float64 `json:"heartbeat_interval_sec"`
	}
	body := map[string]any{"name": r.cfg.Name, "kind": "distributed", "endpoint": strings.TrimRight(r.cfg.Endpoint, "/"),
		"models": []string{r.cfg.Model.Name}, "vram_gb": r.cfg.VRAMGB, "ram_gb": r.cfg.RAMGB,
		// ADR-038 E5: the head's stage engine, so the gateway can choose per pipeline (engine auto|cpp|nexus).
		"stage_engines": []string{r.cfg.Head.Engine}}
	if err := r.call(ctx, http.MethodPost, "/v1/nodes/register", r.enroll, body, &out); err != nil {
		return err
	}
	if !nodeIDRe.MatchString(out.NodeID) || out.Token == "" || len(out.Token) > 512 {
		return errors.New("gateway answer has no usable node id or token")
	}
	r.id, r.token = out.NodeID, out.Token
	if out.Interval >= 1 && out.Interval <= 300 {
		r.interval = time.Duration(out.Interval * float64(time.Second))
	}
	r.log.Info("registered with the gateway", "node_id", r.id, "model", r.cfg.Model.Name,
		"heartbeat_s", r.interval.Seconds())
	return nil
}

// Heartbeat reports the node alive. A 401 means the gateway no longer knows the token.
func (r *Registrar) Heartbeat(ctx context.Context) error {
	return r.call(ctx, http.MethodPost, "/v1/nodes/heartbeat", r.token, map[string]any{"models": []string{r.cfg.Model.Name}}, nil)
}

// Deregister removes the registration (best effort, at shutdown).
func (r *Registrar) Deregister(ctx context.Context) {
	if r.id == "" {
		return
	}
	if err := r.call(ctx, http.MethodDelete, "/v1/nodes/"+r.id, r.token, nil, nil); err != nil {
		r.log.Warn("deregister failed", "error", err.Error())
	}
}

// Loop registers and heartbeats until ctx ends, then deregisters. Failures back off up to 60 s.
func (r *Registrar) Loop(ctx context.Context) {
	backoff := time.Second
	registered := false
	for {
		var err error
		if !registered {
			err = r.Register(ctx)
			registered = err == nil
		} else if err = r.Heartbeat(ctx); err != nil {
			var se statusErr
			if errors.As(err, &se) && int(se) == http.StatusUnauthorized {
				r.log.Warn("the gateway forgot this node; registering again")
				registered = false
			}
		}
		wait := r.interval
		if err != nil {
			if ctx.Err() == nil {
				r.log.Warn("gateway call failed", "error", err.Error(), "retry_s", backoff.Seconds())
			}
			wait = backoff
			backoff = min(backoff*2, 60*time.Second)
		} else {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			dctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			r.Deregister(dctx)
			cancel()
			return
		case <-time.After(wait):
		}
	}
}

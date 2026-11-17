package gateway

// reach_rendezvous_test.go: the HTTPS reach rendezvous on the Go gateway and hub (ADR-026 phase 3b,
// reach_rendezvous.go): the shared vectors are accepted as real registrations, a full exchange (register, long poll,
// connect, answer) works, every refusal fails closed, the handler is mounted only when switched on, and the
// configuration rules hold. TEST ONLY keys: the vector seeds are public.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type rvVector struct {
	Seed      string `json:"seed"`
	GatewayID string `json:"gateway_id"`
	PublicKey string `json:"public_key"`
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
	Host      string `json:"host"`
	Payload   string `json:"payload"`
	Sig       string `json:"sig"`
}

func rvVectors(t *testing.T) []rvVector {
	b, err := os.ReadFile("../../../../decentralized/protocol/vectors/reach-rendezvous.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Register []rvVector `json:"register"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Register) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	return v.Register
}

// rvPost sends a JSON body (or a GET when body is nil and method is GET) and returns the status and the body.
func rvPost(t *testing.T, c *http.Client, method, url, token string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func rvRegBody(v rvVector) map[string]any {
	return map[string]any{"v": 1, "gateway_id": v.GatewayID, "public_key": v.PublicKey, "nonce": v.Nonce, "expires_at": v.ExpiresAt, "sig": v.Sig}
}

func TestReachRendezvousVectors(t *testing.T) {
	for _, v := range rvVectors(t) {
		seed, _ := hex.DecodeString(v.Seed)
		k := ed25519.NewKeyFromSeed(seed)
		pub := k.Public().(ed25519.PublicKey)
		if base64.StdEncoding.EncodeToString(pub) != v.PublicKey || rvGatewayIDOf(pub) != v.GatewayID {
			t.Fatalf("key or id differs for %s", v.GatewayID)
		}
		p := rendezvousRegPayload(v.GatewayID, v.Nonce, v.ExpiresAt, v.Host)
		if string(p) != v.Payload || base64.StdEncoding.EncodeToString(ed25519.Sign(k, p)) != v.Sig {
			t.Fatalf("payload or signature differs for %s", v.GatewayID)
		}
		// The vector is accepted by the server as a real registration, at the vector's host and time.
		rv := newReachRendezvous(rendezvousConfig{Host: v.Host, Now: func() time.Time { return time.Unix(v.ExpiresAt-60, 0) }})
		srv := httptest.NewServer(rv)
		st, body := rvPost(t, srv.Client(), "POST", srv.URL+"/v1/reach/register", "", rvRegBody(v))
		// SECURITY: the same registration again is a replay (CWE-294).
		st2, _ := rvPost(t, srv.Client(), "POST", srv.URL+"/v1/reach/register", "", rvRegBody(v))
		// SECURITY: at another host the signature does not hold (CWE-290).
		other := newReachRendezvous(rendezvousConfig{Host: "other.example.org", Now: func() time.Time { return time.Unix(v.ExpiresAt-60, 0) }})
		osrv := httptest.NewServer(other)
		st3, _ := rvPost(t, osrv.Client(), "POST", osrv.URL+"/v1/reach/register", "", rvRegBody(v))
		srv.Close()
		osrv.Close()
		if st != 200 || !strings.Contains(string(body), `"token"`) || st2 != 409 || st3 != 401 {
			t.Fatalf("%s: register %d %s, replay %d, other host %d", v.GatewayID, st, body, st2, st3)
		}
	}
}

// rvSigned makes a fresh registration for key k at host.
func rvSigned(k ed25519.PrivateKey, host string, exp int64) map[string]any {
	pub := k.Public().(ed25519.PublicKey)
	id := rvGatewayIDOf(pub)
	nb := make([]byte, 32)
	_, _ = rand.Read(nb)
	nonce := hex.EncodeToString(nb)
	return map[string]any{"v": 1, "gateway_id": id, "public_key": base64.StdEncoding.EncodeToString(pub), "nonce": nonce,
		"expires_at": exp, "sig": base64.StdEncoding.EncodeToString(ed25519.Sign(k, rendezvousRegPayload(id, nonce, exp, host)))}
}

func TestReachRendezvousExchange(t *testing.T) {
	rv := newReachRendezvous(rendezvousConfig{AllowLoopback: true, PollWait: 3 * time.Second, AnswerWait: 3 * time.Second})
	srv := httptest.NewServer(rv)
	defer srv.Close()
	c := srv.Client()
	host := strings.TrimPrefix(srv.URL, "http://")
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	reg := rvSigned(k, host, time.Now().Unix()+60)
	id := reg["gateway_id"].(string)
	st, body := rvPost(t, c, "POST", srv.URL+"/v1/reach/register", "", reg)
	var tok struct {
		Token string `json:"token"`
	}
	if st != 200 || json.Unmarshal(body, &tok) != nil || len(tok.Token) != 64 {
		t.Fatalf("register: %d %s", st, body)
	}
	// The gateway answers the offer it receives on its long poll.
	done := make(chan string, 1)
	go func() {
		req, _ := http.NewRequest("GET", srv.URL+"/v1/reach/inbox", nil)
		req.Header.Set("Authorization", "Bearer "+tok.Token)
		resp, err := c.Do(req)
		if err != nil {
			done <- err.Error()
			return
		}
		var in struct {
			Offers []rvOffer `json:"offers"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&in)
		resp.Body.Close()
		if len(in.Offers) != 1 || len(in.Offers[0].Cands) != 1 {
			done <- "offers: " + strconv.Itoa(len(in.Offers))
			return
		}
		b, _ := json.Marshal(map[string]any{"offer_id": in.Offers[0].ID, "answer": map[string]any{"peer": "x", "cands": []string{"127.0.0.1:9"}}})
		areq, _ := http.NewRequest("POST", srv.URL+"/v1/reach/answer", bytes.NewReader(b))
		areq.Header.Set("Content-Type", "application/json")
		areq.Header.Set("Authorization", "Bearer "+tok.Token)
		aresp, err := c.Do(areq)
		if err != nil {
			done <- err.Error()
			return
		}
		aresp.Body.Close()
		done <- strconv.Itoa(aresp.StatusCode)
	}()
	time.Sleep(100 * time.Millisecond)
	// SECURITY: a candidate that is neither the dialer's own address nor private is dropped (CWE-918): 8.8.8.8 goes.
	st, body = rvPost(t, c, "POST", srv.URL+"/v1/reach/connect", "", map[string]any{"v": 1, "gateway_id": id,
		"nonce": strings.Repeat("ab", 32), "cands": []string{"127.0.0.1:4000", "8.8.8.8:4000"}})
	if st != 200 || !strings.Contains(string(body), `"answer"`) {
		t.Fatalf("connect: %d %s", st, body)
	}
	if got := <-done; got != "204" {
		t.Fatalf("gateway side: %s", got)
	}
	// Unknown gateway, no usable candidate, unknown token, wrong method or path: all refused.
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/connect", "", map[string]any{"v": 1, "gateway_id": strings.Repeat("cd", 20),
		"nonce": strings.Repeat("ab", 32), "cands": []string{"127.0.0.1:4000"}}); st != 404 {
		t.Errorf("unknown gateway: %d", st)
	}
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/connect", "", map[string]any{"v": 1, "gateway_id": id,
		"nonce": strings.Repeat("ab", 32), "cands": []string{"8.8.8.8:4000"}}); st != 400 {
		t.Errorf("only foreign candidates: %d", st)
	}
	if st, _ := rvPost(t, c, "GET", srv.URL+"/v1/reach/inbox", strings.Repeat("0", 64), nil); st != 401 {
		t.Errorf("unknown token: %d", st)
	}
	// SECURITY: a gateway cannot answer an offer that is not its own (CWE-639).
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/answer", tok.Token, map[string]any{"offer_id": strings.Repeat("ef", 16),
		"answer": map[string]any{}}); st != 404 {
		t.Errorf("unknown offer: %d", st)
	}
	if st, _ := rvPost(t, c, "GET", srv.URL+"/v1/reach/register", "", nil); st != 404 {
		t.Errorf("GET register: %d", st)
	}
}

func TestReachRendezvousRefusals(t *testing.T) {
	now := time.Now()
	rv := newReachRendezvous(rendezvousConfig{MaxGateways: 1, ConnectPerMin: 2, Now: func() time.Time { return now }})
	srv := httptest.NewServer(rv)
	defer srv.Close()
	c := srv.Client()
	host := strings.TrimPrefix(srv.URL, "http://")
	_, k, _ := ed25519.GenerateKey(rand.Reader)
	for name, body := range map[string]any{
		"unknown field": map[string]any{"v": 1, "x": 1},
		"version":       func() map[string]any { m := rvSigned(k, host, now.Unix()+60); m["v"] = 2; return m }(),
		"past expiry":   rvSigned(k, host, now.Unix()-1),
		"far expiry":    rvSigned(k, host, now.Unix()+121),
		"id not of key": func() map[string]any {
			m := rvSigned(k, host, now.Unix()+60)
			m["gateway_id"] = strings.Repeat("ab", 20)
			return m
		}(),
		"big body": map[string]any{"v": 1, "sig": strings.Repeat("a", 5000)},
	} {
		if st, b := rvPost(t, c, "POST", srv.URL+"/v1/reach/register", "", body); st != 400 {
			t.Errorf("%s: %d %s", name, st, b)
		}
	}
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/register", "", rvSigned(k, "wrong.example.org", now.Unix()+60)); st != 401 {
		t.Errorf("wrong host: %d", st)
	}
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/register", "", rvSigned(k, host, now.Unix()+60)); st != 200 {
		t.Errorf("first: %d", st)
	}
	_, k2, _ := ed25519.GenerateKey(rand.Reader)
	if st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/register", "", rvSigned(k2, host, now.Unix()+60)); st != 503 {
		t.Errorf("full: %d", st)
	}
	// SECURITY: connect requests are budgeted per source address (CWE-400).
	statuses := []int{}
	for i := 0; i < 3; i++ {
		st, _ := rvPost(t, c, "POST", srv.URL+"/v1/reach/connect", "", map[string]any{"v": 1})
		statuses = append(statuses, st)
	}
	if statuses[2] != 429 {
		t.Errorf("connect budget: %v", statuses)
	}
	// Without application/json the body is refused.
	req, _ := http.NewRequest("POST", srv.URL+"/v1/reach/register", strings.NewReader("{}"))
	if resp, err := c.Do(req); err != nil || resp.StatusCode != 400 {
		t.Errorf("no content type: %v", err)
	} else {
		resp.Body.Close()
	}
}

func TestReachRendezvousMountedOnlyWhenOn(t *testing.T) {
	e := setup(t, nil)
	if e.gw.rv != nil {
		t.Fatal("rendezvous on by default")
	}
	off := e.call("POST", "/v1/reach/register", "", map[string]any{"v": 1})
	e.gw.rv = newReachRendezvous(rendezvousConfig{})
	on := e.call("POST", "/v1/reach/register", "", map[string]any{"v": 1})
	if off.status == 400 || on.status != 400 || !strings.Contains(on.text, "bad_request") {
		t.Fatalf("off %d %s, on %d %s", off.status, off.text, on.status, on.text)
	}
}

func TestReachRendezvousConfig(t *testing.T) {
	base := func() Config { c := DefaultConfig(); c.TLSCert, c.TLSKey = "c.pem", "k.pem"; return c }
	for _, ok := range []func(*Config){
		func(c *Config) {},
		func(c *Config) { c.ReachRendezvous = "on" },
		func(c *Config) { c.ReachRendezvous = "on"; c.ReachRendezvousHost = "hub.example.org:8443" },
	} {
		c := base()
		ok(&c)
		if err := validReachRendezvousConfig(&c); err != nil {
			t.Errorf("refused: %v", err)
		}
	}
	for _, bad := range []func(*Config){
		func(c *Config) { c.ReachRendezvous = "yes" },
		func(c *Config) { c.ReachRendezvous = "on"; c.TLSCert = "" },
		func(c *Config) { c.ReachRendezvous = "on"; c.ReachRendezvousMax = 0 },
		func(c *Config) { c.ReachRendezvous = "on"; c.ReachRendezvousHost = "Hub.Example.org" },
		func(c *Config) { c.ReachRendezvous = "on"; c.ReachRendezvousHost = "hub.example.org:0" },
		func(c *Config) {
			c.ReachRendezvous = "on"
			c.ReachRendezvousHost = strings.Repeat("ab", 20) + ".reach.p2p-ai.invalid"
		},
	} {
		c := base()
		bad(&c)
		if err := validReachRendezvousConfig(&c); err == nil {
			t.Errorf("accepted %+v", c.ReachRendezvousHost)
		}
	}
	c, err := ConfigFromEnv(func(k string) string {
		return map[string]string{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 20), "GATEWAY_REACH_RENDEZVOUS": "ON", "GATEWAY_REACH_RENDEZVOUS_MAX": "7"}[k]
	})
	if c.ReachRendezvous != "on" || c.ReachRendezvousMax != 7 {
		t.Errorf("env: %v %+v", err, c.ReachRendezvous)
	}
}

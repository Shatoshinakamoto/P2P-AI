package gateway

// node_attach_test.go -- tests for the node attachment listener (node_attach.go).
//
// A fake NODE-SPEC node (fakeNode) speaks the real wire protocol: hello with the enrollment
// token, Ed25519 auth, capabilities, heartbeats that receive signed commands (verified with the
// gateway's published public key), command results and job events.
//
// Security coverage: attachment without or with a wrong enrollment token is refused and
// registers nothing (CWE-306); a bad auth signature is refused (CWE-287); a nonce pair cannot be
// reused (CWE-294); the peer allow-list is enforced (CWE-284); hellos and peers are bounded
// (CWE-770); every command a node receives verifies against the gateway key; config refuses an
// unauthenticated or plaintext public node listener (CWE-319); the key file is owner-only (CWE-732).

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// attachEnv is a gateway with node attachment on, plus servers for both listeners.
type attachEnv struct {
	*env
	node *httptest.Server
	pub  ed25519.PublicKey
}

func setupAttach(t *testing.T, mod func(*Config)) *attachEnv {
	t.Helper()
	dir := t.TempDir()
	e := setup(t, func(c *Config) {
		c.NodeListen = "127.0.0.1:0"
		c.NodeKeyFile = filepath.Join(dir, "gateway-node.key")
		c.NodePubKeyFile = filepath.Join(dir, "gateway_public_key_hex")
		c.HeartbeatTimeoutSec = 5
		c.NodeTimeoutSec = 5
		if mod != nil {
			mod(c)
		}
	})
	if err := e.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	ns := httptest.NewServer(e.gw.NodeAttachHandler())
	t.Cleanup(ns.Close)
	raw, err := os.ReadFile(e.gw.Cfg.NodePubKeyFile)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(pub) != ed25519.PublicKeySize || hex.EncodeToString(pub) != e.gw.NodePublicKeyHex() {
		t.Fatalf("published public key %q does not match the gateway key", raw)
	}
	return &attachEnv{env: e, node: ns, pub: pub}
}

// fakeNode is a minimal NODE-SPEC node.
type fakeNode struct {
	t       *testing.T
	url     string
	gwPub   ed25519.PublicKey
	gwID    string
	priv    ed25519.PrivateKey
	pub     ed25519.PublicKey
	peer    string
	token   string
	mu      sync.Mutex
	runs    []Map // run_inference bodies received
	loads   []Map // load_model bodies received
	cancels int
	reply   []string // tokens to stream back
	reject  bool
	// runJob, when set, answers run_job commands (runs_test.go): it gets the run_job body and
	// returns the command_result body without command_id. Unset = refused like a node without
	// a sandbox.
	runJob func(body Map) Map
	jobs   []Map // run_job bodies received
	// runCancels are the cancel_run bodies received (runs_test.go).
	runCancels []Map
	stop       chan struct{}
	done       chan struct{}
	// extraCaps are added to the capabilities; onCmd handles command types exec does not
	// (node_workspace_test.go).
	extraCaps Map
	onCmd     func(cmd Map)
	// hbExtra, when set, is merged into every heartbeat's status (selftrain_test.go: idle_ready). Guarded by mu.
	hbExtra Map
	// onRun, when set, answers run_inference with the events it returns (agent_runs_test.go:
	// tool calls); it runs off the heartbeat loop, so it may block.
	onRun func(body Map) []Map
}

func newFakeNode(t *testing.T, ae *attachEnv) *fakeNode {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	return &fakeNode{t: t, url: ae.node.URL, gwPub: ae.pub, gwID: ae.gw.Cfg.GatewayID, priv: priv, pub: pub,
		peer: sha256Hex(pub)[:40], reply: []string{"hello ", "world"}, stop: make(chan struct{}), done: make(chan struct{})}
}

func (f *fakeNode) post(path, bearerTok string, body any) (int, Map) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", f.url+path, bytes.NewReader(b))
	if bearerTok != "" {
		req.Header.Set("Authorization", "Bearer "+bearerTok)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1, nil
	}
	defer r.Body.Close()
	var m Map
	_ = json.NewDecoder(r.Body).Decode(&m)
	return r.StatusCode, m
}

func (f *fakeNode) hello(tok string) (int, []byte, Map) {
	cn := make([]byte, 32)
	_, _ = rand.Read(cn)
	st, m := f.post("/v1/node/hello", tok, Map{"protocol_version": 1, "client_nonce_hex": hex.EncodeToString(cn),
		"identity": Map{"peer_id": f.peer, "public_key_hex": hex.EncodeToString(f.pub), "key_algorithm": "ed25519"}})
	return st, cn, m
}

// attach runs hello + auth + capabilities and returns the session token.
func (f *fakeNode) attach(tok string) {
	f.t.Helper()
	st, cn, m := f.hello(tok)
	if st != 200 || m["gateway_id"] != f.gwID {
		f.t.Fatalf("hello = %d %v", st, m)
	}
	sn, _ := hex.DecodeString(m["server_nonce_hex"].(string))
	sig := ed25519.Sign(f.priv, authBytes(cn, sn, f.gwID))
	st, m = f.post("/v1/node/auth", "", Map{"peer_id": f.peer, "signature_hex": hex.EncodeToString(sig)})
	if st != 200 {
		f.t.Fatalf("auth = %d %v", st, m)
	}
	f.token = m["session_token"].(string)
	caps := Map{"peer_id": f.peer, "node_name": "docker-live-node", "cpu_cores": 4, "system_ram_bytes": 16 << 30,
		"devices": []Map{{"index": 0, "vendor": "", "model": "cpu", "vram_total_bytes": 0, "backend": "cpu"}},
		"loaded":  []Map{{"name": "m", "digest": strings.Repeat("a", 64), "vram_bytes": 0}}}
	for k, v := range f.extraCaps {
		caps[k] = v
	}
	if st, m = f.post("/v1/node/capabilities", f.token, caps); st != 200 {
		f.t.Fatalf("capabilities = %d %v", st, m)
	}
}

// verify checks a signed envelope exactly like a node does and returns the command.
func (f *fakeNode) verify(env Map) (Map, error) {
	payload, err := base64.StdEncoding.DecodeString(env["payload_b64"].(string))
	if err != nil {
		return nil, err
	}
	sig, _ := hex.DecodeString(env["signature_hex"].(string))
	nonce, _ := hex.DecodeString(env["nonce_hex"].(string))
	issued, expires := int64(env["issued_at_unix"].(float64)), int64(env["expires_at_unix"].(float64))
	if env["gateway_id"] != f.gwID || expires-issued != commandTTLSec || len(nonce) != 16 {
		return nil, fmt.Errorf("bad envelope fields %v", env)
	}
	if !ed25519.Verify(f.gwPub, envelopeBytes(f.gwID, issued, expires, nonce, payload), sig) {
		return nil, fmt.Errorf("bad envelope signature")
	}
	var cmd Map
	return cmd, json.Unmarshal(payload, &cmd)
}

// run heartbeats every 10 ms and executes the commands it receives, until stopped.
func (f *fakeNode) run() {
	go func() {
		defer close(f.done)
		for {
			select {
			case <-f.stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			status := Map{"active_jobs": 0, "loaded": []Map{{"name": "m", "digest": strings.Repeat("a", 64), "vram_bytes": 0}}}
			f.mu.Lock()
			for k, v := range f.hbExtra {
				status[k] = v
			}
			f.mu.Unlock()
			st, m := f.post("/v1/node/heartbeat", f.token, Map{"status": status})
			if st != 200 {
				continue
			}
			cmds, _ := m["commands"].([]any)
			for _, c := range cmds {
				cmd, err := f.verify(c.(Map))
				if err != nil {
					f.post("/v1/node/command_result", f.token, Map{"command_id": "", "ok": false})
					continue
				}
				f.exec(cmd)
			}
		}
	}()
}

func (f *fakeNode) exec(cmd Map) {
	cid := cmd["command_id"].(string)
	if f.onCmd != nil && cmd["type"] != "run_inference" && cmd["type"] != "load_model" && cmd["type"] != "cancel_job" && cmd["type"] != "cancel_run" {
		f.onCmd(cmd)
		return
	}
	switch cmd["type"] {
	case "load_model": // api_pull_test.go: record the request; reject when f.reject is set
		f.mu.Lock()
		f.loads = append(f.loads, cmd["load_model"].(Map))
		reject := f.reject
		f.mu.Unlock()
		if reject {
			f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": false,
				"error": Map{"code": "permission_denied", "message": "allow_pull is off"}})
			return
		}
		f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": true})
	case "cancel_job":
		f.mu.Lock()
		f.cancels++
		f.mu.Unlock()
		f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": true})
	case "cancel_run":
		f.mu.Lock()
		f.runCancels = append(f.runCancels, cmd["cancel_run"].(Map))
		f.mu.Unlock()
		f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": true, "result": Map{"cancelled": true}})
	case "run_job":
		body := cmd["run_job"].(Map)
		f.mu.Lock()
		f.jobs = append(f.jobs, body)
		h := f.runJob
		f.mu.Unlock()
		// Answered off the heartbeat loop, as a real node does, so heartbeats keep going.
		go func() {
			res := Map{"ok": false, "error": Map{"code": "permission_denied", "message": "sandbox_disabled"}}
			if h != nil {
				res = h(body)
			}
			res["command_id"] = cid
			f.post("/v1/node/command_result", f.token, res)
		}()
	case "run_inference":
		body := cmd["run_inference"].(Map)
		f.mu.Lock()
		f.runs = append(f.runs, body)
		reject, reply, onRun := f.reject, append([]string{}, f.reply...), f.onRun
		f.mu.Unlock()
		if reject {
			f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": false,
				"error": Map{"code": "resource_exhausted", "message": "busy"}})
			return
		}
		f.post("/v1/node/command_result", f.token, Map{"command_id": cid, "ok": true})
		job := body["job_id"].(string)
		if onRun != nil {
			go func() {
				for _, ev := range onRun(body) {
					f.post("/v1/node/events", f.token, Map{"job_id": job, "event": ev})
				}
			}()
			return
		}
		for _, tok := range reply {
			f.post("/v1/node/events", f.token, Map{"job_id": job, "event": Map{"type": "token", "token": tok}})
		}
		f.post("/v1/node/events", f.token, Map{"job_id": job, "event": Map{"type": "completed", "tokens": len(reply)}})
	}
}

func (f *fakeNode) shutdown() {
	select {
	case <-f.stop:
	default:
		close(f.stop)
		<-f.done
	}
}

func attachedNodes(g *Gateway) []*Node {
	g.Reg.mu.Lock()
	defer g.Reg.mu.Unlock()
	var out []*Node
	for _, n := range g.Reg.Nodes {
		if n.Attached {
			out = append(out, n)
		}
	}
	return out
}

func TestNodeRoutesNotOnAPIListener(t *testing.T) {
	ae := setupAttach(t, nil)
	for _, p := range []string{"/v1/node/hello", "/v1/node/auth", "/v1/node/capabilities",
		"/v1/node/heartbeat", "/v1/node/events", "/v1/node/command_result"} {
		if got := ae.call("POST", p, enroll, Map{}).status; got != 404 {
			t.Fatalf("API listener %s = %d, want 404 (node routes live only on GATEWAY_NODE_LISTEN)", p, got)
		}
	}
}

// The original exploit against the old native routes: an attacker-chosen key and no token.
func TestNodeAttachRequiresEnrollToken(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	for _, tok := range []string{"", "wrong-token-0123456789"} {
		if st, _, _ := f.hello(tok); st != 401 {
			t.Fatalf("hello with token %q = %d, want 401", tok, st)
		}
		sig := ed25519.Sign(f.priv, authBytes(make([]byte, 32), make([]byte, 32), f.gwID))
		if st, _ := f.post("/v1/node/auth", "", Map{"peer_id": f.peer, "signature_hex": hex.EncodeToString(sig)}); st != 401 {
			t.Fatalf("auth after refused hello = %d, want 401", st)
		}
	}
	if n := len(attachedNodes(ae.gw)); n != 0 {
		t.Fatalf("refused attachment registered %d node(s)", n)
	}
}

func TestNodeAttachRejectsBadSignatureAndReplay(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	st, cn, m := f.hello(enroll)
	if st != 200 {
		t.Fatalf("hello = %d", st)
	}
	sn, _ := hex.DecodeString(m["server_nonce_hex"].(string))
	bad := ed25519.Sign(f.priv, []byte("not the transcript"))
	if st, _ := f.post("/v1/node/auth", "", Map{"peer_id": f.peer, "signature_hex": hex.EncodeToString(bad)}); st != 401 {
		t.Fatalf("bad signature = %d, want 401", st)
	}
	// The pending hello was consumed by the failed attempt: a correct signature now fails too.
	good := ed25519.Sign(f.priv, authBytes(cn, sn, f.gwID))
	if st, _ := f.post("/v1/node/auth", "", Map{"peer_id": f.peer, "signature_hex": hex.EncodeToString(good)}); st != 401 {
		t.Fatalf("replayed nonce pair = %d, want 401", st)
	}
	// A different key claiming the same peer id is refused at hello.
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	st, _ = f.post("/v1/node/hello", enroll, Map{"protocol_version": 1, "client_nonce_hex": hex.EncodeToString(cn),
		"identity": Map{"peer_id": f.peer, "public_key_hex": hex.EncodeToString(other), "key_algorithm": "ed25519"}})
	if st != 400 {
		t.Fatalf("peer id / key mismatch = %d, want 400", st)
	}
	if st, _ := f.post("/v1/node/heartbeat", "forged-session", Map{"status": Map{}}); st != 401 {
		t.Fatalf("forged session = %d, want 401", st)
	}
}

func TestNodeAttachAllowList(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.NodeAllowedPeers = []string{strings.Repeat("0", 40)} })
	f := newFakeNode(t, ae)
	if st, _, _ := f.hello(enroll); st != 403 {
		t.Fatalf("hello from a peer outside the allow-list = %d, want 403", st)
	}
}

func TestNodeAttachPendingBounded(t *testing.T) {
	ae := setupAttach(t, nil)
	ae.gw.attach.mu.Lock()
	for i := 0; i < maxPendingHellos; i++ {
		ae.gw.attach.pending[fmt.Sprintf("p%d", i)] = &attachPending{at: time.Now()}
	}
	ae.gw.attach.mu.Unlock()
	if st, _, _ := newFakeNode(t, ae).hello(enroll); st != 503 {
		t.Fatalf("hello with a full pending table = %d, want 503", st)
	}
}

func TestNodeAttachEndToEnd(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 || nodes[0].Name != "docker-live-node-"+f.peer[:6] || nodes[0].Kind != "cpu" {
		t.Fatalf("attached node not routable as expected: %+v", nodes)
	}
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)

	r := ae.call("POST", "/v1/chat/completions", k, chat("hi", nil))
	eq(t, r.status, 200, r.text)
	eq(t, r.json["choices"].([]any)[0].(Map)["message"].(Map)["content"], "hello world", "content")

	c := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false}))
	eq(t, c.json["message"].(Map)["content"], "hello world", "ollama chat")

	s := ae.call("POST", "/api/chat", k, chat("hi", nil))
	var sb strings.Builder
	var last Map
	for _, l := range strings.Split(strings.TrimSpace(s.text), "\n") {
		var m Map
		if json.Unmarshal([]byte(l), &m) != nil {
			t.Fatalf("bad stream line %q", l)
		}
		sb.WriteString(m["message"].(Map)["content"].(string))
		last = m
	}
	eq(t, last["done"], true, "stream done")
	eq(t, sb.String(), "hello world", "stream text")

	f.mu.Lock()
	run := f.runs[0]
	f.mu.Unlock()
	eq(t, run["model_digest"], strings.Repeat("a", 64), "digest sent to node")
	eq(t, run["origin"], "public", "origin")
}

func TestNodeAttachRejectedJobFailsClosed(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.reject = true
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	r := ae.call("POST", "/api/chat", ae.userKey(-1), chat("hi", Map{"stream": false}))
	if r.status < 500 {
		t.Fatalf("job the node refused = %d %s, want a 5xx", r.status, r.text)
	}
	// A model the node has not loaded is never sent to it.
	r = ae.call("POST", "/api/chat", ae.userKey(-1), Map{"model": "other", "messages": []Map{{"role": "user", "content": "x"}}, "stream": false})
	if r.status < 500 {
		t.Fatalf("unloaded model = %d, want a 5xx", r.status)
	}
}

func TestNodeAttachOfflineNodeNotUsed(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 1 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	time.Sleep(1100 * time.Millisecond) // no heartbeats: the node goes offline
	start := time.Now()
	r := ae.call("POST", "/api/chat", ae.userKey(-1), chat("hi", Map{"stream": false}))
	if r.status < 500 || time.Since(start) > 3*time.Second {
		t.Fatalf("offline node = %d after %s, want a fast 5xx", r.status, time.Since(start))
	}
}

func TestNodeAttachConfig(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.NodeListen, c.NodeKeyFile = "127.0.0.1:8090", "/tmp/k"
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("valid attachment config rejected: %v", c.Validate())
	}
	for name, mutate := range map[string]func(*Config){
		"no enrollment token":       func(c *Config) { c.EnrollToken = "" },
		"no key file":               func(c *Config) { c.NodeKeyFile = "" },
		"public plaintext listener": func(c *Config) { c.NodeListen = "0.0.0.0:8090" },
		"same port as the API":      func(c *Config) { c.NodeListen = c.Listen },
		"bad allow-list entry":      func(c *Config) { c.NodeAllowedPeers = []string{"not-a-peer"} },
		"bad listen address":        func(c *Config) { c.NodeListen = "8090" },
	} {
		c := base()
		mutate(&c)
		if c.Validate() == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	c := base()
	c.NodeListen, c.AllowInsecureHTTP = "0.0.0.0:8090", true
	if err := c.Validate(); err != nil {
		t.Fatalf("explicit dev-only plaintext node listener rejected: %v", err)
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signKey,
		"GATEWAY_NODE_LISTEN": "127.0.0.1:8090", "GATEWAY_NODE_KEY_FILE": "/keys/k", "GATEWAY_NODE_PUBKEY_FILE": "/pub/p",
		"GATEWAY_NODE_ALLOWED_PEERS": " " + strings.Repeat("A", 40) + " ,"}
	got, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil || got.NodeListen != "127.0.0.1:8090" || got.NodeKeyFile != "/keys/k" || got.NodePubKeyFile != "/pub/p" ||
		len(got.NodeAllowedPeers) != 1 || got.NodeAllowedPeers[0] != strings.Repeat("a", 40) {
		t.Fatalf("node attachment env not parsed: %+v %v", got, err)
	}
}

func TestNodeIdentityFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "k")
	a, err := LoadOrCreateNodeIdentity(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
			t.Fatalf("new key file mode %v, want 0600", st.Mode().Perm())
		}
	}
	b, err := LoadOrCreateNodeIdentity(p)
	if err != nil || a.PublicHex() != b.PublicHex() {
		t.Fatalf("key not reloaded: %v", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(p, 0o644)
		if _, err := LoadOrCreateNodeIdentity(p); err == nil {
			t.Fatal("group/other-readable key file accepted")
		}
		_ = os.Chmod(p, 0o600)
	}
	_ = os.WriteFile(p, []byte("zz"), 0o600)
	if _, err := LoadOrCreateNodeIdentity(p); err == nil {
		t.Fatal("malformed key file accepted")
	}
	if _, err := LoadOrCreateNodeIdentity(""); err == nil {
		t.Fatal("empty key path accepted")
	}
}

func TestNodeAttachIdentityEndpoint(t *testing.T) {
	ae := setupAttach(t, nil)
	r, err := http.Get(ae.node.URL + "/v1/node/identity")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	var m Map
	_ = json.Unmarshal(raw, &m)
	if m["gateway_public_key_hex"] != ae.gw.NodePublicKeyHex() || m["gateway_id"] != ae.gw.Cfg.GatewayID {
		t.Fatalf("identity endpoint = %s", raw)
	}
	if strings.Contains(string(raw), "priv") {
		t.Fatal("identity endpoint leaks private material")
	}
}

// Regression: a valid TLS pair used to end Validate's switch early, so the checks after it
// (attachment size, workspace dir, node listener token) were skipped whenever TLS was on.
func TestValidateTLSDoesNotSkipLaterChecks(t *testing.T) {
	fixture := filepath.Join("..", "..", "..", "..", "decentralized", "gateway-core", "tests", "fixtures")
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.TLSCert = filepath.Join(fixture, "tls-test-cert.pem")
		c.TLSKey = filepath.Join(fixture, "tls-test-key.pem")
		c.Listen = "0.0.0.0:8443"
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("valid TLS config rejected: %v", c.Validate())
	}
	for name, mutate := range map[string]func(*Config){
		"empty workspace dir":         func(c *Config) { c.WorkspaceDir = "" },
		"tiny attachment cap":         func(c *Config) { c.MaxAttachmentBytes = 1 },
		"node listener without token": func(c *Config) { c.EnrollToken, c.NodeListen, c.NodeKeyFile = "", "0.0.0.0:8090", "/k" },
	} {
		c := base()
		mutate(&c)
		if c.Validate() == nil {
			t.Fatalf("%s accepted when TLS is configured", name)
		}
	}
}

// A node that stops polling after it was routed to: the request fails over within the
// heartbeat timeout instead of holding the user for the whole job timeout.
func TestNodeAttachSilentNodeFailsFast(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec, c.NodeTimeoutSec = 1, 30 })
	f := newFakeNode(t, ae)
	f.attach(enroll) // fresh lastSeen, but the node never heartbeats again
	start := time.Now()
	r := ae.call("POST", "/api/chat", ae.userKey(-1), chat("hi", Map{"stream": false}))
	if r.status < 500 || time.Since(start) > 4*time.Second {
		t.Fatalf("silent node = %d after %s, want a 5xx within the heartbeat timeout", r.status, time.Since(start))
	}
}

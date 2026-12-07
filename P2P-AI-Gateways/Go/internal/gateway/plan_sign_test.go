package gateway

// plan_sign_test.go -- tests for plan_sign.go: byte compatibility with the C++ runtime
// (shared vector), structural and input validation (malicious and malformed requests), the
// admin endpoints, key separation and the audit log (CWE-347, CWE-20, CWE-294, NIST SP 800-57).

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// planVectorPath is the shared vector, also read by the C++ test_runtime.
var planVectorPath = filepath.Join("..", "..", "..", "..", "P2P-AI-Distributed", "CPP", "protocol", "examples", "plan-v1.txt")

// planVectorSHA256 pins the vector's plan_sha256, so the Go side is checked even in a build
// context that does not contain the C++ tree.
const planVectorSHA256 = "479a64eb0706144c11464e21601fbc4864c988cf0d33843510e1ff725c2de1a4"

// vectorPlan builds the fixed plan of the shared vector and signs it with the public TEST-ONLY
// seed SHA-256("p2p-ai plan-v1 test vector seed (TEST ONLY)").
func vectorPlan() (*ExecutionPlan, ed25519.PrivateKey) {
	s := sha256.Sum256([]byte("p2p-ai plan-v1 test vector seed (TEST ONLY)"))
	priv := ed25519.NewKeyFromSeed(s[:])
	d := sha256.Sum256([]byte("p2p-ai plan-v1 test vector model"))
	p := &ExecutionPlan{
		PlanID: 0x0102030405060708, SessionID: 0x1122334455667788,
		Model:     PlanModel{Name: "llama3.2:1b", Digest: hex.EncodeToString(d[:]), LayerCount: 16},
		GatewayID: "gw-1", IssuedAt: 1794700000, ExpiresAt: 1794700600,
		Stages: []PlanStage{{0, "node-a", 0, 0, 8}, {1, "node-b", 1, 8, 16}},
	}
	for i := range p.Nonce {
		p.Nonce[i] = byte(i)
	}
	p.Signature = ed25519.Sign(priv, p.canonicalBytes())
	return p, priv
}

// vectorText renders the shared vector file.
func vectorText(p *ExecutionPlan, priv ed25519.PrivateKey) string {
	enc := p.encode()
	sum := sha256.Sum256(enc)
	var b strings.Builder
	b.WriteString("# P2PGPU-PLAN-V1 shared test vector: the Go gateway signer (plan_sign_test.go) and the C++\n")
	b.WriteString("# runtime (test_runtime: decode_plan, Ed25519Verifier, authorize_plan) must both reproduce it.\n")
	b.WriteString("# SECURITY-WARNING: TEST ONLY. seed_hex is public (SHA-256 of a fixed label); never use it for a\n")
	b.WriteString("# real gateway. Regenerate (only when the format changes on purpose) from P2P-AI-Gateways/Go with:\n")
	b.WriteString("#   PLAN_VECTOR_OUT=$PWD/../../P2P-AI-Distributed/CPP/protocol/examples/plan-v1.txt \\\n")
	b.WriteString("#     go test ./internal/gateway -run TestPlanVector\n")
	fmt.Fprintf(&b, "seed_hex=%s\n", hex.EncodeToString(priv.Seed()))
	fmt.Fprintf(&b, "public_key_hex=%s\n", hex.EncodeToString(priv.Public().(ed25519.PublicKey)))
	fmt.Fprintf(&b, "gateway_id=%s\nplan_id=%d\nsession_id=%d\n", p.GatewayID, p.PlanID, p.SessionID)
	fmt.Fprintf(&b, "model_name=%s\nmodel_digest=%s\nlayer_count=%d\n", p.Model.Name, p.Model.Digest, p.Model.LayerCount)
	fmt.Fprintf(&b, "issued_at_s=%d\nexpires_at_s=%d\nnonce_hex=%s\n", p.IssuedAt, p.ExpiresAt, hex.EncodeToString(p.Nonce[:]))
	for _, s := range p.Stages {
		fmt.Fprintf(&b, "stage=%d %s %d %d %d\n", s.Index, s.PeerID, s.DeviceIndex, s.LayerBegin, s.LayerEnd)
	}
	fmt.Fprintf(&b, "canonical_hex=%s\nsignature_hex=%s\nplan_hex=%s\nplan_sha256=%s\n",
		hex.EncodeToString(p.canonicalBytes()), hex.EncodeToString(p.Signature), hex.EncodeToString(enc), hex.EncodeToString(sum[:]))
	return b.String()
}

func TestPlanVector(t *testing.T) {
	p, priv := vectorPlan()
	if err := p.validate(); err != nil {
		t.Fatalf("vector plan invalid: %v", err)
	}
	text := vectorText(p, priv)
	if out := os.Getenv("PLAN_VECTOR_OUT"); out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", out)
	}
	sum := sha256.Sum256(p.encode())
	if got := hex.EncodeToString(sum[:]); got != planVectorSHA256 {
		t.Fatalf("plan_sha256 = %s, pinned %s: the plan encoding changed", got, planVectorSHA256)
	}
	// Layout spot checks against the C++ put_str/put_u* helpers (big-endian, u32 lengths).
	c := p.canonicalBytes()
	if binary.BigEndian.Uint32(c[:4]) != 14 || string(c[4:18]) != planTag {
		t.Fatalf("tag prefix: %x", c[:18])
	}
	if binary.BigEndian.Uint64(c[18:26]) != p.PlanID || binary.BigEndian.Uint64(c[26:34]) != p.SessionID {
		t.Fatal("plan_id / session_id layout")
	}
	enc := p.encode()
	if len(enc) != len(c)+4+64 || binary.BigEndian.Uint32(enc[len(c):len(c)+4]) != 64 || !bytes.Equal(enc[len(c)+4:], p.Signature) {
		t.Fatal("encode = canonical || u32 64 || signature")
	}
	want, err := os.ReadFile(planVectorPath)
	if os.IsNotExist(err) {
		t.Skip("shared vector not in this build context; pinned hash checked")
	}
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != text {
		t.Fatalf("%s differs from the Go encoding; regenerate only if the format changed on purpose", planVectorPath)
	}
	// The vector's fields parse back into the same plan (guards the file's own consistency).
	kv := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(want))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok && !strings.HasPrefix(k, "#") && k != "stage" {
			kv[k] = v
		}
	}
	if kv["plan_id"] != strconv.FormatUint(p.PlanID, 10) || !ed25519.Verify(priv.Public().(ed25519.PublicKey), c, p.Signature) {
		t.Fatal("vector fields")
	}
}

// goodReq is a valid two-stage request body.
func goodReq() Map {
	return Map{
		"model": Map{"name": "llama3.2:1b", "digest": strings.Repeat("ab", 32), "layer_count": 16},
		"stages": []any{
			Map{"peer_id": "node-a", "device_index": 0, "layer_begin": 0, "layer_end": 8},
			Map{"peer_id": "node-b", "device_index": 1, "layer_begin": 8, "layer_end": 16},
		},
	}
}

func testSigner(t *testing.T) *planSigner {
	t.Helper()
	cfg := DefaultConfig()
	cfg.PlanKeyFile = filepath.Join(t.TempDir(), "plan.key")
	ps, err := newPlanSigner(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	ps.now = func() time.Time { return time.Unix(1794700000, 0) }
	return ps
}

func TestPlanSignAndValidate(t *testing.T) {
	ps := testSigner(t)
	sign := func(body Map) (*ExecutionPlan, error) {
		req, err := parsePlanRequest(body)
		if err != nil {
			return nil, err
		}
		return ps.sign(req)
	}
	p, err := sign(goodReq())
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(ps.pub, p.canonicalBytes(), p.Signature) || p.IssuedAt != 1794700000 || p.ExpiresAt != 1794700600 ||
		p.GatewayID != "gw-1" || p.PlanID == 0 || p.SessionID == 0 || p.Stages[1].Index != 1 {
		t.Fatalf("signed plan: %+v", p)
	}
	q, _ := sign(goodReq())
	if q.PlanID == p.PlanID || q.SessionID == p.SessionID || q.Nonce == p.Nonce {
		t.Fatal("plan id, session id and nonce must be fresh for every plan (CWE-294)")
	}
	// An upper-case digest is accepted and signed in canonical lower case.
	up := goodReq()
	up["model"].(Map)["digest"] = strings.Repeat("AB", 32)
	if u, err := sign(up); err != nil || u.Model.Digest != strings.Repeat("ab", 32) {
		t.Fatalf("upper-case digest: %v", err)
	}
	ttl := goodReq()
	ttl["ttl_s"] = 3600
	if u, err := sign(ttl); err != nil || u.ExpiresAt-u.IssuedAt != 3600 {
		t.Fatalf("ttl 3600: %v", err)
	}
	// 64 stages of one layer each is the largest plan and stays under the 16 KiB frame bound.
	big := goodReq()
	var st []any
	for i := 0; i < 64; i++ {
		st = append(st, Map{"peer_id": strings.Repeat("p", 120) + strconv.Itoa(i), "device_index": 0, "layer_begin": i, "layer_end": i + 1})
	}
	big["stages"], big["model"].(Map)["layer_count"] = st, 64
	if u, err := sign(big); err != nil || len(u.encode()) > planMaxBytes {
		t.Fatalf("64 stages: %v", err)
	}

	mod := func(f func(Map)) Map { b := goodReq(); f(b); return b }
	stage := func(b Map, i int) Map { return b["stages"].([]any)[i].(Map) }
	bad := map[string]Map{
		"gap":              mod(func(b Map) { stage(b, 1)["layer_begin"] = 9 }),
		"overlap":          mod(func(b Map) { stage(b, 1)["layer_begin"] = 7 }),
		"short cover":      mod(func(b Map) { stage(b, 1)["layer_end"] = 15 }),
		"past the end":     mod(func(b Map) { stage(b, 1)["layer_end"] = 17 }),
		"empty stage":      mod(func(b Map) { stage(b, 0)["layer_end"] = 0; stage(b, 1)["layer_begin"] = 0 }),
		"one stage":        mod(func(b Map) { b["stages"] = b["stages"].([]any)[:1]; stage(b, 0)["layer_end"] = 16 }),
		"no stages":        mod(func(b Map) { delete(b, "stages") }),
		"65 stages":        mod(func(b Map) { b["stages"] = append(st, st[0]) }),
		"duplicate peer":   mod(func(b Map) { stage(b, 1)["peer_id"] = "node-a" }),
		"peer id space":    mod(func(b Map) { stage(b, 0)["peer_id"] = "node a" }),
		"peer id newline":  mod(func(b Map) { stage(b, 0)["peer_id"] = "node-a\nINFO fake" }),
		"peer id 129":      mod(func(b Map) { stage(b, 0)["peer_id"] = strings.Repeat("a", 129) }),
		"peer id empty":    mod(func(b Map) { stage(b, 0)["peer_id"] = "" }),
		"device 1024":      mod(func(b Map) { stage(b, 0)["device_index"] = 1024 }),
		"negative device":  mod(func(b Map) { stage(b, 0)["device_index"] = -1 }),
		"fraction":         mod(func(b Map) { stage(b, 0)["layer_end"] = 7.5 }),
		"string number":    mod(func(b Map) { stage(b, 0)["layer_end"] = "8" }),
		"index given":      mod(func(b Map) { stage(b, 0)["index"] = 5 }),
		"unknown field":    mod(func(b Map) { b["gateway_id"] = "evil" }),
		"plan id given":    mod(func(b Map) { b["plan_id"] = 1 }),
		"digest short":     mod(func(b Map) { b["model"].(Map)["digest"] = strings.Repeat("a", 63) }),
		"digest non-hex":   mod(func(b Map) { b["model"].(Map)["digest"] = strings.Repeat("g", 64) }),
		"digest missing":   mod(func(b Map) { delete(b["model"].(Map), "digest") }),
		"layers 0":         mod(func(b Map) { b["model"].(Map)["layer_count"] = 0 }),
		"layers 4097":      mod(func(b Map) { b["model"].(Map)["layer_count"] = 4097; stage(b, 1)["layer_end"] = 4097 }),
		"name empty":       mod(func(b Map) { b["model"].(Map)["name"] = "" }),
		"name control":     mod(func(b Map) { b["model"].(Map)["name"] = "m\x00" }),
		"name 257":         mod(func(b Map) { b["model"].(Map)["name"] = strings.Repeat("m", 257) }),
		"ttl 29":           mod(func(b Map) { b["ttl_s"] = 29 }),
		"ttl 3601":         mod(func(b Map) { b["ttl_s"] = 3601 }),
		"ttl negative":     mod(func(b Map) { b["ttl_s"] = -600 }),
		"model not object": mod(func(b Map) { b["model"] = "llama" }),
	}
	for name, body := range bad {
		if _, err := sign(body); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A signer whose gateway id the workers could not pin refuses to sign.
	ps.gatewayID = "gw 1"
	if _, err := sign(goodReq()); err == nil {
		t.Error("bad gateway id accepted")
	}
}

func TestPlanEndpoints(t *testing.T) {
	off := setup(t, nil)
	if r := off.call("POST", "/v1/admin/plans", adminKey, goodReq()); r.status != 404 {
		t.Fatalf("plan signing off: %d", r.status)
	}
	keyFile := filepath.Join(t.TempDir(), "plan.key")
	e, buf := withLog(t, func(c *Config) { c.PlanKeyFile = keyFile })
	if e.gw.initErr != nil || e.gw.plans == nil {
		t.Fatalf("init: %v", e.gw.initErr)
	}
	if st, err := os.Stat(keyFile); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Fatalf("plan key file must be created owner-only: %v", err)
	}
	if r := e.call("POST", "/v1/admin/plans", "", goodReq()); r.status != 401 {
		t.Fatalf("no key: %d", r.status)
	}
	user := e.userKey(-1)
	if r := e.call("POST", "/v1/admin/plans", user, goodReq()); r.status != 403 {
		t.Fatalf("user key: %d", r.status)
	}
	if r := e.call("GET", "/v1/admin/plans/key", user, nil); r.status != 403 {
		t.Fatalf("user key on /key: %d", r.status)
	}
	k := e.call("GET", "/v1/admin/plans/key", adminKey, nil)
	pub := k.json["public_key_hex"].(string)
	if k.status != 200 || k.json["gateway_id"] != "gw-1" || k.json["trust_line"] != "gw-1 "+pub || len(pub) != 64 {
		t.Fatalf("key view: %d %v", k.status, k.json)
	}
	r := e.call("POST", "/v1/admin/plans", adminKey, goodReq())
	if r.status != 200 {
		t.Fatalf("sign: %d %s", r.status, r.text)
	}
	raw, err := base64.StdEncoding.DecodeString(r.json["plan_b64"].(string))
	if err != nil || len(raw) < 68 {
		t.Fatal("plan_b64")
	}
	sum := sha256.Sum256(raw)
	pk, _ := hex.DecodeString(pub)
	canon, sig := raw[:len(raw)-68], raw[len(raw)-64:]
	if hex.EncodeToString(sum[:]) != r.json["plan_sha256"] || r.json["gateway_public_key_hex"] != pub ||
		!ed25519.Verify(pk, canon, sig) {
		t.Fatal("plan_b64 must verify with the published key and hash to plan_sha256")
	}
	view := r.json["plan"].(Map)
	if view["signature_hex"] != hex.EncodeToString(sig) || view["version"] != planTag || view["gateway_id"] != "gw-1" {
		t.Fatalf("plan view: %v", view)
	}
	if _, err := strconv.ParseUint(view["plan_id"].(string), 10, 64); err != nil {
		t.Fatal("plan_id must be a decimal string")
	}
	// Bad request: 400 with a reason, nothing signed.
	bad := goodReq()
	bad["stages"].([]any)[1].(Map)["layer_begin"] = 9
	if r := e.call("POST", "/v1/admin/plans", adminKey, bad); r.status != 400 || !strings.Contains(r.text, "layer_begin") {
		t.Fatalf("bad plan: %d %s", r.status, r.text)
	}
	// Audit line: who signed what; never the seed.
	seed, _ := os.ReadFile(keyFile)
	logs := buf.String()
	if !strings.Contains(logs, `"msg":"plan signed"`) || !strings.Contains(logs, `"key_id":"admin-root"`) ||
		!strings.Contains(logs, `"peers":"node-a,node-b"`) || !strings.Contains(logs, view["plan_id"].(string)) {
		t.Fatalf("audit line missing:\n%s", logs)
	}
	if strings.Contains(logs, strings.TrimSpace(string(seed))) || strings.Contains(logs, adminKey) {
		t.Fatal("key material or admin key in the log")
	}
	if strings.Count(logs, `"msg":"plan signed"`) != 1 {
		t.Fatal("refused requests must not log a signed plan")
	}
	// Restart with the same file: same public key (the key persists).
	e2 := setup(t, func(c *Config) { c.PlanKeyFile = keyFile })
	if e2.gw.plans == nil || e2.gw.plans.publicHex() != pub {
		t.Fatal("plan key must persist across restarts")
	}
}

func TestPlanKeySeparationAndConfig(t *testing.T) {
	dir := t.TempDir()
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken = adminKey, enroll
		return c
	}
	c := base()
	c.NodeListen, c.NodeKeyFile, c.PlanKeyFile = "127.0.0.1:0", filepath.Join(dir, "k"), filepath.Join(dir, ".", "k")
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "differ") {
		t.Fatalf("same path: %v", err)
	}
	c = base()
	c.PlanKeyFile, c.GatewayID = filepath.Join(dir, "p"), "gw 1"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "GATEWAY_ID") {
		t.Fatalf("bad gateway id: %v", err)
	}
	// Same seed under two paths: refused when the gateway starts (key separation by value).
	seed := strings.Repeat("11", 32)
	nk, pk := filepath.Join(dir, "node.key"), filepath.Join(dir, "plan.key")
	for _, f := range []string{nk, pk} {
		if err := os.WriteFile(f, []byte(seed+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c = base()
	c.NodeListen, c.NodeKeyFile, c.PlanKeyFile = "127.0.0.1:0", nk, pk
	c.AttachmentDir, c.WorkspaceDir = filepath.Join(dir, "att"), filepath.Join(dir, "ws")
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if g := New(c); g.initErr == nil || !strings.Contains(g.initErr.Error(), "different key") || g.plans != nil {
		t.Fatalf("same key value: %v", g.initErr)
	}
	// Different keys: both on.
	if err := os.WriteFile(pk, []byte(strings.Repeat("22", 32)), 0o600); err != nil {
		t.Fatal(err)
	}
	if g := New(c); g.initErr != nil || g.plans == nil || g.attach == nil {
		t.Fatalf("separate keys: %v", g.initErr)
	}
	if runtime.GOOS != "windows" {
		// A key file group or others can read is refused (CWE-732).
		if err := os.Chmod(pk, 0o640); err != nil {
			t.Fatal(err)
		}
		if g := New(c); g.initErr == nil || !strings.Contains(g.initErr.Error(), "chmod 600") {
			t.Fatalf("mode 0640: %v", g.initErr)
		}
		_ = os.Chmod(pk, 0o600)
	}
	for name, content := range map[string]string{"short": "abcd", "not hex": strings.Repeat("zz", 32), "too big": strings.Repeat(" ", 300) + seed} {
		f := filepath.Join(dir, "bad-"+strings.ReplaceAll(name, " ", "-"))
		_ = os.WriteFile(f, []byte(content), 0o600)
		if _, err := loadOrCreateSeedKey(f, "plan key file"); err == nil {
			t.Errorf("%s seed file accepted", name)
		}
	}
	if _, err := loadOrCreateSeedKey(dir, "plan key file"); err == nil {
		t.Error("a directory accepted as a key file")
	}
	// The environment variable is read.
	got, err := ConfigFromEnv(func(k string) string {
		return map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_PLAN_KEY_FILE": " /keys/plan.key "}[k]
	})
	if err != nil || got.PlanKeyFile != "/keys/plan.key" {
		t.Fatalf("env: %v %q", err, got.PlanKeyFile)
	}
}

// plan_journal_test.go tests (in this file) for the gateway-side plan journal:
// a record is appended after each sign, survives a restart (reload), reports live
// leases, fails closed on a corrupt file, and is refused at config when set
// without a plan key (CWE-345, CWE-400, NIST AU-12).

func TestPlanJournalRecordsAndReloads(t *testing.T) {
	dir := t.TempDir()
	jpath := filepath.Join(dir, "plans.jsonl")
	cfg := DefaultConfig()
	cfg.PlanKeyFile = filepath.Join(dir, "plan.key")
	cfg.PlanJournalFile = jpath
	ps, err := newPlanSigner(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ps.journal.Close() // release the handle so TempDir cleanup can unlink it (Windows)
	ps.now = func() time.Time { return time.Unix(1794700000, 0) }

	// Sign two plans.
	for _, peer := range []string{"node-a", "node-b"} {
		req, err := parsePlanRequest(Map{
			"model": map[string]any{"name": "test-model", "digest": strings.Repeat("ab", 32), "layer_count": 16},
			"stages": []any{
				map[string]any{"peer_id": peer, "device_index": 0, "layer_begin": 0, "layer_end": 8},
				map[string]any{"peer_id": "node-c", "device_index": 1, "layer_begin": 8, "layer_end": 16},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ps.sign(req); err != nil {
			t.Fatal(err)
		}
	}
	// The journal must exist and hold 2 lines.
	data, err := os.ReadFile(jpath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("journal lines = %d, want 2: %q", len(lines), data)
	}
	var recs []planJournalLine
	for _, l := range lines {
		var r planJournalLine
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("journal line: %v", err)
		}
		recs = append(recs, r)
	}
	// Live leases as of now (both are issued at the fixed now and expire later).
	live := ps.journal.Live(1794700000)
	if len(live) != 2 {
		t.Fatalf("live leases = %d, want 2", len(live))
	}
	// None live after expiry.
	if got := ps.journal.Live(1794703700); len(got) != 0 {
		t.Fatalf("leases live after expiry = %d, want 0", len(got))
	}
	// Reload from disk (simulate a restart) and confirm the leases are still known.
	reloaded, err := openPlanJournal(jpath)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	if len(reloaded.Live(1794700000)) != 2 {
		t.Fatalf("after reload live = %d, want 2", len(reloaded.Live(1794700000)))
	}
}

func TestPlanJournalCorruptFailsClosed(t *testing.T) {
	dir := t.TempDir()
	jpath := filepath.Join(dir, "plans.jsonl")
	if err := os.WriteFile(jpath, []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.PlanKeyFile = filepath.Join(dir, "plan.key")
	cfg.PlanJournalFile = jpath
	if _, err := newPlanSigner(cfg, nil); err == nil {
		t.Fatal("a corrupt journal must fail closed at start")
	}
}

func TestPlanJournalNeedsKey(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig()
	cfg.AdminKey, cfg.EnrollToken = adminKey, enroll        // satisfy the base config so we reach the plan checks
	cfg.PlanJournalFile = filepath.Join(dir, "plans.jsonl") // no PlanKeyFile
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "PLAN_KEY_FILE") {
		t.Fatalf("journal without plan key: %v", err)
	}
}

func TestPlanJournalOffWhenUnset(t *testing.T) {
	ps := testSigner(t)
	if ps.journal != nil {
		t.Fatal("journal must be nil when PLAN_JOURNAL_FILE is unset")
	}
}

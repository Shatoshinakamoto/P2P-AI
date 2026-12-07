package splitlocal

// splitlocal_test.go -- unit tests of the split helper: the GGUF reader on good and hostile files, init's
// outputs and permissions, the strict state file, the CA's name constraints and run's preparation against a fake
// gateway (plan key over pinned TLS, gateway id check, trust files, secret copies). The whole path with real stage
// programs is scripts/split_helper_e2e.py.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	shardcfg "github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/shard"
)

// gguf builds a small GGUF v3 file with the given key/values (strings and uint32 only, plus one array to skip).
func gguf(t *testing.T, kv map[string]any) string {
	t.Helper()
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) { w(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	w(uint32(3))
	w(uint64(0))
	w(uint64(len(kv) + 1))
	// An array of strings first, which the reader must skip correctly.
	str("tokenizer.ggml.tokens")
	w(uint32(tArray))
	w(uint32(tString))
	w(uint64(2))
	str("a")
	str("bc")
	for k, v := range kv {
		str(k)
		switch x := v.(type) {
		case string:
			w(uint32(tString))
			str(x)
		case uint32:
			w(uint32(tU32))
			w(x)
		}
	}
	p := filepath.Join(t.TempDir(), "m.gguf")
	if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadModelInfo(t *testing.T) {
	p := gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24), "llama.block_count": uint32(9)})
	info, err := ReadModelInfo(p)
	if err != nil || info.Arch != "qwen2" || info.Layers != 24 {
		t.Fatalf("got %+v, %v", info, err)
	}
	bad := map[string][]byte{
		"not gguf":   []byte("GGML...."),
		"version 1":  append([]byte("GGUF"), 1, 0, 0, 0),
		"truncated":  append([]byte("GGUF"), 3, 0, 0, 0, 0),
		"huge count": append(append([]byte("GGUF"), 3, 0, 0, 0), append(make([]byte, 8), 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f)...),
	}
	for name, data := range bad {
		f := filepath.Join(t.TempDir(), "x.gguf")
		_ = os.WriteFile(f, data, 0o644)
		if _, err := ReadModelInfo(f); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A huge string length must be refused before any allocation (CWE-789).
	var b bytes.Buffer
	b.WriteString("GGUF")
	_ = binary.Write(&b, binary.LittleEndian, []any{uint32(3), uint64(0), uint64(1), uint64(1 << 40)})
	f := filepath.Join(t.TempDir(), "y.gguf")
	_ = os.WriteFile(f, b.Bytes(), 0o644)
	if _, err := ReadModelInfo(f); err == nil {
		t.Error("huge key length accepted")
	}
	// No block count for the named architecture.
	if _, err := ReadModelInfo(gguf(t, map[string]any{"general.architecture": "qwen3", "qwen2.block_count": uint32(24)})); err == nil {
		t.Error("missing <arch>.block_count accepted")
	}
}

func TestAutoSplitAndName(t *testing.T) {
	for layers, want := range map[int]int{64: 45, 24: 17, 2: 1, 3: 2, 48: 34} {
		if got := AutoSplit(layers); got != want {
			t.Errorf("AutoSplit(%d) = %d, want %d", layers, got, want)
		}
	}
	if n := DefaultModelName("/m/Qwen2.5-32B-Instruct Q4_K_M.gguf"); n != "qwen2.5-32b-instruct-q4_k_m:split" {
		t.Errorf("name %q", n)
	}
	if n := DefaultModelName("/m/???.gguf"); n != "model:split" {
		t.Errorf("name %q", n)
	}
}

func newSetup(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, ".env"), []byte("P2P_GATEWAY_ID=gw-test\n"), 0o644)
	return d
}

func TestInitWritesOwnerOnlyStateAndPublicGatewayFiles(t *testing.T) {
	setup := newSetup(t)
	model := gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24)})
	s, err := Init(InitOptions{SetupDir: setup, Model: model, Backend: "cpu", Listen: "127.0.0.1:11999"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Split != 17 || s.TailGPU != 1 || s.Endpoint != "https://host.docker.internal:11999" || len(s.ModelSHA256) != 64 {
		t.Fatalf("state %+v", s)
	}
	got, err := LoadState(setup)
	if err != nil || *got != *s {
		t.Fatalf("LoadState: %+v %v", got, err)
	}
	var pl struct {
		Pipelines []struct {
			HeadNode string `json:"head_node"`
			Model    struct {
				Digest     string `json:"digest"`
				LayerCount int    `json:"layer_count"`
			} `json:"model"`
			Stages []struct {
				PeerID     string `json:"peer_id"`
				LayerBegin int    `json:"layer_begin"`
				LayerEnd   int    `json:"layer_end"`
			} `json:"stages"`
		} `json:"pipelines"`
	}
	raw, _ := os.ReadFile(filepath.Join(setup, GatewayDir, "pipelines.json"))
	if err := json.Unmarshal(raw, &pl); err != nil || len(pl.Pipelines) != 1 || pl.Pipelines[0].HeadNode != HeadNode ||
		pl.Pipelines[0].Model.Digest != s.ModelSHA256 || pl.Pipelines[0].Stages[1].LayerBegin != 17 ||
		pl.Pipelines[0].Stages[1].LayerEnd != 24 {
		t.Fatalf("pipelines %s", raw)
	}
	_ = filepath.Walk(filepath.Join(setup, GatewayDir), func(p string, fi os.FileInfo, _ error) error {
		if fi != nil && !fi.IsDir() {
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("PRIVATE KEY")) {
				t.Errorf("private key in the gateway-facing folder: %s", p)
			}
		}
		return nil
	})
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(filepath.Join(setup, StateDir))
		if st.Mode().Perm() != 0o700 {
			t.Errorf("state folder mode %o", st.Mode().Perm())
		}
		for _, f := range []string{"head.key", "tail.key", "https.key", "head.seed", "tail.seed", "state.json"} {
			st, err := os.Stat(filepath.Join(setup, StateDir, f))
			if err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("%s mode %v %v", f, st, err)
			}
		}
	}
	// Bad options fail before anything is written.
	for name, o := range map[string]InitOptions{
		"split too big": {Split: 24}, "backend": {Backend: "opencl"}, "listen any": {Listen: "0.0.0.0:11500"},
		"low port": {Listen: "127.0.0.1:80"}, "sha": {SHA256: "abc"}, "name": {ModelName: "a b"},
	} {
		o.SetupDir, o.Model = setup, model
		if _, err := Init(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Init(InitOptions{SetupDir: t.TempDir(), Model: model}); err == nil {
		t.Error("a folder without .env accepted")
	}
}

func TestLoadStateIsStrict(t *testing.T) {
	setup := newSetup(t)
	model := gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24)})
	if _, err := Init(InitOptions{SetupDir: setup, Model: model, Listen: "127.0.0.1:11999"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(setup, StateDir, "state.json")
	orig, _ := os.ReadFile(p)
	for name, edit := range map[string]func(map[string]any){
		"unknown key": func(m map[string]any) { m["extra"] = 1 },
		"split":       func(m map[string]any) { m["split"] = 24 },
		"backend":     func(m map[string]any) { m["backend"] = "x" },
		"endpoint":    func(m map[string]any) { m["endpoint"] = "https://evil.example:11999" },
		"listen":      func(m map[string]any) { m["listen"] = "0.0.0.0:11999" },
	} {
		m := map[string]any{}
		_ = json.Unmarshal(orig, &m)
		edit(m)
		b, _ := json.Marshal(m)
		_ = os.WriteFile(p, b, 0o600)
		if _, err := LoadState(setup); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCAIsNameConstrained(t *testing.T) {
	is, err := IssuePKI(TrustDomain, HeadID, TailID)
	if err != nil {
		t.Fatal(err)
	}
	parse := func(b []byte) *x509.Certificate {
		blk, _ := pem.Decode(b)
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ca := parse(is.CA)
	// ADR-038 E5: DNS and IP constraints stay; no URI constraint (rustls, used by the NEXUS stage, refuses one).
	if !ca.PermittedDNSDomainsCritical || len(ca.PermittedDNSDomains) != 2 || len(ca.PermittedIPRanges) != 1 ||
		len(ca.PermittedURIDomains) != 0 || !ca.MaxPathLenZero {
		t.Fatalf("constraints %+v", ca.PermittedDNSDomains)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	if _, err := parse(is.HTTPSCert).Verify(x509.VerifyOptions{Roots: pool, DNSName: "host.docker.internal"}); err != nil {
		t.Errorf("https cert: %v", err)
	}
	tail := parse(is.TailCert)
	if _, err := tail.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Errorf("tail cert: %v", err)
	}
	if tail.URIs[0].String() != "spiffe://"+TrustDomain+"/peer/"+TailID {
		t.Errorf("tail URI %v", tail.URIs)
	}
	for _, s := range [][]byte{is.CA, is.HeadCert, is.TailCert, is.HTTPSCert} {
		if bytes.Contains(s, []byte("PRIVATE")) {
			t.Error("a certificate PEM holds a key")
		}
	}
}

func TestEnvValue(t *testing.T) {
	env := "A=1\nP2P_GATEWAY_ID=first\r\n# c\nP2P_GATEWAY_ID=\"second\"\n"
	if v := envValue(env, "P2P_GATEWAY_ID"); v != "second" {
		t.Errorf("got %q", v)
	}
	if v := envValue(env, "MISSING"); v != "" {
		t.Errorf("got %q", v)
	}
}

func TestPrepareWritesTrustAndConfig(t *testing.T) {
	setup := newSetup(t)
	model := gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24)})
	if _, err := Init(InitOptions{SetupDir: setup, Model: model, Listen: "127.0.0.1:11999", Split: 12}); err != nil {
		t.Fatal(err)
	}
	gwPub := strings.Repeat("ab", 32)
	gwID := "gw-test"
	var seenAuth string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/admin/plans/key" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"gateway_id": gwID, "public_key_hex": gwPub})
	}))
	defer srv.Close()
	_ = os.MkdirAll(filepath.Join(setup, "tls", "ca"), 0o700)
	_ = os.WriteFile(filepath.Join(setup, "tls", "ca", "ca.pem"),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o644)
	_ = os.MkdirAll(filepath.Join(setup, "secrets"), 0o700)
	for f, v := range map[string]string{"admin_key": "adm-0123456789", "enroll_token": "enr-0123456789abcdef", "signing_key": strings.Repeat("k", 40)} {
		_ = os.WriteFile(filepath.Join(setup, "secrets", f), []byte(v), 0o644)
	}
	o := RunOptions{SetupDir: setup, BinDir: "/opt/p2p", GatewayURL: srv.URL}
	tail, shard, _, err := Prepare(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if seenAuth != "Bearer adm-0123456789" {
		t.Errorf("admin key not sent as bearer")
	}
	dir := filepath.Join(setup, StateDir)
	ht, _ := os.ReadFile(filepath.Join(dir, "head.trust"))
	tailPub, _ := seedPublic(filepath.Join(dir, "tail.seed"))
	if string(ht) != gwID+" "+gwPub+"\n"+TailID+" "+tailPub+"\n" {
		t.Errorf("head.trust %q", ht)
	}
	if runtime.GOOS != "windows" {
		for _, f := range []string{"enroll_token", "signing_key", "head.trust", "p2pshard.json"} {
			if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.Mode().Perm() != 0o600 {
				t.Errorf("%s not 0600", f)
			}
		}
	}
	a := strings.Join(tail.Args, " ")
	for _, want := range []string{"--layers 12:24", "--trusted-gateway gw-test", "--peer-id split-tail", "--listen 127.0.0.1:7400"} {
		if !strings.Contains(a, want) {
			t.Errorf("tail args lack %q", want)
		}
	}
	if strings.Contains(a, "--max-model-bytes") {
		t.Error("small model got --max-model-bytes")
	}
	if shard.Args[1] != "serve" {
		t.Errorf("shard args %v", shard.Args)
	}
	// The config p2pshard reads must pass its own strict parser (same field names).
	cfgRaw, _ := os.ReadFile(filepath.Join(dir, "p2pshard.json"))
	if c, err := shardcfg.ParseConfig(cfgRaw); err != nil || c.Name != HeadNode || c.Head.TrustedGateways[0] != "gw-test" ||
		c.Head.PeerID != HeadID || c.Head.TrustDomain != TrustDomain || c.TLSCert == "" {
		t.Errorf("p2pshard config: %v %s", err, cfgRaw)
	}

	// A gateway with another id than .env names is refused (CWE-345).
	gwID = "someone-else"
	if _, _, _, err := Prepare(context.Background(), o); err == nil || !strings.Contains(err.Error(), "not this setup's gateway") {
		t.Errorf("other gateway id: %v", err)
	}
	// A gateway that does not sign plans (no pipelines file) gives a plain hint.
	srv.Config.Handler = http.NotFoundHandler()
	if _, _, _, err := Prepare(context.Background(), o); err == nil || !strings.Contains(err.Error(), "--split-model") {
		t.Errorf("404: %v", err)
	}
}

// ---- ADR-038 E5: stage engine choice.

// engineSetup runs init with opts and fakes this setup's gateway (plan key route) and secrets, like
// TestPrepareWritesTrustAndConfig. It returns the setup folder and the fake gateway's URL.
func engineSetup(t *testing.T, opts InitOptions) (string, string) {
	t.Helper()
	setup := newSetup(t)
	opts.SetupDir = setup
	opts.Model = gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24)})
	opts.Listen, opts.Split = "127.0.0.1:11999", 12
	if _, err := Init(opts); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"gateway_id": "gw-test", "public_key_hex": strings.Repeat("ab", 32)})
	}))
	t.Cleanup(srv.Close)
	_ = os.MkdirAll(filepath.Join(setup, "tls", "ca"), 0o700)
	_ = os.WriteFile(filepath.Join(setup, "tls", "ca", "ca.pem"),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o644)
	_ = os.MkdirAll(filepath.Join(setup, "secrets"), 0o700)
	for f, v := range map[string]string{"admin_key": "adm-0123456789", "enroll_token": "enr-0123456789abcdef", "signing_key": strings.Repeat("k", 40)} {
		_ = os.WriteFile(filepath.Join(setup, "secrets", f), []byte(v), 0o600)
	}
	return setup, srv.URL
}

// binDir makes a bin folder holding the named (empty, regular) programs.
func binDir(t *testing.T, names ...string) string {
	d := t.TempDir()
	for _, n := range names {
		_ = os.WriteFile(exe(d, n), []byte("x"), 0o700)
	}
	return d
}

func TestInitEngineChoices(t *testing.T) {
	model := gguf(t, map[string]any{"general.architecture": "qwen2", "qwen2.block_count": uint32(24)})
	s, err := Init(InitOptions{SetupDir: newSetup(t), Model: model, Listen: "127.0.0.1:11999"})
	if err != nil || s.Engine != EngineAuto || s.Backend != "vulkan" {
		t.Fatalf("default: %v %+v", err, s)
	}
	s, err = Init(InitOptions{SetupDir: newSetup(t), Model: model, Listen: "127.0.0.1:11999", Engine: EngineNexus})
	if err != nil || s.Backend != "cpu" {
		t.Fatalf("nexus picks cpu: %v %+v", err, s)
	}
	for name, o := range map[string]InitOptions{
		"unknown engine": {Engine: "ollama"},
		"nexus on gpu":   {Engine: EngineNexus, Backend: "cuda"},
	} {
		o.SetupDir, o.Model, o.Listen = newSetup(t), model, "127.0.0.1:11999"
		if _, err := Init(o); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestResolveEngine(t *testing.T) {
	setup, _ := engineSetup(t, InitOptions{Backend: "cpu"})
	s, _ := LoadState(setup)
	withNexus, without := binDir(t, "nexus-runtime"), binDir(t)
	cases := []struct {
		state, override, bin, want string
		fails                      bool
	}{
		{"auto", "", withNexus, EngineNexus, false},
		{"auto", "", without, EngineCPP, false},
		{"", "", withNexus, EngineNexus, false}, // a state written before E5 is auto
		{"cpp", "", withNexus, EngineCPP, false},
		{"auto", "cpp", withNexus, EngineCPP, false},
		{"nexus", "", without, "", true}, // a fixed nexus choice that cannot run is refused, never switched
		{"auto", "ollama", withNexus, "", true},
	}
	for i, c := range cases {
		s.Engine = c.state
		got, _, err := ResolveEngine(s, RunOptions{SetupDir: setup, BinDir: c.bin, Engine: c.override})
		if (err != nil) != c.fails || got != c.want {
			t.Errorf("case %d: got %q err %v", i, got, err)
		}
	}
	// A GPU backend keeps auto on C++.
	s.Engine, s.Backend = EngineAuto, "vulkan"
	if got, _, _ := ResolveEngine(s, RunOptions{SetupDir: setup, BinDir: withNexus}); got != EngineCPP {
		t.Errorf("vulkan auto: %q", got)
	}
	// A CA made before E5 (URI name constraint) keeps auto on C++ and refuses a fixed nexus.
	s.Backend = "cpu"
	writeURIConstrainedCA(t, filepath.Join(setup, StateDir, "ca.pem"))
	if got, why, _ := ResolveEngine(s, RunOptions{SetupDir: setup, BinDir: withNexus}); got != EngineCPP || !strings.Contains(why, "init again") {
		t.Errorf("old CA auto: %q %q", got, why)
	}
	s.Engine = EngineNexus
	if _, _, err := ResolveEngine(s, RunOptions{SetupDir: setup, BinDir: withNexus}); err == nil {
		t.Error("old CA with fixed nexus accepted")
	}
}

// writeURIConstrainedCA writes a CA like the ones p2psplit made before ADR-038 E5.
func writeURIConstrainedCA(t *testing.T, path string) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		PermittedURIDomains: []string{TrustDomain}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
}

func TestPrepareNexusEngine(t *testing.T) {
	setup, url := engineSetup(t, InitOptions{Engine: EngineNexus})
	bin := binDir(t, "nexus-runtime", "p2pshard")
	tail, _, _, err := Prepare(context.Background(), RunOptions{SetupDir: setup, BinDir: bin, GatewayURL: url})
	if err != nil {
		t.Fatal(err)
	}
	// The tail is `nexus-runtime stage worker <the C++ worker's flags>`.
	if tail.Path != exe(bin, "nexus-runtime") || tail.Args[1] != "stage" || tail.Args[2] != "worker" || tail.Args[3] != "--listen" {
		t.Fatalf("tail command %v", tail.Args)
	}
	dir := filepath.Join(setup, StateDir)
	cfgRaw, _ := os.ReadFile(filepath.Join(dir, "p2pshard.json"))
	c, err := shardcfg.ParseConfig(cfgRaw)
	if err != nil || c.Head.Engine != "nexus" || c.Head.Binary != exe(bin, "nexus-runtime") {
		t.Fatalf("p2pshard config: %v %s", err, cfgRaw)
	}
	var ri RunInfo
	raw, _ := os.ReadFile(filepath.Join(dir, "run.json"))
	if json.Unmarshal(raw, &ri) != nil || ri.Engine != EngineNexus {
		t.Fatalf("run.json %s", raw)
	}
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(filepath.Join(dir, "run.json")); err != nil || st.Mode().Perm() != 0o600 {
			t.Error("run.json not 0600")
		}
	}
	// Check needs only p2pshard and nexus-runtime for the NEXUS engine.
	if _, err := Check(RunOptions{SetupDir: setup, BinDir: bin}); err != nil {
		t.Errorf("check: %v", err)
	}
	if !stageReady("[1] nexus stage: worker ready layers=12:24 sessions=1 listen=127.0.0.1:7400") || !stageReady("event=listening port=7400 slots=1") || stageReady("loading") {
		t.Error("stageReady")
	}
}

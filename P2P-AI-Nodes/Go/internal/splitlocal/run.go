package splitlocal

// run.go -- `p2psplit run`: starts the tail stage and p2pshard for the split model and keeps them running.
//
// Steps, every start:
//  1. Load state.json (state.go) and the setup's .env (gateway id, API port).
//  2. Ask the gateway for its plan-signing public key (GET /v1/admin/plans/key over HTTPS, verified against the
//     setup's own CA, with the admin key) and write both stages' trust files: the gateway's key and the other
//     stage's key. The gateway makes its plan key on first start, so this cannot be done at init.
//  3. Copy the gateway's enrollment token and signing key into the owner-only state folder (p2pshard refuses
//     secret files others can read; setup keeps its copies 0644 inside a 0700 folder for Compose).
//  4. Write the p2pshard config, start p2p_stage_worker for layers [split, N) and wait until it listens, then start
//     p2pshard. If either child ends, the other is stopped and run returns an error.
//
// Inputs / trust boundaries: the gateway's answer (bounded, strictly typed, gateway id compared with .env); files
// in the setup folder (bounded reads). Children get fixed argument vectors (no shell: CWE-78, CWE-88).
// Security controls: TLS 1.2+ with the setup CA pinned and no redirects for the admin call (CWE-295, CWE-601);
// the admin key is used once and never logged (CWE-532); secrets are written owner-only (CWE-732); the children
// log to files in the owner-only folder, never the prompt (they do not log prompts).
// Dependencies: Go standard library.

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var gwIDRe = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// RunOptions name the setup folder and where the three native programs are.
type RunOptions struct {
	SetupDir string
	BinDir   string        // holds p2pshard, p2p_stage_head and p2p_stage_worker (.exe on Windows)
	Log      io.Writer     // the helper's own progress lines
	TailWait time.Duration // how long the tail may take to hash the file and load its layers (default 30 min)
	// GatewayURL overrides https://127.0.0.1:<GATEWAY_API_PORT> (tests only).
	GatewayURL string
	// Engine overrides the state's engine for this run ("" = the state's; ADR-038 E5, `p2psplit run --engine`).
	Engine string
}

// RunInfo is <setup>/split/run.json, written at every start so the desktop Split page can show which engine ran.
type RunInfo struct {
	Engine string `json:"engine"`
	Reason string `json:"reason"`
}

// ResolveEngine picks the stage engine for this run (ADR-038 E5): a fixed choice is kept (and checked); auto
// takes NEXUS when the backend is cpu, nexus-runtime is in the bin folder and the split CA has no URI name
// constraint (setups made before E5 have one, which rustls refuses), else C++. reason is a short, fixed text.
//
// Security: the result is always from the closed allow-list; a fixed nexus choice that cannot work is refused
// rather than silently changed (fail closed).
func ResolveEngine(s *State, o RunOptions) (engine, reason string, err error) {
	want := s.Engine
	if o.Engine != "" {
		want = o.Engine
	}
	if want == "" {
		want = EngineAuto
	}
	if !contains(Engines, want) {
		return "", "", errors.New("--engine must be auto, cpp or nexus")
	}
	nexusOK, why := nexusUsable(s, o)
	switch want {
	case EngineCPP:
		return EngineCPP, "chosen", nil
	case EngineNexus:
		if !nexusOK {
			return "", "", errors.New("engine nexus: " + why)
		}
		return EngineNexus, "chosen", nil
	}
	if nexusOK {
		return EngineNexus, "auto: NEXUS Engine found", nil
	}
	return EngineCPP, "auto: " + why, nil
}

// nexusUsable reports whether the NEXUS stage can run this split, with a fixed reason when not.
func nexusUsable(s *State, o RunOptions) (bool, string) {
	if s.Backend != "cpu" {
		return false, "the NEXUS stage runs on the CPU only, this split uses " + s.Backend
	}
	if st, err := os.Stat(exe(o.BinDir, "nexus-runtime")); err != nil || !st.Mode().IsRegular() {
		return false, "nexus-runtime is not in the bin folder"
	}
	if caHasURIConstraint(filepath.Join(o.SetupDir, StateDir, "ca.pem")) {
		return false, "this split's CA was made before NEXUS support: run p2psplit init again"
	}
	return true, ""
}

// caHasURIConstraint reports whether the PEM CA at path carries a URI name constraint (or cannot be read: treated
// as unusable for NEXUS, fail closed).
func caHasURIConstraint(path string) bool {
	raw, err := readBounded(path, 64<<10)
	if err != nil {
		return true
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return true
	}
	c, err := x509.ParseCertificate(block.Bytes)
	return err != nil || len(c.PermittedURIDomains) > 0 || len(c.ExcludedURIDomains) > 0
}

// stageReady reports whether a tail log shows the stage listening: the C++ worker's "event=listening" or the NEXUS
// worker's "worker ready" line.
func stageReady(log string) bool {
	return strings.Contains(log, "event=listening") || strings.Contains(log, "nexus stage: worker ready")
}

func exe(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

// envValue returns the last KEY=value line of a .env text (quotes trimmed), or "".
func envValue(env, key string) string {
	v := ""
	for _, l := range strings.Split(env, "\n") {
		l = strings.TrimSpace(strings.TrimSuffix(l, "\r"))
		if strings.HasPrefix(l, key+"=") {
			v = strings.Trim(strings.TrimPrefix(l, key+"="), `"'`)
		}
	}
	return v
}

// gatewayKey asks the gateway for its plan key. SECURITY: TLS verified against the setup's CA only (CWE-295).
func gatewayKey(ctx context.Context, url, caFile, adminKey string) (id, pub string, err error) {
	ca, err := readBounded(caFile, 1<<20)
	if err != nil {
		return "", "", errors.New("cannot read the gateway CA (tls/ca/ca.pem)")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return "", "", errors.New("tls/ca/ca.pem holds no certificate")
	}
	hc := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}},
		// SECURITY: the admin key is never sent on to another place (CWE-601).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/v1/admin/plans/key", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+adminKey)
	resp, err := hc.Do(req)
	if err != nil {
		return "", "", errors.New("the gateway is not reachable at " + url + " (is the setup started?)")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusNotFound {
		return "", "", errors.New("the gateway does not sign plans: set up again with the split model chosen (--split-model)")
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("the gateway answered %d to the plan key request", resp.StatusCode)
	}
	var k struct {
		GatewayID    string `json:"gateway_id"`
		PublicKeyHex string `json:"public_key_hex"`
	}
	if err := json.Unmarshal(body, &k); err != nil || !gwIDRe.MatchString(k.GatewayID) || !hex64Re.MatchString(k.PublicKeyHex) {
		return "", "", errors.New("the gateway's plan key answer is not valid")
	}
	return k.GatewayID, k.PublicKeyHex, nil
}

// seedPublic derives the Ed25519 public key (hex) from a seed file of 64 hex characters (RFC 8032, the same as
// libsodium's crypto_sign_seed_keypair the stage programs use).
func seedPublic(path string) (string, error) {
	b, err := readBounded(path, 256)
	if err != nil {
		return "", errors.New("cannot read " + filepath.Base(path))
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", errors.New(filepath.Base(path) + " is not a 64-hex-character seed")
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	for i := range seed {
		seed[i] = 0 // SECURITY: best effort; Go may hold other copies (CWE-226)
	}
	return hex.EncodeToString(pub), nil
}

// copySecret copies one gateway secret into the state folder, owner-only.
func copySecret(from, to string) error {
	b, err := readBounded(from, 4096)
	if err != nil {
		return errors.New("cannot read " + from)
	}
	v := strings.TrimSpace(string(b))
	if v == "" || strings.ContainsAny(v, "\r\n") {
		return errors.New(from + " must hold one value")
	}
	return writeOwnerOnly(to, []byte(v+"\n"))
}

// Prepare does steps 1-3 and writes the p2pshard config. It returns the two child commands, not started.
func Prepare(ctx context.Context, o RunOptions) (tail, shard *exec.Cmd, logs [2]string, err error) {
	setup, err := filepath.Abs(o.SetupDir)
	if err != nil {
		return nil, nil, logs, err
	}
	s, err := LoadState(setup)
	if err != nil {
		return nil, nil, logs, err
	}
	o.SetupDir = setup
	engine, reason, err := ResolveEngine(s, o)
	if err != nil {
		return nil, nil, logs, err
	}
	if st, err := os.Stat(s.ModelPath); err != nil || st.Size() != s.ModelBytes {
		return nil, nil, logs, errors.New("the model file is missing or changed since init: run p2psplit init again")
	}
	envRaw, err := readBounded(filepath.Join(setup, ".env"), 256<<10)
	if err != nil {
		return nil, nil, logs, errors.New("cannot read the setup's .env")
	}
	env := string(envRaw)
	wantID := envValue(env, "P2P_GATEWAY_ID")
	port := envValue(env, "GATEWAY_API_PORT")
	if port == "" {
		port = "8080"
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return nil, nil, logs, errors.New(".env: GATEWAY_API_PORT is not a port")
	}
	url := o.GatewayURL
	if url == "" {
		url = "https://127.0.0.1:" + port
	}
	admin, err := readBounded(filepath.Join(setup, "secrets", "admin_key"), 4096)
	if err != nil {
		return nil, nil, logs, errors.New("cannot read secrets/admin_key (this is the gateway's own setup folder?)")
	}
	gwID, gwPub, err := gatewayKey(ctx, url, filepath.Join(setup, "tls", "ca", "ca.pem"), strings.TrimSpace(string(admin)))
	if err != nil {
		return nil, nil, logs, err
	}
	// SECURITY: the key must come from this setup's own gateway (CWE-345).
	if wantID != "" && gwID != wantID {
		return nil, nil, logs, errors.New("the gateway on this computer is not this setup's gateway (gateway id differs)")
	}
	dir := filepath.Join(setup, StateDir)
	if err := restrictDir(dir); err != nil {
		return nil, nil, logs, errors.New("cannot make " + dir + " owner-only")
	}
	headPub, err := seedPublic(filepath.Join(dir, "head.seed"))
	if err != nil {
		return nil, nil, logs, err
	}
	tailPub, err := seedPublic(filepath.Join(dir, "tail.seed"))
	if err != nil {
		return nil, nil, logs, err
	}
	for _, t := range []struct{ file, other, pub string }{{"head.trust", TailID, tailPub}, {"tail.trust", HeadID, headPub}} {
		line := gwID + " " + gwPub + "\n" + t.other + " " + t.pub + "\n"
		if err := writeOwnerOnly(filepath.Join(dir, t.file), []byte(line)); err != nil {
			return nil, nil, logs, err
		}
	}
	for _, f := range []string{"enroll_token", "signing_key"} {
		if err := copySecret(filepath.Join(setup, "secrets", f), filepath.Join(dir, f)); err != nil {
			return nil, nil, logs, err
		}
	}
	p := func(name string) string { return filepath.Join(dir, name) }
	// ADR-038 E5: both stages run the chosen engine (the protocol would also allow a mixed pair).
	headBin, tailBin, tailPre := exe(o.BinDir, "p2p_stage_head"), exe(o.BinDir, "p2p_stage_worker"), []string(nil)
	if engine == EngineNexus {
		headBin, tailBin, tailPre = exe(o.BinDir, "nexus-runtime"), exe(o.BinDir, "nexus-runtime"), []string{"stage", "worker"}
	}
	ri, _ := json.Marshal(RunInfo{Engine: engine, Reason: reason})
	if err := writeOwnerOnly(filepath.Join(dir, "run.json"), append(ri, '\n')); err != nil {
		return nil, nil, logs, err
	}
	cfg := map[string]any{
		"name": HeadNode, "listen": s.Listen, "endpoint": s.Endpoint,
		"tls_cert": p("https.pem"), "tls_key": p("https.key"),
		"gateway_url": url, "gateway_ca": filepath.Join(setup, "tls", "ca", "ca.pem"),
		"enroll_token_file": p("enroll_token"), "signing_key_file": p("signing_key"),
		"model": map[string]any{"name": s.ModelName, "path": s.ModelPath, "sha256": s.ModelSHA256},
		"head": map[string]any{
			"binary": headBin, "engine": engine, "connect": "127.0.0.1:" + strconv.Itoa(s.TailPort),
			"ca": p("ca.pem"), "cert": p("head.pem"), "key": p("head.key"), "trust_domain": TrustDomain,
			"peer_id": HeadID, "identity_seed": p("head.seed"), "trust": p("head.trust"),
			"trusted_gateways": []string{gwID}, "backend": s.Backend, "gpu_device": s.HeadGPU, "n_ctx": s.NCtx,
			"recv_timeout_ms": 600000,
			// Resident head: its layers load once, before p2pshard registers, instead of on every request.
			"mode": "resident", "layers": "0:" + strconv.Itoa(s.Split), "load_timeout_s": 1800,
		},
		"max_new_tokens": s.MaxTokens, "run_timeout_s": 1800,
	}
	cj, _ := json.MarshalIndent(cfg, "", "  ")
	if err := writeOwnerOnly(p("p2pshard.json"), append(cj, '\n')); err != nil {
		return nil, nil, logs, err
	}
	targs := []string{
		"--listen", "127.0.0.1:" + strconv.Itoa(s.TailPort), "--ca", p("ca.pem"), "--trust-domain", TrustDomain,
		"--trusted-gateway", gwID, "--cert", p("tail.pem"), "--key", p("tail.key"), "--peer-id", TailID,
		"--identity-seed", p("tail.seed"), "--trust", p("tail.trust"), "--model", s.ModelPath,
		"--model-sha256", s.ModelSHA256, "--layers", fmt.Sprintf("%d:%d", s.Split, s.Layers),
		"--ledger", p("tail.ledger"), "--n-ctx", strconv.Itoa(s.NCtx), "--backend", s.Backend,
		"--gpu-device", strconv.Itoa(s.TailGPU), "--recv-timeout-ms", "600000",
	}
	// The stages refuse files over 8 GiB unless told otherwise; this file is pinned by digest (internal/shard).
	if s.ModelBytes > 8<<30 {
		targs = append(targs, "--max-model-bytes", strconv.FormatInt(s.ModelBytes, 10))
	}
	tail = exec.Command(tailBin, append(tailPre, targs...)...)
	shard = exec.Command(exe(o.BinDir, "p2pshard"), "serve", "--config", p("p2pshard.json"))
	for _, c := range []*exec.Cmd{tail, shard} {
		c.Dir = dir
		prepare(c)
	}
	logs = [2]string{p(filepath.Join("logs", "tail.log")), p(filepath.Join("logs", "p2pshard.log"))}
	return tail, shard, logs, nil
}

// start runs c with its output in logPath (replaced each start).
func start(c *exec.Cmd, logPath string) (*os.File, error) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.New("cannot open " + logPath)
	}
	c.Stdout, c.Stderr, c.Stdin = f, f, nil
	if err := c.Start(); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot start %s: %v", filepath.Base(c.Path), err)
	}
	adopt(c) // Windows: the child ends with the helper (proc_windows.go)
	return f, nil
}

// lastLine is the last non-empty line of a log, cut and made printable, for an error message (CWE-117).
func lastLine(path string) string {
	b, _ := readBounded(path, 4<<20)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	l := strings.TrimSpace(lines[len(lines)-1])
	out := []rune{}
	for _, r := range l {
		if len(out) >= 300 {
			break
		}
		if r >= 0x20 && r != 0x7f {
			out = append(out, r)
		}
	}
	return string(out)
}

// stop asks a child to end and kills it after grace.
func stop(c *exec.Cmd, done <-chan error, grace time.Duration) {
	if c.Process == nil {
		return
	}
	askToStop(c.Process)
	select {
	case <-done:
	case <-time.After(grace):
		_ = c.Process.Kill()
		<-done
	}
}

// Run prepares, starts both children and supervises them until ctx ends or one of them stops.
func Run(ctx context.Context, o RunOptions) error {
	if o.Log == nil {
		o.Log = io.Discard
	}
	if o.TailWait == 0 {
		o.TailWait = 30 * time.Minute
	}
	tail, shard, logs, err := Prepare(ctx, o)
	if err != nil {
		return err
	}
	fmt.Fprintln(o.Log, "p2psplit: starting the tail stage (hashing the model and loading its layers)")
	tf, err := start(tail, logs[0])
	if err != nil {
		return err
	}
	defer tf.Close()
	tailDone := make(chan error, 1)
	go func() { tailDone <- tail.Wait() }()

	// Wait for the tail's "event=listening" line (it logs it after the model is loaded).
	deadline := time.Now().Add(o.TailWait)
	for {
		if b, _ := readBounded(logs[0], 4<<20); stageReady(string(b)) {
			break
		}
		select {
		case <-ctx.Done():
			stop(tail, tailDone, 10*time.Second)
			return ctx.Err()
		case <-tailDone:
			return errors.New("the tail stage stopped: " + lastLine(logs[0]))
		case <-time.After(500 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			stop(tail, tailDone, 10*time.Second)
			return errors.New("the tail stage did not finish loading in time")
		}
	}
	fmt.Fprintln(o.Log, "p2psplit: tail ready; starting the head node (p2pshard)")
	sf, err := start(shard, logs[1])
	if err != nil {
		stop(tail, tailDone, 10*time.Second)
		return err
	}
	defer sf.Close()
	shardDone := make(chan error, 1)
	go func() { shardDone <- shard.Wait() }()

	registered := false
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(o.Log, "p2psplit: stopping")
			stop(shard, shardDone, 10*time.Second)
			stop(tail, tailDone, 10*time.Second)
			return nil
		case <-tailDone:
			stop(shard, shardDone, 10*time.Second)
			return errors.New("the tail stage stopped: " + lastLine(logs[0]))
		case <-shardDone:
			stop(tail, tailDone, 10*time.Second)
			return errors.New("p2pshard stopped: " + lastLine(logs[1]))
		case <-tick.C:
			if !registered {
				if b, _ := readBounded(logs[1], 4<<20); strings.Contains(string(b), "registered with the gateway") {
					registered = true
					st, _ := LoadState(o.SetupDir)
					name := ""
					if st != nil {
						name = st.ModelName
					}
					fmt.Fprintln(o.Log, "p2psplit: ready; the gateway serves the split model", name)
				}
			}
		}
	}
}

// Check is `p2psplit check`: the state, the model file and the three programs, without starting anything.
func Check(o RunOptions) (*State, error) {
	s, err := LoadState(o.SetupDir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(s.ModelPath); err != nil || st.Size() != s.ModelBytes {
		return nil, errors.New("the model file is missing or changed since init")
	}
	engine, _, err := ResolveEngine(s, o)
	if err != nil {
		return nil, err
	}
	need := []string{"p2pshard", "p2p_stage_head", "p2p_stage_worker"}
	if engine == EngineNexus {
		need = []string{"p2pshard", "nexus-runtime"}
	}
	for _, n := range need {
		if st, err := os.Stat(exe(o.BinDir, n)); err != nil || !st.Mode().IsRegular() {
			return nil, errors.New(n + " is not in " + o.BinDir)
		}
	}
	for _, f := range []string{"ca.pem", "head.pem", "head.key", "tail.pem", "tail.key", "https.pem", "https.key",
		"head.seed", "tail.seed"} {
		if _, err := os.Stat(filepath.Join(o.SetupDir, StateDir, f)); err != nil {
			return nil, errors.New("split/" + f + " is missing: run p2psplit init again")
		}
	}
	return s, nil
}

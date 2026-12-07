// Package splitlocal is the split helper (`p2psplit`): it runs one big model across two GPUs of this computer as
// a split session of the volunteer gateway (docs/features/split-sessions.md, "From the desktop app").
//
// Purpose: the desktop app's "Split a big model across my GPUs" checkbox. The gateway runs in a container, but
// Docker on Windows cannot reach AMD GPUs, so the two stages run natively next to it:
//
//	gateway container --HTTPS--> p2pshard (head node, this computer) --runs--> p2p_stage_head (GPU H)
//	                                                                    --mTLS--> p2p_stage_worker (tail, GPU T)
//
// `init` (this file) prepares everything once: a small CA and certificates (pki.go), the stages' identity seeds,
// the gateway's pipelines file and the helper's state. `run` (run.go) starts the tail and p2pshard and keeps them
// running until it is stopped.
//
// Inputs / trust boundaries: the setup folder is the operator's own (deploy/volunteer after setup.sh); the model
// file is untrusted (gguf.go) and pinned by SHA-256; the options come from the desktop app or the command line and
// are validated here with allow-lists (CWE-20).
// Outputs:
//
//	<setup>/split/          owner-only (0700 / protected DACL): state.json, keys, seeds, certificates, logs,
//	                        and at run time the trust files, the p2pshard config and copies of two gateway secrets
//	<setup>/split-gateway/  public: pipelines.json and ca/ca.pem, mounted read-only into the gateway container
//
// Security controls: secrets from crypto/rand (CWE-330); owner-only files (CWE-732); no shell anywhere, children
// get fixed argument vectors (CWE-78, CWE-88); the CA key is never stored (pki.go); bounded reads of every input
// file (CWE-400); the model's digest is pinned in the plan and checked by both stages (CWE-494).
// Dependencies: Go standard library, golang.org/x/sys/windows (acl_windows.go), this module's internal/shard.
package splitlocal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Fixed names. They only have to agree between the pipelines file, the certificates and the configs, all of which
// the helper writes itself.
const (
	Schema      = "p2p-split-local/1"
	HeadNode    = "split-head-local" // p2pshard's registration name = the pipeline's head_node
	HeadID      = "split-head"       // stage 0 peer id
	TailID      = "split-tail"       // stage 1 peer id
	TrustDomain = "p2p-split.local"  // SPIFFE trust domain of the two stages
	StateDir    = "split"
	GatewayDir  = "split-gateway"
)

var (
	modelNameRe = regexp.MustCompile(`^[A-Za-z0-9._:/@+-]{1,256}$`)
	hex64Re     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	stemCleanRe = regexp.MustCompile(`[^a-z0-9._-]+`)
)

// Backends the stage programs accept (docs/commands/p2p-stage-head.md).
var Backends = []string{"cpu", "vulkan", "rocm", "hip", "cuda", "metal"}

// State is <setup>/split/state.json: everything run needs, written by init.
type State struct {
	Schema      string `json:"schema"`
	ModelName   string `json:"model_name"`
	ModelPath   string `json:"model_path"`
	ModelSHA256 string `json:"model_sha256"`
	ModelBytes  int64  `json:"model_bytes"`
	ModelMTime  int64  `json:"model_mtime"` // Unix nanoseconds; with path and size, lets init skip hashing again
	Arch        string `json:"arch"`
	Layers      int    `json:"layers"`
	Split       int    `json:"split"`
	Backend     string `json:"backend"`
	HeadGPU     int    `json:"head_gpu"`
	TailGPU     int    `json:"tail_gpu"`
	NCtx        int    `json:"n_ctx"`
	Listen      string `json:"listen"`
	Endpoint    string `json:"endpoint"`
	TailPort    int    `json:"tail_port"`
	MaxTokens   int    `json:"max_new_tokens"`
	// Engine is the stage engine choice (ADR-038 E5): "auto" (NEXUS when the backend is cpu and nexus-runtime is in
	// the bin folder, else C++), "cpp" or "nexus". Empty in states written before E5 = auto.
	Engine string `json:"engine,omitempty"`
}

// Stage engines (ADR-038 E5). SECURITY: closed allow-list (CWE-20).
const (
	EngineAuto  = "auto"
	EngineCPP   = "cpp"
	EngineNexus = "nexus"
)

// Engines lists the accepted --engine values.
var Engines = []string{EngineAuto, EngineCPP, EngineNexus}

// InitOptions are the choices of one init run. Zero values mean "pick for me".
type InitOptions struct {
	SetupDir  string
	Model     string
	ModelName string // default: the file's name without .gguf, plus ":split"
	SHA256    string // default: computed (a 20 GB file takes about a minute), or reused when unchanged
	Split     int    // first tail layer; default 70 % of the layers on the head (the bigger GPU first)
	Backend   string // default vulkan
	HeadGPU   int
	TailGPU   int // default 1 (two GPUs); equal to HeadGPU only on purpose (one GPU, for testing)
	TailSet   bool
	NCtx      int    // default 4096
	Listen    string // default: 127.0.0.1:11500, or the docker0 address on Linux
	TailPort  int    // default 7400
	MaxTokens int    // default 512
	Engine    string // default auto (ADR-038 E5)
}

func (o *InitOptions) fill() error {
	if o.Engine == "" {
		o.Engine = EngineAuto
	}
	if !contains(Engines, o.Engine) {
		return errors.New("--engine must be auto, cpp or nexus")
	}
	if o.Backend == "" {
		o.Backend = "vulkan"
		if o.Engine == EngineNexus {
			o.Backend = "cpu" // the NEXUS stage runs on the CPU for now
		}
	}
	if o.Engine == EngineNexus && o.Backend != "cpu" {
		return errors.New("--engine nexus needs --backend cpu (the NEXUS stage runs on the CPU for now)")
	}
	if !contains(Backends, o.Backend) {
		return errors.New("--backend must be one of " + strings.Join(Backends, ", "))
	}
	if !o.TailSet {
		o.TailGPU = 1
	}
	if o.HeadGPU < 0 || o.HeadGPU > 63 || o.TailGPU < 0 || o.TailGPU > 63 {
		return errors.New("--head-gpu and --tail-gpu must be 0-63")
	}
	if o.NCtx == 0 {
		o.NCtx = 4096
	}
	if o.NCtx < 16 || o.NCtx > 32768 {
		return errors.New("--n-ctx must be 16-32768")
	}
	if o.TailPort == 0 {
		o.TailPort = 7400
	}
	if o.TailPort < 1024 || o.TailPort > 65535 {
		return errors.New("--tail-port must be 1024-65535")
	}
	if o.MaxTokens == 0 {
		o.MaxTokens = 512
	}
	if o.MaxTokens < 1 || o.MaxTokens > 4096 {
		return errors.New("--max-new-tokens must be 1-4096")
	}
	if o.Listen == "" {
		o.Listen = DefaultListen()
	}
	host, port, err := net.SplitHostPort(o.Listen)
	p, perr := strconv.Atoi(port)
	if err != nil || perr != nil || p < 1024 || p > 65535 || net.ParseIP(host).To4() == nil {
		return errors.New("--listen must be IPV4:PORT with a port of 1024-65535")
	}
	// SECURITY: never all interfaces; the gateway is on this computer (NIST SC-7).
	if net.ParseIP(host).IsUnspecified() {
		return errors.New("--listen must name one address, not 0.0.0.0")
	}
	if o.SHA256 != "" {
		o.SHA256 = strings.ToLower(o.SHA256)
		if !hex64Re.MatchString(o.SHA256) {
			return errors.New("--model-sha256 must be 64 hex characters")
		}
	}
	return nil
}

// DefaultListen is where p2pshard listens so that the gateway container reaches it as host.docker.internal.
// Docker Desktop (Windows, macOS) forwards that name to this computer's loopback. A native Linux engine maps it to
// the docker0 bridge address (host-gateway), so on Linux the helper listens there. Neither is reachable from the
// network (NIST SC-7).
func DefaultListen() string {
	if runtime.GOOS == "linux" {
		if ifc, err := net.InterfaceByName("docker0"); err == nil {
			if addrs, err := ifc.Addrs(); err == nil {
				for _, a := range addrs {
					if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
						return n.IP.To4().String() + ":11500"
					}
				}
			}
		}
	}
	return "127.0.0.1:11500"
}

// DefaultModelName is the model name clients ask the gateway for: the file name, cleaned, plus ":split".
func DefaultModelName(path string) string {
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	stem = strings.Trim(stemCleanRe.ReplaceAllString(stem, "-"), "-.")
	if len(stem) > 200 {
		stem = stem[:200]
	}
	if stem == "" {
		stem = "model"
	}
	return stem + ":split"
}

// AutoSplit puts about 70 % of the layers on the head (the first, usually bigger GPU) and at least one on each.
// On the maintainer PC this matches what fit: 32B, 64 layers, 46 on a 20 GB card and 18 on an 8 GB card.
func AutoSplit(layers int) int {
	k := (layers*7 + 5) / 10
	if k < 1 {
		k = 1
	}
	if k > layers-1 {
		k = layers - 1
	}
	return k
}

// Init prepares the helper's files (see the package comment). Running it again replaces them: new keys, a new CA,
// a new state. It returns the state it wrote.
func Init(o InitOptions) (*State, error) {
	if err := o.fill(); err != nil {
		return nil, err
	}
	setup, err := filepath.Abs(o.SetupDir)
	if err != nil {
		return nil, errors.New("cannot resolve the setup folder")
	}
	if st, err := os.Stat(filepath.Join(setup, ".env")); err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("the setup folder has no .env: run setup first (deploy/volunteer/setup.sh)")
	}
	model, err := filepath.Abs(o.Model)
	if err != nil {
		return nil, errors.New("cannot resolve the model path")
	}
	mst, err := os.Stat(model)
	if err != nil || !mst.Mode().IsRegular() {
		return nil, errors.New("--model is not a regular file")
	}
	info, err := ReadModelInfo(model)
	if err != nil {
		return nil, err
	}
	split := o.Split
	if split == 0 {
		split = AutoSplit(info.Layers)
	}
	if split < 1 || split >= info.Layers {
		return nil, fmt.Errorf("--split must be 1-%d (the model has %d layers)", info.Layers-1, info.Layers)
	}
	name := o.ModelName
	if name == "" {
		name = DefaultModelName(model)
	}
	if !modelNameRe.MatchString(name) {
		return nil, errors.New("--name must match [A-Za-z0-9._:/@+-]{1,256}")
	}
	digest := o.SHA256
	// Setup runs init on every Set up; hashing a 20 GB file each time is slow. Reuse the digest when the same file
	// (path, size, modification time) was hashed before. Safe either way: both stages hash the file again at load and
	// refuse a plan whose digest differs (fail closed, CWE-494).
	if prev, err := LoadState(setup); digest == "" && err == nil && prev.ModelPath == model &&
		prev.ModelBytes == mst.Size() && prev.ModelMTime == mst.ModTime().UnixNano() {
		digest = prev.ModelSHA256
	}
	if digest == "" {
		if digest, err = fileSHA256(model); err != nil {
			return nil, err
		}
	}
	_, port, _ := net.SplitHostPort(o.Listen)
	s := &State{
		Schema: Schema, ModelName: name, ModelPath: model, ModelSHA256: digest, ModelBytes: mst.Size(),
		ModelMTime: mst.ModTime().UnixNano(),
		Arch:       info.Arch, Layers: info.Layers, Split: split, Backend: o.Backend, HeadGPU: o.HeadGPU,
		TailGPU: o.TailGPU, NCtx: o.NCtx, Listen: o.Listen, Endpoint: "https://host.docker.internal:" + port,
		TailPort: o.TailPort, MaxTokens: o.MaxTokens, Engine: o.Engine,
	}

	dir := filepath.Join(setup, StateDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, errors.New("cannot create " + dir)
	}
	// SECURITY: owner-only before any secret is written into it (CWE-732).
	if err := restrictDir(dir); err != nil {
		return nil, errors.New("cannot make " + dir + " owner-only")
	}
	pki, err := IssuePKI(TrustDomain, HeadID, TailID)
	if err != nil {
		return nil, err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"ca.pem", pki.CA}, {"head.pem", pki.HeadCert}, {"head.key", pki.HeadKey},
		{"tail.pem", pki.TailCert}, {"tail.key", pki.TailKey}, {"https.pem", pki.HTTPSCert}, {"https.key", pki.HTTPKey},
	}
	for _, id := range []string{"head", "tail"} {
		seed := make([]byte, ed25519.SeedSize)
		if _, err := rand.Read(seed); err != nil {
			return nil, errors.New("no randomness for the identity seed")
		}
		files = append(files, struct {
			name string
			data []byte
		}{id + ".seed", []byte(hex.EncodeToString(seed) + "\n")})
	}
	for _, f := range files {
		if err := writeOwnerOnly(filepath.Join(dir, f.name), f.data); err != nil {
			return nil, err
		}
	}
	// A new head identity: the old tail ledger refers to old plans only, so it can stay (replays stay refused).
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o700); err != nil {
		return nil, errors.New("cannot create the logs folder")
	}

	// The gateway's side: the pipelines file and the CA it trusts for host.docker.internal. Public data only.
	gw := filepath.Join(setup, GatewayDir)
	if err := os.MkdirAll(filepath.Join(gw, "ca"), 0o755); err != nil {
		return nil, errors.New("cannot create " + gw)
	}
	pipelines := map[string]any{"pipelines": []any{map[string]any{
		"head_node": HeadNode, "ttl_s": 900,
		"model": map[string]any{"name": name, "digest": digest, "layer_count": info.Layers},
		// device_index is the device within each stage process, which sees one GPU only (the plan format's rule,
		// docs/configuration/gateway-sharded-pipelines.md). The physical GPUs are chosen by --gpu-device when the
		// stages start (HeadGPU and TailGPU in state.json), so 0 is right for both stages here.
		"stages": []any{
			map[string]any{"peer_id": HeadID, "device_index": 0, "layer_begin": 0, "layer_end": split},
			map[string]any{"peer_id": TailID, "device_index": 0, "layer_begin": split, "layer_end": info.Layers},
		},
	}}}
	pj, _ := json.MarshalIndent(pipelines, "", "  ")
	if err := writePublic(filepath.Join(gw, "pipelines.json"), append(pj, '\n')); err != nil {
		return nil, err
	}
	if err := writePublic(filepath.Join(gw, "ca", "ca.pem"), pki.CA); err != nil {
		return nil, err
	}
	sj, _ := json.MarshalIndent(s, "", "  ")
	if err := writeOwnerOnly(filepath.Join(dir, "state.json"), append(sj, '\n')); err != nil {
		return nil, err
	}
	return s, nil
}

// LoadState reads <setup>/split/state.json strictly (unknown keys refused) and checks every field again, so a
// hand-edited file fails closed (NIST CM-6, CWE-20).
func LoadState(setup string) (*State, error) {
	raw, err := readBounded(filepath.Join(setup, StateDir, "state.json"), 64<<10)
	if err != nil {
		return nil, errors.New("no split helper state: run p2psplit init first")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	s := &State{}
	if err := dec.Decode(s); err != nil || dec.More() {
		return nil, errors.New("split/state.json is damaged: run p2psplit init again")
	}
	host, port, err := net.SplitHostPort(s.Listen)
	switch {
	case s.Schema != Schema:
		return nil, errors.New("split/state.json has another schema: run p2psplit init again")
	case !modelNameRe.MatchString(s.ModelName), !hex64Re.MatchString(s.ModelSHA256), s.ModelPath == "":
		return nil, errors.New("split/state.json: bad model fields")
	case s.Layers < 2 || s.Layers > 4096 || s.Split < 1 || s.Split >= s.Layers:
		return nil, errors.New("split/state.json: bad layer split")
	case !contains(Backends, s.Backend), s.HeadGPU < 0 || s.HeadGPU > 63, s.TailGPU < 0 || s.TailGPU > 63:
		return nil, errors.New("split/state.json: bad backend or GPU")
	case s.Engine != "" && !contains(Engines, s.Engine), s.Engine == EngineNexus && s.Backend != "cpu":
		return nil, errors.New("split/state.json: bad engine")
	case s.NCtx < 16 || s.NCtx > 32768, s.TailPort < 1024 || s.TailPort > 65535, s.MaxTokens < 1 || s.MaxTokens > 4096:
		return nil, errors.New("split/state.json: bad limits")
	case err != nil || net.ParseIP(host).To4() == nil || net.ParseIP(host).IsUnspecified() ||
		s.Endpoint != "https://host.docker.internal:"+port:
		return nil, errors.New("split/state.json: bad listen address")
	}
	return s, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("cannot open the model file")
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 8<<20)); err != nil {
		return "", errors.New("cannot read the model file")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeOwnerOnly replaces path with data, mode 0600, through a temporary file in the same folder and a rename, so
// a reader never sees half a key. SECURITY: CWE-732; the folder's DACL covers Windows.
func writeOwnerOnly(path string, data []byte) error {
	return writeAtomic(path, data, 0o600)
}

// writePublic writes a file the gateway container must read (mode 0644). It never holds a secret.
func writePublic(path string, data []byte) error {
	return writeAtomic(path, data, 0o644)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return errors.New("cannot write " + path)
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if err := tmp.Chmod(mode); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return errors.New("cannot set the mode of " + path)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return errors.New("cannot write " + path)
	}
	if err := tmp.Close(); err != nil {
		return errors.New("cannot write " + path)
	}
	if err := os.Rename(name, path); err != nil {
		return errors.New("cannot replace " + path)
	}
	ok = true
	return nil
}

// readBounded reads a regular file of at most max bytes (CWE-400).
func readBounded(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New(path + " is not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New(path + " is too large")
	}
	return b, nil
}

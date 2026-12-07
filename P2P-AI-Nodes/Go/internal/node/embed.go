package node

// embed.go — the `embed` command (NODE-SPEC 3.2 "Embeddings"): embedding vectors from a model this node has loaded,
// so the gateway's /v1/embeddings, /api/embed and /api/embeddings routes (and the context pool's dense retrieval) can
// use attached nodes, not only HTTP nodes.
//
// Inputs: a verified `embed{request_id, model_digest, input[], truncate?, dimensions?, options?{context_tokens},
// origin?}` (gateway-signed, still validated here). The text is the client's prompt data.
// Outputs: `command_result{ok:true, embed:{dims, vectors_b64[], prompt_eval_count}}`: one standard base64 string of
// `dims` little-endian float32 values per input, in input order. float32 is what the backend computes, so nothing is
// lost, and the answer is about a third of the same vectors as JSON numbers.
// Trust boundary: the backend's answer is untrusted (a shared or remote Ollama): it is read through a bound and
// checked before it goes back.
//
// Security controls:
//   - the same policy as run_inference (HandleCommand: mode, origin, allow-list, the model must be loaded, CPU/RAM/GPU
//     limits, the public-network gate), so embedding is never a way around a rule that blocks a chat (NIST AC-3);
//   - input bounds: 1-256 non-empty strings, at most 8 MiB together; dimensions 1-65536; context_tokens is checked
//     by the policy (CWE-20, CWE-400);
//   - counted as a job: max_concurrent_jobs and the request-rate limit apply, shutdown refuses new ones and the idle
//     detector sees them (CWE-770; NODE-SPEC 11);
//   - runs off the heartbeat loop with a 120 s deadline, so a slow backend never stops the heartbeats;
//   - the backend's answer: at most 64 MiB, exactly one vector per input, equal lengths 1-65536, finite numbers that
//     fit a float32, and at most 32 MiB of vectors in total (resource_exhausted otherwise);
//   - fixed error messages; nothing of the text or the backend's error is echoed (CWE-209, CWE-532).
// Dependencies: standard library only.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"regexp"
	"time"
)

const (
	embedFeature       = "embed_v1" // listed in capabilities `features` (NODE-SPEC 3.2)
	embedMaxInputs     = 256
	embedMaxInputBytes = 8 << 20
	embedMaxDims       = 65536
	embedMaxOutBytes   = 32 << 20 // inputs × dims × 4 bytes of float32
	embedJobPrefix     = "embed:" // executor job id of an embed request (never sent anywhere)
)

// embedTimeout is the backend deadline of one embed request; a variable only so tests can shorten it.
var embedTimeout = 120 * time.Second

// embedIDRe is the gateway's request id: letters, digits, '_' and '-', 1-64 characters.
var embedIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// embedArgs is a validated embed body.
type embedArgs struct {
	id         string
	inputs     []string
	truncate   *bool
	dimensions int
	numCtx     int
}

// parseEmbed checks an embed body (NODE-SPEC 3.2). It returns the arguments, or an error message for
// invalid_argument. SECURITY: allow-list of fields and bounds (CWE-20, CWE-400).
func parseEmbed(body map[string]any) (*embedArgs, string) {
	a := &embedArgs{id: str(body, "request_id")}
	if !embedIDRe.MatchString(a.id) {
		return nil, "bad request_id"
	}
	list, isList := body["input"].([]any)
	if !isList || len(list) == 0 || len(list) > embedMaxInputs {
		return nil, "input must hold 1 to 256 strings"
	}
	total := 0
	for _, v := range list {
		s, isStr := v.(string)
		if !isStr || s == "" {
			return nil, "input must hold 1 to 256 strings"
		}
		total += len(s)
		if total > embedMaxInputBytes {
			return nil, "input too large"
		}
		a.inputs = append(a.inputs, s)
	}
	if v, has := body["truncate"]; has && v != nil {
		t, isBool := v.(bool)
		if !isBool {
			return nil, "truncate must be a boolean"
		}
		a.truncate = &t
	}
	if v, has := body["dimensions"]; has && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 1 || f > embedMaxDims || f != math.Trunc(f) {
			return nil, "dimensions out of range"
		}
		a.dimensions = int(f)
	}
	// The policy has already bounded context_tokens (context_too_large); only a whole positive number is passed on.
	if f := num(sub(body, "options"), "context_tokens"); f >= 1 && f == math.Trunc(f) && f <= 1<<20 {
		a.numCtx = int(f)
	}
	return a, ""
}

// handleEmbed runs a policy-checked embed command for the loaded model `name` in the background.
//
// Preconditions: HandleCommand verified the envelope and applied the run_inference policy to the body.
func (n *Node) handleEmbed(cid string, body map[string]any, name string) {
	a, msg := parseEmbed(body)
	if msg != "" {
		n.result(cid, false, "invalid_argument", msg, nil)
		return
	}
	// NODE-SPEC 11: no work starts once shutdown has begun; Admit also applies max_concurrent_jobs and the rate limit.
	// ADR-039 M1b: the executor key carries this session's upstream (execKey), so ids never clash across upstreams.
	jobID, ok := execKey(n.Upstream(), embedJobPrefix+a.id)
	if !ok {
		n.result(cid, false, "invalid_argument", "bad id", nil)
		return
	}
	code := "unavailable"
	if !n.stopping() {
		code = n.Exec.AdmitFrom(n.Upstream(), jobID)
	}
	if code != "" {
		n.result(cid, false, code, "busy", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer n.Exec.Release(jobID)
		out, code, msg := n.embed(a, name)
		if code != "" {
			n.result(cid, false, code, msg, nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"embed": out})
	}()
}

// embed asks the backend for the vectors and packs them for the gateway. It returns the `embed` result object, or an
// error code and a fixed message.
func (n *Node) embed(a *embedArgs, name string) (map[string]any, string, string) {
	req := map[string]any{"model": name, "input": a.inputs}
	if a.truncate != nil {
		req["truncate"] = *a.truncate
	}
	if a.dimensions > 0 {
		req["dimensions"] = a.dimensions
	}
	if a.numCtx > 0 {
		req["options"] = map[string]any{"num_ctx": a.numCtx}
	}
	var vecs [][]float64
	var pt int
	var err error
	if IsNativeModel(name) {
		// ADR-038 E9b: a `nexus/` model is embedded by the native runtime only, never by Ollama (CWE-436).
		ctx, cancel := context.WithTimeout(context.Background(), embedTimeout)
		vecs, pt, err = n.Ol.nativeEmbed(ctx, name, a.inputs, a.dimensions)
		cancel()
	} else {
		vecs, pt, err = n.Ol.Embed(req, embedTimeout)
	}
	if err != nil {
		return nil, "unavailable", "backend unavailable"
	}
	dims, ok := checkVectors(vecs, len(a.inputs))
	if !ok {
		return nil, "internal", "backend returned invalid embeddings"
	}
	if len(vecs)*dims*4 > embedMaxOutBytes {
		return nil, "resource_exhausted", "embeddings too large"
	}
	out := make([]string, len(vecs))
	buf := make([]byte, 4*dims)
	for i, v := range vecs {
		for j, f := range v {
			binary.LittleEndian.PutUint32(buf[4*j:], math.Float32bits(float32(f)))
		}
		out[i] = base64.StdEncoding.EncodeToString(buf)
	}
	return map[string]any{"dims": dims, "vectors_b64": out, "prompt_eval_count": pt}, "", ""
}

// checkVectors reports the common length of want vectors, each 1-embedMaxDims finite values that fit a float32.
// SECURITY: the backend's answer is untrusted (CWE-20).
func checkVectors(v [][]float64, want int) (int, bool) {
	if len(v) != want || want == 0 {
		return 0, false
	}
	dims := len(v[0])
	if dims == 0 || dims > embedMaxDims {
		return 0, false
	}
	for _, x := range v {
		if len(x) != dims {
			return 0, false
		}
		for _, f := range x {
			if math.IsNaN(f) || math.Abs(f) > math.MaxFloat32 {
				return 0, false
			}
		}
	}
	return dims, true
}

// Embed calls the backend's /api/embed with body and a deadline. It returns the vectors and the prompt token count
// (0 when missing or absurd). SECURITY: the answer is read through maxResponse (64 MiB, CWE-400).
func (o *Ollama) Embed(body map[string]any, timeout time.Duration) ([][]float64, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// ADR-038 E1: the NEXUS Engine proxy when it is in use, else (or on its early failure in auto) Ollama.
	res, err := o.inferDo(ctx, "/api/embed", body)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return nil, 0, errBadResponse
	}
	if res.StatusCode >= 300 {
		return nil, 0, &HTTPError{res.StatusCode}
	}
	var out struct {
		Embeddings      [][]float64 `json:"embeddings"`
		PromptEvalCount float64     `json:"prompt_eval_count"`
	}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&out); err != nil {
		return nil, 0, errBadResponse
	}
	pt := 0
	if out.PromptEvalCount > 0 && out.PromptEvalCount < 1e9 {
		pt = int(out.PromptEvalCount)
	}
	return out.Embeddings, pt, nil
}

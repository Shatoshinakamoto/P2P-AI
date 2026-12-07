// runtime_hints.go (node) - ADR-048 runtime pieces that are opt-in switches (owner choice 2026-12-07 "Build all as
// opt-in"): context buckets (D32), the result copy on request (A6), concurrency from OLLAMA_NUM_PARALLEL (A7), and
// the KV-cache bytes per token a loaded model needs (D2, reported to the gateway).
//
// Purpose:
//   - D32 ctx_buckets: Ollama reloads a model whenever num_ctx changes (55-62 s for a 32B model on the reference PC).
//     With the switch on, a job's context is rounded up to one of 2048, 4096, ..., 131072 (capped by
//     max_context_tokens), and a model already loaded with a context at least the request keeps that context, so
//     near-equal values stop causing reloads. The node reports each loaded model's context, so a gateway can prefer
//     nodes whose runner already fits (gateway runtime_hints.go, ctx affinity).
//   - A6 result_copy "on_request": the gzip copy of the answer goes only to a gateway that asks (non-streamed jobs).
//   - A7 concurrency_from_ollama: max_concurrent_jobs follows OLLAMA_NUM_PARALLEL when that is set.
//   - D2: kv_bytes_per_token = 2 (K and V) x layers x KV heads x head size x 2 bytes (f16 cache), from the backend's
//     allow-listed /api/show record (model_info.go reduceModelInfo).
//
// Inputs / trust boundaries: the gateway-signed job body (still validated: context_tokens is bounded by the policy
// before it gets here); the backend's /api/ps and /api/show answers (untrusted, bounded numbers only); the
// OLLAMA_NUM_PARALLEL environment variable (operator input, range-checked).
// Outputs: the job's options.context_tokens (never above max_context_tokens and never below the request), whether
// result_gzip_b64 is sent, max_concurrent_jobs, and kv_bytes_per_token / context_tokens on loaded entries.
// Security: CWE-20 (allow-listed words, whole numbers in fixed ranges), CWE-770 (the bucket never exceeds the
// operator's max_context_tokens, so rounding cannot lift the memory cap), CWE-190 (products computed in int64 with
// bounded factors). Dependencies: Go standard library only.
package node

import (
	"math"
	"os"
	"strconv"
	"strings"
)

// result_copy words (ADR-048 A6).
const (
	ResultCopyAlways    = "always"
	ResultCopyOnRequest = "on_request"
)

// ctxBuckets are the context sizes a job is rounded up to (ADR-048 D32), smallest first.
var ctxBuckets = [...]int{2048, 4096, 8192, 16384, 32768, 65536, 131072}

// ollamaParallelMax bounds OLLAMA_NUM_PARALLEL when it sets max_concurrent_jobs (CWE-20, CWE-770).
const ollamaParallelMax = 64

// kvFieldMax bounds each model_info factor used for kv_bytes_per_token (layers, heads, width), so a hostile backend
// cannot make the product overflow (CWE-190): 4096 x 1024 x 65536 x 4 stays far below int64.
const kvFieldMax = 65536

// validateRuntimeHints checks result_copy and applies concurrency_from_ollama.
//
// result_copy: "" means "always" (configs written before it existed); any other word than the two is refused (fail
// closed, CWE-20). concurrency_from_ollama: OLLAMA_NUM_PARALLEL must be a whole number 1..64 to be used; an unset
// variable keeps max_concurrent_jobs, and a malformed one is refused so the operator sees the mistake (CWE-20).
func validateRuntimeHints(c *Config) error {
	switch c.ResultCopy {
	case "":
		c.ResultCopy = ResultCopyAlways
	case ResultCopyAlways, ResultCopyOnRequest:
	default:
		return cfgErr("result_copy must be %q or %q", ResultCopyAlways, ResultCopyOnRequest)
	}
	if c.ConcurrencyFromOllama {
		if raw := strings.TrimSpace(os.Getenv("OLLAMA_NUM_PARALLEL")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > ollamaParallelMax {
				return cfgErr("OLLAMA_NUM_PARALLEL must be a whole number from 1 to %d for concurrency_from_ollama", ollamaParallelMax)
			}
			c.MaxConcurrentJobs = v
		}
	}
	return nil
}

// wantsResultCopy reports whether a completed event should carry result_gzip_b64: always, or (on_request) only when
// the gateway's signed command set result_copy to the boolean true.
func wantsResultCopy(mode string, body map[string]any) bool {
	if mode != ResultCopyOnRequest {
		return true
	}
	v, _ := body["result_copy"].(bool)
	return v
}

// bucketUp is the smallest bucket at or above req; requests above the largest bucket keep their own value (the
// policy has already bounded them by max_context_tokens).
func bucketUp(req int) int {
	for _, b := range ctxBuckets {
		if b >= req {
			return b
		}
	}
	return req
}

// pickCtx chooses the context for a job: req is the request's context_tokens (0 = not set), loaded the context the
// model is loaded with now (0 = unknown or not loaded), max the operator's max_context_tokens. It returns 0 to leave
// num_ctx unset.
//
//   - A loaded runner whose context is at least the request (and within max) is reused as it is: no reload.
//   - Otherwise the request is rounded up to its bucket, capped by max, and never below the request.
//
// SECURITY: the result never exceeds max unless the request itself already did, which the policy refuses earlier
// (context_too_large), so rounding cannot be used to lift the operator's memory cap (CWE-770).
func pickCtx(req, loaded, max int) int {
	if loaded > 0 && loaded >= req && loaded <= max {
		return loaded
	}
	if req <= 0 {
		return 0
	}
	b := bucketUp(req)
	if b > max {
		b = max
	}
	if b < req {
		b = req
	}
	return b
}

// applyCtxBucket sets body.options.context_tokens per pickCtx for model. The loaded context is read from the
// backend's cached /api/ps answer; when that fails the request is only rounded up.
func applyCtxBucket(body map[string]any, model string, ol *Ollama, max int) {
	opt, _ := body["options"].(map[string]any)
	req := 0
	if opt != nil {
		if f := num(opt, "context_tokens"); f >= 1 && f == math.Trunc(f) && f <= 1<<20 {
			req = int(f)
		}
	}
	loaded := 0
	if ol != nil {
		if ps, err := ol.Ps(); err == nil {
			for _, r := range ps {
				if r.Name == model {
					loaded = r.CtxTokens
					break
				}
			}
		}
	}
	n := pickCtx(req, loaded, max)
	if n <= 0 {
		return
	}
	if opt == nil {
		opt = map[string]any{}
		body["options"] = opt
	}
	opt["context_tokens"] = float64(n)
}

// psCtxTokens reads /api/ps context_length: a whole number 1..1<<20, else 0 (CWE-20).
func psCtxTokens(m map[string]any) int {
	f := num(m, "context_length")
	if f < 1 || f > 1<<20 || f != math.Trunc(f) {
		return 0
	}
	return int(f)
}

// kvBytesPerToken is the f16 KV-cache bytes one token of context takes for the model described by a reduced
// model_info record (reduceModelInfo): 2 x block_count x head_count_kv x (embedding_length / head_count) x 2.
// head_count_kv defaults to head_count (no grouped-query attention). 0 when a factor is missing or out of range.
// The figure assumes an f16 cache; a backend run with a quantised KV cache (OLLAMA_KV_CACHE_TYPE) uses less, so the
// gateway's use of it stays on the safe side.
func kvBytesPerToken(rec map[string]any) int64 {
	info, _ := rec["model_info"].(map[string]any)
	arch, _ := info["general.architecture"].(string)
	if arch == "" {
		return 0
	}
	field := func(k string) int64 {
		f, ok := info[arch+"."+k].(float64)
		if !ok || f < 1 || f > kvFieldMax || f != math.Trunc(f) {
			return 0
		}
		return int64(f)
	}
	layers, heads, width := field("block_count"), field("attention.head_count"), field("embedding_length")
	kvHeads := field("attention.head_count_kv")
	if kvHeads == 0 {
		kvHeads = heads
	}
	if layers == 0 || heads == 0 || width == 0 || kvHeads == 0 || width%heads != 0 || kvHeads > heads {
		return 0
	}
	return 2 * layers * kvHeads * (width / heads) * 2
}

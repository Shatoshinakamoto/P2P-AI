package gateway

// options.go -- validation and bounds for the generation options a client may send.
//
// Purpose: every inference API (OpenAI chat, legacy completions, Ollama chat and generate) ends
// in one canonical Options map that is forwarded to a contributor's node and on to Ollama.
// Before this file, only a few keys were type-checked and nothing capped the output length, so
// one request could keep a peer's GPU busy until the job timeout (num_predict -1 means "no
// limit" in Ollama, and 1e15 passed the OpenAI parser).
//
// How it works:
//   - checkOptions validates the allow-listed keys (type and range) and refuses anything invalid
//     with 400. Keys outside the allow-list never reach it: the parsers copy only these keys.
//   - capOutput, called by infer, sets num_predict to GATEWAY_MAX_OUTPUT_TOKENS when the client
//     sent none or asked for "no limit" (-1, -2), and lowers a larger value to that cap. The
//     client then sees finish_reason "length" (done_reason "length"), as for any limit.
//
// Inputs / trust boundaries: client JSON (untrusted). The cap is operator configuration.
//
// Security controls:
//   - CWE-20: allow-list of keys, strict types and ranges, null treated as absent.
//   - CWE-770 / NIST SC-5 / OWASP API4: output length always bounded by the operator's cap;
//     context size (num_ctx) and stop lists bounded, so a request cannot ask a node for an
//     unbounded allocation.
//
// Dependencies: Go standard library only.

import (
	"math"
	"strconv"
)

const (
	// maxNumCtx bounds num_ctx (the context window a node allocates): 128k tokens, the largest
	// window of the models this network targets.
	maxNumCtx = 131072
	// maxStops / maxStopBytes bound stop sequences for the Ollama APIs; the OpenAI APIs keep
	// OpenAI's own limit of 4 (checked in their parsers).
	maxStops     = 16
	maxStopBytes = 200
	// maxSeed keeps seeds inside the range a JSON number holds exactly (2^53).
	maxSeed = 1 << 53
)

// optionKeys are the generation options forwarded to nodes; every other key is dropped.
var optionKeys = []string{"temperature", "num_predict", "top_p", "top_k", "seed", "stop", "num_ctx"}

// isInt reports whether v is a JSON number holding an integer.
func isInt(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok && !math.IsInf(f, 0) && f == math.Trunc(f)
}

// numIn reports whether v is a finite JSON number in [lo, hi].
func numIn(v any, lo, hi float64) bool {
	f, ok := v.(float64)
	return ok && !math.IsNaN(f) && f >= lo && f <= hi
}

// checkOptions validates the canonical generation options in place and returns an error
// message for a 400, or "". A null value is treated as absent and removed.
//
// Allowed: temperature 0..2, top_p 0..1, top_k integer 0..1000, seed integer |seed| <= 2^53,
// num_ctx integer 1..131072, num_predict integer >= 1 or -1/-2 (Ollama's "no limit", capped
// later), stop a string or up to 16 strings of at most 200 bytes.
//
// Security: CWE-20 type and range allow-list; CWE-770 bounded sizes (see the file header).
func checkOptions(o Map) string {
	for k, v := range o {
		if v == nil {
			delete(o, k)
			continue
		}
		switch k {
		case "temperature":
			if !numIn(v, 0, 2) {
				return "temperature must be a number from 0 to 2"
			}
		case "top_p":
			if !numIn(v, 0, 1) {
				return "top_p must be a number from 0 to 1"
			}
		case "top_k":
			if f, ok := isInt(v); !ok || f < 0 || f > 1000 {
				return "top_k must be an integer from 0 to 1000"
			}
		case "seed":
			if f, ok := isInt(v); !ok || math.Abs(f) > maxSeed {
				return "seed must be an integer"
			}
		case "num_ctx":
			if f, ok := isInt(v); !ok || f < 1 || f > maxNumCtx {
				return "num_ctx must be an integer from 1 to " + strconv.Itoa(maxNumCtx)
			}
		case "num_predict":
			if f, ok := isInt(v); !ok || (f < 1 && f != -1 && f != -2) {
				return "max_tokens / num_predict must be a positive integer"
			}
		case "stop":
			switch s := v.(type) {
			case string:
				if len(s) > maxStopBytes {
					return "invalid stop"
				}
				o[k] = []string{s}
			case []string:
				// set by a parser that already checked it
			case []any:
				l, ok := strList(s, maxStops)
				if !ok {
					return "invalid stop"
				}
				for _, x := range l {
					if len(x) > maxStopBytes {
						return "invalid stop"
					}
				}
				o[k] = l
			default:
				return "invalid stop"
			}
		default:
			// SECURITY: deny by default; the parsers only copy optionKeys, so this is a backstop.
			delete(o, k)
		}
	}
	return ""
}

// capOutput sets o["num_predict"] to max when it is absent or "no limit" (-1, -2), and lowers a
// larger value to max (CWE-770). max comes from GATEWAY_MAX_OUTPUT_TOKENS (validated >= 1).
func capOutput(o Map, max int) {
	if max < 1 {
		max = 4096 // a Config built without DefaultConfig: still bounded (fail closed)
	}
	f, ok := o["num_predict"].(float64)
	if !ok || f < 1 || f > float64(max) {
		o["num_predict"] = float64(max)
	}
}

// Output-token cap (NODE-SPEC section 7; conformance vectors "max_tokens").
//
// Purpose: bound how many tokens one run_inference job may generate on this node. Without it a gateway (or the
// client behind it) could send max_tokens -1, 0 or a huge number, or nothing at all, and Ollama's own default is to
// generate until the model stops, so one job could hold the GPU for as long as it likes.
//
// Inputs / trust boundaries: the "options" object of a run_inference body (signed by the gateway but chosen by its
// client, so untrusted for resource use) and config max_output_tokens (operator, validated at start).
// Outputs: the num_predict value the node sends to Ollama, or ErrOptions (reported as invalid_argument).
//
// Security controls: deny-by-default typing (only whole JSON numbers >= 1; strings, booleans, fractions refused,
// CWE-1287); the node's own limit always wins (CWE-770, NIST SP 800-53 SC-6); the executor also stops reading the
// stream at the cap in case the backend ignores num_predict.
//
// Dependencies: standard library only.
package node

import (
	"errors"
	"fmt"
	"math"
)

// MaxOutputTokensCap is the highest accepted max_output_tokens: far above any model's context, low enough to stop
// typos.
const MaxOutputTokensCap = 1048576

// ErrOptions marks an invalid "options" object in a run_inference body; its message is safe to return.
var ErrOptions = errors.New("invalid options")

// OutputTokenLimit returns the number of tokens a job may generate.
//
// options is the decoded "options" value of the run_inference body (nil when absent); limit is config
// max_output_tokens (1..MaxOutputTokensCap). It returns limit when options.max_tokens is absent or null, otherwise
// min(max_tokens, limit). It returns an error wrapping ErrOptions when options is not an object or max_tokens is
// not a whole number >= 1.
//
// Security: encoding/json decodes every JSON number to float64, so an integral float such as 5.0 is the same value
// as 5; NaN/Inf cannot come from JSON but are refused anyway. Values above limit are clamped, never trusted.
func OutputTokenLimit(options any, limit int) (int, error) {
	if options == nil {
		return limit, nil
	}
	m, ok := options.(map[string]any)
	if !ok {
		return 0, fmt.Errorf("%w: options must be an object", ErrOptions)
	}
	v, present := m["max_tokens"]
	if !present || v == nil {
		return limit, nil
	}
	f, ok := v.(float64)
	// SECURITY: strict whole-number check; no coercion of strings or booleans (CWE-1287).
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return 0, fmt.Errorf("%w: options.max_tokens must be a whole number", ErrOptions)
	}
	if f < 1 {
		return 0, fmt.Errorf("%w: options.max_tokens must be at least 1", ErrOptions)
	}
	// Compare as float before converting so 1e30 cannot overflow int.
	if f >= float64(limit) {
		return limit, nil
	}
	return int(f), nil
}

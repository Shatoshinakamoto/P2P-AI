package gateway

// tool_score_gate.go — tool-capability plan item 12 (docs/features/tool-capability-plan.md): the tool-call scorecard
// as an admission gate. A model whose measured scorecard result is below the operator's minimum is not given write or
// exec tools in an agent run, unless the operator lists it as an override. Item 9's "score stored with each model" is
// the same file. Opt-in: off unless GATEWAY_TOOL_SCORE_MIN > 0.
//
// How:
//   - The operator measures models with scripts/toolcall_scorecard.py (it saves each result into the scores file with
//     --save-score FILE) and points GATEWAY_TOOL_SCORES_FILE at that file:
//       {"version": 1, "models": {"qwen2.5-coder:7b": 82.5, "llama3.2:1b": 31.0}}
//   - At run start (startRunFromBody, shared by POST /v1/agents/runs and inline chat tool use) every requested tool
//     that writes the workspace or runs caller-chosen code (Write, or Exec but not ExecFixed) needs the run's model to
//     have a score >= GATEWAY_TOOL_SCORE_MIN, or to be named in GATEWAY_TOOL_SCORE_ALLOW. Read-only tool sets are
//     never gated. A model with no score counts as below the minimum (fail closed).
//
// Inputs / trust boundaries: the scores file is operator input (trusted content, but checked: owner-writable only,
// regular file, size cap, strict JSON, model names by the gateway's model-name rule, scores 0-100). The run's model
// and tool names are client input, already validated by startRunFromBody before this check.
//
// Security controls:
//   - Least functionality for weak models (NIST AC-6, CM-7; OWASP LLM06 excessive agency): a model that fails the tool
//     scorecard is more likely to issue a wrong write or command, so it gets read-only tools only.
//   - Fail closed: an unreadable, oversized, group/other-writable or malformed file stops start-up (CWE-636, CWE-732,
//     CWE-20, unknown keys refused); an unscored model is treated as below the minimum.
//   - The refusal names the rule and the setting only, never the score table or the file path (CWE-209).
//   - The gate only removes tools a run may get; it never grants a tool the key, role or exec policy would refuse
//     (those checks ran before it in parseRunTools).
// Dependencies: standard library only.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
)

const (
	maxToolScoresFileBytes = 1 << 20 // 1 MiB: thousands of model entries
	maxToolScoreModels     = 4096
	maxToolScoreAllow      = 64
)

// ToolScoreGate is the parsed GATEWAY_TOOL_SCORE_* configuration. The zero value is "off".
type ToolScoreGate struct {
	Min      float64            // GATEWAY_TOOL_SCORE_MIN (0-100, 0 = off)
	File     string             // GATEWAY_TOOL_SCORES_FILE
	Allow    map[string]bool    // GATEWAY_TOOL_SCORE_ALLOW: models that keep write/exec tools whatever their score
	Scores   map[string]float64 // loaded from File by validToolScoreGate
	rawAllow string
}

// toolScoreGateFromEnv reads the settings. g and num are ConfigFromEnv's GATEWAY_ getters.
func toolScoreGateFromEnv(c *Config, g func(key, def string) string, num func(key string, def float64) float64) {
	t := &c.ToolScore
	t.Min = num("TOOL_SCORE_MIN", 0)
	t.File = strings.TrimSpace(g("TOOL_SCORES_FILE", ""))
	t.rawAllow = strings.TrimSpace(g("TOOL_SCORE_ALLOW", ""))
}

// validToolScoreGate checks the settings and loads the scores file. Anything wrong stops start-up (fail closed).
func validToolScoreGate(c *Config) error {
	t := &c.ToolScore
	if math.IsNaN(t.Min) || t.Min < 0 || t.Min > 100 {
		return errors.New("GATEWAY_TOOL_SCORE_MIN must be 0-100 (0 = off)")
	}
	t.Allow = map[string]bool{}
	if t.rawAllow != "" {
		parts := strings.Split(t.rawAllow, ",")
		if len(parts) > maxToolScoreAllow {
			return fmt.Errorf("GATEWAY_TOOL_SCORE_ALLOW lists more than %d models", maxToolScoreAllow)
		}
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if !modelNameRe.MatchString(p) { // SECURITY: names by the gateway's model-name rule (CWE-20)
				return errors.New("GATEWAY_TOOL_SCORE_ALLOW must be a comma-separated list of model names")
			}
			t.Allow[p] = true
		}
	}
	if t.Min == 0 {
		return nil // off: the file is not read, so a stale path cannot stop a gateway that does not use it
	}
	if t.File == "" {
		return errors.New("GATEWAY_TOOL_SCORE_MIN needs GATEWAY_TOOL_SCORES_FILE")
	}
	scores, err := loadToolScores(t.File)
	if err != nil {
		return fmt.Errorf("GATEWAY_TOOL_SCORES_FILE: %v", err)
	}
	t.Scores = scores
	return nil
}

// loadToolScores reads and validates a scores file.
func loadToolScores(path string) (map[string]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open the file")
	}
	defer f.Close()
	// SECURITY: checked on the open handle (CWE-367); a gate others can rewrite is no gate (CWE-732).
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("must not be writable by group or others (chmod 644 or 600)")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxToolScoresFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxToolScoresFileBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxToolScoresFileBytes)
	}
	return parseToolScores(b)
}

// parseToolScores validates the document: {"version": 1, "models": {NAME: SCORE}} and nothing else.
func parseToolScores(b []byte) (map[string]float64, error) {
	var d struct {
		Version int                `json:"version"`
		Models  map[string]float64 `json:"models"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // SECURITY: a misspelt key must not silently drop the gate (CWE-20)
	if err := dec.Decode(&d); err != nil {
		return nil, errors.New("not a valid scores document")
	}
	if dec.More() {
		return nil, errors.New("trailing data")
	}
	if d.Version != 1 {
		return nil, errors.New("version must be 1")
	}
	if len(d.Models) > maxToolScoreModels {
		return nil, fmt.Errorf("more than %d models", maxToolScoreModels)
	}
	for name, s := range d.Models {
		if !modelNameRe.MatchString(name) {
			return nil, errors.New("a model name is not valid")
		}
		if math.IsNaN(s) || s < 0 || s > 100 {
			return nil, errors.New("scores must be 0-100")
		}
	}
	if d.Models == nil {
		d.Models = map[string]float64{}
	}
	return d.Models, nil
}

// gatedTool reports whether a tool needs the minimum score: it changes the workspace or runs caller-chosen code.
// ExecFixed tools (git status/diff/log) run one fixed read-only program and are not gated.
func gatedTool(t workspaceTool) bool {
	return t.Write || (t.Exec && !t.ExecFixed)
}

// check refuses a run whose model is below the minimum when it asks for a gated tool. nil = allowed.
func (t *ToolScoreGate) check(model string, tools []workspaceTool) *apiErr {
	if t == nil || t.Min <= 0 || t.Allow[model] {
		return nil
	}
	gated := false
	for _, x := range tools {
		if gatedTool(x) {
			gated = true
			break
		}
	}
	if !gated {
		return nil
	}
	// SECURITY: an unscored model is below the minimum (fail closed, CWE-636).
	if s, ok := t.Scores[model]; ok && s >= t.Min {
		return nil
	}
	// SECURITY: the answer names the rule, not the score table or the file (CWE-209).
	return newErr(403, "this model is below the gateway's tool-call score minimum for write and exec tools "+
		"(GATEWAY_TOOL_SCORE_MIN); use read-only tools or a model with a higher score", "model_below_tool_score")
}

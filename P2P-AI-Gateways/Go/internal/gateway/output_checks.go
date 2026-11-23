package gateway

// output_checks.go -- known-answer (canary) and duplicate checks of public nodes' output (rank 9b of the roadmap;
// design in docs/public-network.md section 3, feature page docs/features/node-output-checks.md).
//
// Purpose: reputation (reputation.go) sees whether a public node answers at all. These checks look at WHAT it
// answers, so a node that returns wrong or made-up text loses its record and is quarantined:
//
//	canary     after a request a public node completed, with chance 1 in GATEWAY_CANARY_EVERY, the gateway sends the
//	           same node a short prompt from the operator's pool (GATEWAY_CANARY_FILE) with a known answer,
//	           temperature 0. An answer without any expected text is a strike (canary_mismatch, weight 20).
//	duplicate  for a share GATEWAY_DUPLICATE_SHARE of non-streamed temperature-0 requests a public node answered,
//	           the gateway runs the same request on a trusted or private node and compares the two answers' words.
//	           Below GATEWAY_DUPLICATE_MIN_SIMILARITY it is a strike (duplicate_mismatch, weight 10). The user gets
//	           only the original answer.
//
// Both need GATEWAY_REPUTATION=on (config check). They run in the background, at most checkConcurrency at a time
// (a check that would exceed it is skipped), each within checkTimeout, and never on a check's own answer.
//
// Inputs / trust boundaries: the node's answer is untrusted text and is only compared, never logged or shown. The
// canary pool is operator-controlled local state, read once at start. The user's request (duplicates) goes only to
// a node at a HIGHER level than the one that already served it, so no prompt reaches a party it was not already
// allowed to reach (design 3.2).
//
// Security controls:
//   - NIST SI-7, SI-10: wrong output costs a public node its record; repeated mismatches quarantine it.
//   - CWE-200: duplicates go only to trusted or private nodes (Candidates with TrustTrusted); requests with files,
//     a workspace, tools or a response format are not duplicated (their context is not portable).
//   - CWE-330: which request is checked and which canary is sent are chosen with crypto/rand, so a node cannot tell
//     a check from ordinary work by its timing or order.
//   - CWE-400 / CWE-770: bounded concurrency and time; the pool file is size-capped and its entries bounded; the
//     word comparison reads at most maxCheckWords words of each answer.
//   - CWE-532: log lines name the node and a fixed reason, never a prompt or an answer.
//   - Canary and duplicate traffic is not billed to any key (a gateway-internal job with no owner).
//
// Limits (design 3.4): no proof of correct inference; a careful node that answers checks correctly and misbehaves
// rarely is not caught every time. Language-model output differs across hardware, so a mismatch is a strike, not
// proof.
//
// Dependencies: Go standard library only.

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

const (
	checkConcurrency   = 2
	checkTimeout       = 60 * time.Second
	maxCanaries        = 1000
	maxCanaryFileBytes = 1 << 20
	maxCanaryPrompt    = 2000
	maxCanaryExpect    = 8
	maxCanaryExpectLen = 200
	maxCheckWords      = 5000
	canaryWeight       = 20.0
	duplicateWeight    = 10.0
)

// noChecksKey marks a context whose answers are themselves checks: they are never checked again.
type noChecksKey struct{}

// canary is one known-answer prompt from the pool.
type canary struct {
	Prompt string   `json:"prompt"`
	Expect []string `json:"expect"` // the answer must contain one of these (case and spacing ignored)
	Models []string `json:"models"` // only for these models; empty = any
}

// outputChecks holds the pool, the knobs and the counters.
type outputChecks struct {
	pool          []canary
	every         int     // canary chance 1 in every; 0 = no canaries
	dupShare      float64 // share of eligible requests duplicated; 0 = none
	minSimilarity float64
	slots         chan struct{}
	// Counters for /metrics.
	canariesSent, canaryMismatches, duplicatesSent, duplicateMismatches atomic.Int64
}

// loadCanaries reads and checks GATEWAY_CANARY_FILE. Any problem is an error, so start-up stops (CWE-636).
func loadCanaries(path string) ([]canary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open the canary file: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxCanaryFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read the canary file: %w", err)
	}
	if len(b) > maxCanaryFileBytes {
		return nil, errors.New("the canary file is larger than 1 MiB")
	}
	var doc struct {
		Version  int      `json:"version"`
		Canaries []canary `json:"canaries"`
	}
	if err := json.Unmarshal(b, &doc); err != nil || doc.Version != 1 {
		return nil, errors.New("the canary file is not a valid version 1 pool")
	}
	if len(doc.Canaries) == 0 || len(doc.Canaries) > maxCanaries {
		return nil, fmt.Errorf("the canary file must hold 1 to %d canaries", maxCanaries)
	}
	for i, c := range doc.Canaries {
		// SECURITY: bounded, non-empty entries; model names on the usual allow-list (CWE-20).
		ok := strings.TrimSpace(c.Prompt) != "" && len(c.Prompt) <= maxCanaryPrompt && len(c.Expect) >= 1 && len(c.Expect) <= maxCanaryExpect
		for _, e := range c.Expect {
			ok = ok && strings.TrimSpace(e) != "" && len(e) <= maxCanaryExpectLen
		}
		for _, m := range c.Models {
			ok = ok && explainModelRe.MatchString(m)
		}
		if !ok || len(c.Models) > 16 {
			return nil, fmt.Errorf("canary %d is invalid (prompt 1..%d bytes, 1..%d expected texts of 1..%d bytes, up to 16 model names)",
				i+1, maxCanaryPrompt, maxCanaryExpect, maxCanaryExpectLen)
		}
	}
	return doc.Canaries, nil
}

// randFloat is a uniform number in [0, 1) from crypto/rand (CWE-330).
func randFloat() float64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 1 // no randomness: no check (never more checks than configured)
	}
	return float64(binary.BigEndian.Uint64(b[:])>>11) / (1 << 53)
}

// normText lowercases s and collapses whitespace, for the canary comparison.
func normText(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// canaryPasses reports whether answer contains one of c's expected texts (case and spacing ignored).
func canaryPasses(c canary, answer string) bool {
	a := normText(answer)
	for _, e := range c.Expect {
		if strings.Contains(a, normText(e)) {
			return true
		}
	}
	return false
}

// words is the set of lowercase letter-or-digit words in s, at most maxCheckWords read.
func words(s string) map[string]bool {
	out := map[string]bool{}
	n := 0
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if n++; n > maxCheckWords {
			break
		}
		out[w] = true
	}
	return out
}

// similarity is the Jaccard index of the two answers' word sets, 1 when both are empty.
func similarity(a, b string) float64 {
	wa, wb := words(a), words(b)
	if len(wa) == 0 && len(wb) == 0 {
		return 1
	}
	inter := 0
	for w := range wa {
		if wb[w] {
			inter++
		}
	}
	return float64(inter) / float64(len(wa)+len(wb)-inter)
}

// pickCanary chooses a canary for model, or false when none fits.
func (oc *outputChecks) pickCanary(model string) (canary, bool) {
	var fit []int
	for i, c := range oc.pool {
		if len(c.Models) == 0 {
			fit = append(fit, i)
			continue
		}
		for _, m := range c.Models {
			if modelKey(m) == modelKey(model) {
				fit = append(fit, i)
				break
			}
		}
	}
	if len(fit) == 0 {
		return canary{}, false
	}
	return oc.pool[fit[int(randFloat()*float64(len(fit)))%len(fit)]], true
}

// answerText is the text of a node's non-streamed answer.
func answerText(res Map) string {
	if msg, ok := res["message"].(Map); ok {
		return contentOf(msg)
	}
	s, _ := res["response"].(string)
	return s
}

// afterPublicAnswer is called when node n completed a request (body; res is the whole answer for a non-streamed
// request, nil for a stream). It may start a canary or a duplicate check in the background.
func (g *Gateway) afterPublicAnswer(ctx context.Context, n *Node, body Map, res Map) {
	oc := g.checks
	if oc == nil || ctx.Value(noChecksKey{}) != nil || !g.Reg.repCfg.On || n.Trust() != TrustPublic {
		return
	}
	model, _ := body["model"].(string)
	if oc.every > 0 && len(oc.pool) > 0 && randFloat() < 1/float64(oc.every) {
		if c, ok := oc.pickCanary(model); ok {
			g.runOutputCheck(func(ctx context.Context) { g.canaryCheck(ctx, n, model, c) })
		}
	}
	if oc.dupShare > 0 && res != nil && duplicable(body) && randFloat() < oc.dupShare {
		orig := answerText(res)
		g.runOutputCheck(func(ctx context.Context) { g.duplicateCheck(ctx, n, body, orig) })
	}
}

// duplicable reports whether a request can be re-run elsewhere and compared: temperature 0 set by the client, and
// no files, workspace, tools or response format (CWE-200: their context stays where it was sent).
func duplicable(body Map) bool {
	opts, _ := body["options"].(Map)
	t, ok := opts["temperature"].(float64)
	if !ok || t != 0 {
		return false
	}
	for _, k := range []string{"files", "workspace_id", "tools", "format"} {
		if _, has := body[k]; has {
			return false
		}
	}
	return true
}

// runOutputCheck runs f in the background with a slot and a timeout; when every slot is busy the check is skipped.
func (g *Gateway) runOutputCheck(f func(ctx context.Context)) {
	select {
	case g.checks.slots <- struct{}{}:
	default:
		return // SECURITY: bounded concurrency (CWE-770); a skipped check is only a check less
	}
	go func() {
		defer func() { <-g.checks.slots }()
		ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), noChecksKey{}, true), checkTimeout)
		defer cancel()
		f(ctx)
	}()
}

// checkJob is a gateway-internal job: no owner, so nothing is billed to a key.
func checkJob(model string) *job {
	return &job{ID: "check-" + randHex(6), Model: model, State: "running", Started: time.Now(), Trust: TrustPublic.String()}
}

// canaryCheck sends canary c to node n and strikes it when the answer has none of the expected texts. A node that
// does not answer at all has already been counted as a fault by the normal call path.
func (g *Gateway) canaryCheck(ctx context.Context, n *Node, model string, c canary) {
	oc := g.checks
	oc.canariesSent.Add(1)
	body := Map{"model": model, "messages": []Map{{"role": "user", "content": c.Prompt}}, "stream": false,
		"options": Map{"temperature": 0.0, "seed": 1.0, "num_predict": 64.0}}
	res, e := g.callNonStream(ctx, []*Node{n}, body, checkJob(model), nil)
	if e != nil {
		return
	}
	if !canaryPasses(c, answerText(res)) {
		oc.canaryMismatches.Add(1)
		// NIST AU-2: a failed check is a security-relevant event; the line names no prompt or answer (CWE-532).
		log.Printf("gateway: node %s failed a known-answer check (model %s)", n.Name, model)
		g.Reg.Strike(n.Name, canaryWeight, "canary_mismatch", false)
	}
}

// duplicateCheck re-runs body on one trusted or private node and strikes n when the two answers differ too much.
func (g *Gateway) duplicateCheck(ctx context.Context, n *Node, body Map, orig string) {
	oc := g.checks
	model, _ := body["model"].(string)
	// SECURITY: only nodes at a higher level than public (CWE-200, design 3.2).
	cands := g.Reg.Candidates(model, ModelVRAMGB(model, g.Cfg.ModelVRAMGB), TrustTrusted)
	if len(cands) == 0 {
		return
	}
	dup := make(Map, len(body))
	for k, v := range body {
		dup[k] = v
	}
	opts := Map{}
	if o, ok := body["options"].(Map); ok {
		for k, v := range o {
			opts[k] = v
		}
	}
	opts["temperature"] = 0.0
	if _, has := opts["seed"]; !has {
		opts["seed"] = 1.0
	}
	dup["options"], dup["stream"] = opts, false
	oc.duplicatesSent.Add(1)
	res, e := g.callNonStream(ctx, cands[:1], dup, checkJob(model), nil)
	if e != nil {
		return // no reference answer: no verdict
	}
	if s := similarity(orig, answerText(res)); s < oc.minSimilarity {
		oc.duplicateMismatches.Add(1)
		log.Printf("gateway: node %s failed a duplicate check (model %s, similarity %.2f)", n.Name, model, s)
		g.Reg.Strike(n.Name, duplicateWeight, "duplicate_mismatch", false)
	}
}

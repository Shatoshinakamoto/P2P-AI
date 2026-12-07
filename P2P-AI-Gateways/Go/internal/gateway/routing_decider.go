package gateway

// routing_decider.go — ADR-039 M10 (plan section 5b.2, choice O8): smart routing with a local typed-decision model.
//
// Purpose: for "combo:auto" with picker mode "decision", the gateway asks a small Jev-style decision model running on
// the owner's own computer "which combo fits this request?", with one option letter per combo (A, B, ...). Jev-style
// models answer in one forward pass with a probability per option, so the gateway reads the probabilities of the option
// letters at the answer position and never uses generated text. Under the confidence line (default 0.9), when the model
// is not installed, slow, or answers anything else, the picker's plain rules decide (routing_combos.go pickByRules).
//
// Model (choice O8, answered 2026-12-01): pjev-2b by default after a licence check. Checked 2026-12-07: the model card
// of Kailune-AI/pjev-2b on Hugging Face states "Model weights: Apache-2.0, matching the openbmb/MiniCPM5-2B base", so
// the licence allows use. Optional size variants are listed in the setup's decider.models in preference order and are
// used only when the owner installed them; the first one installed answers, and removing one (deleting it from the
// local Ollama) makes the gateway fall back to the next, then to rules. This file never downloads a model.
//
// Protocol: the decider URL is a local Ollama-compatible server. Installed models come from GET /api/tags (cached 60 s);
// a decision is POST /api/chat with stream false, logprobs true, top_logprobs 20, temperature 0 and num_predict 1. The
// prompt is the SemIf-style JSON the pjev paper uses (evidence, criterion, options with letters and descriptions) and a
// system line asking for one uppercase letter. The answer's first-token top_logprobs give the letter probabilities;
// they are normalised over the letters in play, as the paper reads them, and refused when the letters together hold
// less than half of the probability mass (the model was not answering the question).
//
// Inputs / trust boundaries: the client's request (untrusted) goes, truncated, to a model on the owner's computer; the
// model's answer is untrusted output. Outputs: a combo choice with its confidence, or a reason it was not used.
// Security controls:
//   - CWE-200 / CWE-918: the URL is loopback-only (validated in routing_setup.go), the HTTP client ignores proxy
//     settings and follows no redirects, so prompts never leave the computer;
//   - CWE-20 / ASVS V5 / OWASP LLM01: only option-letter probabilities are read; unknown letters, missing logprobs,
//     low mass or low confidence fall back to the rules; generated text is never used or echoed;
//   - CWE-400 / CWE-770: evidence capped at 4000 characters, at most 26 options, answers read up to 1 MiB, a
//     per-decision timeout (decider.timeout_ms), the tag cache refreshed at most once a minute;
//   - CWE-532: no prompt text is logged; the status shows model names, installed flags and fixed error texts.
// Dependencies: Go standard library only.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	deciderEvidenceMax = 4000
	deciderMaxOptions  = 26
	deciderMaxBody     = 1 << 20
	deciderTagsTTL     = 60 * time.Second
	deciderMinMass     = 0.5
	deciderSystem      = "You are a routing decision model. Answer with the uppercase letter of exactly one option."
	deciderCriterion   = "Which route fits this request best?"
)

// deciderClient talks to the local decision model server.
type deciderClient struct {
	cfg RoutingDecider
	hc  *http.Client

	mu      sync.Mutex
	tagsAt  time.Time
	tags    map[string]bool
	lastErr string
}

// newDeciderClient builds a client for cfg (already validated).
func newDeciderClient(cfg RoutingDecider) *deciderClient {
	tr := &http.Transport{
		Proxy:                 nil, // SECURITY: never send a local prompt through a proxy (CWE-200)
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: time.Duration(cfg.TimeoutMS) * time.Millisecond,
	}
	return &deciderClient{cfg: cfg, hc: &http.Client{
		Transport: tr,
		Timeout:   time.Duration(cfg.TimeoutMS) * time.Millisecond,
		// SECURITY: no redirects, so a local server cannot bounce the prompt elsewhere (CWE-601, CWE-918).
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (d *deciderClient) base() string { return strings.TrimRight(d.cfg.URL, "/") }

func (d *deciderClient) setErr(s string) {
	d.mu.Lock()
	d.lastErr = s
	d.mu.Unlock()
}

// installedSet returns the models the server has, refreshing at most once per deciderTagsTTL.
func (d *deciderClient) installedSet(ctx context.Context) (map[string]bool, error) {
	d.mu.Lock()
	if d.tags != nil && time.Since(d.tagsAt) < deciderTagsTTL {
		t := d.tags
		d.mu.Unlock()
		return t, nil
	}
	d.mu.Unlock()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, d.base()+"/api/tags", nil)
	res, err := d.hc.Do(req)
	if err != nil {
		return nil, errors.New("decision model server not reachable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("decision model server refused the model list")
	}
	var body struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, deciderMaxBody)).Decode(&body); err != nil {
		return nil, errors.New("decision model server sent an unreadable model list")
	}
	set := map[string]bool{}
	for _, m := range body.Models {
		for _, n := range []string{m.Name, m.Model} {
			if n != "" && len(set) < 4096 {
				set[n] = true
				set[strings.TrimSuffix(n, ":latest")] = true
			}
		}
	}
	d.mu.Lock()
	d.tags, d.tagsAt = set, time.Now()
	d.mu.Unlock()
	return set, nil
}

// activeModel returns the first configured model the server has installed.
func (d *deciderClient) activeModel(ctx context.Context) (string, error) {
	set, err := d.installedSet(ctx)
	if err != nil {
		return "", err
	}
	for _, m := range d.cfg.Models {
		if set[m] || set[strings.TrimSuffix(m, ":latest")] {
			return m, nil
		}
	}
	return "", errors.New("no configured decision model is installed")
}

// status is the admin view: which models are installed, which one is active, the confidence line, the last error.
func (d *deciderClient) status(ctx context.Context) Map {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(d.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	set, err := d.installedSet(ctx)
	models := []Map{}
	active := ""
	for _, m := range d.cfg.Models {
		inst := err == nil && (set[m] || set[strings.TrimSuffix(m, ":latest")])
		if inst && active == "" {
			active = m
		}
		models = append(models, Map{"name": m, "installed": inst})
	}
	out := Map{"url": d.cfg.URL, "models": models, "active": active, "confidence": d.cfg.Confidence}
	if err != nil {
		out["reachable"] = false
		out["error"] = err.Error()
	} else {
		out["reachable"] = true
	}
	d.mu.Lock()
	if d.lastErr != "" {
		out["last_error"] = d.lastErr
	}
	d.mu.Unlock()
	return out
}

// deciderAnswer is one decision.
type deciderAnswer struct {
	ok         bool
	ref        comboRef
	model      string
	letter     string
	confidence float64
	why        string
}

// view is the answer for the dry run (no prompt text).
func (a deciderAnswer) view() Map {
	m := Map{"used": a.ok, "confidence": math.Round(a.confidence*1000) / 1000}
	if a.model != "" {
		m["model"] = a.model
	}
	if a.ok {
		m["combo"] = a.ref.combo.Name
	} else {
		m["why"] = a.why
	}
	return m
}

// evidenceOf is the text the decision model sees: the last user message (capped) and the tool count.
func evidenceOf(c *Canon) string {
	last := ""
	for i := len(c.Messages) - 1; i >= 0; i-- {
		if role, _ := c.Messages[i]["role"].(string); role == "user" {
			last = contentOf(c.Messages[i])
			break
		}
	}
	if len(last) > deciderEvidenceMax {
		cut := deciderEvidenceMax
		for cut > 0 && !utf8Start(last[cut]) {
			cut--
		}
		last = last[:cut]
	}
	return last
}

// pickCombo asks the decision model which combo of s fits c.
func (d *deciderClient) pickCombo(ctx context.Context, s *RoutingSetup, c *Canon) deciderAnswer {
	refs := s.all()
	if len(refs) < 2 {
		return deciderAnswer{why: "fewer than two combos"}
	}
	if len(refs) > deciderMaxOptions {
		return deciderAnswer{why: "more than 26 combos"}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(d.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	model, err := d.activeModel(ctx)
	if err != nil {
		d.setErr(err.Error())
		return deciderAnswer{why: err.Error()}
	}
	type opt struct {
		Letter      string `json:"letter"`
		Description string `json:"description"`
	}
	opts := make([]opt, len(refs))
	for i, r := range refs {
		desc := r.combo.Description
		if desc == "" {
			desc = "route " + r.combo.Name
		}
		opts[i] = opt{string(rune('A' + i)), desc}
	}
	evidence := evidenceOf(c)
	if n := len(c.Tools); n > 0 {
		evidence += "\n(the request offers " + itoa(n) + " tools)"
	}
	q, _ := json.Marshal(map[string]any{"evidence": evidence, "criterion": deciderCriterion, "options": opts})
	body, _ := json.Marshal(Map{
		"model": model, "stream": false, "logprobs": true, "top_logprobs": 20,
		"options":  Map{"temperature": 0, "num_predict": 1},
		"messages": []Map{{"role": "system", "content": deciderSystem}, {"role": "user", "content": string(q)}},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, d.base()+"/api/chat", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := d.hc.Do(req)
	if err != nil {
		d.setErr("decision model did not answer in time")
		return deciderAnswer{model: model, why: "no answer in time"}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		d.setErr("decision model server refused the request")
		return deciderAnswer{model: model, why: "server refused the request"}
	}
	var out struct {
		Logprobs []struct {
			TopLogprobs []struct {
				Token   string  `json:"token"`
				Logprob float64 `json:"logprob"`
			} `json:"top_logprobs"`
		} `json:"logprobs"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, deciderMaxBody)).Decode(&out); err != nil || len(out.Logprobs) == 0 {
		d.setErr("decision model gave no probabilities")
		return deciderAnswer{model: model, why: "no probabilities in the answer"}
	}
	idx, conf, ok := letterChoice(out.Logprobs[0].TopLogprobs, len(refs))
	if !ok {
		return deciderAnswer{model: model, why: "the option letters held too little probability"}
	}
	a := deciderAnswer{model: model, letter: string(rune('A' + idx)), confidence: conf, ref: refs[idx]}
	if conf < d.cfg.Confidence {
		a.why = "confidence under the line"
		return a
	}
	a.ok = true
	d.setErr("")
	return a
}

// letterChoice reads option letters from top logprobs: it sums the probability of every token that is exactly one
// option letter (spaces allowed around it), normalises over the letters in play and returns the best one and its
// share. ok is false when the letters together hold less than deciderMinMass, or a probability is not a number.
func letterChoice(top []struct {
	Token   string  `json:"token"`
	Logprob float64 `json:"logprob"`
}, n int) (best int, conf float64, ok bool) {
	probs := make([]float64, n)
	mass := 0.0
	for _, t := range top {
		tok := strings.TrimSpace(t.Token)
		if len(tok) != 1 || tok[0] < 'A' || int(tok[0]-'A') >= n {
			continue
		}
		p := math.Exp(t.Logprob)
		if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1.0000001 {
			return 0, 0, false
		}
		probs[tok[0]-'A'] += p
		mass += p
	}
	if mass < deciderMinMass {
		return 0, 0, false
	}
	for i, p := range probs {
		if p > probs[best] {
			best = i
		}
	}
	return best, probs[best] / mass, true
}

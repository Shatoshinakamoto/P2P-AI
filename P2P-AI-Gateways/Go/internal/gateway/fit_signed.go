package gateway

// fit_signed.go — NR-15 / RTM-19 gateway half: signed fit cards. nexus-engine's `nexus-fit --card measured --sign`
// writes a `nexus-fit-card-v1` card (nexus-engine docs/files/fit-cards.md): raw bench samples for one model on one
// machine, Ed25519-signed over "NEXUS-FIT-CARD-v1\0" + canonical JSON (keys sorted by bytes, no spaces, integers
// only, `sig` removed). A node may send such cards in its capabilities:
//
//	caps["fit_signed"] = [{"model": "<model tag the node offers>", "card": "<the card file as a JSON string>"}]
//
// With GATEWAY_FIT_CARD_KEYS set (1-32 pinned 64-hex Ed25519 public keys of people the owner trusts to measure
// honestly, e.g. their own fleet key), every card signed by one of those keys whose structure is valid replaces the
// node's unsigned claim for that model: decode rate = median over the card's runs of (generated-1)/(total-ttft),
// prefill rate = prompt_tokens / median ttft. The admin view shows source "signed" and the signer's key id.
//
// Security (threat: a node overstating its speed to attract work, or a forged card):
//   - Off unless GATEWAY_FIT_CARD_KEYS is set; only pinned keys count, key id must equal SHA-256(key)[:16]
//     (NIST AC-3, SI-7, SC-13; CWE-345, CWE-347).
//   - Bounded input before parsing: 8 cards per node, 64 KiB per card (CWE-400). Closed key sets at every level,
//     identifier charset, integers only, runs 1..64 with 0 < ttft <= total <= 1 h (CWE-20, CWE-1286).
//   - Strings are limited to [A-Za-z0-9._+:-], so the canonical bytes never depend on JSON escaping rules.
//   - GATEWAY_FIT_CARD_MODEL_MATCH (off|report|require, default report) compares the card's model_sha256 with the
//     digest the node reports for that model; require drops cards for any other file (CWE-345).
//   - Only for models the node actually offers; the card still only reorders nodes inside a tier after every trust
//     and licence filter, and the gateway's own measurements still replace or discount it (fit_routing.go, AC-6).
//   - Nothing from a card is logged; the admin view shows rates and the signer key id only (CWE-532).
// Dependencies: Go standard library only (crypto/ed25519, crypto/sha256, encoding/json).

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	fitSignedMaxCards = 8
	fitSignedMaxBytes = 64 * 1024
	fitSignedMaxKeys  = 32
	fitSignedMaxRuns  = 64
	fitSignedMaxDepth = 8
	fitSignedPrefix   = "NEXUS-FIT-CARD-v1\x00"
)

var (
	fitIdentRe = regexp.MustCompile(`^[A-Za-z0-9._+:-]{1,64}$`)
	fitHex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fitHex16Re = regexp.MustCompile(`^[0-9a-f]{16}$`)
	fitSigRe   = regexp.MustCompile(`^[0-9a-f]{128}$`)
)

// fitCardKeyID is the key id nexus-engine uses: first 16 hex characters of SHA-256 of the raw public key.
func fitCardKeyID(pub ed25519.PublicKey) string {
	s := sha256.Sum256(pub)
	return hex.EncodeToString(s[:])[:16]
}

// parseFitCardKeys turns GATEWAY_FIT_CARD_KEYS into key id -> key. Empty setting = nil map, nil error (off).
func parseFitCardKeys(raw string) (map[string]ed25519.PublicKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	out := map[string]ed25519.PublicKey{}
	for _, k := range strings.Split(raw, ",") {
		k = strings.ToLower(strings.TrimSpace(k))
		if !fitHex64Re.MatchString(k) {
			return nil, errors.New("GATEWAY_FIT_CARD_KEYS must list 64-hex Ed25519 public keys, comma-separated")
		}
		b, _ := hex.DecodeString(k)
		out[fitCardKeyID(b)] = ed25519.PublicKey(b)
	}
	if len(out) > fitSignedMaxKeys {
		return nil, errors.New("GATEWAY_FIT_CARD_KEYS lists more than 32 keys")
	}
	return out, nil
}

// validateFitCardKeys is the start-up check (fails closed on a bad setting, NIST CM-6).
func (f FabricConfig) validateFitCardKeys() error {
	switch f.FitCardModelMatch {
	case "", fitMatchOff, fitMatchReport, fitMatchRequire:
	default:
		return errors.New("GATEWAY_FIT_CARD_MODEL_MATCH must be off, report or require")
	}
	_, err := parseFitCardKeys(f.FitCardKeys)
	return err
}

// fitCardMatchMode is the effective GATEWAY_FIT_CARD_MODEL_MATCH (default report).
func (f FabricConfig) fitCardMatchMode() string {
	if f.FitCardModelMatch == "" {
		return fitMatchReport
	}
	return f.FitCardModelMatch
}

// fitSignedRates is what a verified measured card proves.
type fitSignedRates struct {
	DecodeTPS  float64
	PrefillTPS float64
	KeyID      string
	ModelSHA   string // card body model_sha256 (64 hex)
}

// fitCanonical writes v (decoded with UseNumber) in the nexus-engine canonical form. Refuses non-integer numbers,
// strings outside the identifier charset, and deep nesting.
func fitCanonical(v any, depth int, out *bytes.Buffer) error {
	if depth > fitSignedMaxDepth {
		return errors.New("too deep")
	}
	switch x := v.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(x))
	case json.Number:
		// SECURITY: integers only (CWE-1286); the decimal text is re-printed, so "1e3" or "01" cannot sign as 1000.
		i, err := strconv.ParseInt(string(x), 10, 64)
		if err != nil {
			return errors.New("not an integer")
		}
		out.WriteString(strconv.FormatInt(i, 10))
	case string:
		if !fitIdentRe.MatchString(x) {
			return errors.New("bad string")
		}
		out.WriteByte('"')
		out.WriteString(x) // charset needs no escaping
		out.WriteByte('"')
	case []any:
		out.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := fitCanonical(e, depth+1, out); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // byte order, as nexus-engine's canonical()
		out.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				out.WriteByte(',')
			}
			if !fitIdentRe.MatchString(k) {
				return errors.New("bad key")
			}
			out.WriteString(`"` + k + `":`)
			if err := fitCanonical(x[k], depth+1, out); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	default:
		return errors.New("bad value")
	}
	return nil
}

// fitExactKeys reports whether m has exactly the given keys (closed set, CWE-20).
func fitExactKeys(m map[string]any, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func fitInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	return i, err == nil
}

func fitStr(v any, re *regexp.Regexp) bool {
	s, ok := v.(string)
	return ok && re.MatchString(s)
}

// verifyFitCard checks one measured card against the pinned keys and returns its rates.
// Errors are fixed strings and never include card content (CWE-209).
func verifyFitCard(raw []byte, keys map[string]ed25519.PublicKey) (fitSignedRates, error) {
	var zero fitSignedRates
	if len(raw) == 0 || len(raw) > fitSignedMaxBytes {
		return zero, errors.New("card size")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var top map[string]any
	if err := dec.Decode(&top); err != nil || dec.More() {
		return zero, errors.New("card malformed")
	}
	if !fitExactKeys(top, "format", "created_at", "card", "sig") || top["format"] != "nexus-fit-card-v1" {
		return zero, errors.New("card format")
	}
	if c, ok := fitInt(top["created_at"]); !ok || c <= 0 {
		return zero, errors.New("card created_at")
	}
	sig, ok := top["sig"].(map[string]any)
	if !ok || !fitExactKeys(sig, "alg", "key_id", "public_key", "sig") || sig["alg"] != "ed25519" ||
		!fitStr(sig["key_id"], fitHex16Re) || !fitStr(sig["public_key"], fitHex64Re) || !fitStr(sig["sig"], fitSigRe) {
		return zero, errors.New("card signature shape")
	}
	// SECURITY: only pinned keys; the key id must match both the pin and the key it names (CWE-345).
	pub, pinned := keys[sig["key_id"].(string)]
	if !pinned || hex.EncodeToString(pub) != sig["public_key"].(string) {
		return zero, errors.New("card signer not trusted")
	}
	card, ok := top["card"].(map[string]any)
	if !ok || !fitExactKeys(card, "kind", "body") || card["kind"] != "measured" {
		return zero, errors.New("card kind")
	}
	body, ok := card["body"].(map[string]any)
	if !ok || !fitExactKeys(body, "machine_id", "model_sha256", "runtime", "workload", "runs", "tokens_sha256",
		"rss_peak_bytes", "quality_milli") ||
		!fitStr(body["machine_id"], fitHex64Re) || !fitStr(body["model_sha256"], fitHex64Re) || !fitStr(body["tokens_sha256"], fitHex64Re) {
		return zero, errors.New("card body")
	}
	for _, k := range []string{"rss_peak_bytes", "quality_milli"} {
		if body[k] != nil {
			if i, ok := fitInt(body[k]); !ok || i < 0 {
				return zero, errors.New("card body")
			}
		}
	}
	rt, ok := body["runtime"].(map[string]any)
	if !ok || !fitExactKeys(rt, "engine", "engine_version", "git_commit", "settings", "backend", "quant_policy") {
		return zero, errors.New("card runtime")
	}
	if st, ok := rt["settings"].(map[string]any); !ok || len(st) > 32 {
		return zero, errors.New("card runtime")
	}
	wl, ok := body["workload"].(map[string]any)
	if !ok || !fitExactKeys(wl, "prompt_sha256", "prompt_tokens", "generated_tokens", "sampler") || !fitStr(wl["prompt_sha256"], fitHex64Re) {
		return zero, errors.New("card workload")
	}
	promptTokens, ok := fitInt(wl["prompt_tokens"])
	if !ok || promptTokens < 0 || promptTokens > 1<<24 {
		return zero, errors.New("card workload")
	}
	runs, ok := body["runs"].([]any)
	if !ok || len(runs) == 0 || len(runs) > fitSignedMaxRuns {
		return zero, errors.New("card runs")
	}
	var decodes, ttfts []int64
	for _, r := range runs {
		m, ok := r.(map[string]any)
		if !ok || !fitExactKeys(m, "ttft_us", "total_us", "generated_tokens") {
			return zero, errors.New("card runs")
		}
		ttft, ok1 := fitInt(m["ttft_us"])
		total, ok2 := fitInt(m["total_us"])
		gen, ok3 := fitInt(m["generated_tokens"])
		// SECURITY: physically possible runs only, as nexus-engine validate() (CWE-20).
		if !ok1 || !ok2 || !ok3 || total <= 0 || ttft < 0 || ttft > total || total > 3_600_000_000 || gen < 0 || gen > 1<<24 {
			return zero, errors.New("card runs")
		}
		if total > ttft && gen > 1 {
			decodes = append(decodes, (gen-1)*1_000_000_000/(total-ttft)) // milli tok/s, same integer maths as Rust
		}
		ttfts = append(ttfts, ttft)
	}
	if len(decodes) == 0 {
		return zero, errors.New("card has no decode sample")
	}
	// Signature last, over exactly the bytes nexus-engine signs.
	delete(top, "sig")
	var canon bytes.Buffer
	canon.WriteString(fitSignedPrefix)
	if err := fitCanonical(top, 0, &canon); err != nil {
		return zero, errors.New("card not canonical")
	}
	s, _ := hex.DecodeString(sig["sig"].(string))
	if !ed25519.Verify(pub, canon.Bytes(), s) {
		return zero, errors.New("card signature invalid")
	}
	sort.Slice(decodes, func(a, b int) bool { return decodes[a] < decodes[b] })
	sort.Slice(ttfts, func(a, b int) bool { return ttfts[a] < ttfts[b] })
	out := fitSignedRates{DecodeTPS: float64(decodes[len(decodes)/2]) / 1000, KeyID: sig["key_id"].(string),
		ModelSHA: body["model_sha256"].(string)}
	if t := ttfts[len(ttfts)/2]; t > 0 && promptTokens > 0 {
		out.PrefillTPS = float64(promptTokens) * 1e6 / float64(t)
	}
	if !(out.DecodeTPS > 0 && out.DecodeTPS <= fitMaxDecode) || out.PrefillTPS > fitMaxPrefill {
		return zero, errors.New("card rates out of range")
	}
	return out, nil
}

// applyFitSigned merges verified cards from caps["fit_signed"] into the node's card (creating one when needed).
// Bad entries are skipped one by one, never an error to the node (cards are optional). digests = model name ->
// digest for the models the node lists; cards for anything else are ignored. mode = a GATEWAY_FIT_CARD_MODEL_MATCH value.
// Model match modes (GATEWAY_FIT_CARD_MODEL_MATCH): the card's model_sha256 against the digest the node reports for
// that model. "report" (default) applies the card and shows match/mismatch/unknown in the admin view; "require"
// applies it only on a match; "off" skips the comparison. Ollama reports its manifest digest, not the GGUF file's
// SHA-256, so Ollama models show "mismatch" and need "report"; the NEXUS native lane reports the file hash.
const (
	fitMatchOff     = "off"
	fitMatchReport  = "report"
	fitMatchRequire = "require"
)

// fitModelMatch compares a card's model hash with a node-reported digest ("" = unknown).
func fitModelMatch(cardSHA, digest string) string {
	d := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(digest)), "sha256:")
	switch {
	case !fitHex64Re.MatchString(d):
		return "unknown"
	case d == cardSHA:
		return "match"
	default:
		return "mismatch"
	}
}

func applyFitSigned(card *fitCard, v any, keys map[string]ed25519.PublicKey, digests map[string]string, mode string) *fitCard {
	list, ok := v.([]any)
	if len(keys) == 0 || !ok || len(list) == 0 {
		return card
	}
	if len(list) > fitSignedMaxCards {
		return card // SECURITY: whole list refused when over the cap (CWE-400)
	}
	for _, x := range list {
		e, ok := x.(map[string]any)
		if !ok || !fitExactKeys(e, "model", "card") {
			continue
		}
		model, _ := e["model"].(string)
		text, _ := e["card"].(string)
		digest, offered := digests[model]
		if !offered || len(text) > fitSignedMaxBytes {
			continue
		}
		r, err := verifyFitCard([]byte(text), keys)
		if err != nil {
			continue
		}
		match := ""
		if mode != fitMatchOff {
			match = fitModelMatch(r.ModelSHA, digest)
			// SECURITY: with "require" a card counts only for the exact model file it measured (CWE-345).
			if mode == fitMatchRequire && match != "match" {
				continue
			}
		}
		if card == nil {
			card = &fitCard{Models: map[string]fitClaim{}}
		}
		if len(card.Models) >= fitMaxModels {
			if _, exists := card.Models[model]; !exists {
				continue
			}
		}
		prefill := r.PrefillTPS
		if prefill == 0 {
			prefill = card.Models[model].PrefillTPS
		}
		card.Models[model] = fitClaim{DecodeTPS: r.DecodeTPS, PrefillTPS: prefill, SignedBy: r.KeyID, ModelMatch: match}
	}
	return card
}

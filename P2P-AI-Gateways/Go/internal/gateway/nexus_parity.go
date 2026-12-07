package gateway

// nexus_parity.go — ADR-038 phase E3: the NEXUS Engine parity pass list, as the Go gateway reads it.
//
// Purpose: a model may run on the NEXUS Engine native runtime only after that exact model (Ollama tag and digest)
// passed the parity gate against Ollama with that exact engine version (scripts/nexus_parity_gate.py, ADR-033 N8).
// The gateway operator names a reviewed pass list in GATEWAY_NEXUS_PARITY_LIST_FILE (the repository's copy is
// deploy/nexus/parity-pass-list.json). An attached node may claim parity-passed models in its capabilities
// (`nexus.parity_models`, node nexus_parity.go); the gateway believes a claim only when its own list has the same
// model, digest and engine version and the entry has not expired. The result is shown per node in the admin status
// (`nexus_parity_models`). Routing does not use it yet: that is ADR-038 E5 (engine choice), after the native backend
// (E4).
//
// Inputs: the pass-list file (operator-provided, read once at start); node capabilities (untrusted, from an
// authenticated node session).
// Outputs: the models of one node that are parity-passed by the gateway's own list.
// Security controls:
//   - the gateway's list is the authority; a node's claim alone never counts (NIST AC-6, CWE-807);
//   - strict parsing, the same rules as the node and the script: fixed keys matched exactly, allow-listed shapes, at
//     most 256 entries and 256 KiB, no duplicates, validity at most 180 days; a bad file stops the start (fail
//     closed, CWE-20, NIST CM-6);
//   - a match needs model, digest and engine version to be equal, and the model must be in the node's own model
//     list (NIST SI-7);
//   - only allow-listed strings reach the admin status (CWE-79, CWE-117).
// Dependencies: standard library only. Shared test vectors: scripts/testdata/nexus-parity/.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Pass-list limits; keep in step with scripts/nexus_parity_gate.py and the node's nexus_parity.go.
const (
	parityListFormat   = 1
	parityMaxEntries   = 256
	parityMaxBytes     = 256 * 1024
	parityMaxValidDays = 180
	parityMaxClaims    = 64 // parity_models entries read from one node
)

var (
	parityDigestRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	parityRefRe      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	parityPolicyRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	parityDateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	parityEvidenceRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}Z_[a-z0-9][a-z0-9-]{0,63}_[0-9a-f]{7,40}$`)
	parityEntryKeys  = []string{"model", "ollama_digest", "engine_version", "nexus_ref", "policy", "passed", "expires", "evidence"}
	// parityNativeKeys are optional (NR-8), both or neither: the converted container the native runtime serves (its
	// name and its own 64-hex digest), so the native lane runs exactly the container that passed (ADR-038 X1).
	parityNativeKeys = []string{"runtime_model", "runtime_digest"}
	parityRuntimeRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+-]{0,127}$`)
)

type parityEntry struct {
	model, digest, engineVersion string
	runtimeModel, runtimeDigest  string    // optional native pin (NR-8); empty for an Ollama-only entry
	expires                      time.Time // first day the entry no longer counts (UTC midnight)
}

// parityList is a validated pass list. nil matches nothing.
type parityList struct{ entries []parityEntry }

// loadParityList reads and validates the pass list at path ("" = no list, nil).
func loadParityList(path string) (*parityList, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read the pass list")
	}
	return parseParityList(data)
}

// parseParityList validates a pass list (see the file header). Errors name the entry and field, never long values.
func parseParityList(data []byte) (*parityList, error) {
	if len(data) > parityMaxBytes {
		return nil, fmt.Errorf("pass list larger than %d bytes", parityMaxBytes)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil || top == nil {
		return nil, errors.New("pass list is not a JSON object")
	}
	for k := range top {
		if k != "format" && k != "comment" && k != "entries" {
			return nil, errors.New("pass list has an unknown top-level key")
		}
	}
	var format int
	if err := json.Unmarshal(top["format"], &format); err != nil || format != parityListFormat {
		return nil, fmt.Errorf("pass list format must be %d", parityListFormat)
	}
	if c, ok := top["comment"]; ok {
		var s string
		if json.Unmarshal(c, &s) != nil || len(s) > 2000 {
			return nil, errors.New("pass list comment must be a string of at most 2000 characters")
		}
	}
	var raw []map[string]json.RawMessage
	if err := json.Unmarshal(top["entries"], &raw); err != nil || bytes.Equal(top["entries"], []byte("null")) {
		return nil, errors.New("pass list entries must be a list")
	}
	if len(raw) > parityMaxEntries {
		return nil, fmt.Errorf("pass list has more than %d entries", parityMaxEntries)
	}
	l := &parityList{}
	seen := map[string]bool{}
	for i, m := range raw {
		e, err := parseParityEntry(m)
		if err != nil {
			return nil, fmt.Errorf("pass list entries[%d]: %v", i, err)
		}
		key := e.model + "\x00" + e.digest + "\x00" + e.engineVersion + "\x00" + e.runtimeDigest
		if seen[key] {
			return nil, fmt.Errorf("pass list entries[%d] repeats an earlier model, digest, engine_version and runtime_digest", i)
		}
		seen[key] = true
		l.entries = append(l.entries, e)
	}
	return l, nil
}

// parseParityEntry checks one entry: exactly the known keys (no case folding), each a string of the allowed shape.
func parseParityEntry(m map[string]json.RawMessage) (parityEntry, error) {
	keys := parityEntryKeys
	if _, native := m["runtime_model"]; native {
		keys = append(append([]string{}, parityEntryKeys...), parityNativeKeys...)
	}
	if m == nil || len(m) != len(keys) {
		return parityEntry{}, errors.New("must have exactly the keys " + strings.Join(parityEntryKeys, ", ") +
			" (plus runtime_model and runtime_digest together)")
	}
	s := map[string]string{}
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			return parityEntry{}, fmt.Errorf("missing %s", k)
		}
		var str string
		if json.Unmarshal(v, &str) != nil {
			return parityEntry{}, fmt.Errorf("%s must be a string", k)
		}
		s[k] = str
	}
	for k, re := range map[string]*regexp.Regexp{"model": modelNameRe, "ollama_digest": parityDigestRe,
		"engine_version": nexusVersionRe, "nexus_ref": parityRefRe, "policy": parityPolicyRe, "evidence": parityEvidenceRe} {
		if !re.MatchString(s[k]) {
			return parityEntry{}, fmt.Errorf("%s has a bad shape", k)
		}
	}
	passed, err1 := parityDate(s["passed"])
	expires, err2 := parityDate(s["expires"])
	if err1 != nil || err2 != nil {
		return parityEntry{}, errors.New("passed and expires must be real YYYY-MM-DD dates")
	}
	if !expires.After(passed) || expires.Sub(passed) > parityMaxValidDays*24*time.Hour {
		return parityEntry{}, fmt.Errorf("expires must be after passed and at most %d days later", parityMaxValidDays)
	}
	if len(keys) > len(parityEntryKeys) && (!parityRuntimeRe.MatchString(s["runtime_model"]) || !parityDigestRe.MatchString(s["runtime_digest"])) {
		return parityEntry{}, errors.New("runtime_model or runtime_digest has a bad shape")
	}
	return parityEntry{model: s["model"], digest: s["ollama_digest"], engineVersion: s["engine_version"], expires: expires,
		runtimeModel: s["runtime_model"], runtimeDigest: s["runtime_digest"]}, nil
}

// parityDate parses YYYY-MM-DD as UTC midnight; time.Parse also refuses impossible dates.
func parityDate(v string) (time.Time, error) {
	if !parityDateRe.MatchString(v) {
		return time.Time{}, errors.New("bad date")
	}
	return time.Parse("2006-01-02", v)
}

// match reports whether model with digest passed with engineVersion and is still valid at now.
func (l *parityList) match(model, digest, engineVersion string, now time.Time) bool {
	if l == nil || engineVersion == "" {
		return false
	}
	for _, e := range l.entries {
		if e.model == model && e.digest == digest && e.engineVersion == engineVersion && now.Before(e.expires) {
			return true
		}
	}
	return false
}

// matchNative reports whether the native runtime container runtimeModel with digest passed with engineVersion and
// is still valid at now (NR-8). Only entries with the native pin count. nil matches nothing (NIST SI-7).
func (l *parityList) matchNative(runtimeModel, digest, engineVersion string, now time.Time) bool {
	if l == nil || engineVersion == "" || digest == "" {
		return false
	}
	for _, e := range l.entries {
		if e.runtimeDigest != "" && e.runtimeModel == runtimeModel && e.runtimeDigest == digest &&
			e.engineVersion == engineVersion && now.Before(e.expires) {
			return true
		}
	}
	return false
}

// matchAnyVersion reports whether model with digest passed with any engine version and is still valid at now. Used
// by the split-session engine choice (sharded_pipelines.go, ADR-038 E5), where the head's NEXUS version is not
// reported yet. nil matches nothing.
func (l *parityList) matchAnyVersion(model, digest string, now time.Time) bool {
	if l == nil {
		return false
	}
	for _, e := range l.entries {
		if e.model == model && e.digest == digest && now.Before(e.expires) {
			return true
		}
	}
	return false
}

// nexusParityOf returns the node's parity-passed models (sorted, no duplicates): the claims in caps
// `nexus.parity_models` that name a model in models (the node's own list) and that l confirms for nexusVersion (the
// node's validated engine_version, modelEngineOf). Malformed claims are skipped; at most parityMaxClaims are read.
//
// Security: the claim is checked against the gateway's own reviewed list, never trusted alone (NIST AC-6, CWE-807).
func nexusParityOf(caps Map, nexusVersion string, models []string, l *parityList, now time.Time) []string {
	if l == nil || nexusVersion == "" {
		return nil
	}
	rec, _ := caps["nexus"].(Map)
	claims, _ := rec["parity_models"].([]any)
	if len(claims) > parityMaxClaims {
		claims = claims[:parityMaxClaims]
	}
	has := map[string]bool{}
	for _, m := range models {
		has[m] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range claims {
		cm, _ := c.(Map)
		model, _ := cm["model"].(string)
		digest, _ := cm["digest"].(string)
		if !modelNameRe.MatchString(model) || !parityDigestRe.MatchString(digest) || !has[model] || seen[model] {
			continue
		}
		if l.match(model, digest, nexusVersion, now) {
			seen[model] = true
			out = append(out, model)
		}
	}
	sort.Strings(out)
	return out
}

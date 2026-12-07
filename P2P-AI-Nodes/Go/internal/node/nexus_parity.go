package node

// nexus_parity.go — ADR-038 phase E3: the NEXUS Engine parity pass list, as the Go node reads it.
//
// Purpose: the NEXUS Engine native runtime may serve a model only after that exact model (Ollama tag and digest)
// passed the parity gate against Ollama with that exact engine version (scripts/nexus_parity_gate.py, ADR-033 N8).
// The passes are kept in a reviewed pass-list file (deploy/nexus/parity-pass-list.json). The node reads the list
// named by config nexus_parity_list and, while a NEXUS Engine is in use, lists in its capabilities which of its own
// installed models are on it (`nexus.parity_models`). The gateway checks every claim against its own copy, so this
// is informational: the node's list never widens what it may do (NIST AC-6). model_engine nexus-runtime itself stays
// refused until the native backend is built (ADR-038 E4).
//
// Inputs: the pass-list file (operator-provided, read once at start); installed models from Ollama; the engine
// version from the validated Nexus handshake.
// Outputs: ParityList.Match, and the parity_models list in capabilities.
// Security controls:
//   - strict parsing: fixed keys matched exactly (no case folding), allow-listed value shapes, at most 256 entries
//     and 256 KiB, no duplicates, validity at most 180 days; a bad file stops the node at start (fail closed,
//     CWE-20, NIST CM-6);
//   - a match needs model, digest and engine version to be equal and the entry not expired, so a pass never
//     carries over to another build of the model or another engine version (NIST SI-7);
//   - every string that can reach capabilities is allow-listed, so no log or markup injection (CWE-117, CWE-79).
// Dependencies: standard library only. Shared test vectors: scripts/testdata/nexus-parity/.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// Pass-list limits; keep in step with scripts/nexus_parity_gate.py and the gateway's nexus_parity.go.
const (
	parityListFormat   = 1
	parityMaxEntries   = 256
	parityMaxBytes     = 256 * 1024
	parityMaxValidDays = 180
	parityMaxReported  = 64 // parity_models entries in one capabilities message
)

var (
	parityModelRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$`)
	parityDigestRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	parityRefRe      = regexp.MustCompile(`^[0-9a-f]{40}$`)
	parityPolicyRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	parityDateRe     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	parityEvidenceRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{6}Z_[a-z0-9][a-z0-9-]{0,63}_[0-9a-f]{7,40}$`)
	parityEntryKeys  = []string{"model", "ollama_digest", "engine_version", "nexus_ref", "policy", "passed", "expires", "evidence"}
	// parityNativeKeys are optional (NR-8): both or neither. They pin the converted container the runtime serves
	// (its name and its own 64-hex digest from the runtime's /api/tags), so the native lane can serve exactly the
	// container that passed (native_lane.go, ADR-038 X1).
	parityNativeKeys = []string{"runtime_model", "runtime_digest"}
	parityRuntimeRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+-]{0,127}$`)
)

// ParityEntry is one model that passed the parity gate.
type ParityEntry struct {
	Model, Digest, EngineVersion string
	// RuntimeModel and RuntimeDigest are the optional native pin (NR-8); both empty for an older entry.
	RuntimeModel, RuntimeDigest string
	Expires                     time.Time // first day the entry no longer counts (UTC midnight)
}

// ParityList is a validated pass list. The zero value and nil match nothing.
type ParityList struct{ entries []ParityEntry }

// Len is the number of entries (expired ones included).
func (l *ParityList) Len() int {
	if l == nil {
		return 0
	}
	return len(l.entries)
}

// LoadParityList reads and validates the pass list at path. An empty path gives nil (no list, nothing passes).
func LoadParityList(path string) (*ParityList, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read nexus_parity_list")
	}
	return ParseParityList(data)
}

// ParseParityList validates a pass list (see the file header). Errors name the entry and field, never long values.
func ParseParityList(data []byte) (*ParityList, error) {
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
	if err := json.Unmarshal(top["entries"], &raw); err != nil || top["entries"] == nil || bytes.Equal(top["entries"], []byte("null")) {
		return nil, errors.New("pass list entries must be a list")
	}
	if len(raw) > parityMaxEntries {
		return nil, fmt.Errorf("pass list has more than %d entries", parityMaxEntries)
	}
	l := &ParityList{}
	seen := map[string]bool{}
	for i, m := range raw {
		e, err := parseParityEntry(m)
		if err != nil {
			return nil, fmt.Errorf("pass list entries[%d]: %v", i, err)
		}
		key := e.Model + "\x00" + e.Digest + "\x00" + e.EngineVersion + "\x00" + e.RuntimeDigest
		if seen[key] {
			return nil, fmt.Errorf("pass list entries[%d] repeats an earlier model, digest, engine_version and runtime_digest", i)
		}
		seen[key] = true
		l.entries = append(l.entries, e)
	}
	return l, nil
}

// parseParityEntry checks one entry: exactly the known keys, each a string of the allowed shape.
func parseParityEntry(m map[string]json.RawMessage) (ParityEntry, error) {
	keys := parityEntryKeys
	if _, native := m["runtime_model"]; native {
		keys = append(append([]string{}, parityEntryKeys...), parityNativeKeys...)
	}
	if m == nil || len(m) != len(keys) {
		return ParityEntry{}, errors.New("must have exactly the keys " + strings.Join(parityEntryKeys, ", ") +
			" (plus runtime_model and runtime_digest together)")
	}
	s := map[string]string{}
	for _, k := range keys {
		v, ok := m[k]
		if !ok {
			return ParityEntry{}, fmt.Errorf("missing %s", k)
		}
		var str string
		if json.Unmarshal(v, &str) != nil {
			return ParityEntry{}, fmt.Errorf("%s must be a string", k)
		}
		s[k] = str
	}
	for k, re := range map[string]*regexp.Regexp{"model": parityModelRe, "ollama_digest": parityDigestRe,
		"engine_version": nexusVersionRe, "nexus_ref": parityRefRe, "policy": parityPolicyRe, "evidence": parityEvidenceRe} {
		if !re.MatchString(s[k]) {
			return ParityEntry{}, fmt.Errorf("%s has a bad shape", k)
		}
	}
	passed, err1 := parityDate(s["passed"])
	expires, err2 := parityDate(s["expires"])
	if err1 != nil || err2 != nil {
		return ParityEntry{}, errors.New("passed and expires must be real YYYY-MM-DD dates")
	}
	if !expires.After(passed) || expires.Sub(passed) > parityMaxValidDays*24*time.Hour {
		return ParityEntry{}, fmt.Errorf("expires must be after passed and at most %d days later", parityMaxValidDays)
	}
	if len(keys) > len(parityEntryKeys) && (!parityRuntimeRe.MatchString(s["runtime_model"]) || !parityDigestRe.MatchString(s["runtime_digest"])) {
		return ParityEntry{}, errors.New("runtime_model or runtime_digest has a bad shape")
	}
	return ParityEntry{Model: s["model"], Digest: s["ollama_digest"], EngineVersion: s["engine_version"], Expires: expires,
		RuntimeModel: s["runtime_model"], RuntimeDigest: s["runtime_digest"]}, nil
}

// parityDate parses YYYY-MM-DD as UTC midnight; time.Parse also refuses impossible dates such as 2026-13-01.
func parityDate(v string) (time.Time, error) {
	if !parityDateRe.MatchString(v) {
		return time.Time{}, errors.New("bad date")
	}
	return time.Parse("2006-01-02", v)
}

// Match reports whether model with Ollama digest (optionally "sha256:"-prefixed) passed with engineVersion and the
// entry is still valid at now. All three must be equal (SECURITY: no carry-over between builds, NIST SI-7).
func (l *ParityList) Match(model, digest, engineVersion string, now time.Time) bool {
	if l == nil || engineVersion == "" {
		return false
	}
	digest = strings.TrimPrefix(digest, "sha256:")
	for _, e := range l.entries {
		if e.Model == model && e.Digest == digest && e.EngineVersion == engineVersion && now.Before(e.Expires) {
			return true
		}
	}
	return false
}

// MatchNative reports whether the runtime container runtimeModel with digest passed with engineVersion and the entry
// is still valid at now (NR-8). Only entries that carry the native pin count; all three must be equal (SECURITY: no
// carry-over between containers or runtime builds, NIST SI-7). nil matches nothing.
func (l *ParityList) MatchNative(runtimeModel, digest, engineVersion string, now time.Time) bool {
	if l == nil || engineVersion == "" || digest == "" {
		return false
	}
	for _, e := range l.entries {
		if e.RuntimeDigest != "" && e.RuntimeModel == runtimeModel && e.RuntimeDigest == digest &&
			e.EngineVersion == engineVersion && now.Before(e.Expires) {
			return true
		}
	}
	return false
}

// parityModelsWire lists this node's servable installed models that are on the pass list for engineVersion, in the
// capabilities form [{model, digest}], at most parityMaxReported. Empty list when nothing matches.
func parityModelsWire(l *ParityList, tags []Tag, servable []string, engineVersion string, now time.Time) []map[string]any {
	out := []map[string]any{}
	for _, t := range tags {
		if len(out) >= parityMaxReported {
			break
		}
		// SECURITY: only models the node may serve are named, as for `models` (CWE-200).
		if contains(servable, t.Name) && l.Match(t.Name, t.Digest, engineVersion, now) {
			out = append(out, map[string]any{"model": t.Name, "digest": strings.TrimPrefix(t.Digest, "sha256:")})
		}
	}
	return out
}

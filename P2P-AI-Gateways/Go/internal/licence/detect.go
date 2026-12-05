package licence

// detect.go -- resolve a model's licence to a registry id (or unknown) with evidence.
//
// Purpose: ADR-046 / brainstorm page 12 §6 ("Detection"). A caller (catalogue builder,
// UMD/descriptor ingest, or a future node-metadata normalizer) supplies the declared
// licence evidence it already holds, in precedence order; this resolver returns one of
// the 17 registry ids or "unknown", the source of that answer, and the whole SPDX
// expression kept as evidence. It never guesses, never maps an unrecognised string to a
// permissive default, and never reads a raw /api/show "license" string (that field is
// unnormalised node-supplied text; the gateway deliberately does not trust it for
// routing — page 12 §3.5, node_model_info.go / api_models.go).
//
// Inputs / trust boundaries: every declared string is untrusted data (a descriptor, a
// component record, or weight metadata supplied by a caller). The resolver bounds input
// size, validates against the fixed 17-id registry, and treats anything unrecognised as
// unknown (CWE-20, CWE-116). It performs no I/O and holds no network state.
//
// Security controls:
//   - CWE-20 / CWE-116: strict registry resolution via ParseExpression/resolve; an
//     unknown or malformed value becomes the "unknown" answer, never permissive.
//   - CWE-345: the caller is expected to pass signed-descriptor evidence first; this
//     resolver enforces precedence by taking ordered evidence, not by trusting a source
//     label alone.
//   - CWE-200: no raw /api/show license string is accepted; the type/API has no slot for
//     it, so callers cannot route it through by accident.
//   - CWE-770: declared evidence length is bounded (maxDetectInputBytes); oversized input
//     is treated as unknown, not parsed.
//   - NIST CM-7: only registry-known ids/flags resolve; no "best effort" mapping.
//   - NIST AU-12: the returned Detection records source, declared expression and reason so
//     a routing refusal can name its evidence without re-reading untrusted input.
//
// Dependencies: standard library only (plus this package's registry/parser).
import (
	"fmt"
	"sort"
	"strings"
)

const (
	// maxDetectInputBytes bounds a single declared-licence evidence string (CWE-770).
	// A real SPDX expression or registry id is far smaller; this cap only rejects hostile
	// or corrupted metadata before it reaches the parser.
	maxDetectInputBytes = 512
	// maxDetectEvidence bounds how many evidence items a single Detect call considers
	// (CWE-770). The precedence ladder has four rungs, so this is generous but finite.
	maxDetectEvidence = 16
)

// DetectSource names where a resolved licence declaration came from. The values are
// the evidence classes named by ADR-046 / page 12 §6; they are stored in the audit
// record and shown to the operator, so they are stable strings.
type DetectSource string

const (
	// SourceUMD means the declaration came from a signed Universal Model Descriptor
	// (UMD) / signed gateway descriptor. This is the highest-trust source.
	SourceUMD DetectSource = "umd"
	// SourceNexusComponent means the declaration came from a NEXUS component record
	// (the 17-id / 11-flag registry entry carried by the component).
	SourceNexusComponent DetectSource = "nexus-component"
	// SourceWeightMetadata means the declaration came from model/weight metadata that
	// was already normalised by a trusted reader (e.g. a GGUF/safetensors metadata key
	// or a catalogue/descriptor field). It is NOT a raw /api/show "license" string.
	SourceWeightMetadata DetectSource = "weight-metadata"
	// SourceNone means no evidence was supplied or none resolved.
	SourceNone DetectSource = "none"
)

// Evidence is one declared-licence input. Declared must be the whole SPDX expression
// (or a single registry id/SPDX id) as observed; it is kept as evidence and never
// rewritten into a different licence. Source identifies which trust class supplied it.
//
// SECURITY: callers MUST NOT place a raw /api/show "license" string here. That endpoint
// field is unnormalised node-controlled text and is excluded from the routing trust
// boundary (page 12 §3.5). Use a signed descriptor, a NEXUS component record, or
// weight metadata that has been normalised against the registry.
type Evidence struct {
	Source   DetectSource
	Declared string
}

// Detection is the resolved licence for one model. It is the value the routing/audit
// path records: one registry id (or "unknown"), the source, and the whole declared
// expression kept as evidence.
type Detection struct {
	// Model is the model id this detection describes (echoed back; not parsed).
	Model string `json:"model"`
	// Declared is the whole SPDX expression kept as evidence. Empty when no evidence
	// was supplied or all evidence was empty.
	Declared string `json:"declared,omitempty"`
	// ID is one of the 17 registry ids, or "unknown" when the declaration does not
	// resolve to exactly one registry id. For a multi-id SPDX expression that
	// resolves (e.g. "Apache-2.0 OR MIT"), ID is "unknown" as a single-id answer but
	// IDs carries the full resolved set and Unknown is false — callers that need the
	// expression use IDs/Declared; callers that need one id get a fail-closed answer.
	ID string `json:"id"`
	// IDs are the resolved registry ids, in canonical sorted order, when the
	// declaration is a known expression. Nil/empty when unknown.
	IDs []string `json:"ids,omitempty"`
	// Source is where the winning declaration came from.
	Source DetectSource `json:"source"`
	// Unknown reports that no known registry licence could be resolved.
	Unknown bool `json:"unknown"`
	// Reason explains an unknown outcome. It never contains secrets or raw host paths.
	Reason string `json:"reason,omitempty"`
}

// Detect resolves a model's licence from ordered evidence. It returns the first
// evidence item (in precedence order) that resolves to a known registry id or a known
// SPDX expression; if none resolve, it returns an unknown detection that names the
// highest-precedence source that was attempted.
//
// Precedence is the caller's responsibility: pass signed UMD/descriptor evidence
// first, then NEXUS component evidence, then normalised weight metadata. Detect does
// not reorder evidence; it enforces the "first resolvable wins" rule so a lower-trust
// source cannot override a higher-trust one that already resolved.
//
// SECURITY (fail closed): empty/oversized/malformed/unrecognised evidence is skipped
// as unknown; it never produces a permissive id. A nil/empty evidence list yields
// SourceNone/unknown.
func Detect(model string, evidence []Evidence) Detection {
	det := Detection{
		Model:   model,
		ID:      LicenceUnknown,
		Source:  SourceNone,
		Unknown: true,
		Reason:  "no licence evidence",
	}
	if len(evidence) == 0 {
		return det
	}
	limit := len(evidence)
	if limit > maxDetectEvidence {
		limit = maxDetectEvidence
	}
	var firstAttempted *Evidence
	for i := 0; i < limit; i++ {
		ev := evidence[i]
		src := normaliseSource(ev.Source)
		declared := strings.TrimSpace(ev.Declared)
		if declared == "" {
			continue
		}
		if firstAttempted == nil {
			cp := ev
			cp.Source = src
			cp.Declared = declared
			firstAttempted = &cp
		}
		// SECURITY (CWE-770): bound input before parsing.
		if len(declared) > maxDetectInputBytes {
			// Oversized evidence is treated as unknown; do not parse it. Record the
			// attempt (highest-precedence attempted) and keep scanning lower-precedence
			// evidence; an oversized value cannot resolve.
			if det.Source == SourceNone {
				det.Source = src
				det.Declared = declared
				det.Reason = "licence evidence too large"
			}
			continue
		}
		expr := ParseExpression(declared)
		ids := resolvedIDs(expr)
		if len(ids) == 0 {
			// Unrecognised / unknown expression: record the attempt (for the reason) but
			// keep scanning lower-precedence evidence. A bad high-precedence value does
			// not fabricate a licence, and a good lower-precedence value may still
			// resolve (e.g. descriptor missing but component record present). The caller
			// controls precedence by ordering; "first resolvable wins".
			if det.Source == SourceNone || det.Reason == "no licence evidence" {
				det.Source = src
				det.Declared = declared
				det.Reason = unknownReason(declared)
			}
			continue
		}
		// Resolved. Keep the whole expression as evidence.
		out := Detection{
			Model:    model,
			Declared: declared,
			IDs:      ids,
			Source:   src,
			Unknown:  false,
		}
		if len(ids) == 1 {
			out.ID = ids[0]
		} else {
			// A multi-id SPDX expression resolves to known ids but not to ONE registry
			// id. Return a fail-closed single-id answer while preserving the full set.
			out.ID = LicenceUnknown
			out.Reason = "licence expression resolves to multiple ids; no single registry id"
		}
		return out
	}
	// Nothing resolved. If we saw a non-empty attempt, report it; otherwise "none".
	if firstAttempted != nil {
		det.Source = firstAttempted.Source
		det.Declared = firstAttempted.Declared
		if det.Reason == "no licence evidence" {
			det.Reason = unknownReason(firstAttempted.Declared)
		}
	}
	return det
}

// DetectOne resolves a single declared value from a known source. It is a convenience
// for callers that have exactly one piece of evidence (e.g. a catalogue licence field).
func DetectOne(model string, source DetectSource, declared string) Detection {
	return Detect(model, []Evidence{{Source: source, Declared: declared}})
}

// resolvedIDs returns canonical, sorted, deduplicated registry ids from a parsed
// expression. It returns nil when the expression is unknown or empty.
func resolvedIDs(expr Expression) []string {
	if expr.Unknown || len(expr.Licences) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(expr.Licences))
	out := make([]string, 0, len(expr.Licences))
	for _, id := range expr.Licences {
		r := resolve(id)
		if r == "" {
			// Defensive: ParseExpression should only emit known ids, but fail closed.
			return nil
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil
	}
	sort.Strings(out)
	return out
}

func normaliseSource(s DetectSource) DetectSource {
	switch s {
	case SourceUMD, SourceNexusComponent, SourceWeightMetadata, SourceNone:
		return s
	default:
		// An unknown source label is not trusted as a higher-precedence class; it is
		// treated as the lowest real trust class (weight-metadata) rather than
		// inventing a new tier. Empty maps to none. This keeps precedence fail-closed.
		if strings.TrimSpace(string(s)) == "" {
			return SourceNone
		}
		return SourceWeightMetadata
	}
}

func unknownReason(declared string) string {
	s := strings.TrimSpace(declared)
	if s == "" {
		return "no licence evidence"
	}
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return fmt.Sprintf("no registry licence matches %q", s)
}

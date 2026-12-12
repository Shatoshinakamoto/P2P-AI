// File: P2P-AI-Nodes/Go/internal/node/nexus_receipt.go (ADR-061 NI1: NEXUS answer receipts)
// Purpose: reads a small allow-list of NEXUS Engine response headers (proxy and native runtime) into a receipt that
//
//	the node reports in the completed event as `nexus_receipt`, next to the token ledger `nexus_tokens`. The gateway
//	shows it to the job's own key (turn inspector in the chat app).
//
// Inputs: response headers of the local NEXUS proxy or runtime (trusted process, but parsed as untrusted text).
// Outputs: map with at most six fields: execution_mode, runtime_mode, quality_tier (short lower-case words),
//
//	prefix_hash (64 hex), elapsed_ms, images_deduped (whole numbers).
//
// Security controls:
//   - Allow-list only: every other header is ignored; values must match a short pattern or be a whole number in
//     range, else the field is dropped (CWE-20). Header text is never logged (CWE-117).
//   - No node identity, address or session id is ever part of the receipt (CWE-200).
//   - Backend chunks cannot carry their own `nexus_receipt` (withoutNexusTokens and the Nexus paths delete it), so
//     only these validated headers fill it (CWE-345).
//
// Dependencies: Go standard library only.
package node

import (
	"net/http"
	"regexp"
	"strconv"
)

// nexusReceiptKey is the completed-event field with the NEXUS answer receipt (ADR-061 NI1).
const nexusReceiptKey = "nexus_receipt"

var (
	nexusReceiptWord = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,23}$`)
	nexusReceiptHex  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// maxNexusReceiptMs caps elapsed_ms (one day); maxNexusReceiptCount caps images_deduped.
const (
	maxNexusReceiptMs    = 86_400_000
	maxNexusReceiptCount = 100_000
)

// nexusReceipt reads the receipt headers; nil when none of them is present and valid.
//
// Security: each value is checked against its own pattern or range; nothing else is read (CWE-20).
func nexusReceipt(h http.Header) map[string]any {
	raw := map[string]any{}
	for field, hdr := range map[string]string{"execution_mode": "X-Nexus-Execution-Mode", "runtime_mode": "X-Nexus-Runtime-Mode",
		"quality_tier": "X-Nexus-Quality-Tier", "prefix_hash": "X-Nexus-Prefix-Hash"} {
		if v := h.Get(hdr); v != "" {
			raw[field] = v
		}
	}
	for field, hdr := range map[string]string{"elapsed_ms": "X-Nexus-Elapsed-Ms", "images_deduped": "X-Nexus-Vision-Images-Deduped"} {
		if v := h.Get(hdr); v != "" && len(v) <= 10 {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				raw[field] = n
			}
		}
	}
	return checkNexusReceipt(raw)
}

// checkNexusReceipt keeps only valid receipt fields (words, 64-hex hash, whole numbers in range); nil when none is
// left. Used on the headers and again before the completed event is sent.
func checkNexusReceipt(m map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"execution_mode", "runtime_mode", "quality_tier"} {
		if s, ok := m[k].(string); ok && nexusReceiptWord.MatchString(s) {
			out[k] = s
		}
	}
	if s, ok := m["prefix_hash"].(string); ok && nexusReceiptHex.MatchString(s) {
		out["prefix_hash"] = s
	}
	for k, hi := range map[string]int64{"elapsed_ms": maxNexusReceiptMs, "images_deduped": maxNexusReceiptCount} {
		if n, ok := m[k].(int64); ok && n >= 0 && n <= hi {
			out[k] = n
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

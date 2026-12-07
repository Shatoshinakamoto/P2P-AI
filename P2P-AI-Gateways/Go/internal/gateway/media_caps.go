// media_caps.go -- reads an attached node's media offer from its capabilities (ADR-062 MJ1/MJ2).
//
// Purpose: a node whose local NEXUS runtime makes media reports
//
//	"media": {"v": 1, "kinds": ["image", "speech"], "signing_key": {"alg": "ed25519", "key_id": "<16 hex>", "public_key": "<64 hex>"}}
//
// in its authenticated capabilities report (P2P-AI-Nodes/Go/internal/node/media_job.go). The gateway keeps the
// allow-listed kinds and the 32-byte key; media_mark.go accepts only marks signed with that key.
//
// Inputs: the node's capabilities value (untrusted shape). Outputs: kinds and key, or nil, nil.
// Security controls: strict types and an allow-list (CWE-20); the key id must match the key (NEXUS's id rule), so a
// typo cannot pin the wrong key; a node with no valid key gets no media work (fail closed). The key only narrows
// which outputs are accepted: it grants the node nothing (NIST AC-6).
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/ed25519"
	"encoding/hex"
)

// mediaCapsOf returns the kinds (image, speech, music; at most 4, no repeats) and the signing key of a node's
// `media` capability, or nil, nil when anything is off.
func mediaCapsOf(v any) ([]string, []byte) {
	m, isMap := v.(Map)
	if !isMap {
		return nil, nil
	}
	if ver, _ := m["v"].(float64); ver != 1 {
		return nil, nil
	}
	list, _ := m["kinds"].([]any)
	if len(list) == 0 || len(list) > len(mediaKnownKinds) {
		return nil, nil
	}
	var kinds []string
	for _, x := range list {
		s, _ := x.(string)
		if _, known := mediaFormat[s]; !known || contains(kinds, s) {
			return nil, nil
		}
		kinds = append(kinds, s)
	}
	k, isKey := m["signing_key"].(map[string]any)
	if !isKey {
		return nil, nil
	}
	alg, _ := k["alg"].(string)
	id, _ := k["key_id"].(string)
	pub, _ := k["public_key"].(string)
	if alg != "ed25519" || !mediaHex16.MatchString(id) || !mediaHex64.MatchString(pub) {
		return nil, nil
	}
	b, err := hex.DecodeString(pub)
	if err != nil || len(b) != ed25519.PublicKeySize || mediaKeyID(b) != id {
		return nil, nil
	}
	return kinds, b
}

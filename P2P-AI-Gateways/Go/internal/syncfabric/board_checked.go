package syncfabric

// board_checked.go — the checked edges of a board for NR-11 step 2 (shared boards between gateways): decoding a
// board that came from another machine, merging it with every cap and allow-list applied, a canonical digest, and
// opening a signed envelope without the in-memory replay book (the caller keeps its own sequence numbers).
//
// Inputs: board JSON and envelopes from federation members or the hub (untrusted until checked).
// Security: size cap before decoding (CWE-400); ids, field names, tags, values and timestamps allow-listed or
// bounded before anything is merged (CWE-20); a timestamp further ahead than the caller's limit is refused, so a
// writer cannot pin a field forever with a far-future write (CWE-345); signatures use the same domain-separated
// bytes as Seal (CWE-347). Board text stays untrusted data: callers frame it as notes in prompts (OWASP LLM01).
// Dependencies: Go standard library only.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// MaxBoardBytes bounds one encoded board (CWE-400). It is below MaxPayload so a board always fits one envelope.
const MaxBoardBytes = 256 << 10

// MaxTagLen bounds an OR-Set add tag (writer id plus an HLC reading fits easily).
const MaxTagLen = 160

// ErrBoardTooLarge is returned for an encoded board over MaxBoardBytes.
var ErrBoardTooLarge = errors.New("syncfabric: board too large")

// DecodeBoard parses an encoded board. Unknown fields are refused and nil maps are normalised, so a decoded board
// is safe to merge and digests the same as the board it was encoded from.
func DecodeBoard(raw []byte) (*Board, error) {
	if len(raw) > MaxBoardBytes {
		return nil, ErrBoardTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // SECURITY: closed shape (CWE-20)
	b := NewBoard()
	if err := dec.Decode(b); err != nil || dec.More() {
		return nil, ErrBadEnvelope
	}
	if b.Tasks == nil {
		b.Tasks = NewORSet()
	}
	if b.Tasks.Adds == nil {
		b.Tasks.Adds = map[string]map[string]bool{}
	}
	if b.Tasks.Tombstones == nil {
		b.Tasks.Tombstones = map[string]bool{}
	}
	if b.Fields == nil {
		b.Fields = map[string]map[string]*LWW{}
	}
	return b, nil
}

// Encode returns the board's canonical JSON (Go sorts map keys, so equal states encode to equal bytes).
func (b *Board) Encode() ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxBoardBytes {
		return nil, ErrBoardTooLarge
	}
	return raw, nil
}

// Digest returns the hex SHA-256 of the canonical encoding ("" when the board is over the cap).
func (b *Board) Digest() string {
	raw, err := b.Encode()
	if err != nil {
		return ""
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// validStamp reports whether ts may be merged: a real writer id and a wall time no later than maxWall.
func validStamp(ts Timestamp, maxWall int64) bool {
	return ts.Wall >= 0 && ts.Wall <= maxWall && ts.Node != "" && len(ts.Node) <= MaxNodeIDLen
}

// MergeChecked folds a board from another machine in, skipping every entry that fails a check, and returns how many
// entries were skipped. maxWall is the latest wall time (ms) accepted, normally now plus the allowed clock drift.
//
// Security: element ids and field names use the board allow-list, tags and values are bounded, and timestamps must
// not be ahead of maxWall (CWE-20, CWE-345). The caps of ORSet and Board still apply during the merge (CWE-400).
func (b *Board) MergeChecked(o *Board, maxWall int64) (skipped int) {
	if o == nil || o.Tasks == nil {
		return 0
	}
	clean := NewBoard()
	for tag := range o.Tasks.Tombstones {
		if tag == "" || len(tag) > MaxTagLen {
			skipped++
			continue
		}
		clean.Tasks.Tombstones[tag] = true
	}
	for elem, tags := range o.Tasks.Adds {
		if !idRe.MatchString(elem) {
			skipped++
			continue
		}
		for tag, live := range tags {
			if !live || tag == "" || len(tag) > MaxTagLen {
				skipped++
				continue
			}
			if clean.Tasks.Adds[elem] == nil {
				clean.Tasks.Adds[elem] = map[string]bool{}
			}
			clean.Tasks.Adds[elem][tag] = true
		}
	}
	for id, fs := range o.Fields {
		for field, r := range fs {
			if r == nil || !idRe.MatchString(id) || !idRe.MatchString(field) || len(r.Value) > MaxValueLen ||
				!validStamp(r.At, maxWall) {
				skipped++
				continue
			}
			if clean.Fields[id] == nil {
				clean.Fields[id] = map[string]*LWW{}
			}
			clean.Fields[id][field] = &LWW{Value: r.Value, At: r.At}
		}
	}
	b.Merge(clean)
	return skipped
}

// Open checks e's shape and its signature by pub. Unlike Verifier.Accept it keeps no sequence book: the caller
// compares e.Seq with its own record (the hub keeps one per member, a member one per hub session).
func Open(e *Envelope, pub ed25519.PublicKey) error {
	if e == nil || e.Writer == "" || len(e.Writer) > MaxNodeIDLen || len(e.Topic) > 128 || e.Seq == 0 {
		return ErrBadEnvelope
	}
	if len(e.Payload) > MaxPayload {
		return ErrTooLarge
	}
	if len(pub) != ed25519.PublicKeySize || len(e.Sig) != ed25519.SignatureSize || !ed25519.Verify(pub, signedBytes(e), e.Sig) {
		return ErrBadSignature
	}
	return nil
}

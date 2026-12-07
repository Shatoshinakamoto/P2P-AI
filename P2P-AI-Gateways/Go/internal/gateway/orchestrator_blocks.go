// File: orchestrator_blocks.go
// Purpose: the Dev-Orchestrator's key blocks outlive a restart, and its owner can lift a block or free a slot
// (ADR-039 follow-up to M3c/M4, docs/features/dev-orchestrator.md section 2.8).
//
//   - GATEWAY_ORCH_BLOCKS_FILE (optional; empty = blocks live in memory only, as before): an owner-only JSON file with
//     the live blocks (peer id, fixed reason, when, until when; "until" empty = until the owner lifts it). Read once at
//     start; rewritten (0600 temp file, fsync, rename) after every change.
//   - POST /v1/admin/orchestrator/slots/unblock {"peer_id"}: lifts a block.
//   - POST /v1/admin/orchestrator/slots/release {"peer_id"}: frees a slot node's place for a waiting node; the node is
//     held back for the cool-down (orchCooldown) so it does not take the place straight back.
//
// Inputs and trust boundaries: the file is written only by this gateway but read back from disk, so every field is
// checked again (peer id shape, reason text, times, count, size). The admin routes take the admin key only.
// Outputs: the file, and the board's "blocked" list (peer ids are key hashes, reasons are gateway-built texts).
//
// Security controls:
//   - CWE-20 / CWE-502: strict decode (unknown fields refused, size and count bounds, exact shapes); a malformed file
//     stops the start instead of silently dropping blocks (fail closed, CWE-636).
//   - CWE-732 / CWE-377: written through writeFileAtomic (owner-only temp file, fsync, rename).
//   - CWE-770: at most orchBlockMax entries, as in memory; the file is at most 1 MiB.
//   - CWE-117: reasons are fixed texts built by the gateway; on load anything with control characters is refused.
//   - NIST AC-3 / AC-6: the admin routes need the full admin key; scoped observe/propose keys cannot call them.
//   - NIST AU-2: every unblock and release is logged with the peer id (a key hash) and noted on the board.
//
// Dependencies: Go standard library only.
package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"sort"
	"time"
)

const (
	// orchBlocksFileMax bounds the blocks file (4096 entries fit with room to spare).
	orchBlocksFileMax = 1 << 20
	// orchBlocksVersion is the file format version.
	orchBlocksVersion = 1
	// orchBlockedViewMax bounds the blocked list in the admin board answer.
	orchBlockedViewMax = 100
	// Fixed board notes for the owner's actions (CWE-117).
	orchNoteUnblocked = "unblocked by the owner"
	orchNoteReleased  = "released by the owner"
)

// orchWhyRe is the allowed shape of a stored reason: printable ASCII, 1-200 characters (the gateway's own texts).
var orchWhyRe = regexp.MustCompile(`^[ -~]{1,200}$`)

// orchBlockFile is the on-disk form of the block list.
type orchBlockFile struct {
	Version int            `json:"version"`
	Blocks  []orchBlockRec `json:"blocks"`
}

// orchBlockRec is one stored block. Until is RFC 3339, or "" for a block that lasts until the owner lifts it.
type orchBlockRec struct {
	PeerID string `json:"peer_id"`
	Why    string `json:"why"`
	At     string `json:"at"`
	Until  string `json:"until"`
}

// loadOrchBlocks reads the blocks file. A missing file (or an empty path) is no blocks. Blocks that already ended at
// now are dropped.
// Security: any malformed content is an error, so the gateway refuses to start rather than forget a block (CWE-636).
func loadOrchBlocks(path string, now time.Time) (map[string]orchBlock, error) {
	out := map[string]orchBlock{}
	if path == "" {
		return out, nil
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// SECURITY: read at most one byte past the limit so an oversized file is refused, not truncated (CWE-400).
	raw, err := io.ReadAll(io.LimitReader(f, orchBlocksFileMax+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > orchBlocksFileMax {
		return nil, fmt.Errorf("file is larger than %d bytes", orchBlocksFileMax)
	}
	var doc orchBlockFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields() // SECURITY: exact shape only (CWE-20)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not a valid blocks file: %w", err)
	}
	if dec.More() {
		return nil, errors.New("not a valid blocks file: trailing data")
	}
	if doc.Version != orchBlocksVersion {
		return nil, fmt.Errorf("unsupported version %d", doc.Version)
	}
	if len(doc.Blocks) > orchBlockMax {
		return nil, fmt.Errorf("more than %d blocks", orchBlockMax)
	}
	for i, r := range doc.Blocks {
		// SECURITY: every field is checked again; the file is data from disk (CWE-20, CWE-117).
		if !peerIDRe.MatchString(r.PeerID) || !orchWhyRe.MatchString(r.Why) {
			return nil, fmt.Errorf("block %d: bad peer_id or why", i)
		}
		if _, dup := out[r.PeerID]; dup {
			return nil, fmt.Errorf("block %d: peer_id listed twice", i)
		}
		at, err := time.Parse(time.RFC3339, r.At)
		if err != nil {
			return nil, fmt.Errorf("block %d: bad at", i)
		}
		until := orchBlockForever
		if r.Until != "" {
			if until, err = time.Parse(time.RFC3339, r.Until); err != nil {
				return nil, fmt.Errorf("block %d: bad until", i)
			}
			if !now.Before(until) {
				continue // it already ended
			}
		}
		out[r.PeerID] = orchBlock{until: until, at: at, why: r.Why}
	}
	return out, nil
}

// blockRecsLocked returns the live blocks in file form, sorted by peer id (stable files, easy review).
func (b *orchBoard) blockRecsLocked(now time.Time) []orchBlockRec {
	recs := make([]orchBlockRec, 0, len(b.blocked))
	for id, x := range b.blocked {
		if !now.Before(x.until) {
			continue
		}
		r := orchBlockRec{PeerID: id, Why: x.why, At: x.at.UTC().Format(time.RFC3339)}
		if x.until != orchBlockForever {
			r.Until = x.until.UTC().Format(time.RFC3339)
		}
		recs = append(recs, r)
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].PeerID < recs[j].PeerID })
	return recs
}

// saveSlotBlocks writes the live blocks to GATEWAY_ORCH_BLOCKS_FILE (no-op without one). Call it without a.mu held.
// saveMu orders the writers and the snapshot is taken under it, so the last write always holds the newest list.
// A failed write is logged and retried with the next change; the blocks stay in force in memory.
func (a *nodeAttach) saveSlotBlocks() {
	if a.slots == nil || a.slots.file == "" {
		return
	}
	a.slots.saveMu.Lock()
	defer a.slots.saveMu.Unlock()
	a.mu.Lock()
	recs := a.slots.blockRecsLocked(a.now())
	a.mu.Unlock()
	raw, err := json.MarshalIndent(orchBlockFile{Version: orchBlocksVersion, Blocks: recs}, "", "  ")
	if err == nil {
		err = writeFileAtomic(a.slots.file, append(raw, '\n')) // SECURITY: 0600 temp file, fsync, rename (CWE-732, CWE-377)
	}
	if err != nil {
		// The path is the operator's own setting; the error text carries no node data (CWE-532).
		log.Printf("node attach: saving GATEWAY_ORCH_BLOCKS_FILE failed (%v); blocks stay in force in memory", err)
	}
}

// blockedViewLocked lists live blocks for the admin board, newest first, at most orchBlockedViewMax.
func (b *orchBoard) blockedViewLocked(now time.Time) []Map {
	type row struct {
		id string
		x  orchBlock
	}
	rows := []row{}
	for id, x := range b.blocked {
		if now.Before(x.until) {
			rows = append(rows, row{id, x})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].x.at.Equal(rows[j].x.at) {
			return rows[i].x.at.After(rows[j].x.at)
		}
		return rows[i].id < rows[j].id
	})
	if len(rows) > orchBlockedViewMax {
		rows = rows[:orchBlockedViewMax]
	}
	out := make([]Map, 0, len(rows))
	for _, r := range rows {
		until := ""
		if r.x.until != orchBlockForever {
			until = r.x.until.UTC().Format(time.RFC3339)
		}
		out = append(out, Map{"peer_id": r.id, "reason": r.x.why, "at": r.x.at.UTC().Format(time.RFC3339), "until": until})
	}
	return out
}

// slotUnblock lifts the block on id. Returns false when id had no live block.
// Security: caller must hold the full admin key (server.go); id must match peerIDRe (checked by the caller).
func (a *nodeAttach) slotUnblock(id string) bool {
	now := a.now()
	a.mu.Lock()
	x, ok := a.slots.blocked[id]
	if !ok || !now.Before(x.until) {
		delete(a.slots.blocked, id)
		a.mu.Unlock()
		return false
	}
	delete(a.slots.blocked, id)
	a.slots.noteLocked(id, orchNoteUnblocked, now)
	a.mu.Unlock()
	// NIST AU-2: an owner's change to who may enroll. id is a key hash that passed peerIDRe.
	log.Printf("node attach: admin unblocked slot peer %s", id)
	a.saveSlotBlocks()
	return true
}

// slotRelease frees the place of slot node id for a waiting node, ends its session and holds it back for
// orchCooldown. Returns false when id is not on the slot board.
// Security: caller must hold the full admin key (server.go); id must match peerIDRe (checked by the caller).
func (a *nodeAttach) slotRelease(id string) bool {
	now := a.now()
	a.mu.Lock()
	if _, ok := a.slots.entries[id]; !ok {
		a.mu.Unlock()
		return false
	}
	delete(a.slots.entries, id)
	// The cool-down keeps the node from taking its place straight back when it reconnects.
	a.slots.blockLocked(id, orchNoteReleased, now, now.Add(orchCooldown))
	a.slots.noteLocked(id, orchNoteReleased, now)
	changed := a.promoteLocked(now)
	a.mu.Unlock()
	log.Printf("node attach: admin released slot peer %s", id) // NIST AU-2; id passed peerIDRe
	a.endSlotSession(id)
	a.slotApply(changed)
	a.saveSlotBlocks()
	return true
}

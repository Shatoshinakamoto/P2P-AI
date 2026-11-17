package node

// workspace_prune.go deletes the workspace copies this node holds that its gateway no longer
// lists (MASTER-TODO section 4, slice D2a; guide docs/features/node-workspace-sync.md,
// section "Keep-list"; NODE-SPEC section 3.4).
//
// Command (Go node extension, signed like every command, sent once per gateway session):
//
//	workspace_prune {keep:[workspace ids], origin}
//
// The node deletes every copy that workspace_materialize made (a folder prj-<32 hex>, its
// .meta-prj-<id>.json manifest, its snapshot store .snap-prj-<id>, its file history .hist-prj-<id>.jsonl
// (file_history.go) and any hidden .sync-/.old-
// leftovers) whose id is not in
// keep. Other workspaces (for example job workspaces from workspace_acquire, whose ids are
// random hex) are never touched.
//
// Inputs / trust boundaries: the command is Ed25519-signed by the trusted gateway and
// policy-checked (op WORKSPACE) before this file runs; the keep-list is still validated
// here, and an invalid list deletes nothing (fail safe).
//
// SECURITY controls:
//   - Data minimization: copies of projects deleted or moved while this node was away are
//     removed (NIST SP 800-53 SI-12).
//   - Only names that workspace sync creates are candidates, matched by a fixed pattern on
//     directory entries of workspace_root itself; nothing outside it is reached (CWE-22).
//   - A copy being built or dropped (its sync lock is held) is skipped, never removed
//     under it (CWE-362).
//   - Bounded: at most maxKeepList ids; errors are fixed codes and messages (CWE-770, CWE-209).
//
// Dependencies: Go standard library only.

import (
	"log"
	"os"
	"path/filepath"
	"regexp"
)

const (
	// workspacePruneFeature is advertised in capabilities under "workspace.features".
	workspacePruneFeature = "prune_v1"
	// maxKeepList bounds the keep-list of one command (the gateway sends no more).
	maxKeepList = 10000
)

var (
	// syncCopyIDRe is the id form workspace sync gives a project copy.
	syncCopyIDRe = regexp.MustCompile(`^prj-[0-9a-f]{32}$`)
	// syncEntryRe matches the names under workspace_root that belong to a copy: the folder,
	// its manifest (and a temporary one), the hidden build and swap folders, its
	// snapshot store and its file history.
	syncEntryRe = regexp.MustCompile(`^(?:(prj-[0-9a-f]{32})|\.meta-(prj-[0-9a-f]{32})\.json(?:\.tmp-[0-9a-f]{16})?|\.(?:sync|old)-(prj-[0-9a-f]{32})-[0-9a-f]{16}|\.snap-(prj-[0-9a-f]{32})|\.hist-(prj-[0-9a-f]{32})\.jsonl(?:\.tmp)?)$`)
)

// pruneWorkspaces runs workspace_prune and returns the result fields.
func (n *Node) pruneWorkspaces(body map[string]any) (map[string]any, error) {
	m := n.Workspaces
	raw, ok := body["keep"].([]any)
	if !ok {
		return nil, failSync("invalid_argument", "keep must be a list")
	}
	if len(raw) > maxKeepList {
		return nil, failSync("invalid_argument", "keep list too long")
	}
	keep := make(map[string]bool, len(raw))
	for _, v := range raw {
		id, _ := v.(string)
		// SECURITY: a malformed entry means the gateway and node disagree; delete nothing.
		if !syncCopyIDRe.MatchString(id) {
			return nil, failSync("invalid_argument", "invalid workspace id in keep list")
		}
		keep[id] = true
	}
	entries, err := os.ReadDir(m.rootPath)
	if err != nil {
		return nil, failSync("internal", "workspace prune failed")
	}
	// Collect the ids of copies present in any form.
	present := map[string]bool{}
	for _, e := range entries {
		g := syncEntryRe.FindStringSubmatch(e.Name())
		if g == nil {
			continue
		}
		for _, id := range g[1:] {
			if id != "" {
				present[id] = true
			}
		}
	}
	removed, kept, busy := 0, 0, 0
	for id := range present {
		if keep[id] {
			kept++
			continue
		}
		release, ok := lockWorkspace(m, id)
		if !ok {
			busy++ // being built or dropped right now; the next prune handles it
			continue
		}
		cleanSyncLeftovers(m.rootPath, id)
		dropSnapshots(m.rootPath, id)
		dropHistory(m.rootPath, id)
		errDir := os.RemoveAll(filepath.Join(m.rootPath, id))
		errMeta := os.Remove(filepath.Join(m.rootPath, ".meta-"+id+".json"))
		release()
		if errDir != nil || (errMeta != nil && !os.IsNotExist(errMeta)) {
			log.Printf("workspace sync: copy %s could not be fully removed", id)
			continue
		}
		m.mu.Lock()
		delete(m.workspaces, id)
		m.mu.Unlock()
		removed++
	}
	log.Printf("workspace sync: prune removed %d copy(ies), kept %d, skipped %d busy", removed, kept, busy)
	return map[string]any{"removed": removed, "kept": kept, "busy": busy}, nil
}

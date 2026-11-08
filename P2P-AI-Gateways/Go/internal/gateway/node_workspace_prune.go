// node_workspace_prune.go sends each attaching Go node the list of workspace copies it may
// keep (MASTER-TODO section 4, slice D2a; guide docs/features/node-workspace-sync.md,
// section "Keep-list"; NODE-SPEC section 3.4 workspace_prune).
//
// Why: workspace_drop reaches only a node that is attached when its project is deleted or
// moved. A node that was offline then, or that held a copy before the project moved to
// another node, would keep those files on a contributor's machine. Each time a node starts
// a session and reports capabilities, the gateway now sends it a signed workspace_prune
// command listing the copies it sent to that node; the node deletes every other copy that
// workspace sync made (folders named prj-<id>), and never touches job workspaces.
//
// Inputs / trust boundaries: the peer's capabilities are node claims; only the advertised
// feature decides whether the command is sent. The keep-list comes from the gateway's own
// copy state, never from the node.
//
// SECURITY controls:
//   - Data minimization: copies of deleted or moved projects are removed from nodes when
//     they next attach (NIST SP 800-53 SI-12, CISA Secure by Design).
//   - Fail safe for the user's data: the keep-list is computed under the same lock that
//     starts copies, so a copy being started is always listed and never pruned (CWE-362).
//   - Bounded: at most maxKeepList ids per command; a longer list is not sent (the node
//     would refuse it) and is logged (CWE-770).
//   - Sent once per node session and only to nodes that advertise "prune_v1".
//
// Dependencies: Go standard library only.
package gateway

import (
	"log"
	"sort"
)

const (
	// workspacePruneFeature is the capability a node advertises when it understands
	// workspace_prune.
	workspacePruneFeature = "prune_v1"
	// maxKeepList bounds the keep-list of one command (the Go node accepts the same).
	maxKeepList = 10000
)

// sendKeepList queues a workspace_prune command for a node that has just sent its
// capabilities. The list holds every workspace copy this gateway has sent to the node, in
// any state; the node deletes its other prj- copies.
func (a *nodeAttach) sendKeepList(p *attachedPeer) {
	a.wsync.mu.Lock()
	defer a.wsync.mu.Unlock()
	ids := make([]string, 0)
	for _, s := range a.wsync.projects {
		if s.PeerID == p.peerID {
			ids = append(ids, s.WorkspaceID)
		}
	}
	sort.Strings(ids)
	a.mu.Lock()
	defer a.mu.Unlock()
	// Only the current session of this peer, once, and only when it understands the command.
	if p.keepSent || a.peers[p.peerID] != p || !hasWorkspaceFeature(p, workspacePruneFeature) {
		return
	}
	p.keepSent = true
	if len(ids) > maxKeepList {
		log.Printf("workspace sync: keep-list for peer %s not sent (%d copies, limit %d)", p.peerID, len(ids), maxKeepList)
		return
	}
	keep := make([]any, len(ids))
	for i, id := range ids {
		keep[i] = id
	}
	if _, _, queued := a.enqueueLocked(p, "workspace_prune", Map{"keep": keep, "origin": "public"}, false); !queued {
		p.keepSent = false // the queue was full; try again with the next capabilities report
		return
	}
	log.Printf("workspace sync: keep-list of %d copy(ies) sent to peer %s", len(ids), p.peerID)
}

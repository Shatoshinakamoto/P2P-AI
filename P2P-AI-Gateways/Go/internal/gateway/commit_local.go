package gateway

// commit_local.go -- git_commit mode "local" (docs/features/git-commit-tool.md): a checkpoint that asks the person's
// own IDE or desktop app to make the commit in their own repository.
//
//	GET  /v1/projects/{id}/checkpoints[?local=pending]          checkpoints, newest first           (viewer)
//	POST /v1/projects/{id}/checkpoints/{checkpoint id}/local    {state, commit?, note?}            (editor)
//
// How it works: git_commit {mode: "local"} saves the checkpoint with Local "pending". The app lists the pending
// checkpoints, shows the message and the patch (commit_patch.go), and only after the person says yes applies the
// patch with its own fixed `git apply --index` and `git commit -F -` in the folder the person opened. It then
// reports the outcome here: committed (with the commit id), rejected (the person said no) or failed.
//
// Inputs / trust boundaries: the report comes from a client app with an editor key (untrusted input); the state is
// an allow-list, the commit id a hex pattern, the note bounded and cleaned. The gateway never sends the app a
// command: the app's git steps are its own fixed code.
//
// SECURITY:
//   - Access: listing is viewer, reporting editor (OWASP API1, API5; NIST AC-3); checked by ProjectStore.
//   - A report is accepted once, only for a pending checkpoint (no rewriting a recorded outcome; CWE-362, CWE-841):
//     the check and the write are one Update under the project's lock.
//   - Allow-list validation of state, commit id (40 or 64 hex, git SHA-1 or SHA-256 object names) and note
//     (UTF-8, at most 500 bytes, control characters removed) (CWE-20, CWE-93).
//   - Audit record of the outcome (NIST AU-2): key, project, checkpoint, state; never the note or the message.
//
// Dependencies: standard library only.

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	localPending   = "pending"
	localCommitted = "committed"
	localRejected  = "rejected"
	localFailed    = "failed"
	localMaxNote   = 500
)

var (
	checkpointLocalRe  = regexp.MustCompile(`^/checkpoints/([0-9a-f]{32})/local$`)
	gitObjectIDRe      = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	errLocalNotPending = errors.New("checkpoint is not waiting for a local commit")
	errNoCheckpoint    = errors.New("checkpoint not found")
)

// listCheckpoints serves GET /v1/projects/{id}/checkpoints[?local=pending] (viewer): the checkpoints, newest first.
func (g *Gateway) listCheckpoints(w http.ResponseWriter, r *http.Request, k *APIKey, id string) *apiErr {
	q := r.URL.Query().Get("local")
	// SECURITY: allow-list of filters (CWE-20).
	if q != "" && q != localPending && q != localCommitted && q != localRejected && q != localFailed {
		return newErr(400, "local must be pending, committed, rejected or failed", "invalid_request")
	}
	pr, _, err := g.projects.Get(k.ID, id)
	if err != nil {
		return projectErr(err)
	}
	data := []Map{}
	for i := len(pr.Snapshots) - 1; i >= 0; i-- {
		s := pr.Snapshots[i]
		if s.Kind != snapshotKindCheckpoint || (q != "" && s.Local != q) {
			continue
		}
		m := snapshotResponse(s)
		m["patch_url"] = "/v1/projects/" + pr.ID + "/checkpoints/" + s.ID + "/patch"
		data = append(data, m)
	}
	return ok(w, Map{"object": "list", "data": data})
}

// localNote checks and cleans the optional note of a report.
func localNote(v any) (string, bool) {
	if v == nil {
		return "", true
	}
	s, isStr := v.(string)
	if !isStr || len(s) > localMaxNote || !utf8.ValidString(s) {
		return "", false
	}
	// SECURITY: one line of printable text (CWE-93, CWE-150).
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s), true
}

// reportLocalCommit serves POST /v1/projects/{id}/checkpoints/{cid}/local (editor): the app's outcome.
func (g *Gateway) reportLocalCommit(w http.ResponseWriter, r *http.Request, k *APIKey, id, cid string) *apiErr {
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	for key := range b {
		if key != "state" && key != "commit" && key != "note" {
			return newErr(400, "takes state, commit and note only", "invalid_request")
		}
	}
	state, _ := b["state"].(string)
	commit, _ := b["commit"].(string)
	switch state {
	case localCommitted:
		if !gitObjectIDRe.MatchString(commit) {
			return newErr(400, "commit must be the new commit's id (40 or 64 lowercase hex)", "invalid_request")
		}
	case localRejected, localFailed:
		if b["commit"] != nil {
			return newErr(400, "commit is only for state committed", "invalid_request")
		}
	default:
		return newErr(400, "state must be committed, rejected or failed", "invalid_request")
	}
	note, good := localNote(b["note"])
	if !good {
		return newErr(400, "note must be text of at most 500 bytes", "invalid_request")
	}
	var out SnapshotMeta
	_, err := g.projects.Update(k.ID, id, roleEditor, func(p *Project) error {
		for i := range p.Snapshots {
			s := &p.Snapshots[i]
			if s.ID != cid || s.Kind != snapshotKindCheckpoint {
				continue
			}
			if s.Local != localPending {
				return errLocalNotPending
			}
			s.Local, s.LocalCommit, s.LocalNote = state, commit, note
			s.LocalAt, s.LocalBy = time.Now().Unix(), k.ID
			out = *s
			return nil
		}
		return errNoCheckpoint
	})
	switch {
	case errors.Is(err, errLocalNotPending):
		return newErr(409, "this checkpoint is not waiting for a local commit", "failed_precondition")
	case errors.Is(err, errNoCheckpoint):
		return newErr(404, "checkpoint not found", "not_found")
	case err != nil:
		return projectErr(err)
	}
	// SECURITY: audit record (NIST AU-2); ids and the fixed state only.
	log.Printf("workspace commit: key %s reported local %s for checkpoint %s of project %s", k.ID, state, cid, id)
	return ok(w, snapshotResponse(out))
}

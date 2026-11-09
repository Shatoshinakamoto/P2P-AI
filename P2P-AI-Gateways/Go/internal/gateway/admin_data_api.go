// admin_data_api.go gives operators the data-lifecycle controls of MASTER-TODO section 4
// (slice H1, the gateway part of slice H; guide docs/features/retention-and-data-deletion.md):
//
//	GET    /v1/admin/keys/{key_id}/data       what a key owns: files, artifacts, upload sessions, projects, memberships
//	DELETE /v1/admin/keys/{key_id}/data       delete all of it (works for deleted keys too)
//	GET    /v1/admin/projects                 every project (?owner=, ?orphaned=1, ?limit=, ?offset=), metadata only
//	POST   /v1/admin/projects/{id}/owner      {owner_key_id}: give a project to another user key
//
// Why: deleting an API key revokes access but leaves its files, upload sessions and
// projects behind with no one able to manage them. These routes let an operator see and
// remove that data (data minimization, erasure requests) or move a project to a new owner
// before purging.
//
// Inputs / trust boundaries: admin key only (g.auth with admin=true); key ids and project
// ids are checked against fixed patterns before any lookup.
//
// SECURITY controls:
//   - Admin-only (NIST AC-3, AC-6); every purge and transfer is logged with ids and counts,
//     never file names or contents (NIST AU-2, AU-3; CWE-532).
//   - Purge deletes content files, not just index entries, and reports what it could not
//     remove instead of claiming success (fail safe; NIST MP-6 intent, SI-12).
//   - Listings return metadata only, bounded by limit (CWE-400).
//   - A transfer target must be an existing user key; the admin key and pseudo-owners
//     cannot own projects through this route (NIST AC-6).
//
// Dependencies: Go standard library only.
package gateway

import (
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var (
	adminKeyDataRe      = regexp.MustCompile(`^/v1/admin/keys/(k[0-9a-f]{10}|admin-root)/data$`)
	adminProjectOwnerRe = regexp.MustCompile(`^/v1/admin/projects/([0-9a-f]{32})/owner$`)
)

// isAdminDataRoute reports whether p belongs to this file's handler.
func isAdminDataRoute(p string) bool {
	return p == "/v1/admin/projects" || strings.HasPrefix(p, "/v1/admin/projects/") ||
		(strings.HasPrefix(p, "/v1/admin/keys/") && strings.HasSuffix(p, "/data"))
}

// handleAdminData dispatches the routes in the file header.
func (g *Gateway) handleAdminData(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if _, e := g.auth(ip, r, true); e != nil {
		return e
	}
	if g.AttachmentStore == nil || g.projects == nil {
		return newErr(503, "file storage unavailable", "service_unavailable")
	}
	p, m := r.URL.Path, r.Method
	if sm := adminKeyDataRe.FindStringSubmatch(p); sm != nil {
		switch m {
		case http.MethodGet:
			return ok(w, g.keyDataSummary(sm[1]))
		case http.MethodDelete:
			return g.purgeKeyData(w, sm[1])
		}
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	if p == "/v1/admin/projects" {
		if m != http.MethodGet {
			return newErr(405, "method not allowed", "method_not_allowed")
		}
		return g.adminListProjects(w, r)
	}
	if sm := adminProjectOwnerRe.FindStringSubmatch(p); sm != nil {
		if m != http.MethodPost {
			return newErr(405, "method not allowed", "method_not_allowed")
		}
		return g.transferProject(w, r, sm[1])
	}
	// A malformed key id or project id under these prefixes.
	return newErr(404, "not found", "not_found")
}

// keyDataSummary describes everything owner holds on this replica.
func (g *Gateway) keyDataSummary(owner string) Map {
	files, bytes := g.AttachmentStore.OwnerStats(owner)
	var sessions int
	var reserved int64
	if g.uploads != nil {
		sessions, reserved = g.uploads.mgr.OwnerUsage(owner)
	}
	owned := make([]Map, 0)
	member := 0
	for _, pr := range g.projects.All() {
		if pr.OwnerKeyID == owner {
			owned = append(owned, Map{"id": pr.ID, "name": pr.Name, "file_count": len(pr.Files), "bytes": pr.bytes(),
				"member_count": len(pr.Members), "snapshot_count": len(pr.Snapshots)})
		}
		if _, isMember := pr.Members[owner]; isMember {
			member++
		}
	}
	return Map{"object": "key.data", "key_id": owner, "key_exists": g.Keys.lookup(owner) != nil,
		"files":           Map{"count": files, "bytes": bytes},
		"upload_sessions": Map{"count": sessions, "reserved_bytes": reserved},
		"projects_owned":  owned, "project_memberships": member,
		"quota_used_bytes": g.ownerUsedBytes(owner), "scope": "this replica"}
}

// purgeKeyData deletes everything owner holds on this replica: upload sessions, its own
// files and artifacts, the projects it owns with all their records, and its memberships.
func (g *Gateway) purgeKeyData(w http.ResponseWriter, owner string) *apiErr {
	var aborted, busy int
	if g.uploads != nil {
		var err error
		if aborted, busy, err = g.uploads.mgr.PurgeOwner(owner); err != nil {
			log.Printf("admin: upload index save failed during purge of key %s: %v", owner, err)
			return newErr(500, "purge failed; retry", "internal")
		}
	}
	projects, memberships, perr := g.projects.PurgeOwner(owner)
	// Records of the projects already removed from the store, and the key's own records.
	doomed := map[string]bool{owner: true}
	for _, pr := range projects {
		doomed[pr.recordOwner()] = true
		g.forgetProjectSync(pr.ID)    // and the node's copy, if one was made
		g.forgetProjectContext(pr.ID) // and its context pool (derived data)
	}
	files, bytes, failed := g.AttachmentStore.DeleteOwners(func(o string) bool { return doomed[o] })
	log.Printf("admin: purged data of key %s: %d file record(s), %d byte(s), %d upload session(s), %d project(s), %d membership(s); %d busy session(s), %d record(s) not removed",
		owner, files, bytes, aborted, len(projects), memberships, busy, failed)
	if perr != nil {
		log.Printf("admin: project store error during purge of key %s: %v", owner, perr)
	}
	complete := perr == nil && failed == 0 && busy == 0
	return ok(w, Map{"object": "key.data.purged", "key_id": owner, "complete": complete,
		"files_deleted": files, "bytes_freed": bytes, "upload_sessions_aborted": aborted, "upload_sessions_busy": busy,
		"projects_deleted": len(projects), "memberships_removed": memberships, "records_not_removed": failed,
		"project_store_error": perr != nil, "scope": "this replica"})
}

// adminListProjects lists project metadata for operators, newest first.
func (g *Gateway) adminListProjects(w http.ResponseWriter, r *http.Request) *apiErr {
	q := r.URL.Query()
	owner := q.Get("owner")
	if owner != "" && !memberKeyIDRe.MatchString(owner) && owner != "admin-root" {
		return newErr(400, "invalid owner key id", "invalid_request")
	}
	orphaned := q.Get("orphaned") == "1" || q.Get("orphaned") == "true"
	limit, offset := 200, 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			return newErr(400, "limit must be 1..1000", "invalid_request")
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return newErr(400, "offset must be 0 or more", "invalid_request")
		}
		offset = n
	}
	var matched []Map
	for _, pr := range g.projects.All() {
		exists := g.Keys.lookup(pr.OwnerKeyID) != nil
		if (owner != "" && pr.OwnerKeyID != owner) || (orphaned && exists) {
			continue
		}
		matched = append(matched, Map{"id": pr.ID, "object": "project", "name": pr.Name, "owner_key_id": pr.OwnerKeyID,
			"owner_exists": exists, "member_count": len(pr.Members), "version": pr.Version, "file_count": len(pr.Files),
			"bytes": pr.bytes(), "snapshot_count": len(pr.Snapshots), "session_count": len(pr.Sessions),
			"created_at": pr.CreatedAt, "updated_at": pr.UpdatedAt})
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := min(offset+limit, total)
	return ok(w, Map{"object": "list", "data": append([]Map{}, matched[offset:end]...), "total": total, "offset": offset, "limit": limit})
}

// transferProject gives a project to another existing user key.
func (g *Gateway) transferProject(w http.ResponseWriter, r *http.Request, id string) *apiErr {
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	to, _ := b["owner_key_id"].(string)
	// SECURITY: only an existing user key can own a project (NIST AC-6).
	if !memberKeyIDRe.MatchString(to) || g.Keys.lookup(to) == nil {
		return newErr(400, "owner_key_id must be an existing user key id", "invalid_request")
	}
	pr, prev, err := g.projects.Transfer(id, to)
	if err != nil {
		return projectErr(err)
	}
	log.Printf("admin: transferred project %s from key %s to key %s", id, prev, to)
	resp := projectResponse(pr, roleOwner)
	resp["previous_owner_key_id"] = prev
	return ok(w, resp)
}

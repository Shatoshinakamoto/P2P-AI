package gateway

import (
	"net/http"
	"regexp"
	"strings"
)

var workspaceIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (g *Gateway) handleWorkspaces(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if g.Workspaces == nil {
		return newErr(503, "workspace store unavailable", "service_unavailable")
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces":
		return g.createWorkspace(w, r, ip)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces":
		return g.listWorkspaces(w, r, ip)
	case r.Method == http.MethodGet && workspaceIDRe.MatchString(strings.TrimPrefix(r.URL.Path, "/v1/workspaces/")):
		return g.getWorkspace(w, r, ip)
	case r.Method == http.MethodDelete && workspaceIDRe.MatchString(strings.TrimPrefix(r.URL.Path, "/v1/workspaces/")):
		return g.deleteWorkspace(w, r, ip)
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
}

func (g *Gateway) createWorkspace(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	sessionID := strings.TrimSpace(str(b, "session_id"))
	if sessionID != "" && !sessionIDPattern.MatchString(sessionID) {
		return newErr(400, "invalid session_id", "invalid_request")
	}
	name := strings.TrimSpace(str(b, "name"))
	if len(name) > 128 || strings.ContainsAny(name, string([]rune("\x00\r\n"))) {
		return newErr(400, "invalid workspace name", "invalid_request")
	}
	model, _ := b["model"].(string)
	if len(model) > 256 {
		return newErr(400, "invalid model", "invalid_request")
	}
	rec, err := g.Workspaces.Acquire(k.ID, sessionID, name)
	if err != nil {
		return newErr(500, "unable to acquire workspace", "service_unavailable")
	}
	rec.Model = model
	if err := g.Workspaces.Touch(k.ID, rec.ID); err != nil {
		_ = err
	}
	return ok(w, workspaceResponse(rec))
}

func (g *Gateway) listWorkspaces(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	out := g.Workspaces.List(k.ID)
	data := make([]Map, 0, len(out))
	for i := range out {
		data = append(data, workspaceResponse(&out[i]))
	}
	return ok(w, Map{"object": "list", "data": data})
}

func (g *Gateway) getWorkspace(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/workspaces/")
	rec, err := g.Workspaces.Get(k.ID, id)
	if err != nil || rec == nil {
		return newErr(404, "workspace not found", "not_found")
	}
	if err := g.Workspaces.Touch(k.ID, id); err != nil {
		_ = err
	}
	return ok(w, workspaceResponse(rec))
}

func (g *Gateway) deleteWorkspace(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/workspaces/")
	if err := g.Workspaces.Delete(k.ID, id); err != nil {
		return newErr(404, "workspace not found", "not_found")
	}
	return ok(w, Map{"id": id, "object": "workspace.deleted", "deleted": true})
}

func str(m Map, k string) string {
	v, _ := m[k].(string)
	return v
}

func workspaceResponse(w *WorkspaceRecord) Map {
	return Map{
		"id":           w.ID,
		"object":       "workspace",
		"session_id":   w.SessionID,
		"name":         w.Name,
		"status":       w.Status,
		"model":        w.Model,
		"attachments":  w.Attachments,
		"artifact_ids": w.ArtifactIDs,
		"created_at":   w.CreatedUnix,
		"updated_at":   w.UpdatedUnix,
		"expires_at":   w.ExpiresUnix,
	}
}

func readJSONBodyMap(w http.ResponseWriter, r *http.Request, g *Gateway) (Map, *apiErr) {
	return g.readBody(w, r)
}

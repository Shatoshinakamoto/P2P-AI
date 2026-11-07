// attachments_api.go implements the first Gateway attachment lifecycle slice.
//
// This is deliberately only the public attachment API. Gateway-to-node transfer,
// workspace archive generation and persistent project memory are later slices
// that will build on these OpenAI-compatible file objects.
package gateway

import (
	"bufio"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var fileIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func fileContentRe(fileID string) string {
	return "/v1/files/" + fileID + "/content"
}

func (g *Gateway) files(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if g.AttachmentStore == nil {
		return newErr(503, "attachment store unavailable", "service_unavailable")
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/files":
		return g.listFiles(w, r, ip)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/files":
		return g.uploadFile(w, r, ip)
	case r.Method == http.MethodGet && fileIDRe.MatchString(strings.TrimPrefix(r.URL.Path, "/v1/files/")):
		id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
		return g.getFile(w, r, ip, id)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/files/") && strings.HasSuffix(r.URL.Path, "/content"):
		id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
		id = strings.TrimSuffix(id, "/content")
		return g.downloadFile(w, r, ip, id)
	case r.Method == http.MethodDelete && fileIDRe.MatchString(strings.TrimPrefix(r.URL.Path, "/v1/files/")):
		id := strings.TrimPrefix(r.URL.Path, "/v1/files/")
		return g.deleteFile(w, r, ip, id)
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
}

func (g *Gateway) listFiles(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			return newErr(400, "invalid limit", "invalid_request")
		}
		limit = n
	}
	items := g.AttachmentStore.List(k.ID)
	for i := range items {
		items[i].DiskPath = ""
	}
	// Newest first; random IDs cannot encode creation order.
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAtUnix > items[j].CreatedAtUnix })
	if len(items) > limit {
		items = items[:limit]
	}
	data := make([]Map, 0, len(items))
	for i := range items {
		data = append(data, attachmentResponse(&items[i]))
	}
	return ok(w, Map{"object": "list", "data": data})
}

func (g *Gateway) uploadFile(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	enforce := g.enforce(k)
	if enforce != nil {
		return enforce
	}
	// SECURITY: bound the total request body, not only the decoded file. Extra form
	// fields and multipart framing cannot enlarge the read beyond this budget.
	r.Body = http.MaxBytesReader(w, r.Body, g.Cfg.MaxAttachmentBytes+1024*1024)
	// SECURITY: ParseMultipartForm limits in-memory buffering; larger uploads spill
	// to temporary files owned by Go's multipart package and are not retained.
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return newErr(400, "invalid multipart upload", "invalid_request")
	}
	file, fh, err := r.FormFile("file")
	if err != nil {
		return newErr(400, "missing multipart file field", "invalid_request")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, g.Cfg.MaxAttachmentBytes+1))
	if err != nil {
		return newErr(400, "unreadable file", "invalid_request")
	}
	if int64(len(data)) != fh.Size || int64(len(data)) > g.Cfg.MaxAttachmentBytes {
		return newErr(413, "attachment too large", "too_large")
	}
	purpose := strings.TrimSpace(r.FormValue("purpose"))
	if purpose == "" {
		purpose = "chat_input"
	}
	sessionID := strings.TrimSpace(r.FormValue("session_id"))
	// SECURITY: only allowlist a small character set for identifiers to prevent field
	// injection and later path-as-contract mismatches (OWASP API validation).
	if sessionID != "" && !sessionIDPattern.MatchString(sessionID) {
		return newErr(400, "invalid session_id", "invalid_request")
	}
	rec, err := g.AttachmentStore.Add(k.ID, fh.Filename, purpose, sessionID, "", data)
	if err != nil {
		return newErr(400, "unable to store attachment", "invalid_request")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	return g.fileCreated(w, rec)
}

func (g *Gateway) fileCreated(w http.ResponseWriter, rec *Attachment) *apiErr {
	cp := *rec
	cp.DiskPath = ""
	send(w, 201, attachmentResponse(&cp), map[string]string{
		"Content-Type": "application/json",
	})
	return nil
}

func (g *Gateway) getFile(w http.ResponseWriter, r *http.Request, ip string, id string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	rec, err := g.AttachmentStore.Get(k.ID, id)
	if err != nil {
		// SECURITY: callers cannot distinguish missing metadata from another user's
		// metadata (BOLA/IDOR protection, CWE-639).
		return newErr(404, "attachment not found", "not_found")
	}
	return ok(w, attachmentResponse(rec))
}

func (g *Gateway) downloadFile(w http.ResponseWriter, r *http.Request, ip string, id string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	path, rec, err := g.AttachmentStore.ContentPath(k.ID, id)
	if err != nil {
		return newErr(404, "attachment not found", "not_found")
	}
	f, err := os.Open(path)
	if err != nil {
		return newErr(404, "attachment not found", "not_found")
	}
	defer f.Close()
	if rec.ContentType != "" {
		w.Header().Set("Content-Type", rec.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	// Uploaded content is always downloaded, never displayed inline, to avoid
	// HTML/JS content being interpreted by the browser.
	w.Header().Set("Content-Disposition", contentDisposition(rec.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.WriteHeader(http.StatusOK)
	_, copyErr := io.Copy(w, bufio.NewReader(f))
	if copyErr != nil {
		// The body may already be partially written, so avoid a second write.
		return nil
	}
	return nil
}

func (g *Gateway) deleteFile(w http.ResponseWriter, r *http.Request, ip string, id string) *apiErr {
	k, e := g.auth(ip, r, false)
	if e != nil {
		return e
	}
	if err := g.AttachmentStore.Delete(k.ID, id); err != nil {
		return newErr(404, "attachment not found", "not_found")
	}
	return ok(w, Map{"id": id, "object": "file.deleted", "deleted": true})
}

func attachmentResponse(a *Attachment) Map {
	cp := *a
	cp.DiskPath = ""
	return Map{
		"id":           cp.ID,
		"object":       "file",
		"bytes":        cp.Size,
		"created_at":   cp.CreatedAtUnix,
		"filename":     cp.Filename,
		"purpose":      cp.Purpose,
		"mime_type":    cp.ContentType,
		"sha256":       cp.SHA256,
		"session_id":   cp.SessionID,
		"workspace_id": cp.WorkspaceID,
	}
}

// attachments.go owns SHA-256 helper.

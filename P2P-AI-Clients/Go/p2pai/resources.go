package p2pai

// resources.go -- files, projects and sandbox runs (docs/api/gateway.md, "Files, uploads,
// artifacts and exports", "Projects", "Agent runs, toolkits and sandbox runs").
//
// Security controls:
//   - CWE-22, CWE-74: every id is allow-listed (idRe) before it goes into a path.
//   - CWE-400: an upload is streamed from the caller's reader (no copy in memory); a download is
//     copied to the caller's writer with a byte cap (Options.MaxDownloadBytes) and a short copy is
//     reported, never silently accepted.
//   - CWE-73: the uploaded file name is the base name only; the gateway checks it again.
//   - CWE-345: Download checks the gateway's ETag (the content SHA-256) when the gateway sends
//     one, so a cut or altered download is an error.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

func timeSeconds(n int) time.Duration { return time.Duration(n) * time.Second }

// File is the gateway's file object (GET /v1/files/{id}).
type File struct {
	ID          string `json:"id"`
	Object      string `json:"object"`
	Bytes       int64  `json:"bytes"`
	CreatedAt   int64  `json:"created_at"`
	Filename    string `json:"filename"`
	Purpose     string `json:"purpose"`
	MimeType    string `json:"mime_type"`
	SHA256      string `json:"sha256"`
	SessionID   string `json:"session_id,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	State       string `json:"state"`
	ScanStatus  string `json:"scan_status"`
	Source      string `json:"source"`
	JobID       string `json:"job_id,omitempty"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
}

// UploadFile uploads one small file (POST /v1/files, multipart) and returns its record. purpose
// may be empty (the gateway uses "chat_input"). Large files belong in a resumable upload session.
func (c *Client) UploadFile(ctx context.Context, filename string, r io.Reader, purpose string) (*File, error) {
	// SECURITY: send the base name only; the gateway allow-lists it again (CWE-73).
	name := path.Base(strings.ReplaceAll(filename, "\\", "/"))
	if name == "" || name == "." || name == "/" || strings.ContainsFunc(name, isCtl) || len(name) > 255 {
		return nil, errors.New("p2pai: invalid file name")
	}
	if strings.ContainsFunc(purpose, isCtl) || len(purpose) > 64 {
		return nil, errors.New("p2pai: invalid purpose")
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	// Stream the body: a pipe feeds the multipart writer, so the file is never held in memory.
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := func() error {
			if purpose != "" {
				if err := mw.WriteField("purpose", purpose); err != nil {
					return err
				}
			}
			fw, err := mw.CreateFormFile("file", name)
			if err != nil {
				return err
			}
			if _, err := io.Copy(fw, r); err != nil {
				return err
			}
			return mw.Close()
		}()
		pw.CloseWithError(err)
	}()
	req, err := c.newRequest(ctx, http.MethodPost, "/v1/files", nil, pr, mw.FormDataContentType())
	if err != nil {
		pr.CloseWithError(err)
		return nil, err
	}
	var f File
	if err := c.decode(req, &f); err != nil {
		pr.CloseWithError(err)
		return nil, err
	}
	return &f, nil
}

// Files returns the key's own files.
func (c *Client) Files(ctx context.Context) ([]File, error) {
	var out struct {
		Data []File `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/files", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// File returns one file's record.
func (c *Client) File(ctx context.Context, id string) (*File, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	var f File
	if err := c.doJSON(ctx, http.MethodGet, "/v1/files/"+id, nil, nil, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// DeleteFile deletes one of the key's files.
func (c *Client) DeleteFile(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/files/"+id, nil, nil, nil)
}

// ErrDownloadTooLarge is returned when a download passes Options.MaxDownloadBytes.
var ErrDownloadTooLarge = errors.New("p2pai: the download is larger than MaxDownloadBytes")

// ErrDigestMismatch is returned when a download does not match the gateway's SHA-256 ETag.
var ErrDigestMismatch = errors.New("p2pai: the downloaded content does not match its SHA-256")

// DownloadFile copies a file's content to w and returns the number of bytes written. A file that
// is still being scanned or was rejected is an *APIError with status 409.
func (c *Client) DownloadFile(ctx context.Context, id string, w io.Writer) (int64, error) {
	if err := checkID(id); err != nil {
		return 0, err
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	req, err := c.newRequest(ctx, http.MethodGet, "/v1/files/"+id+"/content", nil, nil, "")
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "*/*")
	res, err := c.send(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.ContentLength > c.maxDownload {
		return 0, ErrDownloadTooLarge
	}
	h := sha256.New()
	// SECURITY: copy at most maxDownload+1 bytes (CWE-400).
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(res.Body, c.maxDownload+1))
	if err != nil {
		return n, fmt.Errorf("p2pai: download: %w", err)
	}
	if n > c.maxDownload {
		return n, ErrDownloadTooLarge
	}
	if res.ContentLength >= 0 && n != res.ContentLength {
		return n, io.ErrUnexpectedEOF
	}
	// SECURITY: the ETag is the content SHA-256 (attachments_api.go); check it when present (CWE-345).
	if et := strings.Trim(strings.TrimPrefix(res.Header.Get("ETag"), "W/"), `"`); len(et) == 64 && isHex(et) {
		if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), et) {
			return n, ErrDigestMismatch
		}
	}
	return n, nil
}

func isHex(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil
}

// Project is a project record (GET /v1/projects/{id}). Members is set for the owner only.
type Project struct {
	ID            string            `json:"id"`
	Object        string            `json:"object"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Role          string            `json:"role"`
	OwnerKeyID    string            `json:"owner_key_id"`
	Version       int64             `json:"version"`
	FileCount     int               `json:"file_count"`
	Bytes         int64             `json:"bytes"`
	SnapshotCount int               `json:"snapshot_count"`
	SessionCount  int               `json:"session_count"`
	CreatedAt     int64             `json:"created_at"`
	UpdatedAt     int64             `json:"updated_at"`
	Members       map[string]string `json:"members,omitempty"`
}

// CreateProject creates a project; the key becomes its owner.
func (c *Client) CreateProject(ctx context.Context, name, description string) (*Project, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("p2pai: a project name is required")
	}
	body := map[string]any{"name": name}
	if description != "" {
		body["description"] = description
	}
	var p Project
	if err := c.doJSON(ctx, http.MethodPost, "/v1/projects", nil, body, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Projects returns the projects the key can access.
func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var out struct {
		Data []Project `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/projects", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Project returns one project (the key must be a viewer).
func (c *Client) Project(ctx context.Context, id string) (*Project, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	var p Project
	if err := c.doJSON(ctx, http.MethodGet, "/v1/projects/"+id, nil, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// DeleteProject deletes a project, its snapshots and files (the key must be the owner).
func (c *Client) DeleteProject(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/projects/"+id, nil, nil, nil)
}

// RunStep is one command of a sandbox run.
type RunStep struct {
	Argv     []string `json:"argv"`
	Cwd      string   `json:"cwd,omitempty"`
	TimeoutS int      `json:"timeout_s,omitempty"`
}

// RunRequest is POST /v1/runs (docs/features/sandbox-runner.md): steps run in one attached peer's
// sandbox runner. Files maps workspace paths to their text content; Inputs names uploaded files.
type RunRequest struct {
	Steps        []RunStep         `json:"steps"`
	Files        map[string]string `json:"files,omitempty"`
	Inputs       []map[string]any  `json:"inputs,omitempty"`
	Collect      []string          `json:"collect,omitempty"`
	WallS        int               `json:"wall_s,omitempty"`
	Requirements map[string]any    `json:"requirements,omitempty"`
}

// Run runs steps in a sandbox and waits for the evidence (status, steps with exit codes and
// output, and an artifact). The gateway must have EXEC on for the key. ctx bounds the wait;
// without a deadline the client waits wall_s plus two minutes.
func (c *Client) Run(ctx context.Context, req RunRequest) (map[string]any, error) {
	if len(req.Steps) == 0 {
		return nil, errors.New("p2pai: a run needs at least one step")
	}
	if _, has := ctx.Deadline(); !has && req.WallS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout+timeSeconds(req.WallS))
		defer cancel()
	}
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodPost, "/v1/runs", nil, req, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Raw sends any JSON request to a gateway path that starts with "/v1/" and returns the decoded
// answer, for routes the client does not wrap yet. body may be nil.
//
// SECURITY: the path must be a clean "/v1/..." path without "..", a query or a fragment, so a
// caller cannot reach another host or an admin page by mistake (CWE-22); q is encoded.
func (c *Client) Raw(ctx context.Context, method, p string, q url.Values, body any) (map[string]any, error) {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return nil, errors.New("p2pai: unsupported method")
	}
	if !strings.HasPrefix(p, "/v1/") || path.Clean(p) != p || strings.ContainsAny(p, "?#%\\") || strings.ContainsFunc(p, isCtl) {
		return nil, errors.New(`p2pai: the path must be a clean "/v1/..." path`)
	}
	var out map[string]any
	if err := c.doJSON(ctx, method, p, q, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

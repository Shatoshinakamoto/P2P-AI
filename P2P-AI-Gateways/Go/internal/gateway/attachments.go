// Package gateway implements the file attachment surface used by future gateway/node
// agentic workflows.
//
// This first slice provides durable, owner-scoped storage for uploaded chat and
// generated file artifacts. It is intentionally an attachment registry, not the
// later full agentic workspace/archive API.
//
// SECURITY: files are stored under a gateway-owned root using random IDs as the
// only filesystem names. User-supplied names are metadata only and are never
// used as storage paths (NIST AC-3, CWE-22).
package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const maxAttachmentFilenameBytes = 255

// Attachment describes one uploaded or generated artifact. DiskPath is not part of
// the serialized response, but is needed to read and delete the object securely.
type Attachment struct {
	ID            string `json:"id"`
	OwnerKeyID    string `json:"owner_key_id"`
	Filename      string `json:"filename"`
	Purpose       string `json:"purpose"`
	SessionID     string `json:"session_id,omitempty"`
	WorkspaceID   string `json:"workspace_id,omitempty"`
	ContentType   string `json:"mime_type"`
	Size          int64  `json:"bytes"`
	SHA256        string `json:"sha256"`
	CreatedAtUnix int64  `json:"created_at"`
	DiskPath      string `json:"-"`
}

// AttachmentStore stores attachment bytes and metadata durably under one root.
// All metadata access is serialized to keep concurrent uploads and deletes safe.
type AttachmentStore struct {
	root  string
	index string
	maxN  int
	mu    sync.Mutex
	items map[string]*Attachment
	order []string
}

// NewAttachmentStore prepares the attachment root and loads its durable index. A
// missing index is not an error: a new deployment starts with no attachments.
func NewAttachmentStore(root string, maxCount int) (*AttachmentStore, error) {
	root = filepath.Clean(root)
	if root == "." || root == "" {
		return nil, fmt.Errorf("attachment root must be absolute or non-empty")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("creating attachment root: %w", err)
	}
	if maxCount < 1 {
		maxCount = 10000
	}
	s := &AttachmentStore{root: root, index: filepath.Join(root, "index.json"), maxN: maxCount, items: map[string]*Attachment{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *AttachmentStore) load() error {
	f, err := os.Open(s.index)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("opening attachment index: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64*1024*1024))
	if err != nil {
		return fmt.Errorf("reading attachment index: %w", err)
	}
	var records []*Attachment
	if err := json.Unmarshal(data, &records); err != nil {
		return fmt.Errorf("invalid attachment index: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range records {
		if rec == nil || !attachmentIDPattern.MatchString(rec.ID) {
			continue
		}
		rec.DiskPath = filepath.Join(s.root, rec.ID)
		// SECURITY: the index is metadata only; the storage name comes from the ID,
		// so a tampered path field cannot point outside the attachment root.
		rec.DiskPath = filepath.Join(s.root, rec.ID)
		s.items[rec.ID] = rec
		s.order = append(s.order, rec.ID)
	}
	return nil
}

// save persists the index atomically using 0600 permissions.
func (s *AttachmentStore) saveLocked() error {
	data, err := json.MarshalIndent(s.snapshot(), "", "  ")
	if err != nil {
		return fmt.Errorf("encoding attachment index: %w", err)
	}
	tmp := s.index + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing attachment index: %w", err)
	}
	if err := os.Rename(tmp, s.index); err != nil {
		return fmt.Errorf("replacing attachment index: %w", err)
	}
	return nil
}

func (s *AttachmentStore) snapshot() []*Attachment {
	out := make([]*Attachment, 0, len(s.order))
	for _, id := range s.order {
		if rec, ok := s.items[id]; ok {
			// Copy so callers cannot mutate the durable record indirectly.
			cp := *rec
			cp.DiskPath = ""
			out = append(out, &cp)
		}
	}
	return out
}

// Add stores data and returns durable metadata. The caller must already have
// enforced authorization and size limits.
func (s *AttachmentStore) Add(ownerKeyID, filename, purpose, sessionID, workspaceID string, data []byte) (*Attachment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.order) >= s.maxN {
		return nil, fmt.Errorf("attachment store is full")
	}
	name, err := safeAttachmentFilename(filename)
	if err != nil {
		return nil, err
	}
	if !validAttachmentPurpose(purpose) {
		return nil, fmt.Errorf("invalid purpose")
	}
	if sessionID != "" && !sessionIDPattern.MatchString(sessionID) {
		return nil, fmt.Errorf("invalid session_id")
	}
	if workspaceID != "" && !sessionIDPattern.MatchString(workspaceID) {
		return nil, fmt.Errorf("invalid workspace_id")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, fmt.Errorf("generating attachment id: %w", err)
	}
	rec := &Attachment{
		ID:            hex.EncodeToString(id[:]),
		OwnerKeyID:    ownerKeyID,
		Filename:      name,
		Purpose:       purpose,
		SessionID:     sessionID,
		WorkspaceID:   workspaceID,
		ContentType:   http.DetectContentType(data),
		Size:          int64(len(data)),
		SHA256:        sha256HexBytes(data),
		CreatedAtUnix: time.Now().Unix(),
	}
	path := filepath.Join(s.root, rec.ID)
	// SECURITY: ID comes from crypto/rand; it is not user controlled, so the path
	// cannot be influenced by upload metadata (CWE-22). Still check that it remains
	// exactly inside root before writing.
	if !strings.HasPrefix(path, filepath.Clean(s.root)+string(filepath.Separator)) {
		return nil, fmt.Errorf("invalid attachment id")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return nil, fmt.Errorf("writing attachment content: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("finalizing attachment: %w", err)
	}
	rec.DiskPath = path
	s.items[rec.ID] = rec
	s.order = append(s.order, rec.ID)
	if err := s.saveLocked(); err != nil {
		_ = os.Remove(path)
		delete(s.items, rec.ID)
		s.order = s.order[:len(s.order)-1]
		return nil, err
	}
	return rec, nil
}

func (s *AttachmentStore) List(ownerKeyID string) []Attachment {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Attachment, 0)
	for _, id := range s.order {
		rec := s.items[id]
		if rec == nil || rec.OwnerKeyID != ownerKeyID {
			continue
		}
		cp := *rec
		cp.DiskPath = ""
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAtUnix > out[j].CreatedAtUnix || (out[i].CreatedAtUnix == out[j].CreatedAtUnix && out[i].ID > out[j].ID)
	})
	return out
}

func (s *AttachmentStore) Get(ownerKeyID, id string) (*Attachment, error) {
	if !attachmentIDPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid attachment id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.items[id]
	if !ok || rec.OwnerKeyID != ownerKeyID {
		return nil, os.ErrNotExist
	}
	cp := *rec
	cp.DiskPath = ""
	return &cp, nil
}

func (s *AttachmentStore) ContentPath(ownerKeyID, id string) (string, *Attachment, error) {
	rec, err := s.Get(ownerKeyID, id)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(s.root, id), rec, nil
}

func (s *AttachmentStore) Delete(ownerKeyID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.items[id]
	if !ok || rec.OwnerKeyID != ownerKeyID {
		return os.ErrNotExist
	}
	if err := os.Remove(rec.DiskPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	delete(s.items, id)
	if len(s.order) > 1 {
		order := s.order[:0]
		for _, existing := range s.order {
			if existing != id {
				order = append(order, existing)
			}
		}
		s.order = order
	} else {
		s.order = nil
	}
	return s.saveLocked()
}

func safeAttachmentFilename(raw string) (string, error) {
	raw = filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	if raw == "." || raw == "" || raw == ".." {
		return "", fmt.Errorf("invalid filename")
	}
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' || r == '(' || r == ')' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	name := strings.Trim(b.String(), " .")
	if name == "" || name == "." || name == ".." || len(name) > maxAttachmentFilenameBytes {
		return "", fmt.Errorf("invalid filename")
	}
	return name, nil
}

func validAttachmentPurpose(s string) bool {
	return len(s) <= 64 && regexpCaseless.MatchString(s)
}

var (
	attachmentIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	sessionIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{0,128}$`)
	regexpCaseless      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func sha256HexBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func contentDisposition(filename string) string {
	q := strings.NewReplacer(`\`, "", `"`, "")
	return `attachment; filename="` + q.Replace(filename) + `"`
}

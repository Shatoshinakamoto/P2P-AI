// File: P2P-AI-Gateways/Go/internal/gateway/chat_memory.go (ADR-061 C3 option B: sealed per-key chat memories)
// Purpose: an optional store for the chat app's memories (short notes the person saved, X1) so they follow the
//
//	  person to other browsers. Off by default: then memories live only in the browser's encrypted vault (C3 A).
//
//		GET    /v1/memory   this key's memories                 (API key)
//		PUT    /v1/memory   replace this key's memories         (API key)
//		DELETE /v1/memory   delete all of this key's memories   (API key)
//
// Inputs: the person's memory entries {id, text, created_at, updated_at} (untrusted), the key.
// Outputs: the same entries for the same key only; one sealed file per key under <workspace dir>/chat-memory/.
// Security controls:
//   - Sealed at rest with AES-256-GCM under its own key file (GATEWAY_CHAT_MEMORY_KEY_FILE), a fresh CSPRNG nonce per
//     write and the key id as associated data, so a file copied to another key's name does not open (NIST SC-28,
//     SC-13, CWE-311, CWE-639). A file that does not open is reported as an error, never served or overwritten
//     silently (fail closed, CWE-636).
//   - Each key reads and writes only its own file; the file name is the SHA-256 of the key id, so no path is built
//     from input (CWE-22). Owner-only folder and files (0700/0600), written atomically.
//   - Allow-listed entry shape: id pattern, text 1-1024 bytes of valid UTF-8 without control characters other than
//     newline and tab, at most 200 entries, body at most 256 KiB (CWE-20, CWE-400).
//   - Audit lines name the key and the entry count, never the text (NIST AU-2, CWE-532).
//
// Dependencies: Go standard library only (crypto/aes, crypto/cipher, crypto/rand, crypto/sha256).
package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	chatMemoryMaxEntries = 200
	chatMemoryMaxText    = 1024
	chatMemoryMaxBody    = 256 << 10
	chatMemoryVersion    = 1
)

var chatMemoryID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// chatMemoryEntry is one memory as the app sends and reads it.
type chatMemoryEntry struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// chatMemoryFile is the on-disk form: version and the sealed JSON list.
type chatMemoryFile struct {
	Version int    `json:"version"`
	Sealed  string `json:"sealed"`
}

// chatMemoryStore keeps the sealed files; mu serialises reads and writes (one small file per key).
type chatMemoryStore struct {
	mu   sync.Mutex
	dir  string
	aead cipher.AEAD
	now  func() time.Time
}

// validChatMemoryConfig checks GATEWAY_CHAT_MEMORY and its key file (config.go chain).
func validChatMemoryConfig(c *Config) error {
	if !c.ChatMemory {
		return nil
	}
	// SECURITY: fail closed: no option to store memories unsealed (CWE-311).
	if c.ChatMemoryKeyFile == "" {
		return errors.New("GATEWAY_CHAT_MEMORY needs GATEWAY_CHAT_MEMORY_KEY_FILE")
	}
	if c.RedisURL != "" {
		return errors.New("GATEWAY_CHAT_MEMORY cannot be used with GATEWAY_REDIS_URL yet (memories are kept per replica)")
	}
	return nil
}

// initChatMemory opens the store when GATEWAY_CHAT_MEMORY is on (server.go New). Errors stop start-up.
func (g *Gateway) initChatMemory() error {
	if !g.Cfg.ChatMemory {
		return nil
	}
	key, err := loadConnectorKey(g.Cfg.ChatMemoryKeyFile) // same file format: 32 raw bytes or 64 hex
	if err != nil {
		return fmt.Errorf("GATEWAY_CHAT_MEMORY_KEY_FILE: %w", err)
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		return err
	}
	dir := filepath.Join(g.Cfg.WorkspaceDir, "chat-memory")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("cannot create the chat-memory folder")
	}
	g.memory = &chatMemoryStore{dir: dir, aead: aead, now: time.Now}
	return nil
}

// path is the key's file: the SHA-256 of the key id, so no input reaches the path (CWE-22).
func (s *chatMemoryStore) path(keyID string) string {
	h := sha256.Sum256([]byte("p2p-chat-memory\x00" + keyID))
	return filepath.Join(s.dir, hex.EncodeToString(h[:])+".json")
}

func chatMemoryAAD(keyID string) []byte { return []byte("p2p-chat-memory-v1\x00" + keyID) }

// read returns the key's entries (empty when it has none). A file that does not open is an error (fail closed).
func (s *chatMemoryStore) read(keyID string) ([]chatMemoryEntry, error) {
	b, err := os.ReadFile(s.path(keyID))
	if errors.Is(err, os.ErrNotExist) {
		return []chatMemoryEntry{}, nil
	}
	if err != nil || len(b) > 4*chatMemoryMaxBody {
		return nil, errors.New("the memory file cannot be read")
	}
	var f chatMemoryFile
	if json.Unmarshal(b, &f) != nil || f.Version != chatMemoryVersion {
		return nil, errors.New("the memory file is not valid")
	}
	raw, err := base64.StdEncoding.DecodeString(f.Sealed)
	n := s.aead.NonceSize()
	if err != nil || len(raw) < n+s.aead.Overhead() {
		return nil, errors.New("the memory file is not valid")
	}
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], chatMemoryAAD(keyID))
	if err != nil {
		return nil, errors.New("the memory file does not open with GATEWAY_CHAT_MEMORY_KEY_FILE")
	}
	var out []chatMemoryEntry
	if json.Unmarshal(plain, &out) != nil {
		return nil, errors.New("the memory file is not valid")
	}
	return out, nil
}

// write seals and stores the key's entries; an empty list removes the file.
func (s *chatMemoryStore) write(keyID string, list []chatMemoryEntry) error {
	p := s.path(keyID)
	if len(list) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	plain, err := json.Marshal(list)
	if err != nil {
		return err
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil { // SECURITY: CSPRNG nonce per write (NIST SP 800-38D)
		return err
	}
	b, err := json.Marshal(chatMemoryFile{Version: chatMemoryVersion,
		Sealed: base64.StdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, chatMemoryAAD(keyID)))})
	if err != nil {
		return err
	}
	return writeFileAtomic(p, b)
}

// cleanMemoryText accepts 1-1024 bytes of valid UTF-8 without control characters other than newline and tab.
func cleanMemoryText(t string) (string, bool) {
	t = strings.TrimSpace(t)
	if t == "" || len(t) > chatMemoryMaxText || !utf8.ValidString(t) {
		return "", false
	}
	for _, r := range t {
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			return "", false
		}
	}
	return t, true
}

// parseMemoryBody checks a PUT body {"entries": [...]} and returns the entries to store.
func (s *chatMemoryStore) parseMemoryBody(body Map) ([]chatMemoryEntry, *apiErr) {
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	for k := range body {
		if k != "entries" {
			return nil, bad("unknown field " + safeField(k))
		}
	}
	arr, isArr := body["entries"].([]any)
	if !isArr {
		return nil, bad(`the body must be {"entries": [...]}`)
	}
	if len(arr) > chatMemoryMaxEntries {
		return nil, bad(fmt.Sprintf("at most %d memories", chatMemoryMaxEntries))
	}
	now := s.now().Unix()
	when := func(v any) int64 {
		f, isNum := v.(float64)
		// Whole seconds between 2020 and one day ahead; anything else becomes now (CWE-20).
		if !isNum || f != float64(int64(f)) || f < 1577836800 || f > float64(now+86400) {
			return now
		}
		return int64(f)
	}
	seen := map[string]bool{}
	out := make([]chatMemoryEntry, 0, len(arr))
	for i, x := range arr {
		m, isMap := x.(map[string]any)
		if !isMap {
			return nil, bad(fmt.Sprintf("memory %d is not an object", i+1))
		}
		id, _ := m["id"].(string)
		if !chatMemoryID.MatchString(id) || seen[id] {
			return nil, bad(fmt.Sprintf("memory %d needs a unique id of 1-40 letters, digits, _ or -", i+1))
		}
		seen[id] = true
		raw, _ := m["text"].(string)
		text, good := cleanMemoryText(raw)
		if !good {
			return nil, bad(fmt.Sprintf("memory %d must be 1-%d bytes of text", i+1, chatMemoryMaxText))
		}
		out = append(out, chatMemoryEntry{ID: id, Text: text, CreatedAt: when(m["created_at"]), UpdatedAt: when(m["updated_at"])})
	}
	return out, nil
}

// memoryRoute serves /v1/memory. handled is false for other paths.
func (g *Gateway) memoryRoute(w http.ResponseWriter, r *http.Request, ip string) (bool, *apiErr) {
	if r.URL.Path != "/v1/memory" {
		return false, nil
	}
	k, e := g.auth(ip, r, false)
	if e != nil {
		return true, e
	}
	if g.memory == nil {
		return true, newErr(404, "chat memory is off on this gateway (GATEWAY_CHAT_MEMORY)", "memory_off")
	}
	s := g.memory
	view := func(list []chatMemoryEntry) Map {
		return Map{"object": "memory", "entries": list, "max_entries": chatMemoryMaxEntries, "max_text_bytes": chatMemoryMaxText}
	}
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		list, err := s.read(k.ID)
		s.mu.Unlock()
		if err != nil {
			// SECURITY: details stay in the log; the key learns only that its store cannot be read (CWE-209).
			log.Printf("chat memory: key %s: %v", k.ID, err)
			return true, newErr(500, "your stored memories cannot be read; ask the operator", "memory_unreadable")
		}
		return true, ok(w, view(list))
	case http.MethodPut:
		body, e := g.readBodyLimit(w, r, chatMemoryMaxBody)
		if e != nil {
			return true, e
		}
		list, e := s.parseMemoryBody(body)
		if e != nil {
			return true, e
		}
		s.mu.Lock()
		err := s.write(k.ID, list)
		s.mu.Unlock()
		if err != nil {
			log.Printf("chat memory: key %s: write failed: %v", k.ID, err)
			return true, newErr(500, "the memories could not be saved", "memory_write_failed")
		}
		// SECURITY: audit the change with a count, never the text (NIST AU-2, CWE-532).
		log.Printf("chat memory: key %s stored %d memories", k.ID, len(list))
		return true, ok(w, view(list))
	case http.MethodDelete:
		s.mu.Lock()
		err := s.write(k.ID, nil)
		s.mu.Unlock()
		if err != nil {
			log.Printf("chat memory: key %s: delete failed: %v", k.ID, err)
			return true, newErr(500, "the memories could not be deleted", "memory_write_failed")
		}
		log.Printf("chat memory: key %s deleted its memories", k.ID)
		return true, ok(w, view([]chatMemoryEntry{}))
	}
	return true, newErr(405, "method not allowed", "method_not_allowed")
}

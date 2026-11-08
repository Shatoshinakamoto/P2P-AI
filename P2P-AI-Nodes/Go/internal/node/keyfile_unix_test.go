//go:build !windows

package node

// POSIX identity key file tests (NODE-SPEC 2.1); the cases mirror P2P-AI-Nodes/CPP/tests/unit.cpp.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestKeyFileCreated0600AndReloaded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	old := syscall.Umask(0o022) // a typical umask must not widen the file
	a, err := LoadOrCreateIdentity(path)
	syscall.Umask(old)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	body, _ := os.ReadFile(path)
	if st.Mode().Perm() != 0o600 || len(body) != 65 || body[64] != '\n' {
		t.Fatal(st.Mode(), len(body))
	}
	b, err := LoadOrCreateIdentity(path)
	if err != nil || a.PeerID != b.PeerID {
		t.Fatal(err)
	}
}

func TestKeyFileTightenedWhenGroupReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "node.key")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", 64)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(path, 0o644)
	id, err := LoadOrCreateIdentity(path)
	want, _ := NewIdentity(bytes.Repeat([]byte{0xaa}, 32))
	if err != nil || id.PeerID != want.PeerID {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode())
	}
}

func TestKeyFileRefusedWhenUnsafeAndOwnedByAnotherUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root to chown")
	}
	path := filepath.Join(t.TempDir(), "node.key")
	_ = os.WriteFile(path, []byte(strings.Repeat("a", 64)), 0o644)
	_ = os.Chmod(path, 0o644)
	if err := os.Chown(path, 65534, -1); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateIdentity(path); err == nil || !strings.Contains(err.Error(), "owned by another user") {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o644 {
		t.Fatal("changed a file owned by someone else")
	}
}

func TestKeyFileRejectsBadFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "node.key")
	for _, body := range []string{"not hex", strings.Repeat("a", 62), strings.Repeat("a", 400)} {
		_ = os.WriteFile(path, []byte(body), 0o600)
		if _, err := LoadOrCreateIdentity(path); !errors.Is(err, ErrKeyFile) {
			t.Errorf("%q accepted: %v", body, err)
		}
	}
	if _, err := LoadOrCreateIdentity(dir); !errors.Is(err, ErrKeyFile) {
		t.Error("directory accepted")
	}
	// SECURITY: a dangling symlink must not make the node create its key at the link target (CWE-59).
	link, target := filepath.Join(dir, "link.key"), filepath.Join(dir, "target.key")
	_ = os.Symlink(target, link)
	if _, err := LoadOrCreateIdentity(link); !errors.Is(err, ErrKeyFile) {
		t.Error("dangling symlink followed")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Error("key created at the link target")
	}
	fifo := filepath.Join(dir, "fifo.key")
	if err := syscall.Mkfifo(fifo, 0o600); err == nil {
		if _, err := LoadOrCreateIdentity(fifo); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Error("fifo:", err)
		}
	}
	if _, err := LoadOrCreateIdentity(filepath.Join(dir, "missing", "node.key")); err == nil || !strings.Contains(err.Error(), "cannot create") {
		t.Error("missing dir:", err)
	}
}

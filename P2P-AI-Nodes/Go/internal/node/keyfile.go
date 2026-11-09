package node

// Identity key file: load or create the node's Ed25519 seed, owner-only (NODE-SPEC section 2.1).
//
// Purpose: the seed in identity_key_file is the node's signing secret (its peer id). This file holds the rules every
// platform shares (content, size, messages); keyfile_unix.go and keyfile_windows.go hold the file system part, so the
// Go node handles the file exactly like the Python, Rust, TypeScript and C++ nodes.
//
// Inputs / trust boundaries: a path from the operator's config and whatever is at that path on disk. Another local
// account, or an older version of the node, may have created or changed the file, so its type, size, content and
// permissions are all checked. Output: the 32-byte seed.
//
// Security controls (details in the platform files):
//   - Create with nothing followed or overwritten: POSIX O_CREAT|O_EXCL|O_NOFOLLOW 0600, Windows CREATE_NEW with a
//     protected owner-only DACL applied at creation (CWE-59, CWE-367, CWE-732; NIST SP 800-57).
//   - Load through one handle (CWE-367); regular files only; at most 256 bytes; exactly 64 hex characters (CWE-20).
//   - An unsafe file this account owns is tightened with a warning; one owned by anyone else is refused (AC-6).
//   - The seed comes from crypto/rand (CWE-330); the file is synced before use; buffers holding the seed or its
//     text are zeroed after use (CWE-226).
//
// Dependencies: standard library only (syscall on Windows, no golang.org/x/sys), so nothing third-party touches the
// secret.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

// keyFileMax is the largest key file accepted (64 hex characters plus room for whitespace).
const keyFileMax = 256

// ErrKeyFile marks an unsafe, malformed or unreadable identity key file; the node stops at start (exit 2).
var ErrKeyFile = errors.New("identity key file")

// keyFileErr builds an ErrKeyFile error with a fixed message (it never holds the seed or the file content).
func keyFileErr(msg string) error { return fmt.Errorf("%w: %s", ErrKeyFile, msg) }

// wipe zeroes a buffer that held the seed or its text.
func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// parseSeed returns the seed from the file's bytes: exactly 64 hex characters, then optional whitespace.
// SECURITY: strict allow-list (CWE-20); the error never echoes the content.
func parseSeed(data []byte) ([]byte, error) {
	n := len(data)
	for n > 0 && (data[n-1] == ' ' || data[n-1] == '\t' || data[n-1] == '\r' || data[n-1] == '\n' ||
		data[n-1] == '\v' || data[n-1] == '\f') {
		n--
	}
	if n != 64 {
		return nil, keyFileErr("must hold 64 hex characters")
	}
	seed := make([]byte, 32)
	if _, err := hex.Decode(seed, data[:n]); err != nil {
		wipe(seed)
		return nil, keyFileErr("must hold 64 hex characters")
	}
	return seed, nil
}

// newSeedText returns a fresh seed from the OS CSPRNG and its file text (64 hex characters and a newline).
func newSeedText() (seed, text []byte, err error) {
	seed = make([]byte, 32)
	if _, err = rand.Read(seed); err != nil {
		return nil, nil, keyFileErr("cannot read the OS random generator")
	}
	text = make([]byte, 65)
	hex.Encode(text, seed)
	text[64] = '\n'
	return seed, text, nil
}

// keyFileWarn tells the operator that an unsafe key file was tightened. The path is the operator's own config value.
func keyFileWarn(path, what string) {
	fmt.Fprintf(os.Stderr, "warning: identity key file %s was %s. If other users could read it, rotate the key "+
		"(this changes the node's peer id).\n", path, what)
}

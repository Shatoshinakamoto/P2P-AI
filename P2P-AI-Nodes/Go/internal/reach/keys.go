package reach

// keys.go: reading the key and CA files the connectivity agent is given.
//
// Purpose: the gateway side signs relay registrations with the gateway's discovery key, so the relay name a node
// dials and the gateway id in the signed advert are the same (one id per key, GatewayIDOf). The agent only reads
// that key; the gateway creates it (GATEWAY_DISCOVERY_KEY_FILE, 64 hex characters of a 32-byte seed).
//
// Inputs / trust boundaries: files named by the operator. Outputs: an Ed25519 key, a CA pool.
//
// Security controls:
//   - CWE-367: the file is opened, then checked with Stat on the open handle, so the file checked is the file read.
//   - CWE-732, CWE-321: a key file that group or others can read is refused on POSIX systems.
//   - CWE-770: key files are at most 256 bytes and CA files at most 1 MiB.
//   - The agent never writes the gateway's discovery key (NIST SC-12: its owner is the gateway). Only `keygen`
//     creates a key of the agent's own, new, with O_EXCL and mode 0600.
//
// Dependencies: Go standard library only.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
)

// readBoundedFile reads a regular file of at most max bytes, refusing group- or world-readable files when private.
func readBoundedFile(path string, max int64, private bool) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open file")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	// SECURITY: owner-only key material (CWE-732). Windows has no POSIX modes; use an ACL there.
	if private && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("key file must not be readable by group or others (chmod 600)")
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, errors.New("file too large or unreadable")
	}
	return b, nil
}

// LoadSeedKey reads an Ed25519 key stored as 64 hex characters of its 32-byte seed (the gateway's key format).
func LoadSeedKey(path string) (ed25519.PrivateKey, error) {
	b, err := readBoundedFile(path, 256, true)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("key file must hold a 32-byte seed as 64 hex characters")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// LoadCAFile reads a PEM bundle of CA certificates. A file with no certificate is an error (fail closed).
func LoadCAFile(path string) (*x509.CertPool, error) {
	b, err := readBoundedFile(path, 1<<20, false)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b) {
		return nil, errors.New("no PEM certificate in CA file")
	}
	return pool, nil
}

// LoadOrCreateSeedKey returns the key in path, creating it first when the file does not exist (p2preach keygen,
// for a gateway agent that has its own key instead of the gateway's discovery key).
//
// Security: a new seed comes from crypto/rand and is written with O_EXCL and mode 0600, so an existing file or a
// planted link is never followed or overwritten (CWE-59, CWE-362, CWE-338); a failed write removes the partial file.
func LoadOrCreateSeedKey(path string) (ed25519.PrivateKey, bool, error) {
	if _, err := os.Lstat(path); err == nil {
		k, err := LoadSeedKey(path)
		return k, false, err
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, errors.New("cannot read key file")
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, false, errors.New("random source failed") // SECURITY: fail closed
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, false, errors.New("cannot create key file")
	}
	_, werr := f.WriteString(hex.EncodeToString(seed))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return nil, false, errors.New("cannot write key file")
	}
	return ed25519.NewKeyFromSeed(seed), true, nil
}

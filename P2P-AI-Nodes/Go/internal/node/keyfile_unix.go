//go:build !windows

package node

// POSIX part of the identity key file rules (NODE-SPEC 2.1; see keyfile.go).

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// loadOrCreateSeed loads the seed from path, or creates a new owner-only key file when nothing is at the path.
func loadOrCreateSeed(path string) ([]byte, error) {
	// SECURITY: open first and check the opened file with fstat, so the checked file is the read file (CWE-367).
	// O_NONBLOCK keeps a FIFO at the path from blocking before the regular-file check.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return createSeedFile(path)
	}
	if err != nil {
		return nil, keyFileErr("cannot open the file")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, keyFileErr("is not a regular file")
	}
	if st.Mode().Perm()&0o077 != 0 {
		// Older versions created the file with the process umask (often 0644). Tighten a file this user owns, so
		// upgrades keep working, and say so; refuse one owned by someone else (deny by default).
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok || int(sys.Uid) != os.Geteuid() {
			return nil, keyFileErr("is accessible by group or others and owned by another user (chmod 600 it)")
		}
		if err := f.Chmod(0o600); err != nil {
			return nil, keyFileErr("cannot restrict its permissions (chmod 600 it)")
		}
		keyFileWarn(path, "accessible by group or others; permissions set to 0600")
	}
	if st.Size() > keyFileMax {
		return nil, keyFileErr("is too large")
	}
	buf := make([]byte, keyFileMax+1)
	defer wipe(buf)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, keyFileErr("cannot read the file")
	}
	if n > keyFileMax {
		return nil, keyFileErr("is too large")
	}
	return parseSeed(buf[:n])
}

// createSeedFile writes a new seed to path. SECURITY: O_EXCL never opens or overwrites anything at the path and
// O_NOFOLLOW refuses a symlink, even a dangling one (CWE-59); mode 0600 is applied at creation (the umask can only
// remove bits); the file is synced before the key is used and removed again if writing fails.
func createSeedFile(path string) ([]byte, error) {
	seed, text, err := newSeedText()
	if err != nil {
		return nil, err
	}
	defer wipe(text)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		wipe(seed)
		return nil, keyFileErr("cannot create the file")
	}
	_, werr := f.Write(text)
	if werr == nil {
		werr = f.Sync() // durable before use: a crash right after the first start must not lose the identity
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		wipe(seed)
		return nil, keyFileErr("cannot write the file")
	}
	return seed, nil
}

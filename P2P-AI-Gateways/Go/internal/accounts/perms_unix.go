//go:build !windows

// File: perms_unix.go — POSIX permission bits for perms.go (see its header for the security notes).
package accounts

import (
	"errors"
	"os"
)

var errLooseMode = errors.New("group or other permission bits are set")

// restrictFile sets an open file to 0600 before anything secret is written to it.
func restrictFile(f *os.File) error { return f.Chmod(0o600) }

// restrictDir sets a directory to 0700 (MkdirAll's mode is reduced by the umask, never widened).
func restrictDir(dir string) error { return os.Chmod(dir, 0o700) }

// fileIsPrivate: SECURITY: any group or other bit refuses the file (CWE-732).
func fileIsPrivate(_ *os.File, st os.FileInfo) error {
	if st.Mode().Perm()&0o077 != 0 {
		return errLooseMode
	}
	return nil
}

// dirIsPrivate: SECURITY: any group or other bit refuses the directory (CWE-732).
func dirIsPrivate(_ string, st os.FileInfo) error {
	if st.Mode().Perm()&0o077 != 0 {
		return errLooseMode
	}
	return nil
}

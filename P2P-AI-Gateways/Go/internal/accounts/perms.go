// File: perms.go — owner-only checks and settings for the account service's data directory and files,
// shared by store.go, tokens.go, server.go and hub.go.
//
// Inputs: paths and open files of the data directory, the state file and key files.
// Outputs: an error when another account could read or write them; restrictive permissions on new ones.
// Trust boundary: the local file system. Other local users must not read refresh-token digests, the
// signing and pairwise keys, or the admin and hub keys (CWE-732, CWE-276, NIST AC-3, AC-6).
// Security controls:
//   - POSIX (perms_unix.go): files 0600 and the directory 0700; group or other bits refuse the file.
//   - Windows (perms_windows.go): POSIX bits do not exist there (Go reports 0666/0777), so the checks read
//     the file's DACL instead. Access may be allowed only to the current user, SYSTEM and Administrators,
//     the rule OpenSSH for Windows uses for private keys. New files and a new directory get a protected
//     DACL for the current user and SYSTEM only, so inherited entries cannot widen them.
//   - Files are checked through the open handle, not the path, so a swap between check and read is
//     not possible (CWE-367).
//
// Dependencies: Go standard library; golang.org/x/sys/windows on Windows only (already in go.sum as a
// dependency of go-redis; maintained by the Go team).
package accounts

import (
	"errors"
	"fmt"
	"os"
)

// CheckPrivateDir creates dir owner-only, or refuses an existing one that others can use (CWE-732).
func CheckPrivateDir(dir string) error {
	st, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		// SECURITY: on Windows MkdirAll ignores the mode and inherits the parent's DACL; replace it.
		return restrictDir(dir)
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if err := dirIsPrivate(dir, st); err != nil {
		return fmt.Errorf("%s must be owner-only (chmod 700, or on Windows only you, SYSTEM and Administrators): %w", dir, err)
	}
	return nil
}

// checkPrivateFile refuses an open file that others can read or write.
func checkPrivateFile(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if err := fileIsPrivate(f, st); err != nil {
		return fmt.Errorf("%s must be owner-only (chmod 600, or on Windows only you, SYSTEM and Administrators): %w", f.Name(), err)
	}
	return nil
}

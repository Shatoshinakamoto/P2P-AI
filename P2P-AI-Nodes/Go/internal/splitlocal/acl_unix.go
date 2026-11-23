//go:build !windows

package splitlocal

// acl_unix.go -- owner-only folders on POSIX: mode 0700 (CWE-732, NIST AC-6).

import "os"

// restrictDir makes dir accessible only by this account. Files are created 0600 inside it.
func restrictDir(dir string) error { return os.Chmod(dir, 0o700) }

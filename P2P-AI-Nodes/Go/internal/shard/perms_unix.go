//go:build !windows

package shard

import (
	"errors"
	"os"
)

// secretPermsOK refuses a secret file that group or others can read or write (CWE-732, NIST AC-6).
func secretPermsOK(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return errors.New("cannot open " + path)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return errors.New(path + " must not be readable by group or others (chmod 600)")
	}
	return nil
}

//go:build linux || windows

package main

// envfile.go -- the runner's settings from a file (--env-file), for hosts that start the runner without a way to set
// environment variables: the Windows VM starts p2psandbox.exe from a scheduled task, which takes a program and its
// arguments but no environment (deploy/volunteer/windows/oem/p2p/config.ps1 writes the file at each boot).
//
// Input: an operator file (trust boundary: the operator; on Windows written by SYSTEM, read-only to the runner's
// account). Format: one KEY=VALUE per line, CRLF or LF, blank lines and lines starting with '#' ignored.
// Security (CWE-20, CWE-15): only P2P_SANDBOX_* names, each at most once; values are printable text of at most
// 4096 bytes; the file is at most 16 KiB and must be an absolute path to a regular file. Messages name the line
// number, never the content (CWE-117). The file's settings replace the environment's: the file is the configuration.
// Dependencies: Go standard library.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// envFileKeyRe is the only form of a key: the runner's own settings, nothing a loader or a runtime reads.
var envFileKeyRe = regexp.MustCompile(`^P2P_SANDBOX_[A-Z0-9_]{1,64}$`)

const (
	maxEnvFileBytes  = 16 << 10
	maxEnvFileValue  = 4096
	maxEnvFileValues = 64
)

// readEnvFile parses the settings file at path and returns its KEY=VALUE pairs in file order.
//
// SECURITY: refuses (never skips) anything out of form, so a mistyped key cannot silently leave a safe default in
// place of the operator's intent, nor set a variable outside the runner's own (CWE-20).
func readEnvFile(path string) ([][2]string, error) {
	if !filepath.IsAbs(path) {
		return nil, cfgError{"--env-file must be an absolute path"}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, cfgError{"--env-file cannot be opened"}
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, cfgError{"--env-file must be a regular file"}
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxEnvFileBytes+1))
	if err != nil {
		return nil, cfgError{"--env-file cannot be read"}
	}
	if len(raw) > maxEnvFileBytes {
		return nil, cfgError{fmt.Sprintf("--env-file is larger than %d bytes", maxEnvFileBytes)}
	}
	// A UTF-8 byte order mark, as some Windows editors write, is allowed at the start only.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	var out [][2]string
	seen := map[string]bool{}
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || !envFileKeyRe.MatchString(k) {
			return nil, cfgError{fmt.Sprintf("--env-file line %d must be P2P_SANDBOX_NAME=value", i+1)}
		}
		if seen[k] {
			return nil, cfgError{fmt.Sprintf("--env-file line %d repeats a setting", i+1)}
		}
		if err := checkEnvValue(v); err != nil {
			return nil, cfgError{fmt.Sprintf("--env-file line %d: %v", i+1, err)}
		}
		seen[k] = true
		out = append(out, [2]string{k, v})
		if len(out) > maxEnvFileValues {
			return nil, cfgError{fmt.Sprintf("--env-file holds more than %d settings", maxEnvFileValues)}
		}
	}
	return out, nil
}

// checkEnvValue allows printable text only: no control characters (NUL, CR, tabs, escapes), at most 4096 bytes.
func checkEnvValue(v string) error {
	if len(v) > maxEnvFileValue {
		return errors.New("the value is too long")
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f || r == 0xfffd {
			return errors.New("the value holds a control character or invalid UTF-8")
		}
	}
	return nil
}

// applyEnvFile sets the file's settings in the process environment (replacing any value already there).
func applyEnvFile(path string) error {
	kv, err := readEnvFile(path)
	if err != nil {
		return err
	}
	for _, p := range kv {
		if err := os.Setenv(p[0], p[1]); err != nil {
			return cfgError{"--env-file: a setting could not be applied"}
		}
	}
	return nil
}

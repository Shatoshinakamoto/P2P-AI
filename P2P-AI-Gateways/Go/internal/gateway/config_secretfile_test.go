// config_secretfile_test.go: tests for GATEWAY_<NAME>_FILE secrets (CWE-526).
package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func secretEnv(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSecretFilesSupplyAndReject(t *testing.T) {
	d := t.TempDir()
	w := func(name, body string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := w("admin", "admin-key-0123456789abc\n")
	get, err := withSecretFiles(secretEnv(map[string]string{"GATEWAY_ADMIN_KEY_FILE": good}))
	if err != nil || get("GATEWAY_ADMIN_KEY") != "admin-key-0123456789abc" {
		t.Fatalf("file secret not read: %v", err)
	}
	cases := map[string]map[string]string{
		"both":    {"GATEWAY_ADMIN_KEY_FILE": good, "GATEWAY_ADMIN_KEY": "x"},
		"missing": {"GATEWAY_ADMIN_KEY_FILE": filepath.Join(d, "nope")},
		"dir":     {"GATEWAY_ADMIN_KEY_FILE": d},
		"empty":   {"GATEWAY_ADMIN_KEY_FILE": w("empty", "\n")},
		"big":     {"GATEWAY_ADMIN_KEY_FILE": w("big", strings.Repeat("a", maxSecretFileBytes+1))},
	}
	for name, env := range cases {
		if _, err := withSecretFiles(secretEnv(env)); err == nil {
			t.Errorf("%s: want error", name)
		} else if strings.Contains(err.Error(), "admin-key-0123") {
			t.Errorf("%s: error leaks content", name)
		}
	}
	// End to end: the file value passes Validate like an env value.
	c, err := ConfigFromEnv(secretEnv(map[string]string{
		"GATEWAY_ADMIN_KEY_FILE": good, "GATEWAY_ENROLL_TOKEN_FILE": w("enr", "enroll-token-0123456789"),
		"GATEWAY_SIGNING_KEY_FILE": w("sig", "signing-key-0123456789ab")}))
	if err != nil || c.AdminKey != "admin-key-0123456789abc" || c.EnrollToken != "enroll-token-0123456789" {
		t.Fatalf("ConfigFromEnv: %v %+v", err, c.AdminKey)
	}
}

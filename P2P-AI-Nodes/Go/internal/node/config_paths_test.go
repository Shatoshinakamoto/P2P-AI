package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigResolvesBothTLSTrustStoresRelativeToConfig(t *testing.T) {
	dir := t.TempDir()
	raw := `{"node_name":"n","gateway_url":"https://gateway.example","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("a", 64) + `","identity_key_file":"keys/node.key","tls":{"ca_file":"certs/gateway-ca.pem"},"ollama_url":"https://ollama.example","ollama_tls":{"ca_file":"certs/ollama-ca.pem"}}`
	configPath := filepath.Join(dir, "node.json")
	if err := os.WriteFile(configPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct{ got, want string }{
		{cfg.IdentityKeyFile, filepath.Join(dir, "keys/node.key")},
		{cfg.TLS.CAFile, filepath.Join(dir, "certs/gateway-ca.pem")},
		{cfg.OllamaTLS.CAFile, filepath.Join(dir, "certs/ollama-ca.pem")},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("resolved path = %q, want %q", check.got, check.want)
		}
	}
}

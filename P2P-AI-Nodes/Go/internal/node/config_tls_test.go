package node

import (
	"strings"
	"testing"
)

func TestParseConfigValidatesOllamaTLS(t *testing.T) {
	base := `{"node_name":"n","gateway_url":"http://127.0.0.1:8080","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("a", 64) + `"}`
	valid := strings.Replace(base, "}", `, "ollama_url":"https://ollama.example:11434", "ollama_tls":{"ca_file":"ca.pem","pin_sha256":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}}`, 1)
	if _, err := ParseConfig([]byte(valid)); err != nil {
		t.Fatalf("valid HTTPS Ollama TLS config rejected: %v", err)
	}
	invalid := []string{
		strings.Replace(base, "}", `, "ollama_tls":{"ca_file":"ca.pem"}}`, 1),
		strings.Replace(base, "}", `, "ollama_tls":{"client_key_file":"client.key"}}`, 1),
		strings.Replace(base, "}", `, "ollama_url":"https://ollama.example:11434", "ollama_tls":{"pin_sha256":"bad"}}`, 1),
	}
	for i, raw := range invalid {
		if _, err := ParseConfig([]byte(raw)); err == nil {
			t.Errorf("invalid TLS config %d accepted", i)
		}
	}
}

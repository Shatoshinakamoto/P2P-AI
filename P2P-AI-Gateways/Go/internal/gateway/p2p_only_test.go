package gateway

import "testing"

func TestP2POnlyRejectsStaticOllama(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AdminKey = adminKey
	cfg.P2POnly = true
	cfg.OllamaURL = "http://127.0.0.1:11434"
	if err := cfg.Validate(); err == nil {
		t.Fatal("P2P-only gateway accepted a gateway-local Ollama URL")
	}

	cfg.OllamaURL = ""
	if err := cfg.Validate(); err != nil {
		t.Fatalf("P2P-only gateway with no local Ollama should validate: %v", err)
	}
}

func TestP2POnlyEnvironmentFlag(t *testing.T) {
	values := map[string]string{
		"GATEWAY_ADMIN_KEY":  adminKey,
		"GATEWAY_P2P_ONLY":   "true",
		"GATEWAY_OLLAMA_URL": "http://127.0.0.1:11434",
	}
	_, err := ConfigFromEnv(func(k string) string { return values[k] })
	if err == nil {
		t.Fatal("P2P-only environment accepted GATEWAY_OLLAMA_URL")
	}

	values["GATEWAY_OLLAMA_URL"] = ""
	cfg, err := ConfigFromEnv(func(k string) string { return values[k] })
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.P2POnly {
		t.Fatal("GATEWAY_P2P_ONLY=true was not parsed")
	}
}

package gateway

// node_model_engine_test.go — ADR-038 E1: the gateway reads a node's model_engine and nexus record strictly.

import "testing"

func TestModelEngineOf(t *testing.T) {
	nx := func(v any) Map { return Map{"profile_version": 1.0, "engine_version": v} }
	cases := []struct {
		name        string
		caps        Map
		engine, ver string
	}{
		{"not reported", Map{}, "", ""},
		{"ollama", Map{"model_engine": "ollama", "nexus": nx("9.9")}, "ollama", ""},
		{"nexus", Map{"model_engine": "nexus-proxy", "nexus": nx("0.1.0")}, "nexus-proxy", "0.1.0"},
		{"nexus without record", Map{"model_engine": "nexus-proxy"}, "nexus-proxy", ""},
		{"runtime not accepted", Map{"model_engine": "nexus-runtime"}, "", ""},
		{"unknown engine", Map{"model_engine": "<b>x</b>"}, "", ""},
		{"engine not a string", Map{"model_engine": 1.0}, "", ""},
		{"profile v2", Map{"model_engine": "nexus-proxy", "nexus": Map{"profile_version": 2.0, "engine_version": "1"}}, "nexus-proxy", ""},
		{"version injection", Map{"model_engine": "nexus-proxy", "nexus": nx("1\nfake")}, "nexus-proxy", ""},
		{"version markup", Map{"model_engine": "nexus-proxy", "nexus": nx("<script>")}, "nexus-proxy", ""},
		{"record not an object", Map{"model_engine": "nexus-proxy", "nexus": "0.1.0"}, "nexus-proxy", ""},
	}
	for _, c := range cases {
		e, v := modelEngineOf(c.caps)
		if e != c.engine || v != c.ver {
			t.Errorf("%s: got %q %q, want %q %q", c.name, e, v, c.engine, c.ver)
		}
	}
}

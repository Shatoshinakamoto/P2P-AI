package node

// Tests for the join-file check (joinfile.go, ADR-039 M1c) and upstreams_file (upstreams.go). The join cases follow
// the rules of P2P-AI-Desktop/core/src/join.rs so both readers accept and refuse the same files.

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var joinNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

const joinCA = "-----BEGIN CERTIFICATE-----\nMIIBszCCAVmgAwIBAgIUQ0Fhc2VkZm9yam9pbnRlc3Q=\n-----END CERTIFICATE-----"

func joinDoc(over map[string]any) string {
	m := map[string]any{"format": "p2p-join/1", "gateway_id": "gw-2", "gateway_url": "https://gw2.example:8090",
		"gateway_pubkey_hex": strings.Repeat("b", 64), "tls_pins": []any{strings.Repeat("c", 64)},
		"enroll_token": "tok-0123456789abcdef", "created": "2026-12-02T00:00:00Z", "expires": "2026-12-03T00:00:00Z"}
	for k, v := range over {
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestJoinFileValid(t *testing.T) {
	jf, err := ParseJoinFile(strings.NewReader(joinDoc(map[string]any{"ca_pem": joinCA})), joinNow)
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(jf.JoinCheckLines(), "\n"), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			t.Fatalf("bad line %q", l)
		}
		lines[k] = v
	}
	if len(lines) != 10 || lines["role"] != "gateway" || lines["gateway_url"] != "https://gw2.example:8090" || lines["gateway_id"] != "gw-2" ||
		lines["tls_pins"] != strings.Repeat("c", 64) || lines["enroll_token"] != "tok-0123456789abcdef" ||
		lines["expires"] != "2026-12-03T00:00:00Z" || lines["relays"] != "" {
		t.Fatal(lines)
	}
	ca, err := base64.StdEncoding.DecodeString(lines["ca_pem_b64"])
	if err != nil || strings.TrimSpace(string(ca)) != joinCA {
		t.Fatal("ca", err)
	}
	// A relayed gateway: relay name with relays and rendezvous.
	reach := "https://" + strings.Repeat("a", 40) + ".reach.p2p-ai.invalid:8090"
	if _, err := ParseJoinFile(strings.NewReader(joinDoc(map[string]any{"gateway_url": reach,
		"reach_relays": []any{"https://relay.example"}, "reach_rendezvous": []any{"https://rv.example"}})), joinNow); err != nil {
		t.Fatal(err)
	}
	// ADR-039 M4: a Dev-Orchestrator's slot invitation has no token; an owner file for one keeps it.
	jf, err = ParseJoinFile(strings.NewReader(joinDoc(map[string]any{"role": "dev-orchestrator", "enroll_token": nil})), joinNow)
	if err != nil || jf.Role != "dev-orchestrator" || !strings.Contains(jf.JoinCheckLines(), "\nrole=dev-orchestrator\nenroll_token=\n") {
		t.Fatal("slot invitation", err)
	}
	jf, err = ParseJoinFile(strings.NewReader(joinDoc(map[string]any{"role": "dev-orchestrator"})), joinNow)
	if err != nil || jf.Role != "dev-orchestrator" || !strings.HasSuffix(jf.JoinCheckLines(), "enroll_token=tok-0123456789abcdef\n") {
		t.Fatal("owner file", err)
	}
}

func TestJoinFileRefused(t *testing.T) {
	reach := "https://" + strings.Repeat("a", 40) + ".reach.p2p-ai.invalid:8090"
	cases := map[string]string{
		"not json":          "{",
		"trailing data":     joinDoc(nil) + "{}",
		"unknown field":     joinDoc(map[string]any{"extra": 1}),
		"format":            joinDoc(map[string]any{"format": "p2p-join/2"}),
		"id dash":           joinDoc(map[string]any{"gateway_id": "-gw"}),
		"id newline":        joinDoc(map[string]any{"gateway_id": "gw\nx=1"}),
		"http url":          joinDoc(map[string]any{"gateway_url": "http://gw2.example"}),
		"url path":          joinDoc(map[string]any{"gateway_url": "https://gw2.example/x"}),
		"url port":          joinDoc(map[string]any{"gateway_url": "https://gw2.example:70000"}),
		"url userinfo":      joinDoc(map[string]any{"gateway_url": "https://u@gw2.example"}),
		"pubkey upper":      joinDoc(map[string]any{"gateway_pubkey_hex": strings.Repeat("B", 64)}),
		"no pins":           joinDoc(map[string]any{"tls_pins": []any{}}),
		"five pins":         joinDoc(map[string]any{"tls_pins": []any{strings.Repeat("c", 64), strings.Repeat("c", 64), strings.Repeat("c", 64), strings.Repeat("c", 64), strings.Repeat("c", 64)}}),
		"ca with key":       joinDoc(map[string]any{"ca_pem": joinCA + "\n-----BEGIN PRIVATE KEY-----\nAA==\n-----END PRIVATE KEY-----"}),
		"relays no reach":   joinDoc(map[string]any{"reach_relays": []any{"https://relay.example"}}),
		"reach no relays":   joinDoc(map[string]any{"gateway_url": reach}),
		"empty relays":      joinDoc(map[string]any{"gateway_url": reach, "reach_relays": []any{}}),
		"rendezvous alone":  joinDoc(map[string]any{"reach_rendezvous": []any{"https://rv.example"}}),
		"relay is reach":    joinDoc(map[string]any{"gateway_url": reach, "reach_relays": []any{reach}}),
		"no token":          joinDoc(map[string]any{"enroll_token": nil}),
		"gateway no token":  joinDoc(map[string]any{"role": "gateway", "enroll_token": nil}),
		"bad role":          joinDoc(map[string]any{"role": "hub"}),
		"role not string":   joinDoc(map[string]any{"role": 1}),
		"empty token orch":  joinDoc(map[string]any{"role": "dev-orchestrator", "enroll_token": ""}),
		"short token":       joinDoc(map[string]any{"enroll_token": "short"}),
		"token space":       joinDoc(map[string]any{"enroll_token": "tok 0123456789abcdef"}),
		"bad created":       joinDoc(map[string]any{"created": "2026-12-02 00:00:00"}),
		"expires first":     joinDoc(map[string]any{"expires": "2026-12-01T00:00:00Z"}),
		"too long validity": joinDoc(map[string]any{"expires": "2027-02-01T00:00:00Z"}),
		"expired":           joinDoc(map[string]any{"created": "2026-11-01T00:00:00Z", "expires": "2026-11-02T00:00:00Z"}),
		"bad date":          joinDoc(map[string]any{"expires": "2026-02-30T00:00:00Z"}),
		"too large":         joinDoc(map[string]any{"ca_pem": strings.Repeat("A", 70<<10)}),
	}
	for name, doc := range cases {
		_, err := ParseJoinFile(strings.NewReader(doc), joinNow)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		// SECURITY: an error never echoes the token or other values (CWE-532, CWE-117).
		if strings.Contains(err.Error(), "tok-0123") || strings.Contains(err.Error(), "gw2.example") {
			t.Errorf("%s: error leaks a value: %v", name, err)
		}
	}
}

func TestUpstreamsFile(t *testing.T) {
	dir := t.TempDir()
	list := []any{map[string]any{"name": "gw2", "gateway_url": "https://gw2.example", "gateway_id": "gw-2",
		"gateway_public_key_hex": strings.Repeat("b", 64), "enroll_token_file": "gw2.token", "tls": map[string]any{"ca_file": "gw2-ca.pem"}}}
	ub, _ := json.Marshal(list)
	if err := os.MkdirAll(filepath.Join(dir, "up"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "up", "upstreams.json"), ub, 0o600); err != nil {
		t.Fatal(err)
	}
	write := func(extra map[string]any) string {
		b, _ := upCfg(t, extra)
		p := filepath.Join(dir, "node.json")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c, err := LoadConfig(write(map[string]any{"upstreams_file": "up/upstreams.json"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Upstreams) != 1 || c.Upstreams[0].Weight != 1 || c.Upstreams[0].EnrollTokenFile != filepath.Join(dir, "up", "gw2.token") ||
		c.Upstreams[0].TLS.CAFile != filepath.Join(dir, "up", "gw2-ca.pem") {
		t.Fatalf("%+v", c.Upstreams)
	}
	if _, err := LoadConfig(write(map[string]any{"upstreams_file": "up/upstreams.json", "upstreams": list})); err == nil {
		t.Fatal("both upstreams and upstreams_file accepted")
	}
	for name, body := range map[string]string{
		"unknown key": `[{"name":"gw2","gateway_url":"https://gw2.example","gateway_id":"gw-2","gateway_public_key_hex":"` + strings.Repeat("b", 64) + `","pin":"x"}]`,
		"not array":   `{"name":"gw2"}`,
		"trailing":    string(ub) + "[]",
		"invalid":     `[{"name":"GW"}]`,
		"too large":   "[" + strings.Repeat(" ", 70<<10) + "]",
	} {
		if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(write(map[string]any{"upstreams_file": "bad.json"})); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := LoadConfig(write(map[string]any{"upstreams_file": "missing.json"})); err == nil {
		t.Fatal("missing file accepted")
	}
}

// TestUpstreamsFileFromSetup loads an upstreams.json in the exact shape deploy/volunteer/setup.sh --also-join writes
// (a join file with a CA, an auto pick trusted by its pin alone, and one with no pin), so the two sides stay in step.
// Absolute paths (/run/secrets, /gateway inside the container) are kept as they are (on Linux).
func TestUpstreamsFileFromSetup(t *testing.T) {
	dir := t.TempDir()
	k, p := strings.Repeat("b", 64), strings.Repeat("c", 64)
	body := `[
  {"name": "up2", "kind": "gateway", "gateway_url": "https://gw2.example.org:8090", "gateway_id": "gw-2", "gateway_public_key_hex": "` + k + `", "enroll_token_file": "/run/secrets/upstream_token_1", "gateway_proxy": "http://gateway-relay:3128", "tls": {"pin_sha256": "` + p + `", "ca_file": "/gateway/upstream-up2-ca.pem"}},
  {"name": "up3", "kind": "gateway", "gateway_url": "https://picked.example.org:8090", "gateway_id": "picked-gw", "gateway_public_key_hex": "` + k + `", "gateway_proxy": "http://gateway-relay:3128", "tls": {"pin_sha256": "` + p + `", "pin_only": true}},
  {"name": "up4", "kind": "gateway", "gateway_url": "https://gw4.example.org", "gateway_id": "gw-4", "gateway_public_key_hex": "` + k + `", "gateway_proxy": "http://gateway-relay:3128", "tls": {}}
]
`
	if err := os.WriteFile(filepath.Join(dir, "upstreams.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := upCfg(t, map[string]any{"upstreams_file": filepath.Join(dir, "upstreams.json"), "gateway_proxy": "http://gateway-relay:3128",
		"gateway_url": "https://gw.example.org:8090"})
	p2 := filepath.Join(dir, "node.json")
	if err := os.WriteFile(p2, b, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadConfig(p2)
	if err != nil {
		t.Fatal(err)
	}
	// The container paths are absolute on Linux, where the node runs in the stack; on Windows "/run/..." is not absolute
	// (it has no drive), so it resolves against the file's folder like any relative path.
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	if len(c.Upstreams) != 3 || c.Upstreams[0].EnrollTokenFile != abs("/run/secrets/upstream_token_1") ||
		c.Upstreams[0].TLS.CAFile != abs("/gateway/upstream-up2-ca.pem") || !c.Upstreams[1].TLS.PinOnly || c.Upstreams[2].EnrollTokenFile != "" {
		t.Fatalf("%+v", c.Upstreams)
	}
}

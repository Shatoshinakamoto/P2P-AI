package node

// Tests for the ollama_url policy (NODE-SPEC 10.1, SSRF defence CWE-918), driven by spec/vectors.json.

import (
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
)

type ollamaVectors struct {
	OllamaURL struct {
		URLs []struct {
			URL         string `json:"url"`
			AllowRemote bool   `json:"allow_remote"`
			Expect      string `json:"expect"`
		} `json:"urls"`
		Addresses []struct {
			IP          string `json:"ip"`
			Scheme      string `json:"scheme"`
			AllowRemote bool   `json:"allow_remote"`
			Expect      string `json:"expect"`
		} `json:"addresses"`
	} `json:"ollama_url"`
}

func loadOllamaVectors(t *testing.T) ollamaVectors {
	t.Helper()
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v ollamaVectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.OllamaURL.URLs) == 0 || len(v.OllamaURL.Addresses) == 0 {
		t.Fatal("ollama_url vectors missing")
	}
	return v
}

func TestOllamaURLVectors(t *testing.T) {
	for _, c := range loadOllamaVectors(t).OllamaURL.URLs {
		_, err := CheckOllamaURL(c.URL, c.AllowRemote)
		if (c.Expect == "ok") != (err == nil) {
			t.Errorf("%q allow_remote=%v: expect %s, err=%v", c.URL, c.AllowRemote, c.Expect, err)
		}
		if err != nil && !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: error is not ErrPolicy: %v", c.URL, err)
		}
	}
}

func TestOllamaAddressVectors(t *testing.T) {
	for _, c := range loadOllamaVectors(t).OllamaURL.Addresses {
		a := netip.MustParseAddr(c.IP)
		if got := AddressAllowed(a, c.Scheme, c.AllowRemote); got != (c.Expect == "allow") {
			t.Errorf("%s %s allow_remote=%v: got %v want %s", c.IP, c.Scheme, c.AllowRemote, got, c.Expect)
		}
	}
}

func TestPolicyControlRefusesResolvedMetadata(t *testing.T) {
	ctl := policyControl("http", false)
	if err := ctl("tcp4", "169.254.169.254:80", nil); err == nil {
		t.Fatal("metadata address must be refused at dial time")
	}
	if err := ctl("tcp6", "[::ffff:169.254.169.254]:80", nil); err == nil {
		t.Fatal("mapped metadata address must be refused at dial time")
	}
	if err := ctl("tcp4", "127.0.0.1:11434", nil); err != nil {
		t.Fatal(err)
	}
}

func TestConfigRejectsMetadataOllamaURL(t *testing.T) {
	base := `{"node_name":"n","gateway_url":"http://127.0.0.1:1","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("0", 64) + `"`
	if _, err := ParseConfig([]byte(base + `,"ollama_url":"http://169.254.169.254"}`)); err == nil {
		t.Fatal("metadata ollama_url accepted")
	}
	if _, err := ParseConfig([]byte(base + `,"ollama_url":"https://8.8.8.8","ollama_allow_remote":"yes"}`)); err == nil {
		t.Fatal("non-boolean ollama_allow_remote accepted")
	}
	c, err := ParseConfig([]byte(base + `,"ollama_url":"https://8.8.8.8","ollama_allow_remote":true}`))
	if err != nil || !c.OllamaAllowRemote {
		t.Fatalf("remote https with allow_remote refused: %v", err)
	}
	if _, err := NewOllamaWithPolicy("http://169.254.169.254", TLSConfig{}, true); err == nil {
		t.Fatal("NewOllamaWithPolicy accepted metadata")
	}
}

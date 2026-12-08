package gateway

// licence_facts_test.go -- ADR-056 licence facts, the shared-network serving rule (L0) and licence receipts (D59).
//
// Security focus: the facts file is strict (unknown keys, bad versions, bad names and licence typos stop start-up),
// group/world-writable files are refused, unverified entries are ignored unless the operator opts in, a no-host
// model is refused on a shared network with 403 licence_conflict even without a licence constraint, and the
// catalogue always wins over the file. CWE-20, CWE-732, CWE-863, NIST AC-3, CM-6.

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeFacts writes a facts document with mode 0600 and returns its path.
func writeFacts(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "model-licenses.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const factsDoc = `{"_comment":"test","version":1,"models":{
 "m":{"licence":"mnpl-0.1","source":"https://example.invalid/licence","verified":true},
 "free":{"licence":"apache-2.0","source":"x","verified":true},
 "guess":{"licence":"mnpl-0.1","source":"x","verified":false}}}`

func TestParseLicenceFacts(t *testing.T) {
	m, err := parseLicenceFacts([]byte(factsDoc), false)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m["m"], "mnpl-0.1", "verified entry")
	eq(t, m["free"], "apache-2.0", "verified entry")
	if _, ok := m["guess"]; ok {
		t.Fatal("an unverified entry was used without GATEWAY_MODEL_LICENCES_UNVERIFIED=on")
	}
	m, err = parseLicenceFacts([]byte(factsDoc), true)
	if err != nil || m["guess"] != "mnpl-0.1" {
		t.Fatalf("unverified on: %v %v", m, err)
	}
	for name, doc := range map[string]string{
		"unknown key":   `{"version":1,"models":{},"extra":1}`,
		"unknown field": `{"version":1,"models":{"m":{"licence":"mit","verifed":true}}}`,
		"version":       `{"version":2,"models":{}}`,
		"bad name":      `{"version":1,"models":{"../x":{"licence":"mit","verified":true}}}`,
		"licence typo":  `{"version":1,"models":{"m":{"licence":"apache-2.1-typo","verified":true}}}`,
		"trailing":      `{"version":1,"models":{}} {}`,
		"long source":   `{"version":1,"models":{"m":{"licence":"mit","source":"` + strings.Repeat("s", maxLicenceFactSource+1) + `"}}}`,
		"not json":      `models: m`,
	} {
		if _, err := parseLicenceFacts([]byte(doc), false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLoadLicenceFactsFileChecks(t *testing.T) {
	p := writeFacts(t, factsDoc)
	if _, err := loadLicenceFacts(p, false); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLicenceFacts(filepath.Dir(p), false); err == nil {
		t.Error("a directory was accepted")
	}
	if _, err := loadLicenceFacts(p+".missing", false); err == nil {
		t.Error("a missing file was accepted")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(p, 0o666); err != nil {
			t.Fatal(err)
		}
		if _, err := loadLicenceFacts(p, false); err == nil {
			t.Error("a world-writable file was accepted")
		}
	}
}

func TestLicenceFactsConfigWords(t *testing.T) {
	for _, kv := range [][2]string{{"MODEL_LICENCES_UNVERIFIED", "yes"}, {"LICENCE_SHARED_NETWORK", "1"}, {"LICENCE_RECEIPTS", "maybe"}} {
		var c Config
		licenceFactsFromEnv(&c, func(k, d string) string {
			if k == kv[0] {
				return kv[1]
			}
			return d
		})
		if err := validLicenceFacts(&c); err == nil {
			t.Errorf("%s=%s accepted", kv[0], kv[1])
		}
	}
	var c Config
	licenceFactsFromEnv(&c, func(_, d string) string { return d })
	if err := validLicenceFacts(&c); err != nil || !c.LicenceFacts.SharedNetwork || !c.LicenceFacts.Receipts || c.LicenceFacts.Unverified {
		t.Fatalf("defaults: %+v %v", c.LicenceFacts, err)
	}
}

// TestLicenceFactsServingRule: the mock node serves model "m"; with the facts file naming it MNPL the request is
// refused 403 licence_conflict on a shared network, served when the operator says the network is private.
func TestLicenceFactsServingRule(t *testing.T) {
	facts := writeFacts(t, factsDoc)
	e := setup(t, func(c *Config) {
		c.LicenceFacts.File = facts
		c.LicenceFacts.SharedNetwork = true
	})
	e.addNode("n1", 24, nil)
	r := e.call("POST", "/v1/chat/completions", e.userKey(-1), chat("hello", nil))
	eq(t, r.status, 403, r.text)
	if !strings.Contains(r.text, "licence_conflict") {
		t.Fatalf("code: %s", r.text)
	}

	p := setup(t, func(c *Config) {
		c.LicenceFacts.File = facts
		c.LicenceFacts.SharedNetwork = false
		c.LicenceFacts.Receipts = true
	})
	p.addNode("n1", 24, nil)
	r = p.call("POST", "/v1/chat/completions", p.userKey(-1), chat("hello", nil))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Model-License"), "LicenseRef-MNPL-0.1", "receipt licence")
	// MNPL carries blocks (non-commercial, no-host), not duties of the reader, so there is no obligations header.
	eq(t, r.h.Get("X-P2P-License-Obligations"), "", "MNPL obligations")
}

// TestLicenceReceiptsOff: no receipt headers when GATEWAY_LICENCE_RECEIPTS=off or the licence is not known.
func TestLicenceReceiptsOff(t *testing.T) {
	e := setup(t, nil) // no facts file: licence unknown, so no receipt
	e.addNode("n1", 24, nil)
	r := e.call("POST", "/v1/chat/completions", e.userKey(-1), chat("hello", nil))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Model-License"), "", "no receipt without a licence")

	g := &Gateway{}
	g.Cfg.LicenceFacts = LicenceFacts{Receipts: false, Models: map[string]string{"m": "apache-2.0"}}
	h := http.Header{}
	g.setLicenceReceipt(h, "m")
	if len(h) != 0 {
		t.Fatalf("receipts off still set %v", h)
	}
	g.Cfg.LicenceFacts.Receipts = true
	g.setLicenceReceipt(h, "m")
	eq(t, h.Get("X-P2P-Model-License"), "Apache-2.0", "receipt on")
}

// TestShippedLicenceFactsFile: deploy/model-licenses.json (generated by scripts/license_policy.py facts) passes the
// gateway's strict parser, so an operator who points GATEWAY_MODEL_LICENCES_FILE at it can start.
func TestShippedLicenceFactsFile(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "model-licenses.json"))
	if err != nil {
		t.Skip("repository deploy folder not present:", err)
	}
	m, err := parseLicenceFacts(b, false)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, m["codestral:22b"], "mnpl-0.1", "codestral")
	eq(t, m["qwen2.5:3b"], "qwen-research", "qwen 3b")
	if _, ok := m["qwen2.5:32b"]; ok {
		t.Fatal("an unverified family-rule entry was used")
	}
}

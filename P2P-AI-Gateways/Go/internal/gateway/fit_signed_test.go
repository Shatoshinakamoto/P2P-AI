// fit_signed_test.go - NR-15 / RTM-19 signed fit cards (fit_signed.go): the nexus-engine sample card verifies with
// its pinned test key and gives the same median as Rust; unpinned keys, edited bytes, wrong key ids, extra fields,
// non-integer numbers, impossible runs and oversized lists are refused (CWE-20, CWE-345, CWE-347, CWE-400); verified
// cards replace the node's claim only for models it offers, and the router reports them as "signed".
// Security: every key here is a test key (the sample card's key is nexus-engine's throwaway fixture key).
package gateway

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

const sampleFitKey = "5271a6358cbf2b284bc098d79374f04516e1ae59c1cea9d586e4b18f38dea06c"

func sampleFitCard(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/fit-cards/measured.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustKeys(t *testing.T, raw string) map[string]ed25519.PublicKey {
	t.Helper()
	k, err := parseFitCardKeys(raw)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// signTestCard re-signs a card map with a fresh test key, the way nexus-fit does.
func signTestCard(t *testing.T, card map[string]any, priv ed25519.PrivateKey) []byte {
	t.Helper()
	delete(card, "sig")
	var canon bytes.Buffer
	canon.WriteString(fitSignedPrefix)
	if err := fitCanonical(card, 0, &canon); err != nil {
		t.Fatal(err)
	}
	pub := priv.Public().(ed25519.PublicKey)
	card["sig"] = map[string]any{"alg": "ed25519", "key_id": fitCardKeyID(pub), "public_key": hex.EncodeToString(pub),
		"sig": hex.EncodeToString(ed25519.Sign(priv, canon.Bytes()))}
	out, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func decodeCard(t *testing.T, b []byte) map[string]any {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestFitSignedSampleCardFromNexusEngine(t *testing.T) {
	r, err := verifyFitCard(sampleFitCard(t), mustKeys(t, sampleFitKey))
	if err != nil {
		t.Fatal(err)
	}
	// nexus-fit --verify-card prints "median decode 34.08 tok/s over 3 runs" for this card; 31e9 / 909521 us = 34083 milli tok/s.
	if math.Abs(r.DecodeTPS-34.083) > 1e-9 || r.KeyID != "f1b3c6df4693e1f1" {
		t.Fatalf("got %+v", r)
	}
	if math.Abs(r.PrefillTPS-10*1e6/109918) > 1e-6 {
		t.Fatalf("prefill %v", r.PrefillTPS)
	}
}

func TestFitSignedRefusals(t *testing.T) {
	good := sampleFitCard(t)
	keys := mustKeys(t, sampleFitKey)
	other := mustKeys(t, strings.Repeat("ab", 32))
	if _, err := verifyFitCard(good, other); err == nil {
		t.Fatal("unpinned signer accepted")
	}
	if _, err := verifyFitCard(nil, keys); err == nil {
		t.Fatal("empty accepted")
	}
	if _, err := verifyFitCard(bytes.Repeat([]byte(" "), fitSignedMaxBytes+1), keys); err == nil {
		t.Fatal("oversized accepted")
	}
	edits := map[string]func(m map[string]any){
		"edited run": func(m map[string]any) {
			m["card"].(map[string]any)["body"].(map[string]any)["runs"].([]any)[0].(map[string]any)["total_us"] = json.Number("525223")
		},
		"extra field": func(m map[string]any) {
			m["card"].(map[string]any)["body"].(map[string]any)["predicted"] = json.Number("1")
		},
		"float":       func(m map[string]any) { m["created_at"] = json.Number("1796679097.5") },
		"wrong kind":  func(m map[string]any) { m["card"].(map[string]any)["kind"] = "machine" },
		"key id swap": func(m map[string]any) { m["sig"].(map[string]any)["key_id"] = "0123456789abcdef" },
		"bad string": func(m map[string]any) {
			m["card"].(map[string]any)["body"].(map[string]any)["runtime"].(map[string]any)["backend"] = "cpu/../x"
		},
		"other format": func(m map[string]any) { m["format"] = "nexus-fit-card-v2" },
	}
	for name, edit := range edits {
		m := decodeCard(t, good)
		edit(m)
		b, _ := json.Marshal(m)
		if _, err := verifyFitCard(b, keys); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	// A correctly signed card with an impossible run (TTFT after the end) is refused before the signature counts.
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))
	m := decodeCard(t, good)
	run := m["card"].(map[string]any)["body"].(map[string]any)["runs"].([]any)[0].(map[string]any)
	run["ttft_us"], run["total_us"] = json.Number("2000"), json.Number("1000")
	pinned := map[string]ed25519.PublicKey{fitCardKeyID(priv.Public().(ed25519.PublicKey)): priv.Public().(ed25519.PublicKey)}
	if _, err := verifyFitCard(signTestCard(t, m, priv), pinned); err == nil {
		t.Fatal("impossible run accepted")
	}
	// The same key signing a sane card is accepted (the helper matches nexus-fit's bytes).
	if _, err := verifyFitCard(signTestCard(t, decodeCard(t, good), priv), pinned); err != nil {
		t.Fatal(err)
	}
}

func TestFitCardKeysSetting(t *testing.T) {
	if k, err := parseFitCardKeys(""); k != nil || err != nil {
		t.Fatal("empty must be off")
	}
	for _, bad := range []string{"xyz", strings.Repeat("a", 63), strings.Repeat("g", 64), sampleFitKey + ",nope",
		strings.TrimSuffix(strings.Repeat(sampleFitKey+",", 0), ",")} {
		if bad == "" {
			continue
		}
		if _, err := parseFitCardKeys(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	many := make([]string, 33)
	for i := range many {
		many[i] = hex.EncodeToString(bytes.Repeat([]byte{byte(i + 1)}, 32))
	}
	if _, err := parseFitCardKeys(strings.Join(many, ",")); err == nil {
		t.Fatal("33 keys accepted")
	}
	f := FabricConfig{FitCardKeys: "nope"}
	if f.validateFitCardKeys() == nil {
		t.Fatal("bad setting passed start-up check")
	}
}

func TestApplyFitSignedAndRouting(t *testing.T) {
	keys := mustKeys(t, sampleFitKey)
	entry := func(model string) map[string]any {
		return map[string]any{"model": model, "card": string(sampleFitCard(t))}
	}
	// Off without keys; cards for models the node does not offer are ignored.
	if c := applyFitSigned(nil, []any{entry("m")}, nil, map[string]string{"m": ""}, fitMatchReport); c != nil {
		t.Fatal("applied without keys")
	}
	if c := applyFitSigned(nil, []any{entry("other")}, keys, map[string]string{"m": ""}, fitMatchReport); c != nil {
		t.Fatal("applied for a model the node does not offer")
	}
	// More than the cap: the whole list is refused.
	over := make([]any, fitSignedMaxCards+1)
	for i := range over {
		over[i] = entry("m")
	}
	if c := applyFitSigned(nil, over, keys, map[string]string{"m": ""}, fitMatchReport); c != nil {
		t.Fatal("over-cap list applied")
	}
	// A verified card replaces the node's own (overstated) claim and the router says "signed".
	own := &fitCard{Models: map[string]fitClaim{"m": {DecodeTPS: 900, PrefillTPS: 5000}}}
	c := applyFitSigned(own, []any{entry("m"), map[string]any{"model": "m", "card": "{}"}, "junk"}, keys, map[string]string{"m": ""}, fitMatchReport)
	n := mk("n1", "mid")
	n.Fit = c
	dec, pre, src, _ := fitRates(n, "m")
	if src != "signed" || math.Abs(dec-34.083) > 1e-9 || pre <= 0 || c.Models["m"].SignedBy != "f1b3c6df4693e1f1" {
		t.Fatalf("got %v %v %s %+v", dec, pre, src, c.Models["m"])
	}
	if c.Models["m"].ModelMatch != "unknown" {
		t.Fatalf("model match %q", c.Models["m"].ModelMatch)
	}
	// The gateway's own measurements still win after enough jobs.
	for i := 0; i < fitMinSamples; i++ {
		fitObserveLocked(n, "m", 10)
	}
	if _, _, src, _ := fitRates(n, "m"); src != "measured" {
		t.Fatalf("measurements must replace the signed card, got %s", src)
	}
}

func TestFitSignedFromAttachedCapabilities(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.Fabric.FitCardKeys = sampleFitKey })
	n := newFakeNode(t, ae)
	card := string(sampleFitCard(t))
	n.extraCaps = Map{"fit_signed": []Map{{"model": "m", "card": card}, {"model": "not-loaded", "card": card}}}
	n.attach(enroll)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, x := range attachedNodes(ae.gw) {
			ae.gw.Reg.mu.Lock()
			fit := x.Fit
			var claim fitClaim
			var other bool
			if fit != nil {
				claim = fit.Models["m"]
				_, other = fit.Models["not-loaded"]
			}
			ae.gw.Reg.mu.Unlock()
			if fit != nil {
				// The fake node reports digest "aaa...", not the card's model hash: applied, marked mismatch (report).
				if claim.SignedBy != "f1b3c6df4693e1f1" || math.Abs(claim.DecodeTPS-34.083) > 1e-9 || other || claim.ModelMatch != "mismatch" {
					t.Fatalf("claim %+v other=%v", claim, other)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("signed card never applied")
}

func TestFitSignedModelMatch(t *testing.T) {
	keys := mustKeys(t, sampleFitKey)
	const cardSHA = "ca59ca7f13d0e15a8cfa77bd17e65d24f6844b554a7b6c12e07a5f89ff76844e"
	entry := []any{map[string]any{"model": "m", "card": string(sampleFitCard(t))}}
	cases := []struct {
		digest, mode, want string
		applied            bool
	}{
		{"sha256:" + strings.ToUpper(cardSHA), fitMatchRequire, "match", true},
		{cardSHA, fitMatchReport, "match", true},
		{strings.Repeat("a", 64), fitMatchReport, "mismatch", true},
		{strings.Repeat("a", 64), fitMatchRequire, "", false},
		{"", fitMatchRequire, "", false},
		{strings.Repeat("a", 64), fitMatchOff, "", true},
	}
	for _, c := range cases {
		got := applyFitSigned(nil, entry, keys, map[string]string{"m": c.digest}, c.mode)
		if (got != nil) != c.applied {
			t.Fatalf("%+v: applied=%v", c, got != nil)
		}
		if got != nil && got.Models["m"].ModelMatch != c.want {
			t.Fatalf("%+v: match %q", c, got.Models["m"].ModelMatch)
		}
	}
	if (FabricConfig{FitCardModelMatch: "strict"}).validateFitCardKeys() == nil {
		t.Fatal("bad mode accepted")
	}
	if (FabricConfig{}).fitCardMatchMode() != fitMatchReport {
		t.Fatal("default must be report")
	}
}

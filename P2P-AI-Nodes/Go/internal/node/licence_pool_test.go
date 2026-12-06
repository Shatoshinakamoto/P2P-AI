// File: P2P-AI-Nodes/Go/internal/node/licence_pool_test.go
//
// Purpose: LIC-10b tests: when the node lists licence_pool_v1, how it checks a job's licence_pool, and that the
// list reaches the NEXUS proxy as nexus_licence_pool and never reaches Ollama. Security cases: malformed lists,
// a non-forced engine, a proxy without the feature, and a proxy that drops the feature between check and send.
package node

import (
	"strings"
	"testing"
)

func poolBody(ids ...any) map[string]any {
	return map[string]any{"prompt": "hi", "licence_pool": map[string]any{"exclude": ids}}
}

// TestCheckLicencePool: plain runs pass; pool runs pass only when ready and well formed (CWE-863, CWE-20).
func TestCheckLicencePool(t *testing.T) {
	if checkLicencePool(map[string]any{"messages": []any{}}, false) != nil {
		t.Fatal("a plain run must pass")
	}
	if checkLicencePool(poolBody("nc-expert"), false) != errLicencePool {
		t.Fatal("a licence pool run must be refused when the node cannot honour it")
	}
	b := poolBody("nc-expert", "rail/adapter@1", "nc-expert")
	if err := checkLicencePool(b, true); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(licencePoolExclude(b), ","); got != "nc-expert,rail/adapter@1" {
		t.Fatalf("canonical list = %q", got)
	}
	many := make([]any, licencePoolMaxParts+1)
	for i := range many {
		many[i] = "p"
	}
	for _, bad := range []any{
		nil, "nc-expert", []any{"x"}, map[string]any{}, map[string]any{"exclude": []any{}},
		map[string]any{"exclude": "x"}, map[string]any{"exclude": []any{1.0}}, map[string]any{"exclude": []any{""}},
		map[string]any{"exclude": []any{"a b"}}, map[string]any{"exclude": []any{"new\nline"}},
		map[string]any{"exclude": []any{strings.Repeat("a", licencePoolMaxIDBytes+1)}},
		map[string]any{"exclude": many}, map[string]any{"exclude": []any{"a"}, "include": []any{"b"}},
	} {
		if err := checkLicencePool(map[string]any{"licence_pool": bad}, true); err != errLicencePoolShape {
			t.Fatalf("%#v: err %v", bad, err)
		}
	}
}

// poolHandshake makes the fake proxy list licence_pool_v1.
func poolHandshake(f *fakeNexus) {
	f.handshake["features"] = []any{"stateless", "tool-calls-out", licencePoolFeature}
}

// TestLicencePoolReadyNeedsForcedProxyWithFeature: only a forced NEXUS proxy that lists the feature qualifies.
func TestLicencePoolReadyNeedsForcedProxyWithFeature(t *testing.T) {
	m := NewMockOllama(map[string]string{"m:1": "sha256:" + strings.Repeat("a", 64)})
	t.Cleanup(m.Close)
	plain, err := NewOllamaWithPolicy(m.URL, TLSConfig{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if plain.LicencePoolReady() {
		t.Fatal("Ollama alone cannot leave model parts out")
	}
	// auto mode (may fall back to Ollama): never ready, even with the feature.
	o, _, f := ollamaWithNexus(t, false)
	f.set(poolHandshake)
	o.nx.handshake()
	if o.LicencePoolReady() {
		t.Fatal("a non-forced engine can fall back to Ollama and must not be ready")
	}
	// forced, proxy without the feature: not ready.
	o, _, f = ollamaWithNexus(t, true)
	o.nx.handshake()
	if o.LicencePoolReady() {
		t.Fatal("a proxy without licence_pool_v1 must not be ready")
	}
	f.set(poolHandshake)
	o.nx.handshake()
	if !o.LicencePoolReady() {
		t.Fatal("forced proxy listing licence_pool_v1 must be ready")
	}
}

// TestLicencePoolReachesProxyOnly: the canonical list goes to the proxy as nexus_licence_pool on generate and chat,
// nothing reaches Ollama, and a proxy that dropped the feature after the check makes the run fail (CWE-367).
func TestLicencePoolReachesProxyOnly(t *testing.T) {
	o, m, f := ollamaWithNexus(t, true)
	f.set(poolHandshake)
	o.nx.handshake()
	for _, cmd := range []map[string]any{
		poolBody("nc-expert"),
		{"messages": []any{map[string]any{"role": "user", "content": "hi"}}, "licence_pool": map[string]any{"exclude": []any{"nc-expert"}}},
	} {
		if err := checkLicencePool(cmd, o.LicencePoolReady()); err != nil {
			t.Fatal(err)
		}
		out, err := collect(t, o, cmd)
		if err != nil || out != "from-nexus" {
			t.Fatalf("out %q err %v", out, err)
		}
		f.mu.Lock()
		got := toJSON(f.lastBody["nexus_licence_pool"])
		_, leaked := f.lastBody["licence_pool"]
		f.mu.Unlock()
		if got != `{"exclude":["nc-expert"]}` || leaked {
			t.Fatalf("proxy body pool = %s, raw field forwarded %v", got, leaked)
		}
	}
	if ollamaGenerates(m) != 0 {
		t.Fatal("a pool run must never reach Ollama")
	}
	// The proxy drops the feature between the job check and the send: the run is refused, not sent.
	cmd := poolBody("nc-expert")
	if err := checkLicencePool(cmd, o.LicencePoolReady()); err != nil {
		t.Fatal(err)
	}
	f.set(func(f *fakeNexus) { f.handshake["features"] = []any{"stateless"} })
	o.nx.handshake()
	before := f.served()
	if _, err := collect(t, o, cmd); err != errLicencePool {
		t.Fatalf("err %v", err)
	}
	if f.served() != before {
		t.Fatal("nothing may be sent once the proxy no longer honours pools")
	}
	// A body whose pool skipped checkLicencePool (raw []any form) is refused too.
	if _, err := collect(t, o, poolBody("nc-expert")); err != errLicencePoolShape {
		t.Fatalf("unchecked pool: err %v", err)
	}
}

// TestCapabilitiesListLicencePoolOnlyWhenReady: licence_pool_v1 appears in capabilities only with a forced proxy
// that lists it, so a gateway never sends a pool job this node would have to refuse.
func TestCapabilitiesListLicencePoolOnlyWhenReady(t *testing.T) {
	_, _, n := setup(t)
	has := func() bool {
		fs, _ := n.Capabilities()["features"].([]string)
		for _, x := range fs {
			if x == licencePoolFeature {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("no pools without a NEXUS proxy")
	}
	f := newFakeNexus(t)
	f.set(poolHandshake)
	x, err := newNexusBackend(f.URL, TLSConfig{}, false, testNexusToken, true, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	n.Ol.SetNexus(x)
	n.handshakeNexusNow()
	if !has() {
		t.Fatal("forced proxy with licence_pool_v1: the node must list it")
	}
}

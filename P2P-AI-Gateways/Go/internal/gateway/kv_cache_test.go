package gateway

// kv_cache_test.go -- tests for the context memory (KV cache) a long-context request reserves
// on top of the model estimate (scheduler.go KVExtraGB, fitLocked, AcquireKV, Release).
//
// Security properties checked:
//   - CWE-400 / CWE-770 / NIST SC-5: a request that asks for a long context (num_ctx) cannot be
//     placed on a node whose device has no room for its KV cache, and concurrent long-context
//     requests cannot together overcommit a device; the memory comes back on release.
//   - CWE-20: GATEWAY_KV_CACHE_RATIO, GATEWAY_DEFAULT_CONTEXT_TOKENS and the explain route's
//     context_tokens are range-checked.
//   - Backward compatibility (no behaviour change for ordinary requests): a request within the
//     default context reserves exactly what it did before.

import (
	"math"
	"strings"
	"testing"
)

func kvRegistry(t *testing.T) *Registry {
	t.Helper()
	r, _ := testRegistry(t)
	r.sched.KVRatio, r.sched.DefaultCtx = 0.025, 4096
	return r
}

func kvNear(t *testing.T, got, want float64, what string) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

// The estimate: nothing within the default context or with the ratio off, then linear in the
// extra tokens and in the model size.
func TestKVExtraEstimate(t *testing.T) {
	r := kvRegistry(t)
	kvNear(t, r.KVExtraGB(4, 0), 0, "unset context")
	kvNear(t, r.KVExtraGB(4, 4096), 0, "default context")
	kvNear(t, r.KVExtraGB(4, 2048), 0, "shorter context")
	kvNear(t, r.KVExtraGB(4, 5096), 0.1, "1,000 extra tokens, 4 GB model")
	kvNear(t, r.KVExtraGB(8, 14096), 2, "10,000 extra tokens, 8 GB model")
	kvNear(t, r.KVExtraGB(0, 131072), 0, "cloud model (no local memory)")
	r.sched.KVRatio = 0
	kvNear(t, r.KVExtraGB(4, 131072), 0, "ratio 0 turns it off")
}

// A long context that does not fit next to the model is refused for a new load and for a
// resident model, with a reason the explain route shows.
func TestKVLongContextNeedsRoom(t *testing.T) {
	r := kvRegistry(t)
	n := addTestNode(t, r, &Node{Name: "g10", VRAMGB: 10})
	big := r.KVExtraGB(4, 131072) // 12.7 GB of context for a 4 GB model
	if c := r.CandidatesKV("m", 4, big, TrustPublic); len(c) != 0 {
		t.Fatalf("4 GB model + %.1f GB context placed on a 10 GB device: %s", big, names(c))
	}
	ex := r.ExplainKV("m", 4, big, TrustPublic)
	kvNear(t, ex["context_gb"].(float64), round2(big), "explain shows the context memory")
	if reasons := ex["excluded"].([]Map); len(reasons) != 1 || !strings.Contains(reasons[0]["reason"].(string), "requested context") {
		t.Fatalf("exclusion reason: %v", reasons)
	}
	if _, ok := r.AcquireKV(n, "m", 4, big); ok {
		t.Fatal("acquire must re-check the context memory")
	}
	// The model alone, and a moderate context, still fit.
	l, ok := r.AcquireKV(n, "m", 4, r.KVExtraGB(4, 32768)) // 2.87 GB of context
	if !ok {
		t.Fatal("4 GB model + 2.9 GB context should fit 10 GB")
	}
	// Now resident: sharing it with a context that no longer fits is refused too.
	if _, ok := r.AcquireKV(n, "m", 4, 3.5); ok {
		t.Fatal("resident model: 4 + 2.87 + 3.5 GB > 10 GB must be refused")
	}
	if c := r.CandidatesKV("m", 4, 3.5, TrustPublic); len(c) != 0 {
		t.Fatalf("planning must refuse it as well: %s", names(c))
	}
	r.Release(l, Outcome{})
	if l2, ok := r.AcquireKV(n, "m", 4, 3.5); !ok {
		t.Fatal("after release the context memory is free again")
	} else {
		r.Release(l2, Outcome{})
	}
}

// Concurrent long-context requests add up on the model's device and give the memory back.
func TestKVConcurrentRequestsAddUp(t *testing.T) {
	r := kvRegistry(t)
	n := addTestNode(t, r, &Node{Name: "g10", VRAMGB: 10})
	kv := 2.0
	var leases []*NodeLease
	for i := 0; i < 3; i++ { // 4 + 3 x 2 = 10 GB: exactly full
		l, ok := r.AcquireKV(n, "m", 4, kv)
		if !ok {
			t.Fatalf("request %d should fit", i+1)
		}
		leases = append(leases, l)
	}
	r.mu.Lock()
	kvNear(t, r.usedOn(n, 0), 10, "model + three contexts reserved")
	r.mu.Unlock()
	if _, ok := r.AcquireKV(n, "m", 4, kv); ok {
		t.Fatal("a fourth long-context request would overcommit the device")
	}
	// A request within the default context still shares the resident model.
	l0, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("an ordinary request needs no extra memory")
	}
	r.Release(l0, Outcome{})
	r.mu.Lock()
	st := r.schedStatusLocked(n)
	r.mu.Unlock()
	rm := st["resident_models"].([]Map)
	if len(rm) != 1 || rm[0]["context_gb"] != 6.0 {
		t.Fatalf("status should show the 6 GB of context memory held: %v", rm)
	}
	for _, l := range leases {
		r.Release(l, Outcome{})
		r.Release(l, Outcome{}) // a second release changes nothing
	}
	r.mu.Lock()
	kvNear(t, r.usedOn(n, 0), 4, "only the idle model is left")
	r.mu.Unlock()
}

// Placement of a new model counts the context: a device that fits the model but not the model
// plus its context is skipped for a bigger one.
func TestKVPicksADeviceWithRoom(t *testing.T) {
	r := kvRegistry(t)
	addTestNode(t, r, &Node{Name: "small", VRAMGB: 6})
	addTestNode(t, r, &Node{Name: "large", VRAMGB: 24})
	if c := names(r.CandidatesKV("m", 4, 0, TrustPublic)); c != "large,small" && c != "small,large" {
		t.Fatalf("both fit without context: %s", c)
	}
	if c := names(r.CandidatesKV("m", 4, 5, TrustPublic)); c != "large" {
		t.Fatalf("only the 24 GB node has room for 4 + 5 GB: %s", c)
	}
}

// HTTP: num_ctx is honoured end to end; ordinary requests are unchanged; the explain route
// takes a validated context_tokens.
func TestKVCacheHTTP(t *testing.T) {
	e := setup(t, nil) // defaults: ratio 0.025, default context 4096
	e.addNode("n10", 10, nil)
	k := e.userKey(-1)
	ask := func(ctx float64) resp {
		body := Map{"model": "m", "stream": false, "messages": []Map{{"role": "user", "content": "hi"}}}
		if ctx > 0 {
			body["options"] = Map{"num_ctx": ctx}
		}
		return e.call("POST", "/api/chat", k, body)
	}
	eq(t, ask(0).status, 200, "no num_ctx")
	eq(t, ask(4096).status, 200, "default context")
	eq(t, ask(32768).status, 200, "32k context fits 10 GB with a 4 GB model")
	r := ask(131072)
	eq(t, r.status, 503, "128k context needs 12.7 GB more than the model: "+r.text)

	ex := e.call("POST", "/v1/admin/scheduler/explain", adminKey, Map{"model": "m", "context_tokens": 131072.0})
	eq(t, ex.status, 200, ex.text)
	eq(t, len(ex.json["candidates"].([]any)), 0, "explain: no candidate for 128k")
	for _, bad := range []any{0.0, -1.0, 131073.0, 1.5, "4096"} {
		eq(t, e.call("POST", "/v1/admin/scheduler/explain", adminKey, Map{"model": "m", "context_tokens": bad}).status, 400, "context_tokens validated")
	}
}

func TestKVConfigValidation(t *testing.T) {
	for k, v := range map[string]string{
		"GATEWAY_KV_CACHE_RATIO":         "-0.1",
		"GATEWAY_DEFAULT_CONTEXT_TOKENS": "100",
	} {
		env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, k: v}
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
			t.Fatalf("%s=%s accepted", k, v)
		}
	}
	for _, v := range []string{"1.5", "NaN"} {
		env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_KV_CACHE_RATIO": v}
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
			t.Fatalf("GATEWAY_KV_CACHE_RATIO=%s accepted", v)
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey}
	c, err := ConfigFromEnv(func(s string) string { return env[s] })
	if err != nil || c.KVCacheRatio != 0.025 || c.DefaultContextTokens != 4096 {
		t.Fatalf("defaults: %v %+v", err, c)
	}
	env["GATEWAY_KV_CACHE_RATIO"], env["GATEWAY_DEFAULT_CONTEXT_TOKENS"] = "0", "8192"
	c, err = ConfigFromEnv(func(s string) string { return env[s] })
	if err != nil || c.KVCacheRatio != 0 || c.DefaultContextTokens != 8192 {
		t.Fatalf("override: %v %+v", err, c)
	}
}

// Planning and the reservation each apply the context memory on their own (defence in depth):
// planning leaves out nodes without room, and the reservation re-checks, because a node can
// fill up between the two.
func TestKVPlanAndAcquireUseContext(t *testing.T) {
	e := setup(t, nil)
	e.addNode("n10", 10, nil)
	long := Map{"num_ctx": 131072.0}
	finals, _ := e.gw.plan(&Canon{Model: "m", Options: long}, "", "", TrustPublic)
	eq(t, len(finals), 0, "plan: no node has room for a 128k context next to the model")
	// The long-context path keeps the trust filter: the node is "trusted" (the default level),
	// so a request that needs "private" gets no node even though the context fits (NIST AC-4).
	finals, _ = e.gw.plan(&Canon{Model: "m", Options: Map{"num_ctx": 8192.0}}, "", "", TrustPrivate)
	eq(t, len(finals), 0, "plan: an 8k context on a node below the request's trust level")
	finals, _ = e.gw.plan(&Canon{Model: "m", Options: Map{"num_ctx": 8192.0}}, "", "", TrustTrusted)
	eq(t, len(finals), 1, "plan: an 8k context fits")
	if l := e.gw.acquire(finals[0], Map{"model": "m", "options": long}); l != nil {
		t.Fatal("acquire must refuse the 128k context on its own")
	}
	l := e.gw.acquire(finals[0], Map{"model": "m", "options": Map{"num_ctx": 8192.0}})
	if l == nil {
		t.Fatal("acquire: an 8k context fits")
	}
	e.gw.Reg.Release(l, Outcome{})
	eq(t, contextTokens(Map{"num_ctx": 1.5}), 0, "a non-integer num_ctx counts as unset")
	eq(t, contextTokens(Map{"num_ctx": "4096"}), 0, "a string num_ctx counts as unset")
	eq(t, contextTokens(nil), 0, "no options")
}

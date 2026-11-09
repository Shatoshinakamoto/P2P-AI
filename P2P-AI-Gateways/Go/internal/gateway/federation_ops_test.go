package gateway

// federation_ops_test.go -- two operational cases of federation v1, run with a real hub and a real
// member gateway talking over TLS (the same harness as TestFederationHubEndToEnd):
//
//   - quota exhaustion: a member whose monthly token cap is used up takes itself out of routing
//     (its capacity record says quota 0, the hub drops its entries) and the hub answers 503 instead
//     of sending work the member would refuse;
//   - hub key rotation: the documented order (members list the old and the new key first, then the
//     hub switches, then members drop the old key) keeps requests flowing, and a member that is
//     still on the old key alone rejects the new key's commands and runs nothing.
//
// Security controls checked here: a quota is enforced end to end (CWE-770, NIST SC-5); a command
// signed by a key the member does not pin is never acted on (CWE-345, NIST SC-13, IA-3); the
// rotation leaves no moment in which a command from the old or the new key is refused
// (availability, NIST CP-2).
//
// Dependencies: Go standard library only, plus the helpers of federation_hub_test.go.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
	"time"
)

// TestFederationHubQuotaExhaustion: the member's cap is exactly one mock request (10 prompt and
// 5 completion tokens). The first request runs; after the next heartbeat the hub shows the member
// with quota 0 and no routing entries, and a second request is refused with 503 before it reaches
// the member's node.
func TestFederationHubQuotaExhaustion(t *testing.T) {
	he := newHubEnv(t, nil)
	user := he.userKey(-1)
	mg := he.realMemberWith(t, he.token(t, "small quota"), func(c *Config) { c.FederationMonthlyTokens = 15 })
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("member connect: %v", err)
	}
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("member heartbeat: %v", err)
	}
	he.approve(t, mg.m.memberID, "trusted")
	if e, _ := he.member(t, mg.m.memberID)["entries"].([]any); len(e) != 1 {
		t.Fatalf("before the first request the member has no entry: %v", he.member(t, mg.m.memberID))
	}
	if r := mg.drive(t, he.chatAsync(user, chat("first", nil))); r.status != 200 {
		t.Fatalf("first request: %d %s", r.status, r.text)
	}
	// The capacity record after the request carries the used-up quota.
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("heartbeat after the request: %v", err)
	}
	m := he.member(t, mg.m.memberID)
	if cap, _ := m["capacity"].(Map); cap["quota_remaining_tokens"] != float64(0) {
		t.Fatalf("quota in the hub's view of the member: %v", m)
	}
	if e, _ := m["entries"].([]any); len(e) != 0 {
		t.Fatalf("a member without quota still has routing entries: %v", e)
	}
	mg.node.mu.Lock()
	before := mg.node.hits
	mg.node.mu.Unlock()
	if r := he.call("POST", "/v1/chat/completions", user, chat("second", nil)); r.status != 503 {
		t.Fatalf("request to a member without quota: %d %s", r.status, r.text)
	}
	mg.node.mu.Lock()
	after := mg.node.hits
	mg.node.mu.Unlock()
	if after != before {
		t.Fatalf("the member's node was reached after its quota ran out: %d -> %d", before, after)
	}
	// The member's own view agrees: the usage it reports has reached its cap.
	st := mg.env.call("GET", "/v1/admin/federation", adminKey, nil)
	if u, _ := st.json["usage"].(Map); st.status != 200 || u["prompt_tokens"] != float64(10) || u["completion_tokens"] != float64(5) {
		t.Fatalf("member status: %d %s", st.status, st.text)
	}
}

// TestFederationHubKeyRotation: see the file header. The member pins keys through its verifier,
// which is what GATEWAY_FEDERATION_HUB_KEYS builds at start.
func TestFederationHubKeyRotation(t *testing.T) {
	he := newHubEnv(t, nil)
	user := he.userKey(-1)
	oldPub := he.pubHex()
	newPub, newPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	newHex := hex.EncodeToString(newPub)
	mg := he.realMember(t, he.token(t, "rotating"))
	pin := func(keys ...string) {
		t.Helper()
		v, err := newFedVerifier(keys, 1<<20)
		if err != nil {
			t.Fatalf("pin %v: %v", keys, err)
		}
		mg.m.mu.Lock()
		mg.m.verifier = v
		mg.m.mu.Unlock()
	}
	ask := func(text string) resp {
		t.Helper()
		return mg.drive(t, he.chatAsync(user, chat(text, nil)))
	}
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("member connect: %v", err)
	}
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("member heartbeat: %v", err)
	}
	he.approve(t, mg.m.memberID, "trusted")

	// 1. Before: the member pins the old key and the hub signs with it.
	if r := ask("before rotation"); r.status != 200 {
		t.Fatalf("before the rotation: %d %s", r.status, r.text)
	}
	// 2. Members first: the member lists the old and the new key. The hub still signs with the old one.
	pin(oldPub, newHex)
	if r := ask("both pinned, old signs"); r.status != 200 {
		t.Fatalf("old key signs while both are pinned: %d %s", r.status, r.text)
	}
	// 3. The hub switches to the new key. A member that pins both keeps working.
	he.h.priv, he.h.pub = newPriv, newPub
	if he.pubHex() != newHex {
		t.Fatal("the hub did not take the new key")
	}
	if r := ask("both pinned, new signs"); r.status != 200 {
		t.Fatalf("new key signs while both are pinned: %d %s", r.status, r.text)
	}
	// 4. The member drops the old key: only the new key is pinned and requests still work.
	pin(newHex)
	if r := ask("new key only"); r.status != 200 {
		t.Fatalf("new key signs and only it is pinned: %d %s", r.status, r.text)
	}
	// 5. A member that was not updated (the old key alone) rejects the new key's command and runs nothing.
	pin(oldPub)
	mg.node.mu.Lock()
	hitsBefore := mg.node.hits
	mg.node.mu.Unlock()
	mg.m.mu.Lock()
	rejectedBefore := mg.m.counts.Rejected
	mg.m.mu.Unlock()
	ch := he.chatAsync(user, chat("stale member", nil))
	deadline := time.Now().Add(8 * time.Second) // the test hub gives up after its 5 s node timeout
	var got resp
	answered := false
	for !answered && time.Now().Before(deadline) {
		select {
		case got = <-ch:
			answered = true
		default:
			if err := mg.m.heartbeat(context.Background()); err != nil {
				t.Fatalf("heartbeat of the stale member: %v", err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if answered && got.status == 200 {
		t.Fatalf("a member on the old key alone served a command of the new key: %s", got.text)
	}
	mg.m.mu.Lock()
	rejectedAfter := mg.m.counts.Rejected
	mg.m.mu.Unlock()
	if rejectedAfter <= rejectedBefore {
		t.Fatalf("the member did not count the rejected command (%d -> %d)", rejectedBefore, rejectedAfter)
	}
	mg.node.mu.Lock()
	hitsAfter := mg.node.hits
	mg.node.mu.Unlock()
	if hitsAfter != hitsBefore {
		t.Fatalf("the member's node ran work for a command it rejected: %d -> %d", hitsBefore, hitsAfter)
	}
}

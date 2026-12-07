package gateway

// coord_federation_test.go — tests for CWF-17 (coord_federation.go): a hub resource marked shared is joined from
// two member gateways and the hub itself; a member's waiter wakes the moment another site releases; unshared
// resources, other keys' tickets and public-trust members are refused; a member waiter that stops asking ends;
// key ids cannot reach another namespace; off on either side means no hub queues.

import (
	"context"
	"testing"
	"time"
)

func coordFedCfg(c *Config) { coordOnCfg(c); c.Fabric.CoordQueuesFederation = "on" }

// coordMember is a member gateway with hub queues on, connected and approved at trust.
func coordMember(t *testing.T, he *hubEnv, label, trust string, mod func(*Config)) *memberGW {
	t.Helper()
	mg := he.realMemberWith(t, he.token(t, label), mod)
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("%s connect: %v", label, err)
	}
	beatMember(t, mg)
	he.approve(t, mg.m.memberID, trust)
	return mg
}

func hubResource(t *testing.T, he *hubEnv, name string, shared bool) string {
	t.Helper()
	r := he.call("POST", coordAdminRoute, adminKey, Map{"name": name, "capacity": 1, "shared": shared})
	if r.status != 201 || r.json["shared"] != shared {
		t.Fatalf("hub resource: %d %s", r.status, r.text)
	}
	return r.json["id"].(string)
}

func TestCoordHubQueueSharedAcrossMembers(t *testing.T) {
	he := newHubEnv(t, coordFedCfg)
	pc := hubResource(t, he, "Owner PC", true)
	gpu := hubResource(t, he, "Hub GPU", false)
	a := coordMember(t, he, "site-a", "trusted", coordFedCfg)
	b := coordMember(t, he, "site-b", "trusted", coordFedCfg)
	ua, ub, ub2 := a.userKey(-1), b.userKey(-1), b.userKey(-1)

	// Only the shared resource is visible from a member (NIST AC-4).
	r := a.call("GET", coordHubPrefix+"resources", ua, nil)
	if r.status != 200 || len(r.json["data"].([]any)) != 1 || r.json["data"].([]any)[0].(Map)["id"] != pc {
		t.Fatalf("member list: %d %s", r.status, r.text)
	}
	if r := a.call("POST", coordHubPrefix+"resources/"+gpu+"/join", ua, Map{}); r.status != 404 {
		t.Fatalf("join an unshared resource: %d %s", r.status, r.text)
	}
	ta := a.call("POST", coordHubPrefix+"resources/"+pc+"/join", ua, Map{"note": "site A check"})
	tb := b.call("POST", coordHubPrefix+"resources/"+pc+"/join", ub, Map{"units": 1})
	th := coordJoin(t, he.env, he.userKey(-1), pc, 1) // a hub-local key queues in the same line
	if ta.json["state"] != "held" || tb.json["state"] != "waiting" || th["state"] != "waiting" {
		t.Fatalf("states: %s / %s / %v", ta.text, tb.text, th)
	}
	ida, idb := ta.json["id"].(string), tb.json["id"].(string)
	// Owner-only across sites (CWE-639): another key on the same member, a hub key, another member.
	if r := b.call("GET", coordHubPrefix+"tickets/"+idb, ub2, nil); r.status != 404 {
		t.Fatalf("other key on the same member: %d", r.status)
	}
	if r := he.call("GET", "/v1/coord/tickets/"+idb, he.userKey(-1), nil); r.status != 404 {
		t.Fatalf("hub key on a member ticket: %d", r.status)
	}
	if r := a.call("DELETE", coordHubPrefix+"tickets/"+idb, ua, nil); r.status != 404 {
		t.Fatalf("member A released B's ticket: %d", r.status)
	}
	// B waits through its member; A releases through its member; B wakes at once.
	done := make(chan resp, 1)
	go func() { done <- b.call("GET", coordHubPrefix+"tickets/"+idb+"/wait?timeout_s=20", ub, nil) }()
	time.Sleep(200 * time.Millisecond)
	start := time.Now()
	if r := a.call("DELETE", coordHubPrefix+"tickets/"+ida, ua, nil); r.status != 200 || r.json["state"] != "released" {
		t.Fatalf("release: %d %s", r.status, r.text)
	}
	select {
	case r := <-done:
		if r.json["state"] != "held" {
			t.Fatalf("waiter: %s", r.text)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("woke late: %v", d)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the member waiter did not wake")
	}
	if r := b.call("POST", coordHubPrefix+"tickets/"+idb+"/renew", ub, nil); r.status != 200 {
		t.Fatalf("renew: %d %s", r.status, r.text)
	}
	if r := b.call("GET", coordHubPrefix+"tickets/"+idb+"/wait?timeout_s=40", ub, nil); r.status != 400 {
		t.Fatalf("wait over 25 s accepted: %d", r.status)
	}
}

func TestCoordHubQueueRefusals(t *testing.T) {
	he := newHubEnv(t, coordFedCfg)
	pc := hubResource(t, he, "Owner PC", true)
	pub := coordMember(t, he, "public-site", "public", coordFedCfg)
	if r := pub.call("POST", coordHubPrefix+"resources/"+pc+"/join", pub.userKey(-1), Map{}); r.status != 403 {
		t.Fatalf("public member joined: %d %s", r.status, r.text)
	}
	// A member with the switch off has no hub routes.
	off := coordMember(t, he, "off-site", "trusted", coordOnCfg)
	if r := off.call("GET", coordHubPrefix+"resources", off.userKey(-1), nil); r.status != 404 {
		t.Fatalf("member switch off: %d", r.status)
	}
	// Key ids with ':' (another namespace) and unknown fields are refused by the hub itself.
	tr := coordMember(t, he, "trusted-site", "trusted", coordFedCfg)
	tr.m.mu.Lock()
	tok := tr.m.session
	tr.m.mu.Unlock()
	for _, body := range []Map{
		{"op": "list", "key_id": "kabc:kother"},
		{"op": "list", "key_id": "k1", "owner": "x"},
		{"op": "drop", "key_id": "k1"},
	} {
		if st, _, err := tr.m.call(context.Background(), "/v1/member/coord", tok, body, coordFedMaxAnswer); err != nil || st != 400 {
			t.Fatalf("%v: %d %v", body, st, err)
		}
	}
	// A member waiter that stops asking ends, so the queue moves on.
	u := tr.userKey(-1)
	first := coordJoin(t, he.env, he.userKey(-1), pc, 1)
	w := tr.call("POST", coordHubPrefix+"resources/"+pc+"/join", u, Map{})
	if first["state"] != "held" || w.json["state"] != "waiting" {
		t.Fatalf("setup: %v %s", first, w.text)
	}
	b := he.gw.coordBook()
	b.mu.Lock()
	b.tickets[w.json["id"].(string)].LastSeen = time.Now().Add(-coordRemoteIdle - time.Minute)
	b.mu.Unlock()
	he.gw.coordSweep(b, time.Now())
	if r := tr.call("GET", coordHubPrefix+"tickets/"+w.json["id"].(string), u, nil); r.json["state"] != "expired" {
		t.Fatalf("idle member waiter: %s", r.text)
	}
}

func TestCoordHubQueueOffOnTheHub(t *testing.T) {
	he := newHubEnv(t, coordOnCfg) // queues on, federation of queues off
	mg := coordMember(t, he, "site", "trusted", coordFedCfg)
	if r := mg.call("GET", coordHubPrefix+"resources", mg.userKey(-1), nil); r.status != 404 {
		t.Fatalf("hub did not announce coord_v1 but the member used it: %d %s", r.status, r.text)
	}
}

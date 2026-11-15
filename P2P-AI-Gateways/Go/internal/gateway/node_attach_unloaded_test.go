package gateway

// node_attach_unloaded_test.go -- an attached node that reports nothing loaded serves no model (scheduler.go
// hasModel). Found by the backend-crash chaos runs of 2026-11-15: a node whose backend had died reported an empty
// loaded list, the scheduler read the empty list as "any model", kept planning it, and the gateway refused each such
// job itself ("model not loaded on node") and counted a node fault. Security: deny by default for attached nodes
// (NIST AC-3); a node's report can only make it serve less.

import (
	"strings"
	"testing"
)

// An empty model list: "any model" for an HTTP node that did not report its models, "none" for an attached node.
func TestHasModelEmptyListMeansNoneForAnAttachedNode(t *testing.T) {
	http := &Node{Name: "h"}
	attached := &Node{Name: "a", Attached: true}
	if !http.hasModel("m") {
		t.Fatal("an HTTP node without a model list must still count as serving any model")
	}
	if attached.hasModel("m") {
		t.Fatal("an attached node that reports nothing loaded counted as serving a model")
	}
	attached.Models = []string{"m"}
	if !attached.hasModel("m:latest") || attached.hasModel("x") {
		t.Fatal("an attached node with a model list must serve exactly that list")
	}
}

// The chaos case end to end: the only node reports nothing loaded (its backend died). A chat request gets a
// retryable 503 no_capacity at once, not a 502 after a refusal, and the node collects no fault toward quarantine.
// When it reports the model loaded again it serves.
func TestAttachedNodeWithNothingLoadedIsNotPlanned(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	// The node's backend died: its next heartbeat reports no loaded model.
	f.mu.Lock()
	f.hbExtra = Map{"loaded": []Map{}}
	f.mu.Unlock()
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		defer ae.gw.attach.mu.Unlock()
		p := ae.gw.attach.peers[f.peer]
		return p != nil && len(p.loaded) == 0
	}, "the node reports nothing loaded")
	r := ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": false}))
	eq(t, r.status, 503, r.text)
	if e, _ := r.json["error"].(Map); e["code"] != "no_capacity" {
		t.Fatalf("error = %v, want no_capacity", r.json["error"])
	}
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	ae.gw.Reg.mu.Lock()
	failures := nodes[0].Failures
	ae.gw.Reg.mu.Unlock()
	eq(t, failures, 0, "faults counted on a node that was never sent the job")
	eq(t, ae.gw.Reg.State(nodes[0]), StateReady, "the node is not quarantined")
	// The backend is back.
	f.mu.Lock()
	f.hbExtra = Map{"loaded": []Map{{"name": "m", "digest": strings.Repeat("a", 64), "vram_bytes": 0}}}
	f.mu.Unlock()
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		defer ae.gw.attach.mu.Unlock()
		p := ae.gw.attach.peers[f.peer]
		return p != nil && len(p.loaded) == 1
	}, "the node reports the model loaded again")
	r = ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
}

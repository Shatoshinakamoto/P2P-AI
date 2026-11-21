package gateway

// node_attach_request_id_test.go - NODE-SPEC 12: run_inference carries the gateway's own request id
// (gateway_request_id), the same id the client gets back as X-Request-Id, so the node's job log lines can be tied to
// the gateway's access log. SECURITY: a client's X-Request-Id never reaches the node (CWE-113, CWE-117).

import "testing"

func TestRunInferenceCarriesGatewayRequestID(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	r := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false}), "X-Request-Id", "client-chosen-id")
	eq(t, r.status, 200, r.text)
	id := r.h.Get("X-Request-Id")
	if len(id) != 20 || id[:4] != "req-" {
		t.Fatalf("X-Request-Id = %q, want the gateway's req-<16 hex>", id)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(f.runs))
	}
	eq(t, f.runs[0]["gateway_request_id"], id, "the node gets the gateway's request id")
	if f.runs[0]["gateway_request_id"] == "client-chosen-id" {
		t.Fatal("the client's id must never reach the node")
	}
}

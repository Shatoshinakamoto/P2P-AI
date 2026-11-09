package gateway

// catalog_routes_test.go -- tests for how the user-facing model routes (api_models.go,
// api_embeddings.go) and the admin POST /api/pull (api_pull.go) follow the scheduler's node
// states (scheduler.go) and the operator's model catalog (models_catalog.go).
//
// Security properties checked:
//   - NIST SI-17: a quarantined or drained node leaves the model list at once, the same moment
//     routing stops using it; a node that is only busy stays listed.
//     GET /v1/peers/capabilities follows the same node states, catalog and key allow-list rules.
//   - CWE-494 / CWE-345: under GATEWAY_MODEL_CATALOG_FILE the list, /api/show and embeddings
//     only offer allow-listed models that a node holds with the pinned digest; others are 404.
//   - CWE-494 / CWE-829: an admin pull under a catalog is limited to allow-listed models and
//     always signs the pinned digest, never a different one.
//   - CWE-770: a node loading a model through /api/pull shows as "provisioning", and after a
//     success the model counts as settling so automatic provisioning does not download it again.

import (
	"strings"
	"testing"
	"time"
)

// peerModels returns GET /v1/peers/capabilities as "name=model,model" entries joined by ";".
func peerModels(t *testing.T, e *env, key string) string {
	t.Helper()
	r := e.call("GET", "/v1/peers/capabilities", key, nil)
	eq(t, r.status, 200, r.text)
	var out []string
	for _, d := range r.json["data"].([]any) {
		var ms []string
		for _, m := range d.(Map)["models"].([]any) {
			ms = append(ms, modelBase(m.(string)))
		}
		out = append(out, d.(Map)["name"].(string)+"="+strings.Join(ms, ","))
	}
	return strings.Join(out, ";")
}

// A node leaves the model list when the scheduler takes it out of service, and comes back when
// an admin clears it. Busy nodes at GATEWAY_NODE_MAX_INFLIGHT stay listed.
func TestModelListFollowsNodeState(t *testing.T) {
	e := setup(t, func(c *Config) { c.NodeMaxInflight = 1 })
	e.addNode("n1", 24, Map{"models": []string{"m"}})
	user := e.userKey(-1)
	listed := func() string { return strings.Join(modelIDs(e.call("GET", "/v1/models", user, nil)), ",") }
	eq(t, listed(), "m", "in service")
	if !strings.HasSuffix(peerModels(t, e, user), "=m") {
		t.Fatalf("capability listing in service: %s", peerModels(t, e, user))
	}
	var n *Node
	e.gw.Reg.mu.Lock()
	for _, x := range e.gw.Reg.Nodes {
		n = x
	}
	e.gw.Reg.mu.Unlock()

	e.gw.Reg.mu.Lock()
	n.Inflight = 1 // at GATEWAY_NODE_MAX_INFLIGHT: routing waits, but the model still exists
	e.gw.Reg.mu.Unlock()
	eq(t, listed(), "m", "busy node stays listed")
	e.gw.Reg.mu.Lock()
	n.Inflight = 0
	e.gw.Reg.mu.Unlock()

	eq(t, e.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": StateDraining}).status, 200, "drain")
	eq(t, listed(), "", "drained node leaves the list")
	eq(t, peerModels(t, e, user), "", "drained node leaves the capability listing")
	eq(t, e.call("POST", "/v1/admin/nodes/state", adminKey, Map{"node": "n1", "state": StateReady}).status, 200, "clear")
	eq(t, listed(), "m", "cleared node is back")

	for i := 0; i < failureThreshold; i++ {
		e.gw.Reg.AddFailure(n)
	}
	eq(t, e.gw.Reg.State(n), StateQuarantined, "quarantined")
	eq(t, listed(), "", "quarantined node leaves the list")
	eq(t, peerModels(t, e, user), "", "quarantined node leaves the capability listing")
	eq(t, e.call("GET", "/v1/models/m", user, nil).status, 404, "and its model id")
}

// Under a catalog the lists, /api/show and embeddings offer only allow-listed models held with
// the pinned digest. HTTP-registered nodes cannot prove a digest and contribute nothing.
func TestModelListUnderCatalog(t *testing.T) {
	ol := newFakeOllama(t, "sha256:"+digA) // has m (digest a...) and other:1b
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+digA+`"},{"name":"x","digest":"`+digB+`"}]}`)
	e := setup(t, func(c *Config) { c.OllamaURL, c.ModelCatalogFile = ol.srv.URL, cat })
	if err := e.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	e.gw.RefreshLocal()
	e.addNode("plain", 24, Map{"models": []string{"m", "x", "free"}}) // reports no digests
	user := e.userKey(-1)

	r := e.call("GET", "/v1/models", user, nil)
	ids := modelIDs(r)
	if len(ids) != 1 || modelBase(ids[0]) != "m" {
		t.Fatalf("listed under the catalog: %v", ids)
	}
	eq(t, r.json["data"].([]any)[0].(Map)["p2p"].(Map)["providers"], float64(1), "only the node that proves the digest")
	for _, model := range []string{"other:1b", "x", "free"} {
		eq(t, e.call("GET", "/v1/models/"+model, user, nil).status, 404, model+": not offered")
		eq(t, e.call("POST", "/api/show", user, Map{"model": model}).status, 404, model+": no metadata")
	}
	tags := e.call("GET", "/api/tags", user, nil).json["models"].([]any)
	eq(t, len(tags), 1, "/api/tags follows the catalog")
	eq(t, e.call("POST", "/v1/embeddings", user, Map{"model": "free", "input": "x"}).status, 404, "embeddings: unlisted model")
	// The capability listing offers the same models: the local Ollama only m, the HTTP node none.
	caps := peerModels(t, e, user)
	for _, entry := range strings.Split(caps, ";") {
		if ms := entry[strings.Index(entry, "=")+1:]; ms != "" && ms != "m" {
			t.Fatalf("capability listing offers models outside the catalog: %s", caps)
		}
	}
	if !strings.Contains(caps, "=m") {
		t.Fatalf("capability listing lost the catalog model: %s", caps)
	}
	// A key limited to other models does not see m there either (same rule as /v1/models).
	scoped := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "scoped", "models": []string{"not-m"}})
	eq(t, scoped.status, 201, "create the model-limited key")
	if c := peerModels(t, e, scoped.json["key"].(string)); strings.Contains(c, "=m") {
		t.Fatalf("model-limited key sees other models in the capability listing: %s", c)
	}
	if st := e.call("POST", "/v1/embeddings", user, Map{"model": "m", "input": "x"}).status; st == 404 {
		t.Fatalf("embeddings: a listed model must not be 404")
	}

	ol.mu.Lock()
	ol.digest = "sha256:" + digB // the weights behind the tag were replaced
	ol.mu.Unlock()
	e.gw.RefreshLocal()
	eq(t, len(modelIDs(e.call("GET", "/v1/models", user, nil))), 0, "swapped digest is not offered")
}

// slowLoadNode answers load_model only when release is closed, so a test can look at the
// gateway while the node "downloads". It keeps heartbeating meanwhile.
type slowLoadNode struct {
	*fakeNode
	release chan struct{}
	loads   chan Map
}

func (s *slowLoadNode) run() {
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			st, m := s.post("/v1/node/heartbeat", s.token, Map{"status": Map{"active_jobs": 0,
				"loaded": []Map{{"name": "m", "digest": digA, "vram_bytes": 0}}}})
			if st != 200 {
				continue
			}
			cmds, _ := m["commands"].([]any)
			for _, c := range cmds {
				cmd, err := s.verify(c.(Map))
				if err != nil || cmd["type"] != "load_model" {
					continue
				}
				s.loads <- cmd["load_model"].(Map)["model"].(Map)
				go func(cid string) {
					<-s.release
					s.post("/v1/node/command_result", s.token, Map{"command_id": cid, "ok": true})
				}(cmd["command_id"].(string))
			}
		}
	}()
}

// SECURITY (CWE-494, CWE-829, CWE-770): an admin pull under a catalog is limited to listed
// models, signs the pinned digest, marks the node provisioning while it loads, and leaves the
// model settling afterwards.
func TestPullUnderCatalog(t *testing.T) {
	old := pullTimeout
	pullTimeout = 3 * time.Second
	t.Cleanup(func() { pullTimeout = old })
	cat := writeCatalog(t, `{"version":1,"models":[{"name":"m","digest":"`+digA+`"},{"name":"new:1b","digest":"sha256:`+digC+`","auto_provision":true}]}`)
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
	s := &slowLoadNode{fakeNode: newFakeNode(t, ae), release: make(chan struct{}), loads: make(chan Map, 4)}
	s.attach(enroll)
	s.run()
	defer s.shutdown()
	waitFor(t, func() bool { return len(attachedNodes(ae.gw)) == 1 }, "node routed")
	n := attachedNodes(ae.gw)[0]
	peers := []string{s.peer}

	eq(t, ae.call("POST", "/api/pull", adminKey, Map{"model": "free:1b", "digest": digB, "peer_ids": peers}).status, 404, "unlisted model")
	eq(t, ae.call("POST", "/api/pull", adminKey, Map{"model": "new:1b", "digest": digB, "peer_ids": peers}).status, 400, "digest other than the pin")
	eq(t, len(s.loads), 0, "nothing was signed for refused pulls")

	// An earlier refusal by this node for this digest, from automatic provisioning.
	ae.gw.provisioner.mu.Lock()
	ae.gw.provisioner.refused[s.peer+"\x00"+digC] = time.Now().Add(time.Hour)
	ae.gw.provisioner.mu.Unlock()

	done := make(chan resp, 1)
	go func() { done <- ae.call("POST", "/api/pull", adminKey, Map{"model": "new:1b", "peer_ids": peers}) }()
	var got Map
	select {
	case got = <-s.loads:
	case <-time.After(3 * time.Second):
		t.Fatal("no load_model reached the node")
	}
	eq(t, got["digest"], digC, "the pinned digest is signed when none is given")
	eq(t, ae.gw.Reg.State(n), StateProvisioning, "node is provisioning while it loads")
	close(s.release)
	r := <-done
	eq(t, r.status, 200, r.text)
	eq(t, r.json["digest"], digC, "answer names the pinned digest")
	eq(t, ae.gw.Reg.State(n) == StateProvisioning, false, "provisioning ends with the answer")
	eq(t, ae.gw.provisioner.inProgress("new:1b"), true, "settling until the node reports it")
	ae.gw.provisioner.mu.Lock()
	_, stillRefused := ae.gw.provisioner.refused[s.peer+"\x00"+digC]
	ae.gw.provisioner.mu.Unlock()
	eq(t, stillRefused, false, "a success forgets the earlier refusal")
}

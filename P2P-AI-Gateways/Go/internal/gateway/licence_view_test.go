// Tests for GET /v1/projects/{id}/licence (licence_view.go): members read it, others get 404 (BOLA, CWE-639),
// writes get 405, and the view carries the effective sets with registry facts.
package gateway

import (
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

func TestProjectLicenceRoute(t *testing.T) {
	ae := agentEnv(t, nil)
	newToolNode(t, ae, toolCaps(false)) // copiedProject needs a node to hold the copy
	owner, viewer, pid := copiedProject(t, ae)
	outsider, _ := projectKey(t, ae.env)
	for _, k := range []string{owner, viewer} {
		r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/licence", k, nil), 200, "licence view")
		if r.json["object"] != "project.licence" || r.json["project_id"] != pid || r.json["active"] != false {
			t.Fatalf("view: %s", r.text)
		}
	}
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/licence", outsider, nil), 404, "outsider")
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/licence", owner, Map{}), 405, "post")
}

func TestProjectLicenceView(t *testing.T) {
	req := &licence.Requirement{Required: []string{"commercial-allowed"}, RequiredLicences: []string{"mit", "apache-2.0"}}
	acc := licence.Accepted{Licences: []string{"mit", "apache-2.0", "not-a-licence"}, Uses: []string{"train"}}
	m := projectLicenceView("p1", req, acc, true)
	if m["active"] != true || m["required_licences"].([]string)[0] != "apache-2.0" || m["uses"].([]string)[0] != "train" {
		t.Fatalf("view: %v", m)
	}
	reg := m["registry"].(map[string]Map)
	if reg["mit"]["spdx"] != "MIT" || len(reg["mit"]["flags"].([]string)) == 0 {
		t.Fatalf("registry: %v", reg)
	}
	if _, has := reg["not-a-licence"]; has {
		t.Fatal("unknown id got registry facts")
	}
	off := projectLicenceView("p1", nil, licence.Accepted{}, false)
	if off["active"] != false || len(off["accepted_licences"].([]string)) != 0 {
		t.Fatalf("off: %v", off)
	}
}

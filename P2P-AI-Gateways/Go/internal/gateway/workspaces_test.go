package gateway

import (
	"net/http"
	"testing"
)

func TestWorkspaceLifecycle(t *testing.T) {
	e := setup(t, func(c *Config) { c.WorkspaceDir = t.TempDir() })
	key := e.userKey(1)
	body := Map{"session_id": "session-1", "name": "project", "model": "m"}
	created := e.call(http.MethodPost, "/v1/workspaces", key, body)
	if created.status != http.StatusOK {
		t.Fatalf("create: %d %s", created.status, created.text)
	}
	id := created.json["id"].(string)
	if created.json["session_id"] != "session-1" {
		t.Fatalf("session = %v", created.json["session_id"])
	}
	list := e.call(http.MethodGet, "/v1/workspaces", key, nil)
	if list.status != 200 || len(list.json["data"].([]any)) != 1 {
		t.Fatalf("list: %d %s", list.status, list.text)
	}
	got := e.call(http.MethodGet, "/v1/workspaces/"+id, key, nil)
	if got.status != 200 || got.json["id"] != id {
		t.Fatalf("get: %d %s", got.status, got.text)
	}
	resume := e.call(http.MethodPost, "/v1/workspaces", key, body)
	if resume.status != 200 || resume.json["id"] != id {
		t.Fatalf("resume: %d %s", resume.status, resume.text)
	}
	other := e.userKey(2)
	if e.call(http.MethodGet, "/v1/workspaces/"+id, other, nil).status != 404 {
		t.Fatal("cross-owner read should not exist")
	}
	if e.call(http.MethodPost, "/v1/workspaces", key[:0], body).status != 401 {
		t.Fatal("unauthorized")
	}
	deleted := e.call(http.MethodDelete, "/v1/workspaces/"+id, key, nil)
	if deleted.status != 200 || deleted.json["deleted"] != true {
		t.Fatalf("delete: %d %s", deleted.status, deleted.text)
	}
	if e.call(http.MethodGet, "/v1/workspaces/"+id, key, nil).status != 404 {
		t.Fatal("deleted workspace still readable")
	}
}

package gateway

// ext_routes_test.go -- RS-1 on the gateway side: the public build answers 404 under /v1/ext/; a private build's
// user route needs a key and gets the caller in its context; its admin route refuses a user key; method mismatch is
// 405; hooks get copies, a panicking hook does not stop the dispatcher, and a job hook fires on a finished job.
// SECURITY focus: CWE-862 (auth before the handler), CWE-284 (prefixes), CWE-248 (panic recovery).

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/ext"
)

func TestExtPublicBuildHasNoRoutes(t *testing.T) {
	e := setup(t, nil)
	eq(t, e.call("GET", "/v1/ext/anything", e.userKey(-1), nil).status, 404, "public build")
	eq(t, e.call("GET", "/v1/admin/ext/anything", adminKey, nil).status, 404, "public build admin")
}

func TestExtRoutesAndHooks(t *testing.T) {
	e := setup(t, nil)
	var mu sync.Mutex
	var gotCaller ext.Caller
	var jobs []ext.JobEvent
	done := make(chan struct{}, 4)
	user := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := ext.CallerFrom(r.Context())
		mu.Lock()
		gotCaller = c
		mu.Unlock()
		w.WriteHeader(204)
	})
	admin := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	e.gw.initExt(ext.Registered{
		Routes: []ext.Route{
			{Method: "GET", Path: "/v1/ext/hello", Auth: ext.AuthUser, Handler: user},
			{Method: "POST", Path: "/v1/admin/ext/sync", Auth: ext.AuthAdmin, Handler: admin},
		},
		OnJobDone: []func(ext.JobEvent){
			func(ext.JobEvent) { panic("extension bug") }, // must be recovered
			func(j ext.JobEvent) {
				mu.Lock()
				jobs = append(jobs, j)
				mu.Unlock()
				done <- struct{}{}
			},
		},
	})
	k := e.userKey(-1)
	eq(t, e.call("GET", "/v1/ext/hello", "", nil).status, 401, "no key")
	eq(t, e.call("GET", "/v1/ext/hello", k, nil).status, 204, "user route")
	mu.Lock()
	if gotCaller.KeyID == "" || gotCaller.Role != "user" {
		t.Fatalf("caller: %+v", gotCaller)
	}
	mu.Unlock()
	eq(t, e.call("POST", "/v1/ext/hello", k, nil).status, 405, "method")
	eq(t, e.call("GET", "/v1/ext/other", k, nil).status, 404, "unknown path")
	if s := e.call("POST", "/v1/admin/ext/sync", k, nil).status; s != 401 && s != 403 {
		t.Fatalf("user key on admin route: %d", s)
	}
	eq(t, e.call("POST", "/v1/admin/ext/sync", adminKey, nil).status, 204, "admin route")

	// A finished job reaches the hook (after the panicking one), as a copy without node identity.
	e.addNode("n1", 24, nil)
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("hi", nil)).status, 200, "chat")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("job hook not called")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(jobs) != 1 || jobs[0].State != "done" || jobs[0].Model != "m" || jobs[0].ID == "" {
		t.Fatalf("job events: %+v", jobs)
	}
}

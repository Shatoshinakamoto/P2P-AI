package ext

// ext_test.go -- RS-1 registration rules: prefixes per auth level, allow-listed paths, no duplicates, no
// unauthenticated routes, bounded counts, and registration closed after Freeze (CWE-20, CWE-284, CWE-770, NIST AC-3).

import (
	"net/http"
	"strings"
	"testing"
)

var okH = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

func TestRegisterRouteRules(t *testing.T) {
	resetForTest()
	if err := RegisterRoute(Route{Method: "GET", Path: "/v1/ext/hello", Auth: AuthUser, Handler: okH}); err != nil {
		t.Fatal(err)
	}
	if err := RegisterRoute(Route{Method: "POST", Path: "/v1/admin/ext/master/sync", Auth: AuthAdmin, Handler: okH}); err != nil {
		t.Fatal(err)
	}
	bad := []Route{
		{Method: "GET", Path: "/v1/ext/hello", Auth: AuthUser, Handler: okH},                       // duplicate
		{Method: "GET", Path: "/v1/chat/completions", Auth: AuthUser, Handler: okH},                // core route
		{Method: "GET", Path: "/v1/admin/ext/x", Auth: AuthUser, Handler: okH},                     // admin prefix as user
		{Method: "GET", Path: "/v1/ext/x", Auth: AuthAdmin, Handler: okH},                          // user prefix as admin
		{Method: "GET", Path: "/v1/ext/x", Auth: 0, Handler: okH},                                  // no auth
		{Method: "GET", Path: "/v1/ext/../admin", Auth: AuthUser, Handler: okH},                    // traversal
		{Method: "GET", Path: "/v1/ext/X", Auth: AuthUser, Handler: okH},                           // upper case
		{Method: "TRACE", Path: "/v1/ext/y", Auth: AuthUser, Handler: okH},                         // method
		{Method: "GET", Path: "/v1/ext/z", Auth: AuthUser},                                         // no handler
		{Method: "GET", Path: "/v1/ext/" + strings.Repeat("a", 130), Auth: AuthUser, Handler: okH}, // too long
	}
	for _, r := range bad {
		if err := RegisterRoute(r); err == nil {
			t.Errorf("accepted %s %s auth=%d", r.Method, r.Path, r.Auth)
		}
	}
	if err := OnAttach(nil); err == nil {
		t.Error("nil hook accepted")
	}
	if err := OnJobDone(func(JobEvent) {}); err != nil {
		t.Fatal(err)
	}
	reg := Freeze()
	if len(reg.Routes) != 2 || len(reg.OnJobDone) != 1 {
		t.Fatalf("registered: %+v", reg)
	}
	if err := RegisterRoute(Route{Method: "GET", Path: "/v1/ext/late", Auth: AuthUser, Handler: okH}); err != ErrFrozen {
		t.Fatalf("late route: %v", err)
	}
	if err := OnAttach(func(NodeEvent) {}); err != ErrFrozen {
		t.Fatalf("late hook: %v", err)
	}
}

func TestRegisterRouteBound(t *testing.T) {
	resetForTest()
	for i := 0; i < maxRoutes; i++ {
		p := "/v1/ext/r" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + string(rune('a'+i/26))
		if err := RegisterRoute(Route{Method: "GET", Path: p, Auth: AuthUser, Handler: okH}); err != nil {
			t.Fatalf("%d %s: %v", i, p, err)
		}
	}
	if err := RegisterRoute(Route{Method: "GET", Path: "/v1/ext/one-more", Auth: AuthUser, Handler: okH}); err == nil {
		t.Fatal("route cap not enforced")
	}
}

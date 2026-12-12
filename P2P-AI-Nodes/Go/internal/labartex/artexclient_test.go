// artexclient_test.go -- the ARTEX client and the finding converter, against a fake ARTEX HTTP
// server that mimics the fork's auth/task/findings endpoints. No real ARTEX, Postgres or network.
package labartex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeArtex is a stand-in ARTEX server with just the endpoints the driver uses.
type fakeArtex struct {
	setupToken string
	password   string
	token      string
	taskStatus string
	scopeSet   []string
	findings   []ArtexFinding
}

func (f *fakeArtex) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/init", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Password   string `json:"password"`
			SetupToken string `json:"setup_token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.SetupToken != f.setupToken {
			http.Error(w, "bad setup token", http.StatusForbidden)
			return
		}
		f.password = b.Password
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var b struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Username != "ARTEX" || b.Password != f.password {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"token": f.token})
	})
	mux.HandleFunc("/api/tasks", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"id": "t1"})
	})
	mux.HandleFunc("/api/tasks/t1/scope", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Scope []string `json:"scope"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.scopeSet = b.Scope
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/tasks/t1", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "t1", "status": f.taskStatus})
	})
	mux.HandleFunc("/api/exploration/findings", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(f.findings)
	})
	return mux
}

func newClientTo(t *testing.T, f *fakeArtex) (*ArtexClient, func()) {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	c := NewArtexClient(srv.URL)
	return c, srv.Close
}

func TestArtexClientFlow(t *testing.T) {
	f := &fakeArtex{setupToken: "setup-ok", token: "jwt-123", taskStatus: "done",
		findings: []ArtexFinding{{VulnClass: "sql-injection", Severity: "critical", Summary: "SQLi in login",
			Evidence: "' OR 1=1", Assets: []ArtexFindingAsset{{Label: "POST http://127.0.0.1:8080/login"}}}}}
	c, done := newClientTo(t, f)
	defer done()
	ctx := context.Background()

	if err := c.Init(ctx, "setup-ok", "pw-correct-horse"); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := c.Login(ctx, "pw-correct-horse"); err != nil {
		t.Fatalf("login: %v", err)
	}
	if c.token != "jwt-123" {
		t.Fatalf("token not stored: %q", c.token)
	}
	id, err := c.CreateTask(ctx, "lab", "probe 127.0.0.1")
	if err != nil || id != "t1" {
		t.Fatalf("createTask: %v %q", err, id)
	}
	if err := c.SetTaskScope(ctx, id, []string{"127.0.0.1"}); err != nil {
		t.Fatalf("scope: %v", err)
	}
	if len(f.scopeSet) != 1 || f.scopeSet[0] != "127.0.0.1" {
		t.Fatalf("scope not set: %v", f.scopeSet)
	}
	st, err := c.WaitForTask(ctx, id, 10*time.Millisecond)
	if err != nil || !taskDone(st) {
		t.Fatalf("wait: %v %+v", err, st)
	}
	fs, err := c.ListFindings(ctx, id)
	if err != nil || len(fs) != 1 || fs[0].VulnClass != "sql-injection" {
		t.Fatalf("findings: %v %+v", err, fs)
	}
}

func TestInitRejectsBadSetupToken(t *testing.T) {
	f := &fakeArtex{setupToken: "right", token: "x"}
	c, done := newClientTo(t, f)
	defer done()
	if err := c.Init(context.Background(), "wrong", "pw"); err == nil {
		t.Fatal("bad setup token accepted")
	}
}

func TestLoginRequiresCorrectPassword(t *testing.T) {
	f := &fakeArtex{setupToken: "s", token: "x", password: "set"}
	c, done := newClientTo(t, f)
	defer done()
	if err := c.Login(context.Background(), "nope"); err == nil {
		t.Fatal("wrong password accepted")
	}
}

func TestWaitForTaskHonorsBudget(t *testing.T) {
	f := &fakeArtex{token: "x", taskStatus: "running"} // never finishes
	c, done := newClientTo(t, f)
	defer done()
	c.token = "x"
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	st, err := c.WaitForTask(ctx, "t1", 10*time.Millisecond)
	if err == nil {
		t.Fatal("expected budget deadline error")
	}
	if st == nil || st.Status != "running" {
		t.Fatalf("should still return last status for export: %+v", st)
	}
}

func TestListFindingsWrappedShape(t *testing.T) {
	// ARTEX may return {findings:[...]} instead of a bare array; accept both.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"findings": []map[string]any{{"vulnclass": "xss", "severity": "medium"}}})
	}))
	defer srv.Close()
	c := NewArtexClient(srv.URL)
	fs, err := c.ListFindings(context.Background(), "t1")
	if err != nil || len(fs) != 1 || fs[0].VulnClass != "xss" {
		t.Fatalf("wrapped findings: %v %+v", err, fs)
	}
}

func TestBuildReportConversion(t *testing.T) {
	findings := []ArtexFinding{
		{VulnClass: "sql-injection (CWE-89)", Name: "SQL injection", Severity: "critical",
			Summary: "param id", Evidence: "' OR 1=1", Assets: []ArtexFindingAsset{{Label: "POST http://127.0.0.1:8080/login"}}},
		{VulnClass: "reflected-xss", Severity: "medium", Summary: "reflected in q"},
		{VulnClass: "info-leak", Severity: "low", Summary: "version banner"},
	}
	rep := BuildReport("dynamic", "127.0.0.1:8080", findings, "task hit budget", 2000)
	if rep.Engine != "artex (dynamic)" {
		t.Fatalf("engine label: %q", rep.Engine)
	}
	if len(rep.Findings) != 3 {
		t.Fatalf("findings: %d", len(rep.Findings))
	}
	// severity mapping
	if rep.Findings[0].Severity != "error" || rep.Findings[1].Severity != "warning" || rep.Findings[2].Severity != "note" {
		t.Fatalf("severity map: %+v", rep.Findings)
	}
	// CWE extraction and source tag
	if rep.Findings[0].CWE != "CWE-89" || rep.Findings[0].Source != "artex" {
		t.Fatalf("cwe/source: %+v", rep.Findings[0])
	}
	// asset label becomes the location
	if !strings.Contains(rep.Findings[0].File, "127.0.0.1:8080/login") {
		t.Fatalf("location: %q", rep.Findings[0].File)
	}
	if rep.ModelNote != "task hit budget" {
		t.Fatalf("model note dropped: %q", rep.ModelNote)
	}
}

func TestBuildReportCapsFindings(t *testing.T) {
	var findings []ArtexFinding
	for i := 0; i < 50; i++ {
		findings = append(findings, ArtexFinding{VulnClass: "x", Severity: "low"})
	}
	rep := BuildReport("static", "src", findings, "", 10)
	if len(rep.Findings) != 10 {
		t.Fatalf("not capped: %d", len(rep.Findings))
	}
}

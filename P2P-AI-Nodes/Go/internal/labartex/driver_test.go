// driver_test.go -- the ARTEX orchestration policy against a fake ArtexAPI. Asserts the fixed
// sequence, the loopback-only scope, the mode-driven goal text, and that a budget deadline still
// yields a report. No real ARTEX.
package labartex

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeAPI struct {
	inited      bool
	loggedIn    bool
	createdGoal string
	createdDesc string
	scope       []string
	findings    []ArtexFinding
	waitErr     error
	status      string
	loginErr    error
}

func (f *fakeAPI) Init(ctx context.Context, s, p string) error { f.inited = true; return nil }
func (f *fakeAPI) Login(ctx context.Context, p string) error {
	if f.loginErr != nil {
		return f.loginErr
	}
	f.loggedIn = true
	return nil
}
func (f *fakeAPI) CreateTask(ctx context.Context, d, g string) (string, error) {
	f.createdDesc, f.createdGoal = d, g
	return "tX", nil
}
func (f *fakeAPI) SetTaskScope(ctx context.Context, id string, scope []string) error {
	f.scope = scope
	return nil
}
func (f *fakeAPI) WaitForTask(ctx context.Context, id string, iv time.Duration) (*TaskStatus, error) {
	return &TaskStatus{ID: id, Status: f.status}, f.waitErr
}
func (f *fakeAPI) ListFindings(ctx context.Context, id string) ([]ArtexFinding, error) {
	return f.findings, nil
}

func TestDriveDynamicHappyPath(t *testing.T) {
	f := &fakeAPI{status: "done", findings: []ArtexFinding{{VulnClass: "xss", Severity: "high"}}}
	rep, err := Drive(context.Background(), f, DriveConfig{
		Mode: "dynamic", SetupToken: "s", Password: "p", TargetURL: "http://127.0.0.1:8080",
		TargetDesc: "myapp", MaxFindings: 100, PollEvery: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("drive: %v", err)
	}
	if !f.inited || !f.loggedIn {
		t.Fatal("setup/login not done")
	}
	// scope pinned to loopback
	if strings.Join(f.scope, ",") != "127.0.0.1,localhost" {
		t.Fatalf("scope not loopback-only: %v", f.scope)
	}
	// goal names the loopback URL and stays in scope
	if !strings.Contains(f.createdGoal, "127.0.0.1:8080") || !strings.Contains(strings.ToLower(f.createdGoal), "loopback") {
		t.Fatalf("goal wrong: %q", f.createdGoal)
	}
	if rep.Engine != "artex (dynamic)" || len(rep.Findings) != 1 {
		t.Fatalf("report: %+v", rep)
	}
}

func TestDriveStaticGoalNoNetwork(t *testing.T) {
	f := &fakeAPI{status: "done"}
	_, err := Drive(context.Background(), f, DriveConfig{Mode: "static", Password: "p", TargetDesc: "proj"})
	if err != nil {
		t.Fatalf("drive: %v", err)
	}
	if !strings.Contains(strings.ToLower(f.createdGoal), "no network") && !strings.Contains(strings.ToLower(f.createdGoal), "do not attempt to reach") {
		t.Fatalf("static goal should forbid network: %q", f.createdGoal)
	}
}

func TestDriveBudgetStillReports(t *testing.T) {
	f := &fakeAPI{status: "running", waitErr: context.DeadlineExceeded,
		findings: []ArtexFinding{{VulnClass: "sqli", Severity: "critical"}}}
	rep, err := Drive(context.Background(), f, DriveConfig{Mode: "dynamic", Password: "p", TargetURL: "http://127.0.0.1:9"})
	if err != nil {
		t.Fatalf("budget should not be fatal when findings exist: %v", err)
	}
	if len(rep.Findings) != 1 || !strings.Contains(rep.ModelNote, "budget") {
		t.Fatalf("budget note/findings: %+v", rep)
	}
}

func TestDriveRejectsBadMode(t *testing.T) {
	if _, err := Drive(context.Background(), &fakeAPI{}, DriveConfig{Mode: "nmap"}); err == nil {
		t.Fatal("bad mode accepted")
	}
}

func TestDriveLoginFailureFatal(t *testing.T) {
	f := &fakeAPI{loginErr: errors.New("nope")}
	if _, err := Drive(context.Background(), f, DriveConfig{Mode: "dynamic", Password: "p"}); err == nil {
		t.Fatal("login failure should be fatal")
	}
}

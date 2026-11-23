package shard

// resident_test.go -- tests for the resident head runner (resident.go) and its config fields.
//
// The fake head is this test binary itself, started again with P2PSHARD_FAKE_HEAD set (see TestMain), so the
// same tests run on Linux, macOS and Windows. It speaks the serve protocol of p2p_stage_head --mode serve and
// numbers its answers, which shows whether a request reused the running process or started a new one.
// Security tests are marked "SECURITY:".

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("P2PSHARD_FAKE_HEAD"); mode != "" {
		os.Exit(fakeResidentHead(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeResidentHead stands in for p2p_stage_head --mode serve. The plan text picks the behaviour of one request.
func fakeResidentHead(mode string, args []string) int {
	a := " " + strings.Join(args, " ") + " "
	if !strings.Contains(a, " --mode serve ") || strings.Contains(a, " --plan ") || strings.Contains(a, " --prompt-file ") {
		fmt.Fprintln(os.Stderr, "error: wrong arguments for serve mode")
		return 2
	}
	switch mode {
	case "die":
		fmt.Fprintln(os.Stderr, "error: model load failed [InvalidArgument]: no such device")
		return 1
	case "noready":
		fmt.Print("hello\n")
		time.Sleep(time.Second)
		return 0
	}
	fmt.Print("P2PHEAD1 READY 0 12\n")
	in := bufio.NewReader(os.Stdin)
	n := 0
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return 0 // stdin closed: done
		}
		f := strings.Fields(line)
		if len(f) != 5 || f[0] != "P2PHEAD1" || f[1] != "RUN" {
			fmt.Print("P2PHEAD1 ERR 2 3\nbad")
			return 2
		}
		pl, _ := strconv.Atoi(f[2])
		pr, _ := strconv.Atoi(f[3])
		plan, prompt := make([]byte, pl), make([]byte, pr)
		if _, err := io.ReadFull(in, plan); err != nil {
			return 2
		}
		if _, err := io.ReadFull(in, prompt); err != nil {
			return 2
		}
		n++
		switch string(plan) {
		case "REFUSE":
			d := "plan refused [Expired]: the plan has expired"
			fmt.Printf("P2PHEAD1 ERR 2 %d\n%s", len(d), d)
		case "HANG":
			time.Sleep(30 * time.Second)
		case "CRASH":
			fmt.Fprintln(os.Stderr, "error: session failed [Timeout]: tail gone")
			return 1
		case "BADLEN":
			fmt.Print("P2PHEAD1 OK 999999999 1 1 1\n")
		default:
			text := fmt.Sprintf("answer %d: %s max=%s", n, plan, f[4])
			fmt.Printf("P2PHEAD1 OK %d 3 1 %d\n%s", len(text), strings.Count(string(prompt), "\n"), text)
		}
	}
}

func residentFor(t *testing.T, mode string) *ResidentRunner {
	t.Helper()
	t.Setenv("P2PSHARD_FAKE_HEAD", mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := mustCfg(t, validConfigJSON())
	c.Head.Binary = exe
	r := &ResidentRunner{Cfg: c}
	t.Cleanup(r.Close)
	return r
}

func runPlan(r *ResidentRunner, ctx context.Context, plan string) (*RunResult, error) {
	return r.Run(ctx, plan, []Turn{{"system", "be brief"}, {"user", "hi"}}, 16)
}

func TestResidentReusesOneHead(t *testing.T) {
	r := residentFor(t, "ok")
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"answer 1: PLAN-A max=16", "answer 2: PLAN-B max=16"} {
		res, err := runPlan(r, context.Background(), []string{"PLAN-A", "PLAN-B"}[i])
		if err != nil {
			t.Fatal(err)
		}
		// The counter goes on: the second request used the same, already loaded head.
		if res.Text != want || res.EvalTokens != 3 || res.PromptTokens != 2 {
			t.Fatalf("request %d: %+v", i+1, res)
		}
	}
}

func TestResidentStartsLazilyAndAfterRefusalKeepsTheHead(t *testing.T) {
	r := residentFor(t, "ok")
	_, err := runPlan(r, context.Background(), "REFUSE")
	var re *RunError
	if !errors.As(err, &re) || re.ExitCode != 2 || !strings.Contains(re.Detail, "plan refused") {
		t.Fatalf("refuse: %v", err)
	}
	// A refused plan is an answer, not a broken stream: the same head answers the next request.
	res, err := runPlan(r, context.Background(), "OK")
	if err != nil || !strings.HasPrefix(res.Text, "answer 2:") {
		t.Fatalf("after refusal: %+v %v", res, err)
	}
}

func TestResidentDeadlineKillsAndRestarts(t *testing.T) {
	r := residentFor(t, "ok")
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := runPlan(r, ctx, "HANG")
	var re *RunError
	// SECURITY: a stuck head cannot hold the node past the run deadline (CWE-400, NIST SC-5).
	if !errors.As(err, &re) || re.Detail != "run deadline reached" || time.Since(start) > 10*time.Second {
		t.Fatalf("hang: %v after %v", err, time.Since(start))
	}
	res, err := runPlan(r, context.Background(), "OK")
	if err != nil || !strings.HasPrefix(res.Text, "answer 1:") {
		t.Fatalf("restart: %+v %v", res, err) // a fresh head starts counting again
	}
}

func TestResidentCrashAndBadAnswerRestart(t *testing.T) {
	r := residentFor(t, "ok")
	var re *RunError
	_, err := runPlan(r, context.Background(), "CRASH")
	if !errors.As(err, &re) || re.ExitCode != -1 || !strings.Contains(re.Detail, "tail gone") {
		t.Fatalf("crash: %v", err)
	}
	// SECURITY: an answer length over the output cap ends the head instead of being read (CWE-400).
	_, err = runPlan(r, context.Background(), "BADLEN")
	if !errors.As(err, &re) || !strings.Contains(re.Detail, "unexpected line") {
		t.Fatalf("badlen: %v", err)
	}
	res, err := runPlan(r, context.Background(), "OK")
	if err != nil || !strings.HasPrefix(res.Text, "answer 1:") {
		t.Fatalf("restart: %+v %v", res, err)
	}
}

func TestResidentStartFailures(t *testing.T) {
	var re *RunError
	err := residentFor(t, "die").Start(context.Background())
	if !errors.As(err, &re) || !strings.Contains(re.Detail, "model load failed") {
		t.Fatalf("die: %v", err)
	}
	err = residentFor(t, "noready").Start(context.Background())
	if !errors.As(err, &re) || !strings.Contains(re.Detail, "unexpected first line") {
		t.Fatalf("noready: %v", err)
	}
}

func TestResidentRefusesOversizeInputs(t *testing.T) {
	r := residentFor(t, "ok")
	var re *RunError
	if _, err := r.Run(context.Background(), strings.Repeat("A", MaxPlanB64Bytes+1), []Turn{{"user", "x"}}, 16); !errors.As(err, &re) {
		t.Fatalf("plan: %v", err)
	}
	if _, err := r.Run(context.Background(), "P", []Turn{{"user", strings.Repeat("x", MaxPromptBytes)}}, 16); !errors.As(err, &re) {
		t.Fatalf("prompt: %v", err)
	}
	if _, err := r.Run(context.Background(), "P", []Turn{{"user", "x"}}, 5000); !errors.As(err, &re) {
		t.Fatalf("max_new: %v", err)
	}
}

func TestResidentArgsAndConfig(t *testing.T) {
	c := mustCfg(t, validConfigJSON())
	if c.Head.Mode != "resident" || c.Head.LoadTimeoutS != 900 {
		t.Fatalf("defaults: %+v", c.Head)
	}
	m := validConfigJSON()
	m["head"].(map[string]any)["layers"] = "0:46"
	c = mustCfg(t, m)
	a := " " + strings.Join(ResidentArgs(c), " ") + " "
	// SECURITY: nothing per request is an argument; the plan and prompt travel on stdin only (CWE-214).
	for _, want := range []string{" --mode serve ", " --layers 0:46 ", " --prompt-format chatml ", " --peer-id head-0 "} {
		if !strings.Contains(a, want) {
			t.Errorf("args lack %q: %s", want, a)
		}
	}
	for _, not := range []string{"--plan", "--prompt-file", "--max-new-tokens"} {
		if strings.Contains(a, not) {
			t.Errorf("args carry %q: %s", not, a)
		}
	}
	for _, bad := range []map[string]any{
		{"mode": "forever"}, {"layers": "46"}, {"layers": "5:5"}, {"layers": "01:4"}, {"layers": "0:46", "mode": "per_request"},
		{"load_timeout_s": 5},
	} {
		m := validConfigJSON()
		for k, v := range bad {
			m["head"].(map[string]any)[k] = v
		}
		b, _ := json.Marshal(m)
		if _, err := ParseConfig(b); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

package composebroker

// engine_integration_test.go -- the broker against a real Docker engine. Runs only when P2P_COMPOSE_IT_DOCKER names
// the engine's socket (for example /var/run/docker.sock); skipped otherwise, so `go test ./...` needs no Docker.
// Images: busybox 1.37 pinned by digest (pulled once, then used from the engine as the plan allows for a digest
// already present), and quay.io/prometheus/busybox by tag for the pull path (Docker Hub limits anonymous pulls).
//
// What it shows (docs/features/compose-broker.md, section 8): a two-service stack with a health check and a
// dependency comes up, a check command runs in it, and from inside the stack the host (on its own address and on
// the Docker bridge), the internet and the engine's DNS for outside names cannot be reached; the containers have no
// capabilities and no-new-privileges; volumes are tmpfs; exit codes, unhealthy services, time limits and the disk
// budget give their outcomes; nothing with the test label is left on the engine afterwards.
//
// P2P_COMPOSE_IT_PROBE_URLS (optional) adds addresses the stack must not reach, comma-separated http:// URLs with a
// literal IPv4 address, for example the LAN router and the machine's own LAN address on a volunteer PC (Docker
// Desktop runs the engine in a VM, so the test process's own addresses are not the PC's). At most 16.

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func itEngine(t *testing.T) (*Engine, Limits) {
	t.Helper()
	sock := os.Getenv("P2P_COMPOSE_IT_DOCKER")
	if sock == "" {
		t.Skip("set P2P_COMPOSE_IT_DOCKER to the Docker socket to run the engine tests")
	}
	eng := NewEngine(sock)
	if err := eng.Negotiate(context.Background()); err != nil {
		t.Fatalf("engine: %v", err)
	}
	lim := DefaultLimits()
	lim.KeepImages = true // keep busybox for the next test
	lim.PollInterval = 200 * time.Millisecond
	return eng, lim
}

// leftovers lists objects with the test label.
func leftovers(t *testing.T, eng *Engine) []string {
	ctx := context.Background()
	var out []string
	c, err1 := eng.ListContainers(ctx, LabelKey)
	n, err2 := eng.ListNetworks(ctx, LabelKey)
	v, err3 := eng.ListVolumes(ctx, LabelKey)
	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatalf("list: %v %v %v", err1, err2, err3)
	}
	for _, x := range c {
		out = append(out, "container "+x[:12])
	}
	for _, x := range n {
		out = append(out, "network "+x[:12])
	}
	return append(out, v...)
}

func runIT(t *testing.T, r *Runner, id string, js string, check *Check, timeout time.Duration) *Result {
	t.Helper()
	res, err := r.Run(context.Background(), Request{ID: id, Doc: docOf(t, js), Check: check, Timeout: timeout})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if left := leftovers(t, r.Eng); len(left) > 0 || res.Cleanup != "complete" {
		t.Fatalf("cleanup %s, left: %v", res.Cleanup, left)
	}
	for _, s := range res.Services {
		t.Logf("service %s state=%s health=%s exit=%s logs=%q", s.Name, s.State, s.Health, codeStr(s.ExitCode), s.Logs)
	}
	if res.Check != nil {
		t.Logf("check mode=%s exit=%s output=%q", res.Check.Mode, codeStr(res.Check.ExitCode), res.Check.Output)
	}
	t.Logf("outcome=%s reason=%q ms=%d engine=%s", res.Outcome, res.Reason, res.DurationMS, res.Engine)
	return res
}

// hostAddrs returns this machine's IPv4 addresses that are not loopback (its LAN-like address and the Docker
// bridge), the ones a test container must not reach.
// codeStr prints an optional exit code for the test log ("-" when there is none).
func codeStr(c *int) string {
	if c == nil {
		return "-"
	}
	return strconv.Itoa(*c)
}

func hostAddrs(t *testing.T) []string {
	ifs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range ifs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil && !ipn.IP.IsLoopback() {
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

// probeURLRe is the form of one extra probe: http, a literal IPv4 address, an optional port and path. SECURITY: the
// URLs go into a shell script inside the test container, so only these characters are accepted (CWE-78).
var probeURLRe = regexp.MustCompile(`^http://[0-9]{1,3}(\.[0-9]{1,3}){3}(:[0-9]{1,5})?(/[A-Za-z0-9._/-]*)?$`)

// probeURLs reads P2P_COMPOSE_IT_PROBE_URLS; a value that does not match probeURLRe fails the test.
func probeURLs(t *testing.T) []string {
	t.Helper()
	v := strings.TrimSpace(os.Getenv("P2P_COMPOSE_IT_PROBE_URLS"))
	if v == "" {
		return nil
	}
	var out []string
	for _, u := range strings.Split(v, ",") {
		u = strings.TrimSpace(u)
		if !probeURLRe.MatchString(u) || len(out) >= 16 {
			t.Fatalf("P2P_COMPOSE_IT_PROBE_URLS: each entry must be http://IPv4[:port][/path], at most 16")
		}
		out = append(out, u)
	}
	return out
}

func TestEngineStackIsolated(t *testing.T) {
	eng, lim := itEngine(t)
	// A host service on every address: the test stack must not reach it on any of them.
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("HOST")) })}
	go func() { _ = hs.Serve(ln) }()
	defer hs.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	var urls []string
	for _, a := range hostAddrs(t) {
		urls = append(urls, "http://"+a+":"+port+"/")
	}
	extra := probeURLs(t)
	urls = append(urls, extra...)
	urls = append(urls, "http://1.1.1.1/", "http://example.com/")
	t.Logf("host addresses tried from inside: %d, extra addresses: %d", len(urls)-2-len(extra), len(extra))
	script := `set -u
out=$(wget -qO- -T 5 http://web:8080/index.html) || { echo WEB_FAIL; exit 10; }
echo "web said: $out"
for u in ` + strings.Join(urls, " ") + `; do
  if wget -qO- -T 3 "$u" >/dev/null 2>&1; then echo "REACHED $u"; exit 11; fi
done
echo "outside: unreachable"
if nslookup example.com >/dev/null 2>&1; then echo "DNS_OUT"; exit 12; fi
echo "outside names: not resolved"
grep -E '^(CapEff|CapPrm|NoNewPrivs):' /proc/self/status
grep ' /data ' /proc/mounts | cut -d' ' -f1,3
echo done`
	r := NewRunner(eng, lim)
	res := runIT(t, r, "0123456789abcdef", `{"services":{
		"web":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sh","-c","mkdir -p /tmp/www && echo hello-from-web > /tmp/www/index.html && exec httpd -f -p 8080 -h /tmp/www"],
			"healthcheck":{"test":["CMD","wget","-qO-","http://127.0.0.1:8080/index.html"],"interval":"1s","retries":20},
			"networks":["back"],"tmpfs":["/tmp"],"read_only":true},
		"client":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sleep","300"],"networks":["back"],"user":"1000:1000",
			"depends_on":{"web":{"condition":"service_healthy"}},"volumes":["data:/data"]}},
		"networks":{"back":{}},"volumes":{"data":{}}}`, &Check{Service: "client", Command: []string{"sh", "-c", script}}, 120*time.Second)
	out := res.Check.Output
	if res.Outcome != "passed" || !strings.Contains(out, "web said: hello-from-web") ||
		!strings.Contains(out, "outside: unreachable") || !strings.Contains(out, "outside names: not resolved") {
		t.Fatalf("outcome %s output %q", res.Outcome, out)
	}
	for _, want := range []string{"CapEff:\t0000000000000000", "CapPrm:\t0000000000000000", "NoNewPrivs:\t1", "tmpfs tmpfs"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	for _, s := range res.Services {
		if s.Name == "web" && s.Health != "healthy" {
			t.Errorf("web health %s", s.Health)
		}
	}
}

func TestEngineOutcomes(t *testing.T) {
	eng, lim := itEngine(t)
	r := NewRunner(eng, lim)
	// The exit code of a test service decides; its log comes back.
	res := runIT(t, r, "1111111111111111", `{"services":{"tests":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":"sh -c 'echo running-tests; exit 3'"}}}`,
		&Check{Service: "tests"}, 60*time.Second)
	if res.Outcome != "failed" || res.Check.ExitCode == nil || *res.Check.ExitCode != 3 || !strings.Contains(res.Services[0].Logs, "running-tests") {
		t.Fatalf("exit: %+v %+v", res, res.Check)
	}
	// A failing health check.
	res = runIT(t, r, "2222222222222222", `{"services":{"app":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sleep","300"],
		"healthcheck":{"test":"exit 1","interval":"1s","retries":1}}}}`, nil, 60*time.Second)
	if res.Outcome != "unhealthy" {
		t.Fatalf("unhealthy: %+v", res)
	}
	// The time limit.
	start := time.Now()
	res = runIT(t, r, "3333333333333333", `{"services":{"app":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sleep","300"]}}}`,
		&Check{Service: "app"}, 5*time.Second)
	if res.Outcome != "timeout" || time.Since(start) > 60*time.Second {
		t.Fatalf("timeout: %+v after %s", res, time.Since(start))
	}
	// Everything up and no check: passed.
	res = runIT(t, r, "4444444444444444", `{"services":{"a":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sleep","300"]},
		"b":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["true"],"network_mode":"none"}}}`, nil, 60*time.Second)
	if res.Outcome != "passed" {
		t.Fatalf("up: %+v", res)
	}
}

func TestEngineDiskBudget(t *testing.T) {
	eng, lim := itEngine(t)
	lim.DiskBudget = 64 << 20
	lim.DiskCheckEach = time.Second
	r := NewRunner(eng, lim)
	res := runIT(t, r, "5555555555555555", `{"services":{"fill":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec",
		"command":["sh","-c","dd if=/dev/zero of=/big bs=1M count=200 2>/dev/null; sleep 300"]}}}`,
		&Check{Service: "fill"}, 90*time.Second)
	if res.Outcome != "disk_budget" {
		t.Fatalf("disk: %+v", res)
	}
}

// TestEnginePullByTag: a tag is always pulled (here from quay.io, a registry on the default list).
func TestEnginePullByTag(t *testing.T) {
	eng, lim := itEngine(t)
	r := NewRunner(eng, lim)
	res := runIT(t, r, "6666666666666666", `{"services":{"t":{"image":"quay.io/prometheus/busybox:latest","command":["sh","-c","echo pulled-ok"]}}}`,
		&Check{Service: "t"}, 120*time.Second)
	if res.Outcome != "passed" || !strings.Contains(res.Services[0].Logs, "pulled-ok") || !strings.HasPrefix(res.Services[0].ImageID, "sha256:") {
		t.Fatalf("pull: %+v", res)
	}
}

func TestEngineSweep(t *testing.T) {
	eng, _ := itEngine(t)
	ctx := context.Background()
	id := "9999999999999999"
	// What a killed broker leaves: a labelled network and volume.
	if _, err := eng.CreateNetwork(ctx, "p2pct-"+id[:12]+"-left", map[string]string{LabelKey: id}); err != nil {
		t.Fatal(err)
	}
	if err := eng.CreateVolume(ctx, "p2pct-"+id[:12]+"-v-left", map[string]string{LabelKey: id}, 8<<20); err != nil {
		t.Fatal(err)
	}
	if err := Sweep(ctx, eng); err != nil {
		t.Fatal(err)
	}
	if left := leftovers(t, eng); len(left) > 0 {
		t.Fatalf("left: %v", left)
	}
	fmt.Fprintln(os.Stderr, "sweep: removed the labelled network and volume")
}

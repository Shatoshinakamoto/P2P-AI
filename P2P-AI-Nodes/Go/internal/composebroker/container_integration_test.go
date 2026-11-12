//go:build linux

package composebroker

// container_integration_test.go -- the broker image as the volunteer stack runs it: no network, read-only root,
// no capabilities, a non-root user in the engine socket's group. Runs only when P2P_COMPOSE_IT_IMAGE names the
// broker image (deploy/Dockerfile.compose-broker) and P2P_COMPOSE_IT_DOCKER the engine socket; needs the docker
// CLI and permission to bind-mount a temporary folder.
//
// What it shows: the broker starts without a network and reports "none"; a gateway-signed test runs through its
// socket and passes; a test signed by another key is refused; nothing with the test label is left.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBrokerContainer(t *testing.T) {
	img, dsock := os.Getenv("P2P_COMPOSE_IT_IMAGE"), os.Getenv("P2P_COMPOSE_IT_DOCKER")
	if img == "" || dsock == "" {
		t.Skip("set P2P_COMPOSE_IT_IMAGE and P2P_COMPOSE_IT_DOCKER to run the broker container test")
	}
	var st syscall.Stat_t
	if err := syscall.Stat(dsock, &st); err != nil {
		t.Fatal(err)
	}
	s := newSigner(t)
	dir := t.TempDir()
	keys, sockDir := filepath.Join(dir, "keys"), filepath.Join(dir, "sock")
	for _, d := range []string{keys, sockDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(keys, "pub"), []byte(hex.EncodeToString(s.pub)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(sockDir, 10007, 10007); err != nil {
		t.Fatal(err)
	}
	name := "p2p-compose-broker-it"
	_ = exec.Command("docker", "rm", "-f", name).Run()
	// The same hardening as deploy/volunteer/compose.docker-tests.yml.
	args := []string{"run", "-d", "--name", name, "--network", "none", "--read-only", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges:true", "--user", "10007:10007", "--group-add", strconv.Itoa(int(st.Gid)),
		"--pids-limit", "64", "--memory", "128m",
		"-v", dsock + ":/var/run/docker.sock", "-v", keys + ":/keys:ro", "-v", sockDir + ":/run/p2p-compose",
		"-e", "P2P_COMPOSE_GATEWAY_ID=gw-it", "-e", "P2P_COMPOSE_GATEWAY_PUBKEY_FILE=/keys/pub", img}
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("docker run: %v %s", err, out)
	}
	defer func() {
		logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
		t.Logf("broker log:\n%s", logs)
		_ = exec.Command("docker", "rm", "-f", name).Run()
	}()
	sock := filepath.Join(sockDir, "compose.sock")
	hc := &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", sock)
	}}}
	var info map[string]any
	for i := 0; i < 50; i++ {
		if res, err := hc.Get("http://compose/v1/compose/info"); err == nil {
			_ = json.NewDecoder(res.Body).Decode(&info)
			res.Body.Close()
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	eng, _ := info["engine"].(map[string]any)
	if info["network"] != "none" || eng["ok"] != true {
		t.Fatalf("info: %v", info)
	}
	t.Logf("info: network=%v engine=%v api=%v", info["network"], eng["version"], eng["api_version"])
	insp, _ := exec.Command("docker", "inspect", "-f", "{{.HostConfig.NetworkMode}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}} {{.Config.User}}", name).Output()
	if got := strings.TrimSpace(string(insp)); got != "none true [ALL] 10007:10007" {
		t.Fatalf("broker container settings: %q", got)
	}
	send := func(env map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(map[string]any{"envelope": env})
		res, err := hc.Post("http://compose/v1/compose/test", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	cmd := map[string]any{"type": "compose_up_test", "command_id": "c1", "compose_up_test": map[string]any{
		"request_id": "ct_abcdefabcdef0001", "timeout_s": float64(120),
		"check": map[string]any{"service": "client", "command": []any{"sh", "-c", "wget -qO- -T 5 http://web:8080/index.html && ! wget -qO- -T 3 http://1.1.1.1/ >/dev/null 2>&1"}},
		"compose": docOf(t, `{"services":{
			"web":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sh","-c","mkdir -p /tmp/w && echo via-broker > /tmp/w/index.html && exec httpd -f -p 8080 -h /tmp/w"],
				"healthcheck":{"test":["CMD","wget","-qO-","http://127.0.0.1:8080/index.html"],"interval":"1s","retries":20}},
			"client":{"image":"busybox@sha256:a7dbc319b1438115a207e11930dc4bb3e643dcb3ec0bdd694bb36cd8fad289ec","command":["sleep","300"],
				"depends_on":{"web":{"condition":"service_healthy"}}}}}`)}}
	code, out := send(s.envelope(cmd, "gw-it"))
	res, _ := out["result"].(map[string]any)
	chk, _ := res["check"].(map[string]any)
	if code != 200 || res["outcome"] != "passed" || res["cleanup"] != "complete" || !strings.Contains(str(chk["output"]), "via-broker") {
		t.Fatalf("test: %d %v", code, out)
	}
	t.Logf("signed test: outcome=%v cleanup=%v duration_ms=%v check_output=%q", res["outcome"], res["cleanup"], res["duration_ms"], chk["output"])
	other := newSigner(t)
	if code, out := send(other.envelope(cmd, "gw-it")); code != 403 {
		t.Fatalf("other key: %d %v", code, out)
	}
	eng2 := NewEngine(dsock)
	if err := eng2.Negotiate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if left := leftovers(t, eng2); len(left) > 0 {
		t.Fatalf("left: %v", left)
	}
}

func str(v any) string { s, _ := v.(string); return s }

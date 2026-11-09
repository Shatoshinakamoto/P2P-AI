package gateway

// logging_test.go -- tests for logging.go: request ids, the access log line, and that secrets
// and prompts never reach the log (CWE-532, CWE-117).

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// syncBuf is a goroutine-safe log sink: handlers log from the server's goroutines.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// lines returns the access log lines ("msg":"request") as maps.
func (s *syncBuf) lines(t *testing.T) []Map {
	t.Helper()
	var out []Map
	for _, l := range strings.Split(strings.TrimSpace(s.String()), "\n") {
		if l == "" {
			continue
		}
		var m Map
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", l)
		}
		if m["msg"] == "request" {
			out = append(out, m)
		}
	}
	return out
}

// lineFor returns the access log line with the given request id.
func (s *syncBuf) lineFor(t *testing.T, id string) Map {
	t.Helper()
	for _, l := range s.lines(t) {
		if l["request_id"] == id {
			return l
		}
	}
	t.Fatalf("no access log line for %s in:\n%s", id, s.String())
	return nil
}

func withLog(t *testing.T, mod func(*Config)) (*env, *syncBuf) {
	e := setup(t, mod)
	buf := &syncBuf{}
	e.gw.log = slog.New(slog.NewJSONHandler(buf, nil))
	return e, buf
}

var gatewayReqIDRe = regexp.MustCompile(`^req-[0-9a-f]{16}$`)

func TestAccessLogAndRequestID(t *testing.T) {
	e, buf := withLog(t, nil)
	r := e.call("GET", "/v1/status", adminKey, nil, "X-Request-Id", "client-trace.42")
	eq(t, r.status, 200, r.text)
	id := r.h.Get("X-Request-Id")
	if !gatewayReqIDRe.MatchString(id) {
		t.Fatalf("response X-Request-Id = %q, want a gateway-generated id", id)
	}
	l := buf.lineFor(t, id)
	eq(t, l["status"], 200.0, "status")
	eq(t, l["route"], "account", "route class")
	eq(t, l["key_id"], "admin-root", "key id")
	eq(t, l["client_request_id"], "client-trace.42", "client id kept separately")
	eq(t, l["level"], "INFO", "level")

	// A client id outside the allow-list is dropped, and can never replace the gateway's id.
	for _, bad := range []string{"has space", strings.Repeat("a", 65), `quote"x`, "ünicode"} {
		r := e.call("GET", "/v1/status", adminKey, nil, "X-Request-Id", bad)
		l := buf.lineFor(t, r.h.Get("X-Request-Id"))
		if _, has := l["client_request_id"]; has {
			t.Fatalf("client id %q accepted", bad)
		}
	}

	// Authentication failure: logged as a warning with its error code, no key id, and the
	// wrong key itself never appears.
	wrong := "wrong-key-" + strings.Repeat("z", 20)
	r = e.call("GET", "/v1/status", wrong, nil)
	eq(t, r.status, 401, r.text)
	l = buf.lineFor(t, r.h.Get("X-Request-Id"))
	eq(t, l["level"], "WARN", "4xx level")
	eq(t, l["error_code"], "unauthenticated", "error code")
	if _, has := l["key_id"]; has {
		t.Fatal("key_id logged for a failed authentication")
	}
	// Forbidden: the key id is recorded even though the role check refused it.
	uk := e.userKey(-1)
	r = e.call("GET", "/v1/status", uk, nil)
	eq(t, r.status, 403, r.text)
	l = buf.lineFor(t, r.h.Get("X-Request-Id"))
	if k, _ := l["key_id"].(string); k == "" || k == "admin-root" {
		t.Fatalf("403 line key_id = %v", l["key_id"])
	}

	// The query string is never logged (it may carry anything a client put there).
	r = e.call("GET", "/v1/status?token=query-secret-91", adminKey, nil)
	if strings.Contains(buf.String(), "query-secret-91") {
		t.Fatal("query string reached the log")
	}

	// Successful health probes are not logged; failing ones would be.
	r = e.call("GET", "/health", "", nil)
	for _, l := range buf.lines(t) {
		if l["request_id"] == r.h.Get("X-Request-Id") {
			t.Fatal("successful /health was logged")
		}
	}
	for _, secret := range []string{adminKey, wrong, uk, enroll} {
		if strings.Contains(buf.String(), secret) {
			t.Fatalf("a secret reached the log")
		}
	}
}

func TestAccessLogInference(t *testing.T) {
	e, buf := withLog(t, nil)
	n := e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	prompt := "very-private-prompt-7f3a"
	for _, stream := range []bool{false, true} {
		r := e.call("POST", "/v1/chat/completions", k, chat(prompt, Map{"stream": stream}), "X-Request-Id", "trace-1")
		eq(t, r.status, 200, r.text)
		id := r.h.Get("X-Request-Id")
		l := buf.lineFor(t, id)
		eq(t, l["route"], "inference", "route")
		eq(t, l["model"], "m", "model")
		eq(t, l["job_id"], r.h.Get("X-P2P-Job-Id"), "job id")
		eq(t, l["node"], "n1", "node")
		eq(t, l["tier"], "mid", "tier")
		eq(t, l["node_attempts"], 1.0, "attempts")
		// Time to first token is logged for streams only (latency stage 0).
		if _, has := l["ttft_ms"]; has != stream {
			t.Fatalf("ttft_ms present = %v for stream = %v: %v", has, stream, l)
		}
		n.mu.Lock()
		got := n.lastRequestID
		n.mu.Unlock()
		// The node gets the gateway's id, never the client's.
		eq(t, got, id, "X-Request-Id forwarded to the HTTP node")
	}
	if strings.Contains(buf.String(), prompt) || strings.Contains(buf.String(), "mock:") {
		t.Fatal("prompt or answer text reached the log")
	}
	if strings.Contains(buf.String(), enroll) || strings.Contains(buf.String(), k) {
		t.Fatal("enrollment token or user key reached the log")
	}
	// No capacity: the model is still recorded, with the error code.
	r := e.call("POST", "/v1/chat/completions", k, Map{"model": "absent", "messages": []Map{{"role": "user", "content": "x"}}})
	eq(t, r.status, 503, r.text)
	l := buf.lineFor(t, r.h.Get("X-Request-Id"))
	eq(t, l["model"], "absent", "model on failure")
	eq(t, l["error_code"], "no_capacity", "error code")
	eq(t, l["level"], "ERROR", "5xx level")
}

func TestAccessLogOffAndConfig(t *testing.T) {
	e, buf := withLog(t, func(c *Config) { c.AccessLog = false })
	e.call("GET", "/v1/status", adminKey, nil)
	if len(buf.lines(t)) != 0 {
		t.Fatal("access log written although GATEWAY_ACCESS_LOG=false")
	}
	base := map[string]string{"GATEWAY_ADMIN_KEY": adminKey}
	get := func(extra map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return base[k]
		}
	}
	for _, bad := range []map[string]string{{"GATEWAY_LOG_FORMAT": "xml"}, {"GATEWAY_ACCESS_LOG": "maybe"}} {
		if _, err := ConfigFromEnv(get(bad)); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
	c, err := ConfigFromEnv(get(map[string]string{"GATEWAY_LOG_FORMAT": "JSON", "GATEWAY_ACCESS_LOG": "off"}))
	if err != nil || c.LogFormat != "json" || c.AccessLog {
		t.Fatalf("json/off not parsed: %+v %v", c.LogFormat, err)
	}
	c, err = ConfigFromEnv(get(nil))
	if err != nil || c.LogFormat != "text" || !c.AccessLog {
		t.Fatalf("defaults: %q %v %v", c.LogFormat, c.AccessLog, err)
	}
}

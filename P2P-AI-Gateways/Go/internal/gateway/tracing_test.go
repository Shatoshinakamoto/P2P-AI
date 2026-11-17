package gateway

// tracing_test.go -- tests for tracing.go: W3C trace context parsing, sampling, the span
// tree sent to a fake OTLP collector, trace context sent to nodes, and that no prompt, answer,
// key or token ever reaches the collector (CWE-532). Also the configuration checks
// (CWE-918, CWE-113) and the bounded buffer (CWE-400).

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// fakeCollector is an OTLP/HTTP endpoint that keeps every request body.
type fakeCollector struct {
	srv    *httptest.Server
	mu     sync.Mutex
	bodies []string
	hdrs   []http.Header
	status int
}

func newCollector(t *testing.T) *fakeCollector {
	slowTicks(t)
	c := &fakeCollector{status: 200}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		if r.URL.Path == "/v1/traces" && r.Method == "POST" {
			c.bodies = append(c.bodies, string(b))
			c.hdrs = append(c.hdrs, r.Header.Clone())
		}
		st := c.status
		c.mu.Unlock()
		w.WriteHeader(st)
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *fakeCollector) all() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.bodies, "\n")
}

// exportedSpan is the part of an OTLP span the tests look at.
type exportedSpan struct {
	TraceID, SpanID, ParentSpanID, Name string
	Kind                                int
	Start, End                          int64
	Attrs                               map[string]string
	Status                              int
}

// spans decodes every exported span.
func (c *fakeCollector) spans(t *testing.T) []exportedSpan {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []exportedSpan
	for _, b := range c.bodies {
		var req otlpTraces
		if err := json.Unmarshal([]byte(b), &req); err != nil {
			t.Fatalf("export is not OTLP JSON: %v", err)
		}
		for _, rs := range req.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					es := exportedSpan{TraceID: s.TraceID, SpanID: s.SpanID, ParentSpanID: s.ParentSpanID,
						Name: s.Name, Kind: s.Kind, Status: s.Status.Code, Attrs: map[string]string{}}
					es.Start = mustInt(t, s.Start)
					es.End = mustInt(t, s.End)
					for _, a := range s.Attributes {
						switch {
						case a.Value.StringValue != nil:
							es.Attrs[a.Key] = *a.Value.StringValue
						case a.Value.IntValue != nil:
							es.Attrs[a.Key] = *a.Value.IntValue
						}
					}
					out = append(out, es)
				}
			}
		}
	}
	return out
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	if err := json.Unmarshal([]byte(s), &n); err != nil {
		t.Fatalf("not a number: %q", s)
	}
	return n
}

// slowTicks keeps the exporter's own tick out of a test, so only flushTraces sends.
func slowTicks(t *testing.T) {
	old := traceFlushEvery
	traceFlushEvery = time.Hour
	t.Cleanup(func() { traceFlushEvery = old })
}

// withTracing sets up a gateway that traces every request into a fake collector.
func withTracing(t *testing.T, mod func(*Config)) (*env, *fakeCollector) {
	col := newCollector(t)
	e := setup(t, func(c *Config) {
		c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL
		if mod != nil {
			mod(c)
		}
	})
	return e, col
}

// flushTraces sends what the gateway's tracer holds now (instead of waiting for the tick).
func flushTraces(g *Gateway) { g.tracer.flush(context.Background()) }

func findSpans(ss []exportedSpan, name string) []exportedSpan {
	var out []exportedSpan
	for _, s := range ss {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}

func TestParseTraceparent(t *testing.T) {
	good := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	sc, ok := parseTraceparent(good)
	if !ok || !sc.sampled || sc.traceparent() != good {
		t.Fatalf("valid header refused or changed: %v %v %q", ok, sc.sampled, sc.traceparent())
	}
	if sc, ok := parseTraceparent("00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00"); !ok || sc.sampled {
		t.Fatal("unsampled flag not read")
	}
	for _, bad := range []string{
		"",
		"01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",  // unknown version
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01",  // upper case
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01",  // zero trace id
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",  // zero span id
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-", // too long
		"00-4bf92f3577b34da6a3ce929d0e0e473-00f067aa0ba902b7-01",   // too short
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7\n01", // newline (header injection)
		"00-4bf92f3577b34da6a3ce929d0e0e47zz-00f067aa0ba902b7-01",  // not hex
	} {
		if _, ok := parseTraceparent(bad); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestSampledByRatio(t *testing.T) {
	n, hits := 4000, 0
	for i := 0; i < n; i++ {
		id := newTraceID()
		if !sampledByRatio(id, 1) || sampledByRatio(id, 0) {
			t.Fatal("ratio 1 must sample all and 0 none")
		}
		if sampledByRatio(id, 0.25) {
			hits++
		}
	}
	if share := float64(hits) / float64(n); math.Abs(share-0.25) > 0.05 {
		t.Fatalf("ratio 0.25 sampled %.3f", share)
	}
}

func TestSpanAttributeAllowList(t *testing.T) {
	tr := &tracer{}
	s := &span{t: tr, start: time.Now()}
	s.setStr("http.request.header.authorization", "Bearer secret")
	s.setStr("gen_ai.prompt", "hello")
	s.setInt("unknown.number", 3)
	s.setStr("p2p.node.name", strings.Repeat("é", 300)) // 600 bytes
	if len(s.attrs) != 1 {
		t.Fatalf("attributes outside the allow-list kept: %+v", s.attrs)
	}
	if v := s.attrs[0].s; len(v) > maxSpanAttrLen || !utf8.ValidString(v) {
		t.Fatalf("long value not cut on a rune boundary: %d bytes, valid %v", len(v), utf8.ValidString(v))
	}
	// Nil spans and a nil tracer ignore everything (tracing off).
	var ns *span
	ns.setStr("p2p.route", "x")
	ns.setInt("p2p.ttft_ms", 1)
	ns.finish()
	var nt *tracer
	nt.close()
	nt.enqueue(nil)
	if r, sp := nt.startRequest(httptest.NewRequest("GET", "/", nil), "other"); sp != nil || r == nil {
		t.Fatal("nil tracer started a span")
	}
}

func TestTracingInferenceHTTPNode(t *testing.T) {
	e, col := withTracing(t, nil)
	n := e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	prompt := "very-private-prompt-trace-9c1d"
	for _, stream := range []bool{false, true} {
		r := e.call("POST", "/v1/chat/completions", k, chat(prompt, Map{"stream": stream}))
		eq(t, r.status, 200, r.text)
	}
	flushTraces(e.gw)
	ss := col.spans(t)
	reqs := findSpans(ss, "gateway.request inference")
	attempts := findSpans(ss, "node.attempt")
	if len(reqs) != 2 || len(attempts) != 2 {
		t.Fatalf("want 2 request and 2 attempt spans, got %d and %d: %+v", len(reqs), len(attempts), ss)
	}
	for _, at := range attempts {
		var rq exportedSpan
		for _, x := range reqs {
			if x.SpanID == at.ParentSpanID && x.TraceID == at.TraceID {
				rq = x
			}
		}
		if rq.SpanID == "" {
			t.Fatalf("attempt is not a child of a request: %+v / %+v", at, reqs)
		}
		eq(t, rq.Kind, spanKindServer, "server kind")
		eq(t, at.Kind, spanKindClient, "client kind")
		eq(t, rq.Attrs["http.response.status_code"], "200", "status")
		eq(t, rq.Attrs["gen_ai.request.model"], "m", "model")
		eq(t, rq.Attrs["p2p.node.name"], "n1", "node")
		eq(t, at.Attrs["p2p.node.transport"], "http", "transport")
		eq(t, at.Attrs["p2p.outcome"], "ok", "outcome")
		if rq.Start > at.Start || rq.End < at.End {
			t.Fatalf("attempt not inside its request: %+v %+v", rq, at)
		}
		if !strings.HasPrefix(rq.Attrs["p2p.request_id"], "req-") || rq.Attrs["p2p.job_id"] == "" {
			t.Fatalf("request or job id missing: %v", rq.Attrs)
		}
	}
	// The node got the gateway's trace context for the last attempt.
	n.mu.Lock()
	tp := n.lastTraceparent
	n.mu.Unlock()
	sc, ok := parseTraceparent(tp)
	named := false
	for _, at := range attempts {
		named = named || (ok && sc.sampled && hex.EncodeToString(sc.trace[:]) == at.TraceID && hex.EncodeToString(sc.span[:]) == at.SpanID)
	}
	if !named {
		t.Fatalf("node traceparent %q does not name an attempt span", tp)
	}
	// SECURITY (CWE-532): nothing secret or private reaches the collector.
	all := col.all()
	for _, secret := range []string{prompt, "mock:", k, adminKey, enroll, signKey} {
		if strings.Contains(all, secret) {
			t.Fatalf("%q reached the trace collector", secret[:min(len(secret), 12)])
		}
	}
	// Resource: service name, version and the gateway id.
	if !strings.Contains(all, `"p2p-ai-gateway"`) || !strings.Contains(all, `"`+e.gw.Cfg.GatewayID+`"`) {
		t.Fatalf("resource attributes missing: %s", all)
	}
}

func TestTracingAccessLogHasTraceID(t *testing.T) {
	col := newCollector(t)
	e, buf := withLog(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL })
	r := e.call("GET", "/v1/status", adminKey, nil)
	eq(t, r.status, 200, r.text)
	l := buf.lineFor(t, r.h.Get("X-Request-Id"))
	flushTraces(e.gw)
	ss := findSpans(col.spans(t), "gateway.request account")
	if len(ss) != 1 || l["trace_id"] != ss[0].TraceID {
		t.Fatalf("access log trace_id %v does not match the span %+v", l["trace_id"], ss)
	}
	eq(t, ss[0].Attrs["p2p.key_id"], "admin-root", "key id")
}

func TestTracingClientTraceparent(t *testing.T) {
	client := "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	// Default: the client's header is ignored (a new trace), and an unsampled flag cannot
	// switch tracing off either.
	e, col := withTracing(t, nil)
	e.call("GET", "/v1/status", adminKey, nil, "traceparent", client)
	e.call("GET", "/v1/status", adminKey, nil, "traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")
	flushTraces(e.gw)
	ss := col.spans(t)
	if len(ss) != 2 {
		t.Fatalf("want 2 spans, got %+v", ss)
	}
	for _, s := range ss {
		if s.TraceID == "4bf92f3577b34da6a3ce929d0e0e4736" || s.ParentSpanID != "" {
			t.Fatalf("client trace context honoured by default: %+v", s)
		}
	}
	// Trusted front end: the request joins the client's trace.
	e2, col2 := withTracing(t, func(c *Config) { c.TracingTrustParent = true })
	e2.call("GET", "/v1/status", adminKey, nil, "traceparent", client)
	e2.call("GET", "/v1/status", adminKey, nil, "traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")
	e2.call("GET", "/v1/status", adminKey, nil, "traceparent", "garbage")
	flushTraces(e2.gw)
	ss = col2.spans(t)
	if len(ss) != 2 {
		t.Fatalf("want the sampled and the garbage request traced, got %+v", ss)
	}
	if ss[0].TraceID != "4bf92f3577b34da6a3ce929d0e0e4736" || ss[0].ParentSpanID != "00f067aa0ba902b7" {
		t.Fatalf("trusted parent not used: %+v", ss[0])
	}
	if ss[1].TraceID == "4bf92f3577b34da6a3ce929d0e0e4736" || ss[1].ParentSpanID != "" {
		t.Fatalf("malformed header used: %+v", ss[1])
	}
}

func TestTracingSampleZeroStillPropagates(t *testing.T) {
	e, col := withTracing(t, func(c *Config) { c.TracingSample = 0 })
	n := e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("x", nil)).status, 200, "chat")
	flushTraces(e.gw)
	if len(col.spans(t)) != 0 {
		t.Fatal("spans exported at sample 0")
	}
	n.mu.Lock()
	tp := n.lastTraceparent
	n.mu.Unlock()
	if sc, ok := parseTraceparent(tp); !ok || sc.sampled {
		t.Fatalf("unsampled context not sent to the node: %q", tp)
	}
}

func TestTracingOffSendsNothing(t *testing.T) {
	e := setup(t, nil)
	n := e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("x", nil)).status, 200, "chat")
	if e.gw.tracer != nil {
		t.Fatal("tracer created while GATEWAY_TRACING is off")
	}
	n.mu.Lock()
	tp := n.lastTraceparent
	n.mu.Unlock()
	if tp != "" {
		t.Fatalf("traceparent sent with tracing off: %q", tp)
	}
}

func TestTracingAttachedNodeSpans(t *testing.T) {
	col := newCollector(t)
	ae := setupAttach(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.mu.Lock()
	f.onRun = func(Map) []Map {
		return []Map{{"type": "token", "token": "secret-answer-text"},
			{"type": "completed", "tokens": 5, "load_duration": 2e6, "prompt_eval_duration": 1e6, "eval_duration": 3e6}}
	}
	f.mu.Unlock()
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	prompt := "attached-private-prompt-77"
	for _, stream := range []bool{false, true} {
		r := ae.call("POST", "/api/chat", k, chat(prompt, Map{"stream": stream}))
		eq(t, r.status, 200, r.text)
	}
	flushTraces(ae.gw)
	ss := col.spans(t)
	attempts := findSpans(ss, "node.attempt")
	gens := findSpans(ss, "node.generate")
	if len(attempts) != 2 || len(gens) != 2 || len(findSpans(ss, "node.ack_wait")) != 2 {
		t.Fatalf("attached spans missing: %+v", ss)
	}
	byID := map[string]exportedSpan{}
	for _, s := range ss {
		byID[s.SpanID] = s
	}
	for _, g := range gens {
		at := byID[g.ParentSpanID]
		if at.Name != "node.attempt" || at.Attrs["p2p.node.transport"] != "attached" {
			t.Fatalf("node.generate parent: %+v", at)
		}
		eq(t, g.Attrs["gen_ai.usage.output_tokens"], "5", "tokens")
	}
	for _, name := range []string{"backend.eval", "backend.prompt_eval", "backend.load"} {
		bs := findSpans(ss, name)
		if len(bs) != 2 {
			t.Fatalf("%s: %d spans", name, len(bs))
		}
		for _, b := range bs {
			gen := byID[b.ParentSpanID]
			eq(t, gen.Name, "node.generate", name+" parent")
			eq(t, b.Attrs["p2p.timing.source"], "node_reported", "source")
			if b.Start < gen.Start || b.End > gen.End {
				t.Fatalf("%s outside its run: %+v in %+v", name, b, gen)
			}
		}
	}
	// The signed command carries no trace field: nodes need no change (NODE-SPEC unchanged).
	f.mu.Lock()
	for _, run := range f.runs {
		if _, has := run["traceparent"]; has {
			t.Fatal("trace context put into the signed command")
		}
	}
	f.mu.Unlock()
	all := col.all()
	for _, secret := range []string{prompt, "secret-answer-text", k, enroll} {
		if strings.Contains(all, secret) {
			t.Fatalf("%q reached the trace collector", secret[:12])
		}
	}
}

func TestTraceAttachedRunClampsNodeTimings(t *testing.T) {
	col := newCollector(t)
	e := setup(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL })
	tr := e.gw.tracer
	root := &span{t: tr, sc: spanContext{trace: newTraceID(), span: newSpanID(), sampled: true}, name: "node.attempt", start: time.Now()}
	ctx := context.WithValue(context.Background(), spanKey{}, spanCarrier{s: root, sc: root.sc})
	sent := time.Now()
	acked := sent.Add(10 * time.Millisecond)
	done := acked.Add(50 * time.Millisecond)
	// A node claims an hour of loading and sends junk for the others.
	e.gw.traceAttachedRun(ctx, sent, acked, done, Map{"load_duration": 3.6e12, "prompt_eval_duration": -1.0, "eval_duration": "x"})
	root.finishAt(done)
	flushTraces(e.gw)
	ss := col.spans(t)
	loads := findSpans(ss, "backend.load")
	if len(loads) != 1 || len(findSpans(ss, "backend.eval")) != 0 || len(findSpans(ss, "backend.prompt_eval")) != 0 {
		t.Fatalf("bad node timings not dropped: %+v", ss)
	}
	if loads[0].Start < acked.UnixNano() || loads[0].End > done.UnixNano() {
		t.Fatalf("node-reported span outside the measured window: %+v", loads[0])
	}
}

func TestTracerBufferBoundAndFailures(t *testing.T) {
	col := newCollector(t)
	col.status = 503
	e := setup(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL })
	tr := e.gw.tracer
	tr.mu.Lock()
	for len(tr.buf) < maxTraceBuffer {
		tr.buf = append(tr.buf, &span{t: tr, start: time.Now(), end: time.Now()})
	}
	tr.mu.Unlock()
	(&span{t: tr, start: time.Now()}).finish() // buffer full: dropped, never blocks
	_, dropped, _ := tr.stats()
	if dropped != 1 {
		t.Fatalf("dropped = %d, want 1", dropped)
	}
	flushTraces(e.gw) // the collector refuses: the batch is counted, the exporter stops for this tick
	_, dropped, failed := tr.stats()
	if failed != 1 || dropped != 1+traceBatch {
		t.Fatalf("failed %d dropped %d", failed, dropped)
	}
}

func TestTracerFollowsNoRedirect(t *testing.T) {
	other := newCollector(t)
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.srv.URL+"/v1/traces", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redir.Close)
	e := setup(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", redir.URL })
	e.call("GET", "/v1/status", adminKey, nil)
	flushTraces(e.gw)
	if other.all() != "" {
		t.Fatal("exporter followed a redirect")
	}
	if _, _, failed := e.gw.tracer.stats(); failed != 1 {
		t.Fatalf("redirect not counted as a failed export: %d", failed)
	}
}

func TestTracingHeadersSent(t *testing.T) {
	col := newCollector(t)
	e := setup(t, func(c *Config) {
		c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL
		c.TracingHeaders = map[string]string{"Authorization": "Bearer collector-cred-1"}
	})
	e.call("GET", "/v1/status", adminKey, nil)
	flushTraces(e.gw)
	col.mu.Lock()
	defer col.mu.Unlock()
	if len(col.hdrs) != 1 || col.hdrs[0].Get("Authorization") != "Bearer collector-cred-1" ||
		col.hdrs[0].Get("Content-Type") != "application/json" {
		t.Fatalf("export headers: %v", col.hdrs)
	}
}

func TestTracingMetrics(t *testing.T) {
	col := newCollector(t)
	e := setup(t, func(c *Config) {
		c.Tracing, c.TracingEndpoint, c.MetricsToken = "otlp", col.srv.URL, metricsToken
	})
	e.call("GET", "/v1/status", adminKey, nil)
	flushTraces(e.gw)
	txt := e.call("GET", "/metrics", metricsToken, nil).text
	if metricValue(t, txt, "p2p_gateway_trace_spans_exported_total") < 1 {
		t.Fatalf("exported counter: %s", txt)
	}
	metricValue(t, txt, "p2p_gateway_trace_spans_dropped_total")
	metricValue(t, txt, "p2p_gateway_trace_export_failures_total")
}

func TestTracingConfig(t *testing.T) {
	base := map[string]string{"GATEWAY_ADMIN_KEY": adminKey}
	get := func(extra map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return base[k]
		}
	}
	c, err := ConfigFromEnv(get(nil))
	if err != nil || c.Tracing != "off" {
		t.Fatalf("default must be off: %v %q", err, c.Tracing)
	}
	ok := []map[string]string{
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318"},
		{"GATEWAY_TRACING": "OTLP", "GATEWAY_TRACING_ENDPOINT": "http://127.0.0.1:4318/v1/traces", "GATEWAY_TRACING_SAMPLE": "0.1"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://10.1.2.3:4318", "GATEWAY_TRACING_TRUST_PARENT": "true"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "https://otlp.example.com", "GATEWAY_TRACING_HEADERS": "Authorization=Bearer abc,x-tenant=t1"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://localhost:4318"},
	}
	for _, m := range ok {
		if _, err := ConfigFromEnv(get(m)); err != nil {
			t.Fatalf("%v refused: %v", m, err)
		}
	}
	bad := []map[string]string{
		{"GATEWAY_TRACING": "zipkin", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318"},
		{"GATEWAY_TRACING": "otlp"}, // no endpoint
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://collector.example.com:4318"}, // plain http over the internet
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://8.8.8.8:4318"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "ftp://jaeger"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "https://user:pw@otlp.example.com"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "https://otlp.example.com/?x=1"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "jaeger:4318"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318", "GATEWAY_TRACING_SAMPLE": "1.5"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318", "GATEWAY_TRACING_SAMPLE": "NaN"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318", "GATEWAY_TRACING_TRUST_PARENT": "maybe"},
		{"GATEWAY_TRACING": "otlp", "GATEWAY_TRACING_ENDPOINT": "http://jaeger:4318", "GATEWAY_TRACING_SERVICE_NAME": "has space"},
		{"GATEWAY_TRACING_HEADERS": "Authorization"},
		{"GATEWAY_TRACING_HEADERS": "Bad Name=x"},
		{"GATEWAY_TRACING_HEADERS": "Host=evil.example"},
		{"GATEWAY_TRACING_HEADERS": "X-A=line\u0001break"},
	}
	for _, m := range bad {
		_, err := ConfigFromEnv(get(m))
		if err == nil {
			t.Fatalf("%v accepted", m)
		}
		// SECURITY: a refused header value (it may be a credential) is never echoed (CWE-532).
		if v := m["GATEWAY_TRACING_HEADERS"]; v != "" && strings.Contains(err.Error(), "evil.example") {
			t.Fatalf("error echoes the header value: %v", err)
		}
	}
	if u := otlpTracesURL("http://jaeger:4318/"); u != "http://jaeger:4318/v1/traces" {
		t.Fatalf("traces url %q", u)
	}
	if u := otlpTracesURL("https://x.example/v1/traces"); u != "https://x.example/v1/traces" {
		t.Fatalf("traces url %q", u)
	}
}

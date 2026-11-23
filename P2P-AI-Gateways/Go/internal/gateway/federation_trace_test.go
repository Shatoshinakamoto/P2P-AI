package gateway

// federation_trace_test.go -- tests for tracing across a federation hub and its members.
//
// Purpose: a request a hub serves through a member gateway shows up in both gateways' traces:
// the hub's node.attempt (transport federation) and the member's own federation.request root
// span, joined by an OTLP span link (tracing.go startLinked, federation_member.go runInfer).
//
// Security checks (see tracing.go header):
//   - The member never continues the hub's trace: new trace id, no parent, its own sampling
//     decision (CWE-345; a hub cannot force sampling, CWE-400). The hub's ids are a link only.
//   - The hub sends traceparent only to members that announced trace_context, and the member
//     only announces it to a hub that sent trace_v1 (older peers refuse unknown fields).
//   - A malformed traceparent or trace_context value is refused (CWE-20).
//   - No prompt or answer reaches either collector (CWE-532).

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// exportedLinks returns, per span id, the links of every span the collector received.
func exportedLinks(t *testing.T, c *fakeCollector) map[string][]otlpLink {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string][]otlpLink{}
	for _, b := range c.bodies {
		var req otlpTraces
		if err := json.Unmarshal([]byte(b), &req); err != nil {
			t.Fatalf("export is not OTLP JSON: %v", err)
		}
		for _, rs := range req.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for _, s := range ss.Spans {
					out[s.SpanID] = s.Links
				}
			}
		}
	}
	return out
}

func TestFederationTraceLinksHubAndMember(t *testing.T) {
	hubCol, memCol := newCollector(t), newCollector(t)
	he := newHubEnv(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", hubCol.srv.URL })
	mg := he.realMemberWith(t, he.token(t, "traced"), func(c *Config) {
		c.Tracing, c.TracingEndpoint = "otlp", memCol.srv.URL
	})
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("member connect: %v", err)
	}
	mg.m.mu.Lock()
	hubTrace := mg.m.hubTrace
	mg.m.mu.Unlock()
	if !hubTrace {
		t.Fatal("the hub did not announce trace_v1")
	}
	if rec := mg.m.capacity(); rec["trace_context"] != true {
		t.Fatalf("member record does not carry trace_context: %v", rec)
	}
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("member heartbeat: %v", err)
	}
	he.approve(t, mg.m.memberID, "trusted")
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("member heartbeat: %v", err)
	}
	r := mg.drive(t, he.chatAsync(he.userKey(-1), chat("traced federation prompt", nil)))
	if r.status != 200 {
		t.Fatalf("federated chat: %d %s", r.status, r.text)
	}
	mg.m.wg.Wait() // the member's job (and its span) is finished
	flushTraces(he.gw)
	flushTraces(mg.gw)

	hubSpans := hubCol.spans(t)
	var attempt *exportedSpan
	for i, s := range findSpans(hubSpans, "node.attempt") {
		if s.Attrs["p2p.node.transport"] == "federation" {
			attempt = &findSpans(hubSpans, "node.attempt")[i]
		}
	}
	if attempt == nil {
		t.Fatalf("no federation node.attempt in the hub's trace: %+v", hubSpans)
	}
	memSpans := memCol.spans(t)
	roots := findSpans(memSpans, "federation.request")
	if len(roots) != 1 {
		t.Fatalf("member federation.request spans: %d (%+v)", len(roots), memSpans)
	}
	root := roots[0]
	// SECURITY: the member's own trace: new trace id, no parent, server kind (CWE-345).
	if root.TraceID == attempt.TraceID || root.ParentSpanID != "" || root.Kind != spanKindServer {
		t.Fatalf("member continued the hub's trace: root %+v, hub attempt %+v", root, *attempt)
	}
	if root.Attrs["p2p.route"] != "federation" || root.Attrs["p2p.outcome"] != "ok" || root.Status != spanStatusOK ||
		root.Attrs["gen_ai.request.model"] != "m" || root.Attrs["p2p.job_id"] == "" {
		t.Fatalf("member root span attributes: %+v", root)
	}
	links := exportedLinks(t, memCol)[root.SpanID]
	if len(links) != 1 || links[0].TraceID != attempt.TraceID || links[0].SpanID != attempt.SpanID {
		t.Fatalf("member root span does not link the hub attempt: %+v (hub %s/%s)", links, attempt.TraceID, attempt.SpanID)
	}
	// The member's own node attempt is a child of its federation.request span.
	found := false
	for _, s := range findSpans(memSpans, "node.attempt") {
		if s.TraceID == root.TraceID && s.ParentSpanID == root.SpanID {
			found = true
		}
	}
	if !found {
		t.Fatalf("member node.attempt is not under federation.request: %+v", memSpans)
	}
	// SECURITY (CWE-532): neither collector holds the prompt or the answer.
	for _, raw := range []string{hubCol.all(), memCol.all()} {
		if strings.Contains(raw, "traced federation prompt") || strings.Contains(raw, "mock:traced") {
			t.Fatal("prompt or answer in an exported trace")
		}
	}
}

func TestFederationTraceContextOnlyToMembersThatTakeIt(t *testing.T) {
	col := newCollector(t)
	he := newHubEnv(t, func(c *Config) { c.Tracing, c.TracingEndpoint = "otlp", col.srv.URL })
	user := he.userKey(-1)

	// A member whose record carries trace_context gets the hub's own traceparent.
	rm := he.rawMember(t, he.token(t, "raw-trace"))
	if st := rm.join(); st != 200 {
		t.Fatalf("join: %d", st)
	}
	rec := capRec(Map{"trusted": 1}, Map{"trace_context": true})
	if st, _ := rm.beat(rec); st != 200 {
		t.Fatalf("beat: %d", st)
	}
	he.approve(t, rm.id, "trusted")
	ch := he.chatAsync(user, chat("with trace", nil))
	cmd := rm.nextCommand(rec)
	body := cmd["fed_infer"].(Map)
	tp, _ := body["traceparent"].(string)
	sc, ok := parseTraceparent(tp)
	if !ok || !sc.sampled {
		t.Fatalf("traceparent sent to a member that takes it: %q", tp)
	}
	if st := rm.result(okResult(cmd, "fine", 3, 2)); st != 200 {
		t.Fatalf("result: %d", st)
	}
	if r := within(t, ch, func() {}, "federated answer"); r.status != 200 {
		t.Fatalf("answer: %d %s", r.status, r.text)
	}
	flushTraces(he.gw)
	att := findSpans(col.spans(t), "node.attempt")
	if len(att) != 1 || att[0].SpanID != hexID(sc.span[:]) || att[0].TraceID != hexID(sc.trace[:]) {
		t.Fatalf("traceparent is not the hub's node.attempt: %q, %+v", tp, att)
	}

	// SECURITY (CWE-20): trace_context must be the boolean true; anything else refuses the record.
	// parseHubCapacity sees the record as JSON decodes it (numbers are float64), as the hub does.
	asJSON := func(rec Map) Map {
		var m Map
		if err := json.Unmarshal(mustJSON(rec), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, bad := range []any{"yes", 1, false, Map{}} {
		if _, ok := parseHubCapacity(asJSON(capRec(Map{"trusted": 1}, Map{"trace_context": bad}))); ok {
			t.Fatalf("trace_context %v accepted", bad)
		}
	}
	c, ok := parseHubCapacity(asJSON(capRec(Map{"trusted": 1}, Map{"trace_context": true})))
	if !ok || !c.trace {
		t.Fatal("trace_context true refused")
	}
	if c, ok := parseHubCapacity(asJSON(capRec(Map{"trusted": 1}, nil))); !ok || c.trace {
		t.Fatal("a record without trace_context must parse with trace off")
	}
}

func TestFedInferTraceparentChecked(t *testing.T) {
	base := func(tp any) Map {
		return Map{"request_id": "r1", "model": "m", "min_trust": "trusted", "stream": false,
			"messages": []any{Map{"role": "user", "content": "hi"}}, "traceparent": tp}
	}
	good := "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	req, code, _ := parseFedInfer(base(good), 1<<20)
	if code != "" || !req.hubSpan.valid() || hexID(req.hubSpan.span[:]) != "b7ad6b7169203331" {
		t.Fatalf("good traceparent: %q %+v", code, req)
	}
	for _, bad := range []any{"", "01-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
		"00-00000000000000000000000000000000-b7ad6b7169203331-01", "00-0AF7651916CD43DD8448EB211C80319C-b7ad6b7169203331-01",
		good + "\r\nX: y", 42, Map{}} {
		if _, code, _ := parseFedInfer(base(bad), 1<<20); code != "invalid_request" {
			t.Fatalf("traceparent %q: code %q", bad, code)
		}
	}
	// Without the field the request has no link (an older hub).
	b := base(nil)
	delete(b, "traceparent")
	if req, code, _ := parseFedInfer(b, 1<<20); code != "" || req.hubSpan.valid() {
		t.Fatalf("no traceparent: %q %+v", code, req)
	}
}

func TestStartLinkedKeepsOwnSamplingAndTrace(t *testing.T) {
	slowTicks(t)
	link, _ := parseTraceparent("00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
	// SECURITY (CWE-400): a sampled hub context does not make a member that samples nothing record.
	off := &tracer{ratio: 0}
	ctx, sp := off.startLinked(context.Background(), "federation.request", link)
	if sp != nil {
		t.Fatal("ratio 0 recorded a span because the hub's context was sampled")
	}
	if c, ok := spanFrom(ctx); !ok || c.sc.trace == link.trace {
		t.Fatal("unsampled context continued the hub's trace id")
	}
	on := &tracer{ratio: 1}
	_, sp = on.startLinked(context.Background(), "federation.request", link)
	if sp == nil || sp.sc.trace == link.trace || sp.parent != (spanID{}) || sp.link != link {
		t.Fatalf("linked span: %+v", sp)
	}
	// A nil tracer (tracing off) records nothing and is safe.
	var none *tracer
	if _, sp := none.startLinked(context.Background(), "x", link); sp != nil {
		t.Fatal("nil tracer recorded")
	}
}

// hexID is the lower-case hex form tracing.go exports.
func hexID(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&15])
	}
	return string(out)
}

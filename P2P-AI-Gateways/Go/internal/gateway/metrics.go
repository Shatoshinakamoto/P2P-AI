// metrics.go: Prometheus-format operational metrics for the gateway (GET /metrics).
//
// Purpose: lets operators watch request rates, error codes, latency, load and node health
// with any Prometheus-compatible scraper, so problems (overload, auth attacks, a Redis outage,
// nodes dropping off) are visible without reading logs. Written with the standard library
// only, in the Prometheus text exposition format 0.0.4, so no new dependency is needed.
//
// Inputs and trust boundaries:
//   - The scraper is untrusted until it presents GATEWAY_METRICS_TOKEN as a bearer token.
//     Without that setting the endpoint does not exist (404): deny by default.
//   - Request data never becomes a label. Labels come from fixed sets (route classes, status
//     classes) or from the gateway's own error codes, so a client cannot create new time
//     series (unbounded memory, CWE-400) or read other tenants' data from label values.
//
// Security controls:
//   - CWE-306 / NIST AC-3: a dedicated scrape token, compared in constant time (CWE-208).
//     Wrong tokens count as authentication failures and trigger the per-IP lockout (CWE-307).
//   - Least privilege (NIST AC-6): the metrics token cannot call any other endpoint, and the
//     configuration refuses a metrics token equal to the admin key or the enrollment token.
//   - CWE-200 / CWE-359: no key IDs, client IPs, model names, prompts or node endpoints in the
//     output; only counts, durations and gauges.
//   - CWE-400: fixed label sets, plus a cap on distinct error codes.
//
// Dependencies: Go standard library only.
package gateway

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// durationBuckets are the upper bounds (seconds) of the request duration histogram. Chat
// requests can take minutes on CPU nodes, hence the long tail.
var durationBuckets = []float64{0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300}

// maxErrorCodes caps distinct error-code label values. Codes are compile-time constants today;
// the cap keeps a future dynamic code from growing the series set without bound (CWE-400).
const maxErrorCodes = 64

// classifyRoute maps a request path to a fixed route class used as a label value.
func classifyRoute(p string) string {
	switch {
	case p == "/v1/chat/completions" || p == "/api/chat" || p == "/api/generate" || p == "/v1/completions" ||
		p == "/v1/embeddings" || p == "/api/embed" || p == "/api/embeddings":
		return "inference"
	case p == "/v1/models" || strings.HasPrefix(p, "/v1/models/") || p == "/api/tags" || p == "/api/version" ||
		p == "/api/ps" || p == "/api/show":
		return "models"
	case p == "/api/pull":
		return "admin"
	case strings.HasPrefix(p, "/v1/admin/"):
		return "admin"
	case strings.HasPrefix(p, "/v1/nodes/"):
		return "nodes"
	case strings.HasPrefix(p, "/v1/jobs/"):
		return "jobs"
	case p == "/v1/runs":
		return "runs" // sandbox runs (runs.go); Go gateway only
	case p == "/v1/files" || strings.HasPrefix(p, "/v1/files/") || p == "/v1/uploads" || strings.HasPrefix(p, "/v1/uploads/") ||
		p == "/v1/artifacts" || strings.HasPrefix(p, "/v1/artifacts/") || p == "/v1/exports":
		// One class for file routes; ids stay out of labels (bounded cardinality, CWE-400).
		return "files"
	case p == "/v1/projects" || strings.HasPrefix(p, "/v1/projects/") || strings.HasPrefix(p, "/v1/sessions/"):
		// One class for project routes; ids and paths stay out of labels (CWE-400).
		return "projects"
	case p == "/v1/agents/runs" || strings.HasPrefix(p, "/v1/agents/runs/"):
		// One class for agent run routes; run ids stay out of labels (CWE-400).
		return "agents"
	case p == "/v1/usage" || p == "/v1/status":
		return "account"
	case p == "/health":
		return "health"
	case p == "/metrics":
		return "metrics"
	case p == "/admin" || strings.HasPrefix(p, "/admin/"):
		return "ui"
	}
	return "other"
}

// statusClass turns an HTTP status into "2xx".."5xx" (0, meaning nothing was written, counts as 2xx:
// net/http sends 200 in that case).
func statusClass(code int) string {
	if code < 200 || code > 599 {
		return "2xx"
	}
	return fmt.Sprintf("%dxx", code/100)
}

type histogram struct {
	buckets []uint64 // per bucket, not cumulative; cumulated when rendered
	sum     float64
	count   uint64
}

func (h *histogram) observe(v float64) {
	if h.buckets == nil {
		h.buckets = make([]uint64, len(durationBuckets))
	}
	for i, ub := range durationBuckets {
		if v <= ub {
			h.buckets[i]++
			break
		}
	}
	h.sum += v
	h.count++
}

// Metrics holds the gateway's counters. All methods are safe for concurrent use.
type Metrics struct {
	mu           sync.Mutex
	requests     map[[2]string]uint64 // {route class, status class}
	durations    map[string]*histogram
	errors       map[string]uint64 // error code -> count
	authFailures uint64
}

func newMetrics() *Metrics {
	return &Metrics{requests: map[[2]string]uint64{}, durations: map[string]*histogram{}, errors: map[string]uint64{}}
}

// observeRequest records one finished request.
func (m *Metrics) observeRequest(route string, status int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[[2]string{route, statusClass(status)}]++
	h := m.durations[route]
	if h == nil {
		h = &histogram{}
		m.durations[route] = h
	}
	h.observe(d.Seconds())
}

// observeError records an API error code (the gateway's own constants, never request data).
func (m *Metrics) observeError(code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, seen := m.errors[code]; !seen && len(m.errors) >= maxErrorCodes {
		code = "other" // SECURITY: bounded label set (CWE-400)
	}
	m.errors[code]++
}

func (m *Metrics) observeAuthFailure() {
	m.mu.Lock()
	m.authFailures++
	m.mu.Unlock()
}

// statusWriter records the status code a handler sends, for the request metrics. It forwards
// Flush (used by streaming responses) and supports http.ResponseController via Unwrap.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// serveMetrics answers GET /metrics. It exists only when GATEWAY_METRICS_TOKEN is set, and
// only that token is accepted (not API keys, not the admin key).
func (g *Gateway) serveMetrics(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	if g.Cfg.MetricsToken == "" {
		return newErr(404, "not found", "not_found") // SECURITY: disabled unless configured (deny by default)
	}
	// SECURITY: constant-time comparison (CWE-208); failures feed the per-IP lockout (CWE-307).
	if !SafeEqual(bearer(r), g.Cfg.MetricsToken) {
		g.fails.Failure(ip)
		g.metrics.observeAuthFailure()
		return newErr(401, "invalid or missing metrics token", "unauthenticated")
	}
	g.fails.Success(ip)
	var b strings.Builder
	g.writeMetrics(&b)
	h := w.Header()
	h.Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, b.String())
	return nil
}

// writeMetrics renders every metric in a stable order (sorted label values).
func (g *Gateway) writeMetrics(b *strings.Builder) {
	family := func(name, typ, help string) {
		fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
	}

	m := g.metrics
	m.mu.Lock()
	reqKeys := make([][2]string, 0, len(m.requests))
	for k := range m.requests {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i][0] != reqKeys[j][0] {
			return reqKeys[i][0] < reqKeys[j][0]
		}
		return reqKeys[i][1] < reqKeys[j][1]
	})
	family("p2p_gateway_http_requests_total", "counter", "HTTP requests by route class and status class.")
	for _, k := range reqKeys {
		fmt.Fprintf(b, "p2p_gateway_http_requests_total{route=%q,code=%q} %d\n", k[0], k[1], m.requests[k])
	}
	routes := make([]string, 0, len(m.durations))
	for r := range m.durations {
		routes = append(routes, r)
	}
	sort.Strings(routes)
	family("p2p_gateway_http_request_duration_seconds", "histogram", "HTTP request duration by route class, including streamed responses.")
	for _, r := range routes {
		h := m.durations[r]
		var cum uint64
		for i, ub := range durationBuckets {
			cum += h.buckets[i]
			fmt.Fprintf(b, "p2p_gateway_http_request_duration_seconds_bucket{route=%q,le=%q} %d\n", r, formatFloat(ub), cum)
		}
		fmt.Fprintf(b, "p2p_gateway_http_request_duration_seconds_bucket{route=%q,le=\"+Inf\"} %d\n", r, h.count)
		fmt.Fprintf(b, "p2p_gateway_http_request_duration_seconds_sum{route=%q} %s\n", r, formatFloat(h.sum))
		fmt.Fprintf(b, "p2p_gateway_http_request_duration_seconds_count{route=%q} %d\n", r, h.count)
	}
	codes := make([]string, 0, len(m.errors))
	for c := range m.errors {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	family("p2p_gateway_errors_total", "counter", "API errors returned, by error code (for example rate_limit_exceeded, concurrency_limit, shared_state_unavailable).")
	for _, c := range codes {
		fmt.Fprintf(b, "p2p_gateway_errors_total{code=%q} %d\n", c, m.errors[c])
	}
	family("p2p_gateway_auth_failures_total", "counter", "Requests with a missing or wrong API key, admin key or metrics token.")
	fmt.Fprintf(b, "p2p_gateway_auth_failures_total %d\n", m.authFailures)
	m.mu.Unlock()

	g.mu.Lock()
	inflight := g.globalIn
	g.mu.Unlock()
	family("p2p_gateway_inflight_requests", "gauge", "Inference requests running on this replica.")
	fmt.Fprintf(b, "p2p_gateway_inflight_requests %d\n", inflight)

	online, total := 0, 0
	g.Reg.mu.Lock()
	for _, n := range g.Reg.Nodes {
		total++
		if g.Reg.online(n) {
			online++
		}
	}
	g.Reg.mu.Unlock()
	family("p2p_gateway_nodes", "gauge", "Nodes known to this replica, by state.")
	fmt.Fprintf(b, "p2p_gateway_nodes{state=\"online\"} %d\n", online)
	fmt.Fprintf(b, "p2p_gateway_nodes{state=\"offline\"} %d\n", total-online)
	g.writeSchedulerMetrics(b, family)

	shared := 0
	if g.shared != nil {
		shared = 1
	}
	family("p2p_gateway_shared_state_enabled", "gauge", "1 when rate limits, keys and usage are shared through Redis (GATEWAY_REDIS_URL).")
	fmt.Fprintf(b, "p2p_gateway_shared_state_enabled %d\n", shared)
	family("p2p_gateway_build_info", "gauge", "Gateway version.")
	fmt.Fprintf(b, "p2p_gateway_build_info{version=%q} 1\n", Version)
	family("p2p_gateway_start_time_seconds", "gauge", "Start time of this replica, Unix seconds.")
	fmt.Fprintf(b, "p2p_gateway_start_time_seconds %d\n", g.started.Unix())
	family("go_goroutines", "gauge", "Goroutines in this process.")
	fmt.Fprintf(b, "go_goroutines %d\n", runtime.NumGoroutine())
}

// formatFloat prints a float the way Prometheus expects (no exponent for typical values).
func formatFloat(v float64) string {
	if math.IsInf(v, 1) {
		return "+Inf"
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.6f", v), "0"), ".")
}

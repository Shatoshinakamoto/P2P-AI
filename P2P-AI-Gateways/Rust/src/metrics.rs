//! metrics.rs: Prometheus-format operational metrics for the Rust gateway (GET /metrics).
//!
//! Purpose: the same metrics as the Go gateway (P2P-AI-Gateways/Go/internal/gateway/metrics.go and
//! docs/features/gateway-metrics.md), with the same names, labels and buckets, so one dashboard and one set of
//! alerts work for every gateway language. Written with the standard library only, in the Prometheus text
//! exposition format 0.0.4, so no new crate is needed.
//!
//! Inputs and trust boundaries:
//!   - The scraper is untrusted until it presents GATEWAY_METRICS_TOKEN as a bearer token (checked in server.rs).
//!     Without that setting the endpoint answers 404: deny by default.
//!   - Request data never becomes a label. Labels come from fixed sets (route classes, status classes) or from the
//!     gateway's own error codes, so a client cannot create new time series or read other tenants' data from labels.
//!
//! Security controls:
//!   - CWE-400 / CWE-770: fixed label sets, plus a cap of 64 distinct error codes (more are counted as "other") and
//!     of 128 latency series.
//!   - CWE-200 / CWE-359: no key ids, client IPs, model names, prompts or node endpoints in the output.
//!   - CWE-20: latency numbers a node reports (load, prompt evaluation, tokens/s) are untrusted; out-of-range values
//!     are dropped (`node_seconds` and `observe_node_stats` in server.rs, `observe_latency` below).
//!
//! Latency metrics (docs/latency-roadmap.md stage 0): dispatch wait, time to first token, the node's first chunk,
//! and node-reported load, prompt evaluation and generation speed, labelled only by the gateway's own cluster names.
//! Same names, buckets and meaning as the Go gateway.
//!
//! Dependencies: Rust standard library only.

use std::collections::BTreeMap;
use std::fmt::Write as _;
use std::sync::Mutex;

use crate::core::lock;

/// Upper bounds (seconds) of the request duration histogram, identical to the Go gateway.
pub const DURATION_BUCKETS: [f64; 13] = [
    0.005, 0.025, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0, 30.0, 60.0, 120.0, 300.0,
];

/// Cap on distinct error-code label values (CWE-400).
pub const MAX_ERROR_CODES: usize = 64;

/// Upper bounds (tokens per second) of the generation-speed histogram, identical to the Go gateway.
pub const TOKEN_RATE_BUCKETS: [f64; 11] = [
    1.0, 2.0, 5.0, 10.0, 20.0, 50.0, 100.0, 200.0, 500.0, 1000.0, 2000.0,
];

/// Latency metric names (docs/latency-roadmap.md stage 0), the same as the Go gateway.
pub const LAT_DISPATCH: &str = "p2p_gateway_inference_dispatch_seconds";
pub const LAT_FIRST_TOKEN: &str = "p2p_gateway_time_to_first_token_seconds";
pub const LAT_NODE_FIRST_CHUNK: &str = "p2p_gateway_node_first_chunk_seconds";
pub const LAT_NODE_LOAD: &str = "p2p_gateway_node_load_seconds";
pub const LAT_NODE_PROMPT_EVAL: &str = "p2p_gateway_node_prompt_eval_seconds";
pub const LAT_TOKEN_RATE: &str = "p2p_gateway_generation_tokens_per_second";

/// Render order and help text of each latency metric, the same as the Go gateway.
pub const LATENCY_FAMILIES: [(&str, &str); 6] = [
    (LAT_DISPATCH, "Time from accepting an inference request to handing its final stage to a node: slot reservation, planning, tiered draft stages, attachments. The gateway refuses rather than queues."),
    (LAT_FIRST_TOKEN, "Streamed requests: time from accepting the request to writing the first token to the client, by the cluster of the node that answered."),
    (LAT_NODE_FIRST_CHUNK, "Streamed node attempts: time from sending the request to the first chunk read back, by cluster (network, node queue, model load, prompt evaluation)."),
    (LAT_NODE_LOAD, "Model load time reported by the node (Ollama load_duration), by cluster. Node-reported, clamped."),
    (LAT_NODE_PROMPT_EVAL, "Prompt evaluation time reported by the node (Ollama prompt_eval_duration), by cluster. Node-reported, clamped."),
    (LAT_TOKEN_RATE, "Generation speed reported by the node (eval_count / eval_duration), by cluster. Node-reported, clamped."),
];

/// Cap on distinct {metric, cluster} latency series (CWE-400). Cluster names come from GATEWAY_CLUSTERS plus
/// "distributed", so the cap is only a backstop.
pub const MAX_LATENCY_SERIES: usize = 128;

/// Map a request path to a fixed route class used as a label value.
///
/// Returns one of inference, models, admin, nodes, jobs, account, health, metrics, ui, other.
/// SECURITY: the result is a `&'static str` from a fixed set, so a client cannot create label values (CWE-400).
pub fn classify_route(p: &str) -> &'static str {
    match p {
        "/v1/chat/completions"
        | "/api/chat"
        | "/api/generate"
        | "/v1/completions"
        | "/v1/embeddings"
        | "/api/embed"
        | "/api/embeddings" => "inference",
        "/v1/models" | "/api/tags" | "/api/version" | "/api/ps" | "/api/show" => "models",
        "/v1/usage" | "/v1/status" => "account",
        "/health" => "health",
        "/metrics" => "metrics",
        "/admin" => "ui",
        "/api/pull" => "admin",
        _ if p.starts_with("/v1/models/") => "models",
        _ if p.starts_with("/v1/admin/") => "admin",
        _ if p.starts_with("/v1/nodes/") => "nodes",
        _ if p.starts_with("/v1/jobs/") => "jobs",
        _ if p.starts_with("/admin/") => "ui",
        _ => "other",
    }
}

/// Turn an HTTP status into "2xx".."5xx"; anything outside 200..599 counts as 2xx, as in the Go gateway.
pub fn status_class(code: u16) -> &'static str {
    match code {
        300..=399 => "3xx",
        400..=499 => "4xx",
        500..=599 => "5xx",
        _ => "2xx",
    }
}

/// Format a number the way the Go gateway does: up to 6 decimals, no trailing zeros, no exponent.
pub fn format_float(v: f64) -> String {
    if v.is_infinite() && v > 0.0 {
        return "+Inf".into();
    }
    let s = format!("{v:.6}");
    let s = s.trim_end_matches('0').trim_end_matches('.');
    if s.is_empty() {
        "0".into()
    } else {
        s.to_string()
    }
}

#[derive(Default, Clone)]
struct Histogram {
    buckets: [u64; DURATION_BUCKETS.len()], // per bucket, not cumulative; cumulated when rendered
    sum: f64,
    count: u64,
}

/// One latency histogram; its bounds are DURATION_BUCKETS, or TOKEN_RATE_BUCKETS for the speed metric.
struct LatHist {
    bounds: &'static [f64],
    buckets: Vec<u64>, // per bucket, not cumulative; cumulated when rendered
    sum: f64,
    count: u64,
}

#[derive(Default)]
struct Inner {
    requests: BTreeMap<(&'static str, &'static str), u64>, // sorted, so the output order is stable
    durations: BTreeMap<&'static str, Histogram>,
    errors: BTreeMap<String, u64>,
    auth_failures: u64,
    latency: BTreeMap<(&'static str, String), LatHist>, // (latency metric, cluster or "")
}

/// Escape a label value (backslash, quote, newline) for the text format (CWE-74). Cluster names and the version
/// come from the gateway's own configuration, so this is defence in depth.
fn escape_label(v: &str) -> String {
    v.replace('\\', "\\\\")
        .replace('"', "\\\"")
        .replace('\n', "\\n")
}

/// Gauges read from the gateway at scrape time.
pub struct Gauges<'a> {
    pub inflight: usize,
    pub nodes_online: usize,
    pub nodes_total: usize,
    pub shared_state: bool,
    pub version: &'a str,
    pub start_time_unix: i64,
}

/// In-memory counters for one gateway replica. Thread-safe. Counters reset when the process restarts;
/// Prometheus' rate() and increase() handle that.
#[derive(Default)]
pub struct Metrics {
    inner: Mutex<Inner>,
}

impl Metrics {
    /// Record one finished request (route must come from `classify_route`).
    pub fn observe_request(&self, route: &'static str, status: u16, seconds: f64) {
        let mut m = lock(&self.inner);
        *m.requests.entry((route, status_class(status))).or_insert(0) += 1;
        let h = m.durations.entry(route).or_default();
        if let Some(i) = DURATION_BUCKETS.iter().position(|ub| seconds <= *ub) {
            h.buckets[i] += 1;
        }
        h.sum += seconds;
        h.count += 1;
    }

    /// Record an API error code (the gateway's own constants, never request data).
    pub fn observe_error(&self, code: &str) {
        let mut m = lock(&self.inner);
        // SECURITY: bounded label set (CWE-400).
        let code = if !m.errors.contains_key(code) && m.errors.len() >= MAX_ERROR_CODES {
            "other"
        } else {
            code
        };
        *m.errors.entry(code.to_string()).or_insert(0) += 1;
    }

    /// Record one latency sample for `name` (one of the `LAT_*` constants); `cluster` is "" for unlabelled metrics.
    ///
    /// A negative, NaN or infinite value is dropped; node-reported values are range-checked by the caller too.
    /// SECURITY: cluster label values are the gateway's own cluster names, never request data, and the series
    /// count is capped (CWE-400, CWE-770).
    pub fn observe_latency(&self, name: &'static str, cluster: &str, v: f64) {
        if !v.is_finite() || v < 0.0 {
            return;
        }
        let mut m = lock(&self.inner);
        let k = (name, cluster.to_string());
        if !m.latency.contains_key(&k) && m.latency.len() >= MAX_LATENCY_SERIES {
            return; // SECURITY: bounded series set (CWE-400)
        }
        let h = m.latency.entry(k).or_insert_with(|| {
            let bounds: &'static [f64] = if name == LAT_TOKEN_RATE {
                &TOKEN_RATE_BUCKETS
            } else {
                &DURATION_BUCKETS
            };
            LatHist {
                bounds,
                buckets: vec![0; bounds.len()],
                sum: 0.0,
                count: 0,
            }
        });
        if let Some(i) = h.bounds.iter().position(|ub| v <= *ub) {
            h.buckets[i] += 1;
        }
        h.sum += v;
        h.count += 1;
    }

    /// Number of distinct latency series recorded (for tests of the cardinality cap).
    pub fn latency_series_count(&self) -> usize {
        lock(&self.inner).latency.len()
    }

    /// Record a request with a missing or wrong API key, admin key, node token or metrics token.
    pub fn observe_auth_failure(&self) {
        lock(&self.inner).auth_failures += 1;
    }

    /// Number of distinct error codes recorded (for tests of the cardinality cap).
    pub fn error_code_count(&self) -> usize {
        lock(&self.inner).errors.len()
    }

    /// Render every metric in a stable order, Prometheus text format 0.0.4.
    ///
    /// SECURITY: label values are route classes, status classes, error codes or the gateway's own version
    /// string, never request data; the version is escaped anyway (CWE-74).
    pub fn render(&self, g: &Gauges) -> String {
        let mut b = String::new();
        let family = |b: &mut String, name: &str, typ: &str, help: &str| {
            let _ = write!(b, "# HELP {name} {help}\n# TYPE {name} {typ}\n");
        };
        {
            let m = lock(&self.inner);
            family(
                &mut b,
                "p2p_gateway_http_requests_total",
                "counter",
                "HTTP requests by route class and status class.",
            );
            for ((route, code), n) in &m.requests {
                let _ = writeln!(
                    b,
                    "p2p_gateway_http_requests_total{{route=\"{route}\",code=\"{code}\"}} {n}"
                );
            }
            family(
                &mut b,
                "p2p_gateway_http_request_duration_seconds",
                "histogram",
                "HTTP request duration by route class, including streamed responses.",
            );
            for (route, h) in &m.durations {
                let mut cum = 0u64;
                for (i, ub) in DURATION_BUCKETS.iter().enumerate() {
                    cum += h.buckets[i];
                    let _ = writeln!(b, "p2p_gateway_http_request_duration_seconds_bucket{{route=\"{route}\",le=\"{}\"}} {cum}", format_float(*ub));
                }
                let _ = writeln!(b, "p2p_gateway_http_request_duration_seconds_bucket{{route=\"{route}\",le=\"+Inf\"}} {}", h.count);
                let _ = writeln!(
                    b,
                    "p2p_gateway_http_request_duration_seconds_sum{{route=\"{route}\"}} {}",
                    format_float(h.sum)
                );
                let _ = writeln!(
                    b,
                    "p2p_gateway_http_request_duration_seconds_count{{route=\"{route}\"}} {}",
                    h.count
                );
            }
            family(&mut b, "p2p_gateway_errors_total", "counter",
                "API errors returned, by error code (for example rate_limit_exceeded, concurrency_limit, shared_state_unavailable).");
            for (code, n) in &m.errors {
                let _ = writeln!(b, "p2p_gateway_errors_total{{code=\"{code}\"}} {n}");
            }
            family(
                &mut b,
                "p2p_gateway_auth_failures_total",
                "counter",
                "Requests with a missing or wrong API key, admin key or metrics token.",
            );
            let _ = writeln!(b, "p2p_gateway_auth_failures_total {}", m.auth_failures);
            for (name, help) in LATENCY_FAMILIES {
                family(&mut b, name, "histogram", help);
                // BTreeMap order: the clusters of one metric come out sorted, as in the Go gateway.
                for ((_, cluster), h) in m.latency.iter().filter(|((n, _), _)| *n == name) {
                    let (lbl, sel) = if cluster.is_empty() {
                        (String::new(), String::new())
                    } else {
                        let c = escape_label(cluster);
                        (format!("cluster=\"{c}\","), format!("{{cluster=\"{c}\"}}"))
                    };
                    let mut cum = 0u64;
                    for (i, ub) in h.bounds.iter().enumerate() {
                        cum += h.buckets[i];
                        let _ = writeln!(
                            b,
                            "{name}_bucket{{{lbl}le=\"{}\"}} {cum}",
                            format_float(*ub)
                        );
                    }
                    let _ = writeln!(b, "{name}_bucket{{{lbl}le=\"+Inf\"}} {}", h.count);
                    let _ = writeln!(b, "{name}_sum{sel} {}", format_float(h.sum));
                    let _ = writeln!(b, "{name}_count{sel} {}", h.count);
                }
            }
        }
        family(
            &mut b,
            "p2p_gateway_inflight_requests",
            "gauge",
            "Inference requests running on this replica.",
        );
        let _ = writeln!(b, "p2p_gateway_inflight_requests {}", g.inflight);
        family(
            &mut b,
            "p2p_gateway_nodes",
            "gauge",
            "Nodes known to this replica, by state.",
        );
        let _ = writeln!(
            b,
            "p2p_gateway_nodes{{state=\"online\"}} {}",
            g.nodes_online
        );
        let _ = writeln!(
            b,
            "p2p_gateway_nodes{{state=\"offline\"}} {}",
            g.nodes_total.saturating_sub(g.nodes_online)
        );
        family(
            &mut b,
            "p2p_gateway_shared_state_enabled",
            "gauge",
            "1 when rate limits, keys and usage are shared through Redis (GATEWAY_REDIS_URL).",
        );
        let _ = writeln!(
            b,
            "p2p_gateway_shared_state_enabled {}",
            u8::from(g.shared_state)
        );
        family(
            &mut b,
            "p2p_gateway_build_info",
            "gauge",
            "Gateway version.",
        );
        let v = escape_label(g.version);
        let _ = writeln!(b, "p2p_gateway_build_info{{version=\"{v}\"}} 1");
        family(
            &mut b,
            "p2p_gateway_start_time_seconds",
            "gauge",
            "Start time of this replica, Unix seconds.",
        );
        let _ = writeln!(b, "p2p_gateway_start_time_seconds {}", g.start_time_unix);
        b
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn route_classes_are_fixed() {
        let cases = [
            ("/v1/chat/completions", "inference"),
            ("/api/generate", "inference"),
            ("/api/tags", "models"),
            ("/v1/completions", "inference"),
            ("/v1/embeddings", "inference"),
            ("/api/embed", "inference"),
            ("/api/embeddings", "inference"),
            ("/api/ps", "models"),
            ("/api/show", "models"),
            ("/v1/models/llama3.2:1b", "models"),
            ("/api/pull", "admin"),
            ("/v1/admin/keys", "admin"),
            ("/v1/nodes/register", "nodes"),
            ("/v1/jobs/job-1", "jobs"),
            ("/v1/usage", "account"),
            ("/health", "health"),
            ("/metrics", "metrics"),
            ("/admin", "ui"),
            ("/admin/app.js", "ui"),
            ("/../../etc/passwd", "other"),
            ("/x\"} 1\nfake 2", "other"),
        ];
        for (p, want) in cases {
            assert_eq!(classify_route(p), want, "{p}");
        }
    }

    #[test]
    fn status_class_and_float() {
        let got: Vec<_> = [0u16, 200, 404, 429, 503, 700]
            .iter()
            .map(|c| status_class(*c))
            .collect();
        assert_eq!(got, ["2xx", "2xx", "4xx", "4xx", "5xx", "2xx"]);
        let got: Vec<_> = [0.005, 1.0, 2.5, 300.0, 0.0]
            .iter()
            .map(|v| format_float(*v))
            .collect();
        assert_eq!(got, ["0.005", "1", "2.5", "300", "0"]);
    }

    #[test]
    fn error_codes_capped_and_histogram_cumulative() {
        let m = Metrics::default();
        for i in 0..MAX_ERROR_CODES + 50 {
            m.observe_error(&format!("code{i}"));
        }
        assert_eq!(m.error_code_count(), MAX_ERROR_CODES + 1); // 64 codes plus "other"
        for s in [0.001, 0.2, 0.2, 400.0] {
            m.observe_request("inference", 200, s);
        }
        let g = Gauges {
            inflight: 0,
            nodes_online: 0,
            nodes_total: 0,
            shared_state: false,
            version: "1",
            start_time_unix: 0,
        };
        let out = m.render(&g);
        assert!(out.contains("p2p_gateway_errors_total{code=\"other\"} 50\n"));
        assert!(out.contains(
            "p2p_gateway_http_request_duration_seconds_bucket{route=\"inference\",le=\"0.25\"} 3\n"
        ));
        assert!(out.contains(
            "p2p_gateway_http_request_duration_seconds_bucket{route=\"inference\",le=\"300\"} 3\n"
        ));
        assert!(out.contains(
            "p2p_gateway_http_request_duration_seconds_bucket{route=\"inference\",le=\"+Inf\"} 4\n"
        ));
    }

    fn gauges() -> Gauges<'static> {
        Gauges {
            inflight: 0,
            nodes_online: 0,
            nodes_total: 0,
            shared_state: false,
            version: "1",
            start_time_unix: 0,
        }
    }

    #[test]
    fn latency_bounds_buckets_and_series_cap() {
        let m = Metrics::default();
        // SECURITY: negative, NaN and infinite samples are dropped (CWE-20).
        for v in [-0.1, f64::NAN, f64::INFINITY, f64::NEG_INFINITY] {
            m.observe_latency(LAT_DISPATCH, "", v);
        }
        assert_eq!(m.latency_series_count(), 0);
        m.observe_latency(LAT_DISPATCH, "", 0.2);
        m.observe_latency(LAT_TOKEN_RATE, "large", 15.0);
        m.observe_latency(LAT_TOKEN_RATE, "large", 5000.0); // above the last bucket: only +Inf
        m.observe_latency(LAT_FIRST_TOKEN, "a\"b", 1.0);
        let out = m.render(&gauges());
        for want in [
            "p2p_gateway_inference_dispatch_seconds_bucket{le=\"0.25\"} 1\n",
            "p2p_gateway_inference_dispatch_seconds_bucket{le=\"0.1\"} 0\n",
            "p2p_gateway_inference_dispatch_seconds_count 1\n",
            "p2p_gateway_generation_tokens_per_second_bucket{cluster=\"large\",le=\"10\"} 0\n",
            "p2p_gateway_generation_tokens_per_second_bucket{cluster=\"large\",le=\"20\"} 1\n",
            "p2p_gateway_generation_tokens_per_second_bucket{cluster=\"large\",le=\"2000\"} 1\n",
            "p2p_gateway_generation_tokens_per_second_bucket{cluster=\"large\",le=\"+Inf\"} 2\n",
            "p2p_gateway_generation_tokens_per_second_sum{cluster=\"large\"} 5015\n",
            // SECURITY: a quote in a label value is escaped (CWE-74).
            "p2p_gateway_time_to_first_token_seconds_count{cluster=\"a\\\"b\"} 1\n",
        ] {
            assert!(out.contains(want), "missing {want:?} in:\n{out}");
        }
        assert!(!out.contains(
            "p2p_gateway_generation_tokens_per_second_bucket{cluster=\"large\",le=\"300\"}"
        ));
        // SECURITY: at most MAX_LATENCY_SERIES series; new ones are dropped, existing ones still count (CWE-400).
        for i in 0..MAX_LATENCY_SERIES + 20 {
            m.observe_latency(LAT_NODE_LOAD, &format!("c{i}"), 1.0);
        }
        assert_eq!(m.latency_series_count(), MAX_LATENCY_SERIES);
        m.observe_latency(LAT_DISPATCH, "", 0.2);
        assert!(m
            .render(&gauges())
            .contains("p2p_gateway_inference_dispatch_seconds_count 2\n"));
    }
}

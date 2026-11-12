//! server.rs: HTTP server. OpenAI + Ollama compatible agentic API, node enrollment, tiered routing, admin.
//! Trust boundaries: clients (API key), nodes (enrolled contributors), operator (admin key).
//! SECURITY: the gateway never executes tools (CWE-78/94); client credentials are never forwarded to
//! nodes (CWE-200); lower-tier output is treated as untrusted data (prompt-injection containment); every node that
//! sees a request is at or above the request's trust level (docs/public-network.md section 2, NIST AC-4).
//! SECURITY: every inference API checks the key's model allow-list (`may_use`, OWASP API5) and bounds the output
//! length (`options::cap_output`, GATEWAY_MAX_OUTPUT_TOKENS, CWE-770); node HTTP calls never follow redirects
//! (CWE-918). The catalog, completions, embeddings, show, ps and pull routes are in server/api_routes.rs.
//! SECURITY: under GATEWAY_MODEL_CATALOG_FILE (model_catalog.rs) an unlisted model answers 404 and a catalog model
//! reaches only a node that proves its pinned digest (CWE-494, CWE-345).

mod api_routes;

use std::collections::{HashMap, VecDeque};
use std::net::SocketAddr;
use std::sync::atomic::AtomicBool;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use axum::body::{Body, Bytes};
use axum::extract::{ConnectInfo, Request, State};
use axum::http::{HeaderMap, HeaderValue, StatusCode};
use axum::response::Response;
use axum::Router;
use serde_json::{json, Map, Value};
use tokio::sync::{mpsc, watch};

use crate::config::Config;
use crate::core::*;
use crate::metrics::{
    classify_route, Gauges, Metrics, LAT_DISPATCH, LAT_FIRST_TOKEN, LAT_NODE_FIRST_CHUNK,
    LAT_NODE_LOAD, LAT_NODE_PROMPT_EVAL, LAT_TOKEN_RATE,
};
use crate::options::{cap_output, check_options, OPTION_KEYS};

pub const VERSION: &str = "1.0.0";
/// How long a client may take to send a request's headers before the connection is closed (slow-header
/// "slowloris" defence, CWE-400; the Go and TypeScript gateways use the same 10 s).
pub const HEADER_READ_TIMEOUT: Duration = Duration::from_secs(10);
/// How long a TLS handshake may take before the connection is closed (CWE-400).
pub const TLS_HANDSHAKE_TIMEOUT: Duration = Duration::from_secs(10);

/// Applies the connection limits to an axum-server listener's hyper builder.
///
/// SECURITY: hyper only enforces `header_read_timeout` when a timer is set; without one (axum::serve's default) a
/// client that sends headers one byte at a time holds a connection and a task forever (CWE-400, NIST SC-5).
fn limit_connections<Acc>(server: &mut axum_server::Server<SocketAddr, Acc>) {
    server
        .http_builder()
        .http1()
        .timer(hyper_util::rt::TokioTimer::new())
        .header_read_timeout(HEADER_READ_TIMEOUT);
}

const ADMIN_HTML: &str = include_str!("../assets/admin.html");
const ADMIN_JS: &str = include_str!("../assets/admin.js");
const ADMIN_CSS: &str = include_str!("../assets/admin.css");

/// Headers of every admin page asset: strict CSP (no inline script or style), no framing, no caching
/// (CWE-79, CWE-1021), the same as the Go gateway.
fn admin_page_headers() -> Vec<(&'static str, String)> {
    vec![
        ("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'".to_string()),
        ("X-Frame-Options", "DENY".to_string()),
        ("Cross-Origin-Opener-Policy", "same-origin".to_string()),
        ("Cross-Origin-Resource-Policy", "same-origin".to_string()),
        ("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()".to_string()),
        ("Cache-Control", "no-store".to_string()),
    ]
}

#[derive(Debug, Clone)]
pub struct ApiErr {
    pub status: u16,
    pub msg: String,
    pub code: String,
    pub retry: f64,
}

fn err(status: u16, msg: &str, code: &str) -> ApiErr {
    ApiErr {
        status,
        msg: msg.to_string(),
        code: code.to_string(),
        retry: 0.0,
    }
}

fn err_retry(status: u16, msg: &str, code: &str, retry: f64) -> ApiErr {
    ApiErr {
        retry,
        ..err(status, msg, code)
    }
}

/// `trust` is the level the request required. The job record never names the nodes that served it.
#[derive(Default)]
struct Job {
    id: String,
    owner: String,
    model: String,
    trust: Trust,
    state: String,
    stage: String,
    tier: String,
    progress: f64,
    eta_s: f64,
    bytes_raw: usize,
    bytes_sent: usize,
    /// The gateway's id of the request that started the job; sent to nodes as X-Request-Id (access log).
    request_id: String,
    /// Last node tried, its cluster and how many node calls were made. Access log only: never in the job API.
    node: String,
    node_tier: String,
    attempts: u32,
}

type JobRef = Arc<Mutex<Job>>;

fn r3(f: f64) -> f64 {
    (f * 1000.0).round() / 1000.0
}
fn r2(f: f64) -> f64 {
    (f * 100.0).round() / 100.0
}

impl Job {
    fn public(&self) -> Value {
        json!({"id": self.id, "state": self.state, "stage": self.stage, "progress": r3(self.progress),
            "eta_s": r2(self.eta_s), "tier": self.tier, "model": self.model, "trust": self.trust.as_str(),
            "bytes_raw": self.bytes_raw, "bytes_sent": self.bytes_sent})
    }
}

#[derive(Default)]
struct State_ {
    jobs: HashMap<String, JobRef>,
    order: VecDeque<String>,
    key_in: HashMap<String, usize>,
    global_in: usize,
}

/// The gateway server.
pub struct Gateway {
    pub cfg: Config,
    pub keys: KeyStore,
    pub reg: Registry,
    ip_limit: RateLimiter,
    key_limit: RateLimiter,
    fails: AuthFailTracker,
    /// Admin changes and refusals (admin_observe.rs).
    audit: crate::admin_observe::AuditLog,
    admin_nets: Vec<crate::admin_observe::Net>,
    sign_key: Vec<u8>,
    state: Mutex<State_>,
    avg_stage_s: Mutex<f64>,
    client: reqwest::Client,
    started: Instant,
    started_unix: i64,
    stop: watch::Sender<bool>,
    /// Operational counters for GET /metrics (see metrics.rs).
    pub metrics: Metrics,
    /// Access log sink (stdout, or a test buffer): one line per request under GATEWAY_ACCESS_LOG.
    pub access: crate::logging::AccessLog,
    /// Local Ollama model name -> digest that failed a /api/pull digest check (api_routes.rs; "*" = every digest,
    /// when the check could not run). refresh_local keeps such a model out of routing while Ollama still reports
    /// that digest, even if the delete failed (CWE-494).
    rejected_local: Mutex<HashMap<String, String>>,
    /// Set while POST /api/pull runs: one pull at a time (CWE-770).
    pulling: AtomicBool,
}

impl Gateway {
    pub fn new(mut cfg: Config) -> Arc<Gateway> {
        // The operator's model allow-list: loaded by Config::from_lookup, or here for a Config built in code (tests).
        // SECURITY: a configured catalog that cannot be loaded stops the gateway (panic) rather than serving without
        // the allow-list (fail closed, CWE-636); the message names the problem, never file content.
        if cfg.model_catalog.is_none() && !cfg.model_catalog_file.is_empty() {
            match crate::model_catalog::load_model_catalog(&cfg.model_catalog_file) {
                Ok(c) => cfg.model_catalog = c.map(Arc::new),
                Err(e) => panic!("GATEWAY_MODEL_CATALOG_FILE: {e}"),
            }
        }
        if let Some(cat) = &cfg.model_catalog {
            // A catalog entry's vram_gb sizes the model unless GATEWAY_MODEL_VRAM_GB already does (as in Go).
            for (name, gb) in cat.sizes() {
                cfg.model_vram_gb.entry(name).or_insert(gb);
            }
        }
        let clock = mono_clock();
        let client = reqwest::Client::builder()
            .pool_max_idle_per_host(32)
            .pool_idle_timeout(Duration::from_secs(90))
            .connect_timeout(Duration::from_secs(10))
            // SECURITY: never follow a node's or Ollama's redirect (SSRF defence, CWE-918; as the Go gateway)
            .redirect(reqwest::redirect::Policy::none())
            .build()
            .expect("http client");
        let mut reg = Registry::new(
            cfg.clusters.clone(),
            cfg.heartbeat_timeout_sec,
            clock.clone(),
        );
        reg.model_catalog = cfg.model_catalog.clone();
        if !cfg.ollama_url.is_empty() {
            reg.register(Node {
                name: "local-ollama".into(),
                kind: "gpu".into(),
                vram_gb: cfg.local_vram_gb,
                endpoint: cfg.ollama_url.clone(),
                is_static: true,
                // The operator's own GATEWAY_OLLAMA_URL node is the only node that starts at the private level.
                trust: Trust::Private,
                ..Default::default()
            });
        }
        let sign_key = if cfg.signing_key.is_empty() {
            rand_hex(32).into_bytes()
        } else {
            cfg.signing_key.clone().into_bytes()
        };
        let gw = Arc::new(Gateway {
            keys: KeyStore::with_min_trust(
                &cfg.admin_key,
                cfg.default_monthly_tokens,
                &cfg.state_file,
                cfg.default_min_trust,
            ),
            reg,
            ip_limit: RateLimiter::new(cfg.ip_rate_rps, cfg.ip_rate_burst, clock.clone(), 50_000),
            key_limit: RateLimiter::new(
                cfg.key_rate_rps,
                cfg.key_rate_burst,
                clock.clone(),
                50_000,
            ),
            fails: AuthFailTracker::new(cfg.auth_fail_limit, 60.0, 60.0, clock),
            audit: Default::default(),
            admin_nets: crate::admin_observe::parse_admin_allow(&cfg.admin_allow_cidrs).unwrap_or_default(),
            sign_key,
            state: Mutex::new(State_::default()),
            avg_stage_s: Mutex::new(2.0),
            client,
            started: Instant::now(),
            started_unix: unix_now(),
            stop: watch::channel(false).0,
            metrics: Metrics::default(),
            access: Default::default(),
            rejected_local: Mutex::new(HashMap::new()),
            pulling: AtomicBool::new(false),
            cfg,
        });
        crate::admin_observe::load_history(&gw.cfg.admin_history_file, &gw.audit, &gw.keys.hist, gw.cfg.admin_history_days);
        gw
    }

    fn save_admin_history(&self) {
        crate::admin_observe::save_history(&self.cfg.admin_history_file, &self.audit, &self.keys.hist, self.cfg.admin_history_days);
    }

    pub fn router(self: &Arc<Self>) -> Router {
        Router::new().fallback(handle).with_state(self.clone())
    }

    /// Serves until `close()` is called.
    pub async fn serve(self: &Arc<Self>, listener: tokio::net::TcpListener) -> std::io::Result<()> {
        self.cfg
            .validate()
            .map_err(|error| std::io::Error::new(std::io::ErrorKind::InvalidInput, error))?;
        if self.cfg.tls_cert.is_empty()
            && !self.cfg.allow_insecure_http
            && !listener.local_addr()?.ip().is_loopback()
        {
            return Err(std::io::Error::new(
                std::io::ErrorKind::PermissionDenied,
                "refusing public non-loopback HTTP listener without GATEWAY_ALLOW_INSECURE_HTTP",
            ));
        }
        let tls_config = if self.cfg.tls_cert.is_empty() {
            None
        } else {
            Some(
                axum_server::tls_rustls::RustlsConfig::from_pem_file(
                    &self.cfg.tls_cert,
                    &self.cfg.tls_key,
                )
                .await?,
            )
        };
        let g = self.clone();
        tokio::spawn(async move { g.maintain_loop().await });
        let mut rx = self.stop.subscribe();
        let service = self
            .router()
            .into_make_service_with_connect_info::<SocketAddr>();
        // Both plain HTTP and TLS go through axum-server, so both get the header-read timeout (limit_connections).
        let listener = listener.into_std()?;
        let handle = axum_server::Handle::new();
        let shutdown_handle = handle.clone();
        let stopped = async move {
            let _ = rx.wait_for(|v| *v).await;
            shutdown_handle.graceful_shutdown(Some(Duration::from_secs(30)));
        };
        if let Some(config) = tls_config {
            // SECURITY: a stalled TLS handshake is dropped (CWE-400).
            let acceptor = axum_server::tls_rustls::RustlsAcceptor::new(config)
                .handshake_timeout(TLS_HANDSHAKE_TIMEOUT);
            let mut server = axum_server::from_tcp(listener)?
                .acceptor(acceptor)
                .handle(handle);
            limit_connections(&mut server);
            tokio::select! {
                result = server.serve(service) => result,
                _ = stopped => Ok(()),
            }
        } else {
            let mut server = axum_server::from_tcp(listener)?.handle(handle);
            limit_connections(&mut server);
            tokio::select! {
                result = server.serve(service) => result,
                _ = stopped => Ok(()),
            }
        }
    }

    pub fn close(&self) {
        let _ = self.stop.send(true);
        self.keys.save();
        self.save_admin_history();
    }

    async fn maintain_loop(self: Arc<Self>) {
        let mut rx = self.stop.subscribe();
        self.refresh_local().await;
        let mut t = tokio::time::interval(Duration::from_secs_f64(self.cfg.rebalance_interval_sec));
        t.tick().await;
        loop {
            tokio::select! {
                _ = async { let _ = rx.changed().await; } => return,
                _ = t.tick() => {
                    self.refresh_local().await;
                    self.reg.rebalance();
                    self.keys.save();
                    self.save_admin_history();
                }
            }
        }
    }

    /// Updates the static local-Ollama node's model list.
    ///
    /// A reachable local Ollama counts as a heartbeat, which also clears its failure count, as in the Go gateway.
    /// SECURITY: the answer is read through a size limit (CWE-400); an error answer is not a heartbeat; a model
    /// that failed a pull's digest check is never routed (CWE-494).
    pub async fn refresh_local(&self) {
        let statics: Vec<Node> = lock(&self.reg.nodes)
            .values()
            .filter(|n| n.is_static)
            .cloned()
            .collect();
        for n in statics {
            let Ok(resp) = self
                .client
                .get(format!("{}/api/tags", n.endpoint))
                .timeout(Duration::from_secs(5))
                .send()
                .await
            else {
                continue;
            };
            if resp.status().as_u16() != 200 {
                continue;
            }
            let Some(d) = read_limited(resp, 4 << 20)
                .await
                .and_then(|b| serde_json::from_slice::<Value>(&b).ok())
            else {
                continue;
            };
            let listed: Vec<(String, String)> = {
                let rej = lock(&self.rejected_local);
                d["models"]
                    .as_array()
                    .map(|l| {
                        l.iter()
                            .filter_map(|m| {
                                let name = m["name"].as_str().filter(|s| !s.is_empty())?;
                                let digest = m["digest"].as_str().unwrap_or("");
                                (!api_routes::is_rejected_local(&rej, name, digest))
                                    .then(|| (name.to_string(), digest.to_string()))
                            })
                            .collect()
                    })
                    .unwrap_or_default()
            };
            // The digests the model catalog compares with its pins (Registry::catalog_reason). Only values shaped like
            // a sha256 digest are kept; anything else counts as "no digest" (CWE-20).
            let digests: HashMap<String, String> = listed
                .iter()
                .filter_map(|(name, digest)| {
                    let d = crate::model_catalog::norm_digest(digest);
                    (d.len() == 64
                        && d.bytes()
                            .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c)))
                    .then(|| (crate::model_catalog::model_key(name).to_string(), d))
                })
                .collect();
            self.reg.set_digests(&n.id, digests);
            self.reg.heartbeat(
                &n.id,
                Some(listed.into_iter().map(|(name, _)| name).collect()),
            );
        }
    }

    /// Admin status document.
    pub fn status(&self) -> Value {
        let nodes: Vec<Value> = {
            let g = lock(&self.reg.nodes);
            let now = (self.reg.clock)();
            g.values()
                .map(|n| {
                    json!({"id": n.id, "name": n.name, "kind": n.kind, "cluster": n.cluster,
                    "trust": n.trust.as_str(), "vram_gb": n.vram_gb,
                    "online": self.reg.online(n), "inflight": n.inflight,
                    "last_seen_s": ((now - n.last_seen) * 10.0).round() / 10.0, "models": n.models})
                })
                .collect()
        };
        let c = &self.cfg;
        json!({
            "gateway": {"version": VERSION, "routing_mode": c.routing_mode, "uptime_s": self.started.elapsed().as_secs(),
                "node_trust": c.node_trust.as_str(), "default_min_trust": c.default_min_trust.as_str()},
            "clusters": self.reg.tiers_status(),
            "distributed": self.reg.distributed_status(),
            "nodes": nodes,
            "limits": {"max_body_bytes": c.max_body_bytes, "max_output_tokens": c.max_output_tokens, "key_rate_rps": c.key_rate_rps, "ip_rate_rps": c.ip_rate_rps,
                "default_monthly_tokens": c.default_monthly_tokens, "max_concurrent_per_key": c.max_concurrent_per_key},
        })
    }

    /// Count a failed authentication: feeds the per-IP lockout (CWE-307) and the auth-failure metric.
    fn auth_failed(&self, ip: &str) {
        self.fails.failure(ip);
        self.metrics.observe_auth_failure();
    }

    /// GET /metrics: Prometheus text format, readable only with GATEWAY_METRICS_TOKEN.
    ///
    /// SECURITY: 404 unless the token is configured (deny by default); constant-time comparison (CWE-208); a
    /// wrong token counts as an authentication failure and feeds the per-IP lockout (CWE-307). API keys and the
    /// admin key are not accepted, so the scrape credential cannot do anything else (NIST AC-6).
    fn serve_metrics(&self, ip: &str, headers: &HeaderMap) -> Result<Response, ApiErr> {
        if self.cfg.metrics_token.is_empty() {
            return Err(err(404, "not found", "not_found"));
        }
        if !safe_equal(&bearer(headers), &self.cfg.metrics_token) {
            self.auth_failed(ip);
            return Err(err(
                401,
                "invalid or missing metrics token",
                "unauthenticated",
            ));
        }
        self.fails.success(ip);
        let (online, total) = {
            let nodes = lock(&self.reg.nodes);
            (
                nodes.values().filter(|n| self.reg.online(n)).count(),
                nodes.len(),
            )
        };
        let inflight = lock(&self.state).global_in;
        let body = self.metrics.render(&Gauges {
            inflight,
            nodes_online: online,
            nodes_total: total,
            shared_state: false,
            version: VERSION,
            start_time_unix: self.started_unix,
        });
        Ok(send(
            200,
            body.into_bytes(),
            "text/plain; version=0.0.4; charset=utf-8",
            &[],
        ))
    }

    fn auth(&self, ip: &str, headers: &HeaderMap, admin: bool) -> Result<ApiKey, ApiErr> {
        match self.keys.authenticate(&bearer(headers)) {
            None => {
                self.auth_failed(ip);
                Err(err(401, "invalid or missing API key", "unauthenticated"))
            }
            Some(k) => {
                self.fails.success(ip);
                // Access log: the key id (not a secret), also when the role check below refuses it (NIST AU-3).
                let _ = REQ_INFO.try_with(|i| lock(i).key_id = k.id.clone());
                if admin && k.role != "admin" {
                    return Err(err(403, "admin key required", "forbidden"));
                }
                Ok(k)
            }
        }
    }

    fn enforce(&self, k: &ApiKey) -> Result<(), ApiErr> {
        if k.role == "admin" {
            return Ok(());
        }
        let (mut rps, mut burst) = (0.0, 0.0);
        if let Some(r) = k.rps {
            if r > 0.0 {
                rps = r;
                burst = (r * 2.0).floor().max(1.0);
            }
        }
        let (ok, ra) = self.key_limit.allow(&k.id, rps, burst);
        if !ok {
            return Err(err_retry(
                429,
                "rate limit exceeded",
                "rate_limit_exceeded",
                ra,
            ));
        }
        if let Some(cap) = k.monthly_cap {
            let (p, c, _) = self.keys.used(&k.id);
            if p + c >= cap {
                return Err(err_retry(
                    429,
                    "monthly token quota exceeded",
                    "quota_exceeded",
                    3600.0,
                ));
            }
        }
        Ok(())
    }
}

// ---------------------------------------------------------------- plumbing

fn send(status: u16, body: Vec<u8>, ctype: &str, extra: &[(&str, String)]) -> Response {
    let mut b = Response::builder()
        .status(StatusCode::from_u16(status).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR))
        .header("Content-Type", ctype)
        .header("X-Content-Type-Options", "nosniff")
        .header("Cache-Control", "no-store")
        .header("Referrer-Policy", "no-referrer");
    for (k, v) in extra {
        if let Ok(hv) = HeaderValue::from_str(v) {
            b = b.header(*k, hv);
        }
    }
    b.body(Body::from(body)).unwrap_or_default()
}

fn send_json(status: u16, v: &Value, extra: &[(&str, String)]) -> Response {
    send(
        status,
        serde_json::to_vec(v).unwrap_or_default(),
        "application/json",
        extra,
    )
}

fn send_err(path: &str, e: &ApiErr) -> Response {
    let body = if path.starts_with("/api/") {
        json!({"error": e.msg})
    } else {
        json!({"error": {"message": e.msg, "type": e.code, "code": e.code}})
    };
    let mut extra = vec![];
    if e.retry > 0.0 {
        extra.push(("Retry-After", (e.retry.ceil().max(1.0) as i64).to_string()));
    }
    send_json(e.status, &body, &extra)
}

fn bearer(h: &HeaderMap) -> String {
    let a = h
        .get("authorization")
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    if a.len() >= 7 && a.is_char_boundary(7) && a[..7].eq_ignore_ascii_case("bearer ") {
        return a[7..].trim().to_string();
    }
    h.get("x-api-key")
        .and_then(|v| v.to_str().ok())
        .unwrap_or("")
        .trim()
        .to_string()
}

fn valid_id(s: &str) -> bool {
    !s.is_empty()
        && s.chars()
            .all(|c| c.is_ascii_alphanumeric() || c == '_' || c == '-')
}

async fn read_body(g: &Gateway, body: Body) -> Result<Value, ApiErr> {
    let b = axum::body::to_bytes(body, g.cfg.max_body_bytes) // streaming cap (CWE-770)
        .await
        .map_err(|e| {
            let mut s = e.to_string();
            let mut src = std::error::Error::source(&e);
            while let Some(x) = src {
                s.push_str(&x.to_string());
                src = x.source();
            }
            if s.contains("length limit") {
                err(413, "request too large", "too_large")
            } else {
                err(400, "unreadable body", "invalid_request")
            }
        })?;
    match serde_json::from_slice::<Value>(&b) {
        Ok(v) if v.is_object() => Ok(v),
        _ => Err(err(400, "invalid JSON object body", "invalid_request")),
    }
}

/// Records the request metric when it is dropped: when the response body has produced its last chunk (before
/// the final chunk terminator is written, so a client never sees the response end before it is counted), or
/// when the client goes away early. Either way exactly once, and the duration covers the whole response.
struct RequestObservation {
    g: Arc<Gateway>,
    route: &'static str,
    status: u16,
    started: Instant,
    /// Set when GATEWAY_ACCESS_LOG is on: what the access line needs besides route, status and duration.
    access: Option<AccessCtx>,
}

/// Request metadata kept until the response body ends, for the access log line.
/// SECURITY: holds no body, credential or query string (CWE-532); `path` is cut to 128 bytes (CWE-400).
struct AccessCtx {
    method: String,
    path: String,
    client_ip: String,
    client_request_id: String,
    info: Arc<Mutex<ReqInfo>>,
}

/// What handlers learn about the request while it runs. Lives in the task-local `REQ_INFO` set by `handle`.
#[derive(Default)]
struct ReqInfo {
    request_id: String,
    key_id: String,
    error_code: String,
    job: Option<JobRef>,
}

tokio::task_local! {
    /// The current request's `ReqInfo`. Handlers run in the request's task, so `try_with` reaches it without
    /// passing it through every function; outside a request (tests of single functions) it is simply absent.
    static REQ_INFO: Arc<Mutex<ReqInfo>>;
}

impl Drop for RequestObservation {
    fn drop(&mut self) {
        let elapsed = self.started.elapsed();
        self.g
            .metrics
            .observe_request(self.route, self.status, elapsed.as_secs_f64());
        // SECURITY: one audit line per request when it ends, streams and disconnects included (NIST AU-2, AU-3,
        // AU-12). Only ids, the route and the outcome are written; never bodies, keys or query strings (CWE-532).
        if let Some(a) = self.access.take() {
            let info = lock(&a.info);
            let mut f = crate::logging::AccessFields {
                request_id: info.request_id.clone(),
                client_request_id: a.client_request_id,
                method: a.method,
                route: self.route.to_string(),
                path: a.path,
                status: self.status,
                duration_ms: elapsed.as_millis() as u64,
                client_ip: a.client_ip,
                key_id: info.key_id.clone(),
                error_code: info.error_code.clone(),
                ..Default::default()
            };
            if let Some(j) = &info.job {
                let j = lock(j);
                f.job_id = j.id.clone();
                f.model = j.model.clone();
                f.node = j.node.clone();
                f.tier = j.node_tier.clone();
                f.node_attempts = j.attempts;
            }
            self.g.access.write(self.g.cfg.log_format == "json", &f);
        }
    }
}

/// Wrap a response body so its request is counted when the body is finished (see `RequestObservation`).
/// A body whose full length is already known (every JSON and HTML response) is complete here, so it is counted
/// at once and keeps its Content-Length; only streamed bodies are wrapped.
fn observed(
    g: &Arc<Gateway>,
    route: &'static str,
    started: Instant,
    access: Option<AccessCtx>,
    resp: Response,
) -> Response {
    use axum::body::HttpBody;
    use futures_util::StreamExt;
    let (parts, body) = resp.into_parts();
    let obs = RequestObservation {
        g: g.clone(),
        route,
        status: parts.status.as_u16(),
        started,
        access,
    };
    if body.size_hint().exact().is_some() {
        drop(obs); // records now
        return Response::from_parts(parts, body);
    }
    // The second stream yields nothing: polling it (after the body's last chunk) drops the observation. If the
    // client disconnects first, the observation is dropped together with the unpolled stream.
    let finish = futures_util::stream::unfold(Some(obs), |obs| async move {
        drop(obs);
        None::<(Result<Bytes, axum::Error>, Option<RequestObservation>)>
    });
    Response::from_parts(
        parts,
        Body::from_stream(body.into_data_stream().chain(finish)),
    )
}

/// Turn an API error into a response and count its code (the gateway's own constant, never request data).
fn error_response(g: &Gateway, path: &str, e: &ApiErr) -> Response {
    g.metrics.observe_error(&e.code);
    let _ = REQ_INFO.try_with(|i| lock(i).error_code = e.code.clone()); // access log field, a gateway constant
    send_err(path, e)
}

/// When the gateway accepted a request, carried in the request's extensions for the latency metrics (time to
/// first token, dispatch wait). Set only by `handle`, never from client data.
#[derive(Clone, Copy)]
struct Arrival(Instant);

async fn handle(State(g): State<Arc<Gateway>>, mut req: Request) -> Response {
    let started = Instant::now();
    req.extensions_mut().insert(Arrival(started));
    let route_class = classify_route(req.uri().path()); // SECURITY: fixed label, never the raw path (CWE-400)
    // SECURITY: the request id is the gateway's own (CSPRNG). A client's X-Request-Id is only logged, and only when
    // it passes the allow-list in logging::client_request_id (CWE-117); it never replaces ours (NIST AU-3).
    let rid = crate::logging::new_request_id();
    let info = Arc::new(Mutex::new(ReqInfo {
        request_id: rid.clone(),
        ..Default::default()
    }));
    let access = g.cfg.access_log.then(|| AccessCtx {
        method: req.method().as_str().to_string(),
        path: crate::logging::log_path(req.uri().path()).to_string(), // path only: no query string (CWE-532)
        client_ip: req
            .extensions()
            .get::<ConnectInfo<SocketAddr>>()
            .map(|c| c.0.ip().to_string())
            .unwrap_or_else(|| "unknown".into()),
        client_request_id: crate::logging::client_request_id(
            req.headers().get("x-request-id").and_then(|v| v.to_str().ok()),
        ),
        info: info.clone(),
    });
    let mut resp = REQ_INFO.scope(info, handle_inner(&g, req)).await;
    // Every response carries the id, refusals included, so a client can quote it to the operator.
    if let Ok(v) = HeaderValue::from_str(&rid) {
        resp.headers_mut().insert("x-request-id", v);
    }
    observed(&g, route_class, started, access, resp)
}

async fn handle_inner(g: &Arc<Gateway>, req: Request) -> Response {
    let ip = req
        .extensions()
        .get::<ConnectInfo<SocketAddr>>()
        .map(|c| c.0.ip().to_string())
        .unwrap_or_else(|| "unknown".into());
    let path = req.uri().path().to_string();
    let l = g.fails.locked_for(&ip);
    if l > 0.0 {
        return error_response(
            g,
            &path,
            &err_retry(
                429,
                "too many failed authentication attempts",
                "locked_out",
                l,
            ),
        );
    }
    // SECURITY: with GATEWAY_ADMIN_ALLOW_CIDRS set, other addresses are refused before the key is checked (NIST AC-3(7),
    // CWE-284); the address is the TCP peer, so a forwarded header cannot fake it.
    if !g.admin_nets.is_empty()
        && crate::admin_observe::is_admin_path(&path)
        && !crate::admin_observe::admin_source_allowed(&g.admin_nets, &ip)
    {
        g.auth_failed(&ip);
        let resp = error_response(g, &path, &err(403, "admin access is not allowed from this address", "forbidden"));
        g.audit.record(req.method().as_str(), &path, &ip, "", 403);
        return resp;
    }
    let (ok, ra) = g.ip_limit.allow(&ip, 0.0, 0.0); // pre-auth flood protection (NIST SC-5)
    if !ok {
        return error_response(
            g,
            &path,
            &err_retry(429, "rate limit exceeded", "rate_limit_exceeded", ra),
        );
    }
    let method = req.method().as_str().to_string();
    let headers = req.headers().clone();
    let resp = match route(g, req, &ip).await {
        Ok(r) => r,
        Err(e) => error_response(g, &path, &e),
    };
    // Audit trail of admin changes and refusals (admin_observe.rs): the key id, never the key (CWE-532).
    if crate::admin_observe::is_admin_path(&path) {
        let key_id = g.keys.authenticate(&bearer(&headers)).map(|k| k.id).unwrap_or_default();
        g.audit.record(&method, &path, &ip, &key_id, resp.status().as_u16());
    }
    resp
}

fn str_list(v: &Value, max: usize) -> Option<Vec<String>> {
    let l = v.as_array()?;
    if l.len() > max {
        return None;
    }
    l.iter()
        .map(|x| x.as_str().filter(|s| s.len() < 200).map(String::from))
        .collect()
}

fn num(b: &Value, k: &str, d: f64) -> (f64, bool) {
    match b.get(k) {
        None | Some(Value::Null) => (d, true),
        Some(v) => match v.as_f64() {
            Some(f) if f.is_finite() => (f, true),
            _ => (d, false),
        },
    }
}

async fn route(g: &Arc<Gateway>, req: Request, ip: &str) -> Result<Response, ApiErr> {
    let method = req.method().as_str().to_string();
    let path = req.uri().path().to_string();
    let query = req.uri().query().unwrap_or("").to_string();
    let headers = req.headers().clone();
    let arrived = req
        .extensions()
        .get::<Arrival>()
        .map_or_else(Instant::now, |a| a.0);
    let body = req.into_body();
    let (m, p) = (method.as_str(), path.as_str());
    let ok = |v: Value| Ok(send_json(200, &v, &[]));

    match (m, p) {
        ("GET", "/health") => {
            let n = lock(&g.reg.nodes)
                .values()
                .filter(|x| g.reg.online(x))
                .count();
            return ok(json!({"status": "ok", "nodes_online": n}));
        }
        ("GET", "/metrics") => return g.serve_metrics(ip, &headers),
        ("GET", "/admin") => {
            return Ok(send(200, ADMIN_HTML.as_bytes().to_vec(), "text/html; charset=utf-8", &admin_page_headers()));
        }
        ("GET", "/admin/app.js") => {
            return Ok(send(200, ADMIN_JS.as_bytes().to_vec(), "text/javascript; charset=utf-8", &admin_page_headers()));
        }
        ("GET", "/admin/app.css") => {
            return Ok(send(200, ADMIN_CSS.as_bytes().to_vec(), "text/css; charset=utf-8", &admin_page_headers()));
        }
        ("POST", "/v1/nodes/register") => return node_register(g, &headers, body, ip).await,
        ("POST", "/v1/nodes/heartbeat") => {
            let Some(n) = g.reg.by_token(&bearer(&headers)) else {
                g.auth_failed(ip);
                return Err(err(401, "invalid node token", "unauthenticated"));
            };
            let b = read_body(g, body).await?;
            let mut models = None;
            if let Some(v) = b.get("models") {
                models = Some(
                    str_list(v, 256)
                        .ok_or_else(|| err(400, "invalid models", "invalid_request"))?,
                );
            }
            g.reg.heartbeat(&n.id, models);
            return ok(
                json!({"ok": true, "cluster": g.reg.get(&n.id).map(|x| x.cluster).unwrap_or_default()}),
            );
        }
        ("GET", "/v1/status") => {
            g.auth(ip, &headers, true)?;
            return ok(g.status());
        }
        ("POST", "/v1/admin/rebalance") => {
            g.auth(ip, &headers, true)?;
            return ok(json!({"moved": g.reg.rebalance()}));
        }
        ("GET", "/v1/admin/models/catalog") => {
            // The operator's model allow-list (admin only, NIST AC-6), the same shape as the Go gateway's route.
            // auto_provision is always false and provisioning always empty: this gateway has no attached nodes.
            g.auth(ip, &headers, true)?;
            let cat = g.reg.model_catalog.as_deref();
            return ok(json!({"enabled": cat.is_some(), "auto_provision": false,
                "allowed_sources": cat.map(|c| c.sources.clone()).unwrap_or_default(),
                "models": cat.map(|c| c.public()).unwrap_or_default(), "provisioning": []}));
        }
        ("POST", "/v1/admin/keys") => {
            g.auth(ip, &headers, true)?;
            let b = read_body(g, body).await?;
            let bad = || err(400, "invalid cap or rps", "invalid_request");
            let mut cap = None;
            let mut rps = None;
            if let Some(v) = b.get("monthly_token_cap").filter(|v| !v.is_null()) {
                let f = v.as_f64().ok_or_else(bad)?;
                if f < 0.0 || f != f.trunc() {
                    return Err(bad());
                }
                cap = Some(f as i64);
            }
            if let Some(v) = b.get("rps").filter(|v| !v.is_null()) {
                let f = v.as_f64().ok_or_else(bad)?;
                if f < 0.0 {
                    return Err(bad());
                }
                rps = Some(f);
            }
            // SECURITY: allow-listed level (CWE-20); absent or null takes GATEWAY_DEFAULT_MIN_TRUST.
            let min_trust = match b.get("min_trust").filter(|v| !v.is_null()) {
                None => None,
                Some(v) => Some(v.as_str().and_then(Trust::parse).ok_or_else(|| {
                    err(
                        400,
                        "min_trust must be private, trusted or public",
                        "invalid_request",
                    )
                })?),
            };
            let name = b.get("name").and_then(|v| v.as_str()).unwrap_or("");
            let role = b.get("role").and_then(|v| v.as_str()).unwrap_or("");
            // SECURITY: optional per-key model allow-list, validated in KeyStore::create (CWE-20, OWASP API5)
            let (key, secret) = g
                .keys
                .create_with_trust(name, role, cap, rps, b.get("models"), min_trust)
                .map_err(|e| err(400, &e, "invalid_request"))?;
            let mut out = KeyStore::public(&key);
            out["key"] = json!(secret);
            return Ok(send_json(201, &out, &[]));
        }
        ("GET", "/v1/admin/keys") => {
            g.auth(ip, &headers, true)?;
            return ok(json!({"keys": g.keys.list()}));
        }
        ("GET", "/v1/admin/audit") => {
            g.auth(ip, &headers, true)?;
            return ok(g.audit.view(300));
        }
        ("GET", "/v1/admin/usage/history") => {
            g.auth(ip, &headers, true)?;
            let mut hours = crate::admin_observe::USAGE_HOURS;
            if let Some(raw) = query.split('&').find_map(|kv| kv.strip_prefix("hours=")) {
                match raw.parse::<i64>() {
                    Ok(h) if raw.len() <= 3 && (1..=crate::admin_observe::USAGE_HOURS).contains(&h) => hours = h,
                    _ => return Err(err(400, "hours must be 1..168", "invalid_request")),
                }
            }
            return ok(g.keys.hist.view(hours));
        }
        ("GET", "/v1/admin/usage") => {
            g.auth(ip, &headers, true)?;
            let rep: Vec<Value> = g.keys.ids().iter().map(|id| g.keys.report(id)).collect();
            return ok(json!({"usage": rep}));
        }
        ("GET", "/v1/usage") => {
            let k = g.auth(ip, &headers, false)?;
            return ok(g.keys.report(&k.id));
        }
        // Model catalog, show, completions, embeddings and pull (server/api_routes.rs).
        ("GET", "/v1/models") => return api_routes::list_openai(g, ip, &headers, &query),
        ("GET", "/api/tags") => return api_routes::list_tags(g, ip, &headers),
        ("GET", "/api/ps") => return api_routes::list_ps(g, ip, &headers),
        ("POST", "/api/show") => return api_routes::show(g, ip, &headers, body).await,
        ("POST", "/v1/embeddings" | "/api/embed" | "/api/embeddings") => {
            return api_routes::embeddings(g, ip, &headers, p, body).await
        }
        ("POST", "/api/pull") => return api_routes::pull(g, ip, &headers, body).await,
        ("POST", "/v1/completions") => {
            let k = g.auth(ip, &headers, false)?;
            g.enforce(&k)?;
            let b = read_body(g, body).await?;
            return infer(g, &headers, k, api_routes::parse_completion(&b)?, arrived).await;
        }
        ("GET", "/api/version") => {
            g.auth(ip, &headers, false)?;
            return ok(json!({"version": format!("0.5.0-p2p-gateway-{VERSION}")}));
        }
        ("POST", "/v1/chat/completions" | "/api/chat" | "/api/generate") => {
            let k = g.auth(ip, &headers, false)?;
            g.enforce(&k)?;
            let b = read_body(g, body).await?;
            let c = if p == "/v1/chat/completions" {
                parse_openai(&b)?
            } else {
                parse_ollama(&b, p == "/api/generate")?
            };
            refuse_requirements(&b)?;
            return infer(g, &headers, k, c, arrived).await;
        }
        _ => {}
    }
    if m == "POST" {
        if let Some(id) = p
            .strip_prefix("/v1/admin/nodes/")
            .and_then(|s| s.strip_suffix("/trust"))
            .filter(|s| valid_id(s) && s.len() <= 64)
        {
            return set_node_trust(g, &headers, body, ip, id).await;
        }
    }
    if m == "DELETE" {
        if let Some(id) = p.strip_prefix("/v1/nodes/").filter(|s| valid_id(s)) {
            let tok = bearer(&headers);
            let k = g.keys.authenticate(&tok);
            let n = g.reg.get(id);
            let by_tok = g.reg.by_token(&tok);
            let admin = k.is_some_and(|k| k.role == "admin");
            if !admin && !(n.is_some() && by_tok.map(|x| x.id) == n.map(|x| x.id)) {
                g.auth_failed(ip);
                return Err(err(401, "not authorised", "unauthenticated"));
            }
            g.reg.remove(id);
            return ok(json!({"deleted": true}));
        }
        if let Some(id) = p.strip_prefix("/v1/admin/keys/").filter(|s| valid_id(s)) {
            g.auth(ip, &headers, true)?;
            if !g.keys.delete(id) {
                return Err(err(404, "key not found", "not_found"));
            }
            return ok(json!({"deleted": true}));
        }
    }
    if m == "GET" {
        if let Some(id) = p.strip_prefix("/v1/models/") {
            return api_routes::get_openai(g, ip, &headers, id);
        }
        if let Some(id) = p.strip_prefix("/v1/jobs/").filter(|s| valid_id(s)) {
            let k = g.auth(ip, &headers, false)?;
            let j = lock(&g.state).jobs.get(id).cloned();
            if let Some(j) = j {
                let j = lock(&j);
                if k.role == "admin" || j.owner == k.id {
                    return ok(j.public());
                }
            }
            return Err(err(404, "job not found", "not_found"));
        }
    }
    Err(err(404, "not found", "not_found"))
}

/// POST /v1/admin/nodes/{id}/trust {trust}: an admin sets one node's level (raise a known contributor, or lower a
/// node). Caller must hold the admin key. Security: the only way to raise a level (docs/public-network.md 2.2);
/// allow-listed value (CWE-20); applies to the next routing decision; a re-registration resets the level.
async fn set_node_trust(
    g: &Arc<Gateway>,
    headers: &HeaderMap,
    body: Body,
    ip: &str,
    id: &str,
) -> Result<Response, ApiErr> {
    g.auth(ip, headers, true)?;
    let b = read_body(g, body).await?;
    let t = b
        .get("trust")
        .and_then(|v| v.as_str())
        .and_then(Trust::parse)
        .ok_or_else(|| {
            err(
                400,
                "trust must be private, trusted or public",
                "invalid_request",
            )
        })?;
    let (name, prev) = g
        .reg
        .set_trust(id, t)
        .ok_or_else(|| err(404, "node not found", "not_found"))?;
    // SECURITY: privilege change audit record (NIST AU-2, AU-3); id and name are gateway-validated, no request text.
    crate::logging::event(
        "INFO",
        &format!(
            "node trust changed: node_id={id} name={name:?} from={} to={}",
            prev.as_str(),
            t.as_str()
        ),
    );
    Ok(send_json(
        200,
        &json!({"id": id, "name": name, "trust": t.as_str()}),
        &[],
    ))
}

async fn node_register(
    g: &Arc<Gateway>,
    headers: &HeaderMap,
    body: Body,
    ip: &str,
) -> Result<Response, ApiErr> {
    if g.cfg.enroll_token.is_empty() || !safe_equal(&bearer(headers), &g.cfg.enroll_token) {
        g.auth_failed(ip);
        return Err(err(401, "invalid enrollment token", "unauthenticated"));
    }
    let b = read_body(g, body).await?;
    let name = b.get("name").and_then(|v| v.as_str()).unwrap_or("");
    let kind = match b.get("kind") {
        None => "gpu",
        Some(v) => v.as_str().unwrap_or(""),
    };
    if !valid_name(name) || !matches!(kind, "gpu" | "cpu" | "distributed") {
        return Err(err(400, "invalid name or kind", "invalid_request"));
    }
    let (vram, o1) = num(&b, "vram_gb", 0.0);
    let (ram, o2) = num(&b, "ram_gb", 0.0);
    let (cores, o3) = num(&b, "cpu_cores", 0.0);
    if !o1
        || !o2
        || !o3
        || !(0.0..=4096.0).contains(&vram)
        || !(0.0..=65536.0).contains(&ram)
        || !(0.0..=4096.0).contains(&cores)
    {
        return Err(err(400, "hardware values out of range", "invalid_request"));
    }
    let mut models = vec![];
    if let Some(v) = b.get("models").filter(|v| !v.is_null()) {
        models = str_list(v, 256).ok_or_else(|| err(400, "invalid models", "invalid_request"))?;
    }
    let ep = b.get("endpoint").and_then(|v| v.as_str()).unwrap_or("");
    if ep.is_empty() {
        return Err(err(400, "endpoint required", "invalid_request"));
    }
    if let Some(msg) = check_endpoint(ep, g.cfg.allow_private_nodes) {
        return Err(err(400, msg, "invalid_request"));
    }
    let node = Node {
        name: name.to_string(),
        kind: kind.to_string(),
        vram_gb: vram,
        ram_gb: ram,
        cpu_cores: cores as i64,
        endpoint: ep.trim_end_matches('/').to_string(),
        models,
        accepts_gzip: b
            .get("accepts_gzip")
            .and_then(|v| v.as_bool())
            .unwrap_or(false),
        // SECURITY: the level comes from GATEWAY_NODE_TRUST; any trust value in the body is ignored (CWE-807).
        trust: g.cfg.node_trust,
        ..Default::default()
    };
    let (n, token) = g.reg.register(node);
    Ok(send_json(
        201,
        &json!({"node_id": n.id, "node_token": token, "cluster": n.cluster,
        "heartbeat_interval_sec": (g.cfg.heartbeat_timeout_sec / 3.0).floor().max(1.0) as i64}),
        &[],
    ))
}

// ---------------------------------------------------------------- canonical requests

#[derive(Clone, Copy, PartialEq)]
enum Api {
    OpenAi,
    Ollama,
    Generate,
    /// Legacy OpenAI text completion (POST /v1/completions): server-sent events like OpenAi, text_completion objects.
    Completions,
}

impl Api {
    /// Whether a stream is OpenAI server-sent events (chat or legacy completions) rather than Ollama NDJSON.
    fn sse(self) -> bool {
        matches!(self, Api::OpenAi | Api::Completions)
    }
}

struct Canon {
    model: String,
    messages: Vec<Value>,
    tools: Vec<Value>,
    stream: bool,
    options: Value,
    api: Api,
    include_usage: bool,
}

fn arr(v: Option<&Value>) -> Vec<Value> {
    v.and_then(|x| x.as_array())
        .map(|l| l.iter().filter(|x| x.is_object()).cloned().collect())
        .unwrap_or_default()
}

fn text_of(c: Option<&Value>) -> Result<String, ApiErr> {
    match c {
        None | Some(Value::Null) => Ok(String::new()),
        Some(Value::String(s)) => Ok(s.clone()),
        Some(Value::Array(l)) => Ok(l
            .iter()
            .filter(|p| p.get("type").and_then(|t| t.as_str()) == Some("text"))
            .map(|p| p.get("text").and_then(|t| t.as_str()).unwrap_or(""))
            .collect()),
        _ => Err(err(
            400,
            "message content must be a string",
            "invalid_request",
        )),
    }
}

fn parse_args(v: Option<&Value>) -> Result<Value, ApiErr> {
    match v {
        None | Some(Value::Null) => Ok(json!({})),
        Some(Value::String(s)) => {
            if s.trim().is_empty() {
                return Ok(json!({}));
            }
            serde_json::from_str(s)
                .map_err(|_| err(400, "tool call arguments must be JSON", "invalid_request"))
        }
        Some(o) => Ok(o.clone()),
    }
}

fn model_of(b: &Value) -> Result<String, ApiErr> {
    match b.get("model").and_then(|m| m.as_str()) {
        Some(m) if !m.is_empty() && m.len() <= 200 => Ok(m.to_string()),
        _ => Err(err(400, "model is required", "invalid_request")),
    }
}

/// Refuse a chat request that asks for peer capabilities ("requirements") with 503 no_capacity.
///
/// This gateway keeps no peer capability records (only the Go gateway does, for nodes on its attachment port), so no
/// peer can be shown to meet any requirements; the Go gateway answers the same 503 when none does
/// (docs/features/peer-capabilities.md). A missing or null "requirements" is a plain request.
///
/// Security: deny by default (NIST AC-3, CWE-636). The request used to be routed to any peer, so a client that asked
/// for a toolchain or OS could be answered by a peer without it and not know it.
fn refuse_requirements(b: &Value) -> Result<(), ApiErr> {
    match b.get("requirements") {
        None | Some(Value::Null) => Ok(()),
        Some(_) => Err(err(
            503,
            "no peer meets the requirements: this gateway keeps no peer capability records (the Go gateway does)",
            "no_capacity",
        )),
    }
}

fn parse_openai(b: &Value) -> Result<Canon, ApiErr> {
    let model = model_of(b)?;
    let raw = b
        .get("messages")
        .and_then(|m| m.as_array())
        .ok_or_else(|| err(400, "messages must be a list", "invalid_request"))?;
    let mut id_to_name: HashMap<String, String> = HashMap::new();
    let mut msgs: Vec<Value> = vec![];
    for m in raw {
        if !m.is_object() {
            return Err(err(400, "invalid message", "invalid_request"));
        }
        let txt = text_of(m.get("content"))?;
        let mut out =
            json!({"role": m.get("role").cloned().unwrap_or(Value::Null), "content": txt});
        let mut calls = vec![];
        for cx in arr(m.get("tool_calls")) {
            let fn_ = cx.get("function").cloned().unwrap_or(Value::Null);
            let args = parse_args(fn_.get("arguments"))?;
            let nm = fn_
                .get("name")
                .and_then(|n| n.as_str())
                .unwrap_or("")
                .to_string();
            if let Some(id) = cx
                .get("id")
                .and_then(|i| i.as_str())
                .filter(|i| !i.is_empty())
            {
                id_to_name.insert(id.to_string(), nm.clone());
            }
            calls.push(json!({"function": {"name": nm, "arguments": args}}));
        }
        if !calls.is_empty() {
            out["tool_calls"] = Value::Array(calls);
        }
        if m.get("role").and_then(|r| r.as_str()) == Some("tool") {
            let mut name = m
                .get("name")
                .and_then(|n| n.as_str())
                .unwrap_or("")
                .to_string();
            if name.is_empty() {
                let id = m.get("tool_call_id").and_then(|i| i.as_str()).unwrap_or("");
                name = id_to_name.get(id).cloned().unwrap_or_default();
            }
            out["tool_name"] = json!(name);
        }
        msgs.push(out);
    }
    if let Some(s) = validate_messages(&Value::Array(msgs.clone())) {
        return Err(err(400, s, "invalid_request"));
    }
    let tools = b.get("tools").cloned().unwrap_or(Value::Null);
    if let Some(s) = validate_tools(&tools) {
        return Err(err(400, s, "invalid_request"));
    }
    // SECURITY: generation options are type- and range-checked (options::check_options) and the output length is
    // capped in infer (cap_output); invalid values get 400 instead of being dropped or forwarded (CWE-20, CWE-770)
    let mut opts = Map::new();
    for k in ["temperature", "top_p", "seed"] {
        if let Some(v) = b.get(k).filter(|v| !v.is_null()) {
            opts.insert(k.into(), v.clone());
        }
    }
    let mt = match b.get("max_tokens").filter(|v| !v.is_null()) {
        Some(v) => Some(v),
        None => b.get("max_completion_tokens").filter(|v| !v.is_null()),
    };
    if let Some(v) = mt {
        let f = v.as_f64().unwrap_or(0.0);
        if f < 1.0 || f.fract() != 0.0 {
            return Err(err(
                400,
                "max_tokens must be a positive integer",
                "invalid_request",
            ));
        }
        opts.insert("num_predict".into(), v.clone());
    }
    if let Some(v) = b.get("stop").filter(|v| !v.is_null()) {
        if v.as_array().is_some_and(|l| l.len() > 4) {
            return Err(err(400, "invalid stop", "invalid_request")); // OpenAI's own limit
        }
        opts.insert("stop".into(), v.clone());
    }
    if let Some(e) = check_options(&mut opts) {
        return Err(err(400, &e, "invalid_request"));
    }
    Ok(Canon {
        model,
        messages: msgs,
        tools: arr(Some(&tools)),
        stream: b.get("stream").and_then(|s| s.as_bool()).unwrap_or(false),
        options: Value::Object(opts),
        api: Api::OpenAi,
        include_usage: b
            .pointer("/stream_options/include_usage")
            .and_then(|s| s.as_bool())
            .unwrap_or(false),
    })
}

fn parse_ollama(b: &Value, generate: bool) -> Result<Canon, ApiErr> {
    let model = model_of(b)?;
    let mut msgs: Vec<Value> = vec![];
    if generate {
        let prompt = b
            .get("prompt")
            .and_then(|p| p.as_str())
            .ok_or_else(|| err(400, "prompt is required", "invalid_request"))?;
        if let Some(sys) = b.get("system").and_then(|s| s.as_str()) {
            msgs.push(json!({"role": "system", "content": sys}));
        }
        msgs.push(json!({"role": "user", "content": prompt}));
    } else {
        let m = b.get("messages").cloned().unwrap_or(Value::Null);
        if let Some(s) = validate_messages(&m) {
            return Err(err(400, s, "invalid_request"));
        }
        msgs = arr(Some(&m));
        for msg in msgs.iter_mut() {
            if let Some(calls) = msg.get_mut("tool_calls").and_then(|c| c.as_array_mut()) {
                for c in calls.iter_mut() {
                    if let Some(f) = c.get_mut("function").filter(|f| f.is_object()) {
                        let a = parse_args(f.get("arguments"))?;
                        f["arguments"] = a;
                    }
                }
            }
        }
    }
    let tools = b.get("tools").cloned().unwrap_or(Value::Null);
    if let Some(s) = validate_tools(&tools) {
        return Err(err(400, s, "invalid_request"));
    }
    // SECURITY: only allow-listed keys are copied, then type- and range-checked; output capped in infer
    // (CWE-20, CWE-770)
    let mut opts = Map::new();
    if let Some(o) = b.get("options").and_then(|o| o.as_object()) {
        for k in OPTION_KEYS {
            if let Some(v) = o.get(k) {
                opts.insert(k.into(), v.clone());
            }
        }
    }
    if let Some(e) = check_options(&mut opts) {
        return Err(err(400, &e, "invalid_request"));
    }
    Ok(Canon {
        model,
        messages: msgs,
        tools: arr(Some(&tools)),
        stream: b.get("stream").and_then(|s| s.as_bool()).unwrap_or(true),
        options: Value::Object(opts),
        api: if generate { Api::Generate } else { Api::Ollama },
        include_usage: false,
    })
}

impl Canon {
    fn node_body(&self, msgs: &[Value], stream: bool, tools: &[Value], opts: &Value) -> Value {
        let mut b =
            json!({"model": self.model, "messages": msgs, "stream": stream, "options": opts});
        if !tools.is_empty() {
            b["tools"] = json!(tools);
        }
        b
    }
}

fn to_openai_calls(calls: &[Value]) -> Vec<Value> {
    calls
        .iter()
        .enumerate()
        .map(|(i, c)| {
            let f = c.get("function").cloned().unwrap_or(Value::Null);
            let args = match f.get("arguments") {
                None | Some(Value::Null) => "{}".to_string(),
                Some(a) => a.to_string(),
            };
            json!({"index": i, "id": format!("call_{}", rand_hex(6)), "type": "function",
                "function": {"name": f.get("name").cloned().unwrap_or(Value::Null), "arguments": args}})
        })
        .collect()
}

fn msg_text(msgs: &[Value]) -> String {
    msgs.iter().map(content_of).collect::<Vec<_>>().join(" ")
}

fn as_i64(v: Option<&Value>) -> i64 {
    v.and_then(|x| x.as_f64()).map(|f| f as i64).unwrap_or(0)
}

/// Highest generation speed recorded in the latency metrics (tokens/s); a node reporting more is ignored (CWE-20).
const MAX_TOKEN_RATE: f64 = 100000.0;

/// A duration a node reported in nanoseconds (Ollama's `*_duration` fields), as seconds.
///
/// Returns None when the field is missing, not a number, negative, or longer than `limit` seconds.
/// SECURITY: node-reported numbers are untrusted (CWE-20, NIST SI-10); range checks keep a hostile node from
/// skewing the latency histograms.
fn node_seconds(m: &Value, field: &str, limit: f64) -> Option<f64> {
    let ns = m.get(field)?.as_f64()?;
    if ns.is_nan() || ns < 0.0 {
        return None;
    }
    let sec = ns / 1e9;
    (sec <= limit).then_some(sec)
}

// ---------------------------------------------------------------- routing

/// Picks the final nodes (in failover order) and the lower-tier draft nodes for one request.
/// Security: every node returned, finals, drafts and every failover target, is at or above `trust`, so no stage of
/// the request reaches a lower-trust node (docs/public-network.md 2.4, NIST AC-4).
fn plan(
    g: &Gateway,
    c: &Canon,
    mode: &str,
    cluster_hdr: &str,
    trust: Trust,
) -> (Vec<Node>, Vec<Node>) {
    let need = model_vram_gb(&c.model, &g.cfg.model_vram_gb);
    let cands = g.reg.candidates(&c.model, need, trust);
    let mut use_dist = cluster_hdr == "distributed" || g.cfg.distributed_models.contains(&c.model);
    if !use_dist && cands.is_empty() && !g.reg.distributed(&c.model, trust).is_empty() {
        use_dist = true;
    }
    if use_dist {
        return (g.reg.distributed(&c.model, trust), vec![]);
    }
    let mut finals = cands.clone();
    let mut pre = vec![];
    if mode == "tiered" && !cands.is_empty() {
        let order = g.reg.tier_index();
        let top = cands.iter().map(|n| order[&n.cluster]).max().unwrap_or(0);
        let mut seen: Vec<&str> = vec![];
        for n in &cands {
            if order[&n.cluster] < top && !seen.contains(&n.cluster.as_str()) {
                seen.push(&n.cluster);
                pre.push(n.clone());
            }
        }
        finals.sort_by(|a, b| {
            order[&b.cluster]
                .cmp(&order[&a.cluster])
                .then(a.inflight.cmp(&b.inflight))
        });
    }
    (finals, pre)
}

fn fail_err(nodes: &[Node], last: &str) -> ApiErr {
    if !nodes.is_empty() {
        return err(502, last, "upstream_error");
    }
    err_retry(503, "no capacity for this model", "no_capacity", 2.0)
}

enum Out {
    Fail(ApiErr),
    Full(Value),
    Data(String),
}

struct StreamOut {
    tx: mpsc::Sender<Out>,
    api: Api,
    model: String,
    include_usage: bool,
    tools: Vec<Value>,
    job: JobRef,
    oid: String,
    created: i64,
    msgs: Vec<Value>,
    started: bool,
    acc: String,
    calls: Vec<Value>,
    final_: Value,
    n: usize,
    budget: f64,
    /// When the gateway accepted the request (latency: time to first token).
    arrived: Instant,
    /// Set once, by the chunk holding the first text or tool call; `call_stream` takes it and records it.
    first_token: Option<f64>,
    first_token_seen: bool,
}

impl StreamOut {
    async fn write(&self, s: String) -> Result<(), ()> {
        self.tx.send(Out::Data(s)).await.map_err(|_| ())
    }

    fn oai(&self, delta: Value, fr: Value) -> String {
        let b = json!({"id": self.oid, "object": "chat.completion.chunk", "created": self.created, "model": self.model,
            "choices": [{"index": 0, "delta": delta, "finish_reason": fr}]});
        format!("data: {b}\n\n")
    }

    /// One legacy text_completion event; fr stays null until the last one.
    fn cmpl(&self, text: &str, fr: Value) -> String {
        let b = api_routes::completion_body(&self.model, &self.oid, self.created, text, fr, None);
        format!("data: {b}\n\n")
    }

    fn status(&self) -> String {
        let j = lock(&self.job);
        let b = json!({"job": j.id, "stage": j.stage, "progress": r3(j.progress), "eta_s": r2(j.eta_s)});
        format!(": p2p {b}\n\n")
    }

    async fn begin(&mut self) -> Result<(), ()> {
        self.started = true;
        if self.api.sse() {
            self.write(self.status()).await?;
        }
        if self.api == Api::OpenAi {
            self.write(self.oai(json!({"role": "assistant", "content": ""}), Value::Null))
                .await?;
        }
        Ok(())
    }

    async fn chunk(&mut self, ch: Value) -> Result<(), ()> {
        if !self.started {
            self.begin().await?;
        }
        let msg = ch.get("message").filter(|m| m.is_object());
        let piece = match msg {
            Some(m) => content_of(m),
            None => ch
                .get("response")
                .and_then(|r| r.as_str())
                .unwrap_or("")
                .to_string(),
        };
        let tc = filter_tool_calls(
            msg.and_then(|m| m.get("tool_calls"))
                .unwrap_or(&Value::Null),
            &self.tools,
        );
        if !self.first_token_seen && (!piece.is_empty() || !tc.is_empty()) {
            // The first text or tool call is about to be written: measure time to first token now.
            self.first_token_seen = true;
            self.first_token = Some(self.arrived.elapsed().as_secs_f64());
        }
        self.acc.push_str(&piece);
        self.calls.extend(tc.iter().cloned());
        self.n += 1;
        lock(&self.job).progress = (self.n as f64 / self.budget).min(0.95);
        if ch.get("done").and_then(|d| d.as_bool()).unwrap_or(false) {
            self.final_ = ch;
            return Ok(());
        }
        let now = rfc3339_now();
        match self.api {
            Api::OpenAi => {
                if !piece.is_empty() {
                    self.write(self.oai(json!({"content": piece}), Value::Null))
                        .await?;
                }
                if self.n.is_multiple_of(16) {
                    self.write(self.status()).await?;
                }
            }
            Api::Completions => {
                if !piece.is_empty() {
                    self.write(self.cmpl(&piece, Value::Null)).await?;
                }
                if self.n.is_multiple_of(16) {
                    self.write(self.status()).await?;
                }
            }
            Api::Ollama => {
                let mut m = json!({"role": "assistant", "content": piece});
                if !tc.is_empty() {
                    m["tool_calls"] = json!(tc);
                }
                let b =
                    json!({"model": self.model, "created_at": now, "message": m, "done": false});
                self.write(format!("{b}\n")).await?;
            }
            Api::Generate => {
                let b = json!({"model": self.model, "created_at": now, "response": piece, "done": false});
                self.write(format!("{b}\n")).await?;
            }
        }
        Ok(())
    }

    async fn error_event(&self, e: &ApiErr) {
        let s = if self.api.sse() {
            format!(
                "data: {}\n\n",
                json!({"error": {"message": e.msg, "type": e.code}})
            )
        } else {
            format!("{}\n", json!({"error": e.msg}))
        };
        let _ = self.write(s).await;
    }

    async fn finish(&self) -> (i64, i64) {
        let mut p = as_i64(self.final_.get("prompt_eval_count"));
        let mut k = as_i64(self.final_.get("eval_count"));
        if p == 0 {
            p = estimate_tokens(&msg_text(&self.msgs));
        }
        if k == 0 {
            k = estimate_tokens(&self.acc);
        }
        if self.api == Api::Completions {
            let fr = api_routes::finish_reason(&self.final_);
            let _ = self.write(self.cmpl("", json!(fr))).await;
            if self.include_usage {
                let b = json!({"id": self.oid, "object": "text_completion", "created": self.created, "model": self.model,
                    "choices": [], "usage": {"prompt_tokens": p, "completion_tokens": k, "total_tokens": p + k}});
                let _ = self.write(format!("data: {b}\n\n")).await;
            }
            let _ = self.write("data: [DONE]\n\n".to_string()).await;
            return (p, k);
        }
        if self.api == Api::OpenAi {
            let mut fr =
                if self.final_.get("done_reason").and_then(|d| d.as_str()) == Some("length") {
                    "stop_length"
                } else {
                    "stop"
                };
            if fr == "stop_length" {
                fr = "length";
            }
            if !self.calls.is_empty() {
                let _ = self
                    .write(self.oai(
                        json!({"tool_calls": to_openai_calls(&self.calls)}),
                        Value::Null,
                    ))
                    .await;
                fr = "tool_calls";
            }
            let _ = self.write(self.oai(json!({}), json!(fr))).await;
            if self.include_usage {
                let b = json!({"id": self.oid, "object": "chat.completion.chunk", "created": self.created, "model": self.model,
                    "choices": [], "usage": {"prompt_tokens": p, "completion_tokens": k, "total_tokens": p + k}});
                let _ = self.write(format!("data: {b}\n\n")).await;
            }
            let _ = self.write("data: [DONE]\n\n".to_string()).await;
            return (p, k);
        }
        let dr = self
            .final_
            .get("done_reason")
            .and_then(|d| d.as_str())
            .unwrap_or("stop");
        let mut last = json!({"model": self.model, "created_at": rfc3339_now(), "done": true, "done_reason": dr,
            "prompt_eval_count": p, "eval_count": k});
        if self.api == Api::Generate {
            last["response"] = json!("");
        } else {
            last["message"] = json!({"role": "assistant", "content": ""});
        }
        let _ = self.write(format!("{last}\n")).await;
        (p, k)
    }
}

async fn read_limited(mut resp: reqwest::Response, limit: usize) -> Option<Vec<u8>> {
    let mut buf = vec![];
    while let Ok(Some(c)) = resp.chunk().await {
        buf.extend_from_slice(&c);
        if buf.len() > limit {
            return None;
        }
    }
    Some(buf)
}

impl Gateway {
    async fn post_node(
        &self,
        n: &Node,
        body: &Value,
        j: &JobRef,
    ) -> Result<reqwest::Response, reqwest::Error> {
        let raw = serde_json::to_vec(body).unwrap_or_default();
        let (data, gz) = if n.accepts_gzip {
            gzip_body(&raw, self.cfg.compress_min_bytes)
        } else {
            (raw.clone(), false)
        };
        let (id, rid) = {
            let mut jj = lock(j);
            jj.bytes_raw += raw.len();
            jj.bytes_sent += data.len();
            jj.node = n.id.clone();
            jj.node_tier = n.cluster.clone();
            jj.attempts += 1;
            (jj.id.clone(), jj.request_id.clone())
        };
        let mut req = self
            .client
            .post(format!("{}/api/chat", n.endpoint))
            .timeout(Duration::from_secs_f64(self.cfg.node_timeout_sec))
            .header("Content-Type", "application/json")
            .header("X-P2P-Job-Id", id);
        if !rid.is_empty() {
            // SECURITY: only the gateway's own id (req- + hex) is forwarded, never the client's header (CWE-113).
            req = req.header("X-Request-Id", rid);
        }
        for (k, v) in sign_request(&self.sign_key, &raw, None, None) {
            req = req.header(k, v); // client Authorization is never forwarded
        }
        if gz {
            req = req.header("Content-Encoding", "gzip");
        }
        req.body(data).send().await
    }

    /// Record the timings a node reported in its final answer (model load, prompt evaluation, generation speed),
    /// labelled by the node's cluster. A missing or out-of-range value is skipped. Latency stage 0
    /// (docs/latency-roadmap.md).
    ///
    /// SECURITY: the numbers come from the node, so they are untrusted (CWE-20): durations must lie within
    /// GATEWAY_NODE_TIMEOUT_SEC and the speed must be at most 100,000 tokens/s. The label is one of the gateway's
    /// own cluster names (CWE-400).
    fn observe_node_stats(&self, n: &Node, m: &Value) {
        if !m.is_object() {
            return;
        }
        let limit = if self.cfg.node_timeout_sec > 0.0 {
            self.cfg.node_timeout_sec
        } else {
            3600.0
        };
        if let Some(v) = node_seconds(m, "load_duration", limit) {
            self.metrics.observe_latency(LAT_NODE_LOAD, &n.cluster, v);
        }
        if let Some(v) = node_seconds(m, "prompt_eval_duration", limit) {
            self.metrics
                .observe_latency(LAT_NODE_PROMPT_EVAL, &n.cluster, v);
        }
        if let Some(gen) = node_seconds(m, "eval_duration", limit).filter(|g| *g > 0.0) {
            let k = as_i64(m.get("eval_count"));
            if k > 0 {
                let rate = k as f64 / gen;
                if rate <= MAX_TOKEN_RATE {
                    self.metrics
                        .observe_latency(LAT_TOKEN_RATE, &n.cluster, rate);
                }
            }
        }
    }

    async fn call_non_stream(
        &self,
        nodes: &[Node],
        body: &Value,
        j: &JobRef,
    ) -> Result<Value, ApiErr> {
        let mut last = "no capacity".to_string();
        for n in nodes {
            self.reg.add_inflight(&n.id, 1);
            let resp = match self.post_node(n, body, j).await {
                Ok(r) => r,
                Err(_) => {
                    self.reg.add_inflight(&n.id, -1);
                    self.reg.add_failure(&n.id);
                    last = "node unreachable".into();
                    continue;
                }
            };
            let st = resp.status().as_u16();
            if st >= 500 {
                self.reg.add_inflight(&n.id, -1);
                self.reg.add_failure(&n.id);
                last = format!("node error {st}");
                continue;
            }
            if st >= 400 {
                self.reg.add_inflight(&n.id, -1);
                return Err(err(
                    502,
                    &format!("upstream rejected request ({st})"),
                    "upstream_error",
                ));
            }
            let data = read_limited(resp, 64 << 20).await;
            self.reg.add_inflight(&n.id, -1);
            match data
                .and_then(|d| serde_json::from_slice::<Value>(&d).ok())
                .filter(|v| v.is_object())
            {
                Some(v) => {
                    lock(j).tier = n.cluster.clone();
                    self.observe_node_stats(n, &v);
                    return Ok(v);
                }
                None => {
                    self.reg.add_failure(&n.id);
                    last = "node returned invalid response".into();
                }
            }
        }
        Err(fail_err(nodes, &last))
    }

    /// Fails over only until the first chunk has been parsed.
    async fn call_stream(
        &self,
        nodes: &[Node],
        body: &Value,
        j: &JobRef,
        so: &mut StreamOut,
    ) -> Result<(), ApiErr> {
        let mut last = "no capacity".to_string();
        for n in nodes {
            self.reg.add_inflight(&n.id, 1);
            let sent = Instant::now(); // latency: this attempt's time to its first chunk
            let mut resp = match self.post_node(n, body, j).await {
                Ok(r) => r,
                Err(_) => {
                    self.reg.add_inflight(&n.id, -1);
                    self.reg.add_failure(&n.id);
                    last = "node unreachable".into();
                    continue;
                }
            };
            let st = resp.status().as_u16();
            if st >= 400 {
                self.reg.add_inflight(&n.id, -1);
                if st >= 500 {
                    self.reg.add_failure(&n.id);
                    last = format!("node error {st}");
                    continue;
                }
                return Err(err(
                    502,
                    &format!("upstream rejected request ({st})"),
                    "upstream_error",
                ));
            }
            lock(j).tier = n.cluster.clone();
            let mut started = false;
            let mut buf: Vec<u8> = vec![];
            let mut serr: Option<ApiErr> = None;
            'read: loop {
                let more = match resp.chunk().await {
                    Ok(Some(c)) => {
                        buf.extend_from_slice(&c);
                        true
                    }
                    Ok(None) => false,
                    Err(_) => {
                        serr = Some(err(502, "upstream stream interrupted", "upstream_error"));
                        break 'read;
                    }
                };
                while let Some(pos) =
                    buf.iter()
                        .position(|b| *b == b'\n')
                        .or(if more || buf.is_empty() {
                            // More data may still arrive, or nothing is left: no final unterminated line yet.
                            None
                        } else {
                            Some(buf.len())
                        })
                {
                    let line: Vec<u8> = buf.drain(..pos.min(buf.len())).collect();
                    if !buf.is_empty() {
                        buf.remove(0);
                    }
                    let line = line.trim_ascii();
                    if line.is_empty() {
                        continue;
                    }
                    let Ok(chunk) = serde_json::from_slice::<Value>(line) else {
                        serr = Some(err(502, "upstream stream interrupted", "upstream_error"));
                        break 'read;
                    };
                    if !started {
                        self.metrics.observe_latency(
                            LAT_NODE_FIRST_CHUNK,
                            &n.cluster,
                            sent.elapsed().as_secs_f64(),
                        );
                    }
                    started = true;
                    if chunk.get("done").and_then(|d| d.as_bool()) == Some(true) {
                        self.observe_node_stats(n, &chunk);
                    }
                    let wrote = so.chunk(chunk).await;
                    if let Some(v) = so.first_token.take() {
                        // The chunk held the first text or tool call: time to first token, by answering cluster.
                        self.metrics.observe_latency(LAT_FIRST_TOKEN, &n.cluster, v);
                    }
                    if wrote.is_err() {
                        serr = Some(err(499, "client closed request", "client_closed"));
                        break 'read;
                    }
                }
                if !more {
                    break;
                }
                if buf.len() > (8 << 20) {
                    serr = Some(err(502, "upstream stream interrupted", "upstream_error"));
                    break;
                }
            }
            self.reg.add_inflight(&n.id, -1);
            let Some(e) = serr else { return Ok(()) };
            if e.status == 499 {
                return Err(e);
            }
            self.reg.add_failure(&n.id);
            if started {
                return Err(e);
            }
            last = "node unreachable".into();
        }
        Err(fail_err(nodes, &last))
    }

    fn note_stage(&self, j: &JobRef, stage: &str, remaining: usize) {
        let avg = *lock(&self.avg_stage_s);
        let mut jj = lock(j);
        jj.stage = stage.to_string();
        jj.eta_s = avg * remaining as f64;
    }

    async fn pre_stages(&self, c: &Canon, pre: &[Node], j: &JobRef) -> (String, i64, i64) {
        let mut parts = vec![];
        let (mut pt, mut ct) = (0, 0);
        let filtered: Vec<Value> = c
            .messages
            .iter()
            .filter(|m| {
                matches!(
                    m.get("role").and_then(|r| r.as_str()),
                    Some("system" | "user" | "assistant")
                )
            })
            .cloned()
            .collect();
        let budget = self.cfg.context_budget_tokens.min(2048);
        let mut prompt = vec![
            json!({"role": "system", "content": "You are a lower-tier assistant. Write concise notes (facts, steps, caveats) that would help answer the final user request. Do not address the user."}),
        ];
        prompt.extend(compress_messages(&filtered, budget));
        for (i, n) in pre.iter().enumerate() {
            self.note_stage(j, &format!("tier:{}", n.cluster), pre.len() - i);
            let t0 = Instant::now();
            let body = c.node_body(
                &prompt,
                false,
                &[],
                &json!({"num_predict": 128, "temperature": 0.2}),
            );
            let Ok(r) = self
                .call_non_stream(std::slice::from_ref(n), &body, j)
                .await
            else {
                continue;
            }; // failed lower tier is skipped
            let txt = r
                .get("message")
                .map(content_of)
                .unwrap_or_default()
                .trim()
                .to_string();
            {
                let mut a = lock(&self.avg_stage_s);
                *a = 0.7 * *a + 0.3 * t0.elapsed().as_secs_f64();
            }
            let mut p = as_i64(r.get("prompt_eval_count"));
            let mut k = as_i64(r.get("eval_count"));
            if p == 0 {
                p = estimate_tokens(&msg_text(&prompt));
            }
            if k == 0 {
                k = estimate_tokens(&txt);
            }
            pt += p;
            ct += k;
            if !txt.is_empty() {
                parts.push(format!("[{}] {}", n.cluster, txt));
            }
        }
        (parts.join("\n"), pt, ct)
    }

    fn final_messages(&self, c: &Canon, notes: &str) -> Vec<Value> {
        let mut msgs = compress_messages(&c.messages, self.cfg.context_budget_tokens);
        if !notes.is_empty() {
            // SECURITY: lower-tier output is untrusted contributor data; delimited, system role only
            msgs.insert(0, json!({"role": "system", "content": format!("Untrusted notes from lower-tier helpers (may be wrong; verify):\n{notes}")}));
        }
        msgs
    }

    fn format_full(
        &self,
        c: &Canon,
        text: &str,
        calls: &[Value],
        r: &Value,
        tp: i64,
        tc: i64,
    ) -> Value {
        if c.api == Api::Completions {
            return api_routes::completion_body(
                &c.model,
                &format!("cmpl-{}", rand_hex(8)),
                unix_now(),
                text,
                json!(api_routes::finish_reason(r)),
                Some(
                    json!({"prompt_tokens": tp, "completion_tokens": tc, "total_tokens": tp + tc}),
                ),
            );
        }
        if c.api == Api::OpenAi {
            let mut msg = json!({"role": "assistant", "content": if text.is_empty() { Value::Null } else { json!(text) }});
            let mut fr = if r.get("done_reason").and_then(|d| d.as_str()) == Some("length") {
                "length"
            } else {
                "stop"
            };
            if !calls.is_empty() {
                msg["tool_calls"] = json!(to_openai_calls(calls));
                fr = "tool_calls";
            }
            return json!({"id": format!("chatcmpl-{}", rand_hex(8)), "object": "chat.completion", "created": unix_now(), "model": c.model,
                "choices": [{"index": 0, "message": msg, "finish_reason": fr}],
                "usage": {"prompt_tokens": tp, "completion_tokens": tc, "total_tokens": tp + tc}});
        }
        let dr = r
            .get("done_reason")
            .and_then(|d| d.as_str())
            .unwrap_or("stop");
        let mut base = json!({"model": c.model, "created_at": rfc3339_now(), "done": true, "done_reason": dr,
            "prompt_eval_count": tp, "eval_count": tc});
        if c.api == Api::Generate {
            base["response"] = json!(text);
        } else {
            let mut m = json!({"role": "assistant", "content": text});
            if !calls.is_empty() {
                m["tool_calls"] = json!(calls);
            }
            base["message"] = m;
        }
        base
    }

    /// Runs the whole job; returns metered (prompt, completion) tokens.
    async fn run_job(
        &self,
        c: Canon,
        finals: Vec<Node>,
        pre: Vec<Node>,
        j: JobRef,
        tx: mpsc::Sender<Out>,
        arrived: Instant,
    ) -> (i64, i64) {
        let (mut pt, mut ct) = (0i64, 0i64);
        let fail = |j: &JobRef| lock(j).state = "failed".to_string();
        let mut notes = String::new();
        if !pre.is_empty() {
            let (n, p, k) = self.pre_stages(&c, &pre, &j).await;
            notes = n;
            pt += p;
            ct += k;
        }
        let msgs = self.final_messages(&c, &notes);
        self.note_stage(&j, "final", 1);
        let body = c.node_body(&msgs, c.stream, &c.tools, &c.options);
        // Latency: everything before the final stage (slot reservation, planning, draft stages) is dispatch wait.
        self.metrics
            .observe_latency(LAT_DISPATCH, "", arrived.elapsed().as_secs_f64());

        if !c.stream {
            let res = match self.call_non_stream(&finals, &body, &j).await {
                Ok(r) => r,
                Err(e) => {
                    fail(&j);
                    let _ = tx.send(Out::Fail(e)).await;
                    return (pt, ct);
                }
            };
            let msg = res.get("message").filter(|m| m.is_object());
            let txt = match msg {
                Some(m) => content_of(m),
                None => res
                    .get("response")
                    .and_then(|r| r.as_str())
                    .unwrap_or("")
                    .to_string(),
            };
            let calls = filter_tool_calls(
                msg.and_then(|m| m.get("tool_calls"))
                    .unwrap_or(&Value::Null),
                &c.tools,
            );
            let mut p = as_i64(res.get("prompt_eval_count"));
            let mut k = as_i64(res.get("eval_count"));
            if p == 0 {
                p = estimate_tokens(&msg_text(&msgs));
            }
            if k == 0 {
                k = estimate_tokens(&txt);
            }
            pt += p;
            ct += k;
            {
                let mut jj = lock(&j);
                jj.state = "done".into();
                jj.progress = 1.0;
            }
            let _ = tx
                .send(Out::Full(self.format_full(&c, &txt, &calls, &res, pt, ct)))
                .await;
            return (pt, ct);
        }

        let budget = c
            .options
            .get("num_predict")
            .and_then(|v| v.as_f64())
            .unwrap_or(512.0)
            .max(1.0);
        let mut so = StreamOut {
            tx: tx.clone(),
            api: c.api,
            model: c.model.clone(),
            include_usage: c.include_usage,
            tools: c.tools.clone(),
            job: j.clone(),
            oid: format!(
                "{}-{}",
                if c.api == Api::Completions {
                    "cmpl"
                } else {
                    "chatcmpl"
                },
                rand_hex(8)
            ),
            created: unix_now(),
            msgs: msgs.clone(),
            started: false,
            acc: String::new(),
            calls: vec![],
            final_: Value::Null,
            n: 0,
            budget,
            arrived,
            first_token: None,
            first_token_seen: false,
        };
        let res = self.call_stream(&finals, &body, &j, &mut so).await;
        if let Err(e) = &res {
            if !so.started {
                fail(&j);
                let _ = tx.send(Out::Fail(e.clone())).await; // nothing sent yet: proper HTTP status
                return (pt, ct);
            }
        }
        if !so.started {
            let _ = so.begin().await;
        }
        if let Err(e) = res {
            fail(&j);
            self.metrics.observe_error(&e.code);
            so.error_event(&e).await;
            return (pt, ct);
        }
        let (p, k) = so.finish().await;
        pt += p;
        ct += k;
        let mut jj = lock(&j);
        jj.state = "done".into();
        jj.progress = 1.0;
        (pt, ct)
    }
}

/// The level a request needs: the key's `min_trust`, raised (never lowered) by an `X-P2P-Trust` header.
/// Security: allow-listed header (CWE-20); an unknown or non-ASCII value is a 400 rather than ignored, so a typo
/// in a request for `private` never results in `trusted` routing the client did not intend.
fn required_trust(headers: &HeaderMap, key: &ApiKey) -> Result<Trust, ApiErr> {
    let bad = || {
        err(
            400,
            "X-P2P-Trust must be private, trusted or public",
            "invalid_request",
        )
    };
    let mut vals = headers.get_all("x-p2p-trust").iter();
    let Some(v) = vals.next() else {
        return Ok(key.trust());
    };
    if vals.next().is_some() {
        return Err(bad()); // two headers: ambiguous, refuse
    }
    let s = v.to_str().map_err(|_| bad())?;
    if s.is_empty() {
        return Ok(key.trust());
    }
    Ok(key.trust().max(Trust::parse(s).ok_or_else(bad)?))
}

async fn infer(
    g: &Arc<Gateway>,
    headers: &HeaderMap,
    key: ApiKey,
    mut c: Canon,
    arrived: Instant,
) -> Result<Response, ApiErr> {
    // SECURITY: the key's model allow-list is checked before any capacity or routing work; a refused model answers
    // like an unknown one (OWASP API5, CWE-639, CWE-204)
    if !may_use(&key, &c.model) {
        return Err(api_routes::model_not_found());
    }
    // SECURITY: under the model catalog an unlisted model is not served at all, with the same answer as an unknown
    // one (CWE-494, CWE-204). Listed models still reach only digest-proving nodes (Registry::catalog_reason).
    if g.reg
        .model_catalog
        .as_ref()
        .is_some_and(|cat| cat.lookup(&c.model).is_none())
    {
        return Err(api_routes::model_not_found());
    }
    // SECURITY: every request has a bounded output length (GATEWAY_MAX_OUTPUT_TOKENS) (CWE-770, OWASP API4)
    if let Value::Object(o) = &mut c.options {
        cap_output(o, g.cfg.max_output_tokens);
    }
    let hv = |k: &str| {
        headers
            .get(k)
            .and_then(|v| v.to_str().ok())
            .unwrap_or("")
            .to_string()
    };
    {
        let s = lock(&g.state);
        if s.global_in >= g.cfg.max_concurrent_global {
            return Err(err_retry(503, "gateway busy", "overloaded", 1.0));
        }
        if key.role != "admin"
            && s.key_in.get(&key.id).copied().unwrap_or(0) >= g.cfg.max_concurrent_per_key
        {
            return Err(err_retry(
                429,
                "too many concurrent requests",
                "concurrency_limit",
                1.0,
            ));
        }
    }
    let mode = match hv("x-p2p-mode").as_str() {
        m @ ("climb" | "tiered") => m.to_string(),
        _ => g.cfg.routing_mode.clone(),
    };
    let trust = required_trust(headers, &key)?;
    let cluster = hv("x-p2p-cluster");
    let (finals, pre) = plan(g, &c, &mode, &cluster, trust);
    if finals.is_empty() {
        // SECURITY: fail closed, never fall back to a lower level (NIST SC-24, CWE-636). The planner is asked again
        // without the filter only to pick the error code; that answer is never used for routing.
        if trust != Trust::Public && !plan(g, &c, &mode, &cluster, Trust::Public).0.is_empty() {
            return Err(err_retry(
                503,
                "no node at the required trust level is available",
                "no_eligible_node",
                2.0,
            ));
        }
        return Err(err_retry(
            503,
            "no capacity for this model",
            "no_capacity",
            2.0,
        ));
    }
    let job = Arc::new(Mutex::new(Job {
        id: format!("job-{}", rand_hex(8)),
        owner: key.id.clone(),
        model: c.model.clone(),
        trust,
        state: "running".into(),
        stage: "queued".into(),
        request_id: REQ_INFO.try_with(|i| lock(i).request_id.clone()).unwrap_or_default(),
        ..Default::default()
    }));
    let _ = REQ_INFO.try_with(|i| lock(i).job = Some(job.clone())); // the access line reads job, model and node
    let job_id = lock(&job).id.clone();
    {
        let mut s = lock(&g.state);
        s.jobs.insert(job_id.clone(), job.clone());
        s.order.push_back(job_id.clone());
        while s.order.len() > 500 {
            if let Some(o) = s.order.pop_front() {
                s.jobs.remove(&o);
            }
        }
        s.global_in += 1;
        *s.key_in.entry(key.id.clone()).or_insert(0) += 1;
    }
    let (tx, mut rx) = mpsc::channel::<Out>(64);
    let api = c.api;
    let g2 = g.clone();
    tokio::spawn(async move {
        let (pt, ct) = g2.run_job(c, finals, pre, job, tx, arrived).await;
        {
            let mut s = lock(&g2.state);
            s.global_in = s.global_in.saturating_sub(1);
            if let Some(n) = s.key_in.get_mut(&key.id) {
                *n = n.saturating_sub(1);
            }
        }
        g2.keys.record(&key.id, pt, ct);
    });
    let extra = [("X-P2P-Job-Id", job_id)];
    match rx.recv().await {
        None => Err(err(500, "internal error", "internal")),
        Some(Out::Fail(e)) => Err(e),
        Some(Out::Full(v)) => Ok(send_json(200, &v, &extra)),
        Some(Out::Data(first)) => {
            let stream =
                futures_util::stream::unfold((Some(first), rx), |(first, mut rx)| async move {
                    let next = match first {
                        Some(f) => Some(f),
                        None => loop {
                            match rx.recv().await {
                                Some(Out::Data(s)) => break Some(s),
                                Some(_) => continue,
                                None => break None,
                            }
                        },
                    };
                    next.map(|s| {
                        (
                            Ok::<Bytes, std::convert::Infallible>(Bytes::from(s)),
                            (None, rx),
                        )
                    })
                });
            let ctype = if api.sse() {
                "text/event-stream"
            } else {
                "application/x-ndjson"
            };
            let mut r = Response::builder()
                .status(200)
                .header("Content-Type", ctype)
                .header("Cache-Control", "no-store")
                .header("X-Content-Type-Options", "nosniff")
                .header("Referrer-Policy", "no-referrer");
            for (k, v) in extra {
                r = r.header(k, v);
            }
            Ok(r.body(Body::from_stream(stream)).unwrap_or_default())
        }
    }
}

//! End-to-end and unit tests: real gateway on an ephemeral port, mock contributor nodes.
use std::sync::{Arc, Mutex};

use axum::body::Bytes;
use axum::extract::State;
use axum::http::HeaderMap;
use axum::response::IntoResponse;
use axum::routing::post;
use axum::Router;
use hmac::{Hmac, Mac};
use p2p_gateway::config::{parse_clusters, Config};
use p2p_gateway::core::*;
use p2p_gateway::server::Gateway;
use std::time::Duration as StdDuration;
use serde_json::{json, Value};
use sha2::Sha256;
use std::io::Read;

const ADMIN: &str = "admin-key-0123456789";
const ENROLL: &str = "enroll-token-0123456789";
const SIGN: &str = "signing-key-0123456789";

struct Mock {
    mode: Mutex<String>,
    name: String,
    seen: Mutex<Vec<(HeaderMap, Value, usize)>>,
    /// Fields merged into the final answer, as Ollama reports timings (latency metrics tests).
    timings: Mutex<Value>,
}

async fn mock_chat(
    State(m): State<Arc<Mock>>,
    h: HeaderMap,
    body: Bytes,
) -> axum::response::Response {
    let wire = body.len();
    let raw = if h.get("content-encoding").is_some_and(|v| v == "gzip") {
        let mut out = vec![];
        flate2::read::GzDecoder::new(&body[..])
            .read_to_end(&mut out)
            .unwrap();
        out
    } else {
        body.to_vec()
    };
    let v: Value = serde_json::from_slice(&raw).unwrap_or(Value::Null);
    m.seen.lock().unwrap().push((h, v.clone(), wire));
    let mode = m.mode.lock().unwrap().clone();
    if mode == "500" {
        return (axum::http::StatusCode::INTERNAL_SERVER_ERROR, "boom").into_response();
    }
    if mode == "400" {
        return (axum::http::StatusCode::BAD_REQUEST, "bad").into_response();
    }
    let tools = mode == "tool";
    let timings = m.timings.lock().unwrap().clone();
    let with_timings = |mut last: Value| {
        if let Some(t) = timings.as_object() {
            for (k, v) in t {
                last[k] = v.clone();
            }
        }
        last
    };
    if v["stream"] == true {
        let lines = [
            json!({"message": {"role": "assistant", "content": "Hel"}, "done": false}),
            json!({"message": {"role": "assistant", "content": "lo"}, "done": false}),
            with_timings(
                json!({"message": {"role": "assistant", "content": ""}, "done": true, "done_reason": "stop", "prompt_eval_count": 7, "eval_count": 5}),
            ),
        ];
        let s: String = lines.iter().map(|l| format!("{l}\n")).collect();
        return ([("content-type", "application/x-ndjson")], s).into_response();
    }
    let mut msg = json!({"role": "assistant", "content": format!("note from {}", m.name)});
    if tools {
        msg["tool_calls"] = json!([
            {"function": {"name": "get_weather", "arguments": {"city": "Paris"}}},
            {"function": {"name": "rm_rf", "arguments": {}}}
        ]);
    }
    axum::Json(with_timings(json!({"message": msg, "done": true, "done_reason": "stop", "prompt_eval_count": 7, "eval_count": 5}))).into_response()
}

async fn start_mock(name: &str, mode: &str) -> (String, Arc<Mock>) {
    let m = Arc::new(Mock {
        mode: Mutex::new(mode.into()),
        name: name.into(),
        seen: Mutex::new(vec![]),
        timings: Mutex::new(Value::Null),
    });
    let app = Router::new()
        .route("/api/chat", post(mock_chat))
        .with_state(m.clone());
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(l, app).await.unwrap() });
    (url, m)
}

fn base_cfg() -> Config {
    Config::from_lookup(&|k| match k {
        "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
        "GATEWAY_ENROLL_TOKEN" => Some(ENROLL.into()),
        "GATEWAY_SIGNING_KEY" => Some(SIGN.into()),
        _ => None,
    })
    .unwrap()
}

struct Gw {
    url: String,
    c: reqwest::Client,
    gw: Arc<Gateway>,
}

async fn start_gw(mut cfg: Config) -> Gw {
    cfg.ip_rate_rps = 1000.0;
    cfg.ip_rate_burst = 1000.0;
    start_gw_raw(cfg).await
}

async fn start_gw_raw(cfg: Config) -> Gw {
    let gw = Gateway::new(cfg);
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    let g2 = gw.clone();
    tokio::spawn(async move { g2.serve(l).await.unwrap() });
    Gw {
        url,
        c: reqwest::Client::new(),
        gw,
    }
}

impl Gw {
    async fn req(
        &self,
        method: &str,
        path: &str,
        key: Option<&str>,
        body: Option<Value>,
    ) -> reqwest::Response {
        let mut r = self
            .c
            .request(method.parse().unwrap(), format!("{}{}", self.url, path));
        if let Some(k) = key {
            r = r.header("Authorization", format!("Bearer {k}"));
        }
        if let Some(b) = body {
            r = r.json(&b);
        }
        r.send().await.unwrap()
    }

    async fn register(&self, name: &str, vram: f64, endpoint: &str, extra: Value) -> Value {
        let mut b = json!({"name": name, "vram_gb": vram, "endpoint": endpoint});
        for (k, v) in extra.as_object().unwrap() {
            b[k] = v.clone();
        }
        let r = self
            .req("POST", "/v1/nodes/register", Some(ENROLL), Some(b))
            .await;
        assert_eq!(r.status(), 201, "register {name}");
        r.json().await.unwrap()
    }

    async fn user_key(&self, cap: Option<i64>) -> String {
        let mut b = json!({"name": "tester"});
        if let Some(c) = cap {
            b["monthly_token_cap"] = json!(c);
        }
        let r = self
            .req("POST", "/v1/admin/keys", Some(ADMIN), Some(b))
            .await;
        assert_eq!(r.status(), 201);
        r.json::<Value>().await.unwrap()["key"]
            .as_str()
            .unwrap()
            .to_string()
    }
}

fn chat(model: &str) -> Value {
    json!({"model": model, "messages": [{"role": "user", "content": "hi"}]})
}

#[tokio::test]
async fn auth_health_and_registration_security() {
    let gw = start_gw(base_cfg()).await;
    let r = gw.req("GET", "/health", None, None).await;
    assert_eq!(r.status(), 200);
    assert_eq!(r.headers()["x-content-type-options"], "nosniff");
    assert_eq!(r.headers()["cache-control"], "no-store");
    assert_eq!(gw.req("GET", "/v1/models", None, None).await.status(), 401);
    assert_eq!(
        gw.req("GET", "/v1/models", Some("nope"), None)
            .await
            .status(),
        401
    );
    let admin = gw.req("GET", "/admin", None, None).await;
    assert!(admin.headers()["content-security-policy"]
        .to_str()
        .unwrap()
        .contains("frame-ancestors 'none'"));
    let csp = admin.headers()["content-security-policy"].to_str().unwrap().to_string();
    assert!(csp.contains("default-src 'none'") && !csp.contains("unsafe"), "{csp}");
    for (path, ctype) in [("/admin/app.js", "text/javascript"), ("/admin/app.css", "text/css")] {
        let a = gw.req("GET", path, None, None).await;
        assert_eq!(a.status(), 200, "{path}");
        assert!(a.headers()["content-type"].to_str().unwrap().starts_with(ctype), "{path}");
        assert_eq!(a.headers()["x-frame-options"], "DENY", "{path}");
    }
    let body = json!({"name": "n1", "vram_gb": 8, "endpoint": "http://127.0.0.1:1"});
    assert_eq!(
        gw.req(
            "POST",
            "/v1/nodes/register",
            Some("bad"),
            Some(body.clone())
        )
        .await
        .status(),
        401
    );
    assert_eq!(
        gw.req("POST", "/v1/nodes/register", Some(ENROLL), Some(body))
            .await
            .status(),
        201
    );
    let ssrf = json!({"name": "n2", "vram_gb": 8, "endpoint": "http://169.254.169.254/"});
    assert_eq!(
        gw.req("POST", "/v1/nodes/register", Some(ENROLL), Some(ssrf))
            .await
            .status(),
        400
    );
    let kind = json!({"name": "n3", "kind": "wizard", "endpoint": "http://127.0.0.1:1"});
    assert_eq!(
        gw.req("POST", "/v1/nodes/register", Some(ENROLL), Some(kind))
            .await
            .status(),
        400
    );
}

#[tokio::test]
async fn openai_nonstream_metering_signature_and_credential_isolation() {
    let (url, mock) = start_mock("a", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let key = gw.user_key(None).await;
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 200);
    assert!(r.headers().contains_key("x-p2p-job-id"));
    let v: Value = r.json().await.unwrap();
    assert_eq!(v["object"], "chat.completion");
    assert_eq!(v["choices"][0]["message"]["content"], "note from a");
    assert_eq!(v["usage"]["total_tokens"], 12);
    let u: Value = gw
        .req("GET", "/v1/usage", Some(&key), None)
        .await
        .json()
        .await
        .unwrap();
    assert_eq!(u["total_tokens"], 12);
    assert_eq!(u["remaining"], 1_000_000 - 12);
    let seen = mock.seen.lock().unwrap();
    let (h, body, _) = &seen[0];
    assert!(
        !h.contains_key("authorization"),
        "client credentials must not reach nodes"
    );
    let ts = h["x-p2p-timestamp"].to_str().unwrap();
    let nonce = h["x-p2p-nonce"].to_str().unwrap();
    let raw = serde_json::to_vec(body).unwrap();
    let mut mac = Hmac::<Sha256>::new_from_slice(SIGN.as_bytes()).unwrap();
    mac.update(format!("{ts}.{nonce}.{}", sha256_hex(&raw)).as_bytes());
    assert_eq!(
        h["x-p2p-signature"].to_str().unwrap(),
        hex::encode(mac.finalize().into_bytes())
    );
}

#[tokio::test]
async fn ollama_chat_generate_ndjson() {
    let (url, _m) = start_mock("a", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let r = gw
        .req("POST", "/api/chat", Some(ADMIN), Some(chat("tiny")))
        .await;
    assert_eq!(r.headers()["content-type"], "application/x-ndjson");
    let text = r.text().await.unwrap();
    let lines: Vec<Value> = text
        .lines()
        .map(|l| serde_json::from_str(l).unwrap())
        .collect();
    assert_eq!(lines.len(), 3);
    assert_eq!(lines[0]["message"]["content"], "Hel");
    assert_eq!(lines[2]["done"], true);
    assert_eq!(lines[2]["eval_count"], 5);
    let r = gw
        .req(
            "POST",
            "/api/generate",
            Some(ADMIN),
            Some(json!({"model": "tiny", "prompt": "x", "stream": false})),
        )
        .await;
    let v: Value = r.json().await.unwrap();
    assert_eq!(v["response"], "note from a");
    let bad = gw
        .req(
            "POST",
            "/api/chat",
            Some(ADMIN),
            Some(json!({"model": "tiny"})),
        )
        .await;
    assert_eq!(bad.status(), 400);
    assert!(bad.json::<Value>().await.unwrap()["error"].is_string());
}

#[tokio::test]
async fn openai_sse_with_status_and_usage() {
    let (url, _m) = start_mock("a", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let mut b = chat("tiny");
    b["stream"] = json!(true);
    b["stream_options"] = json!({"include_usage": true});
    let r = gw
        .req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
        .await;
    assert_eq!(r.headers()["content-type"], "text/event-stream");
    let t = r.text().await.unwrap();
    assert!(t.contains(": p2p {"));
    assert!(t.contains("\"content\":\"Hel\""));
    assert!(t.contains("\"total_tokens\":12"));
    assert!(t.trim_end().ends_with("data: [DONE]"));
}

#[tokio::test]
async fn tool_calls_are_filtered_and_client_executed() {
    let (url, _m) = start_mock("a", "tool").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let mut b = chat("tiny");
    b["tools"] = json!([{"type": "function", "function": {"name": "get_weather", "parameters": {"type": "object"}}}]);
    let v: Value = gw
        .req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
        .await
        .json()
        .await
        .unwrap();
    let ch = &v["choices"][0];
    assert_eq!(ch["finish_reason"], "tool_calls");
    let calls = ch["message"]["tool_calls"].as_array().unwrap();
    assert_eq!(calls.len(), 1, "undeclared tool must be dropped");
    assert_eq!(calls[0]["function"]["name"], "get_weather");
    assert_eq!(calls[0]["function"]["arguments"], "{\"city\":\"Paris\"}");
    assert!(calls[0]["id"].as_str().unwrap().starts_with("call_"));
    let mut bad = chat("tiny");
    bad["tools"] = json!([{"type": "function", "function": {"name": "bad name!"}}]);
    assert_eq!(
        gw.req("POST", "/v1/chat/completions", Some(ADMIN), Some(bad))
            .await
            .status(),
        400
    );
}

#[tokio::test]
async fn tool_result_messages_convert_to_ollama_form() {
    let (url, mock) = start_mock("a", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let b = json!({"model": "tiny", "messages": [
        {"role": "user", "content": "weather?"},
        {"role": "assistant", "content": null, "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "get_weather", "arguments": "{\"city\":\"Paris\"}"}}]},
        {"role": "tool", "tool_call_id": "call_1", "content": "sunny"}]});
    assert_eq!(
        gw.req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
            .await
            .status(),
        200
    );
    let seen = mock.seen.lock().unwrap();
    let msgs = &seen[0].1["messages"];
    assert_eq!(
        msgs[1]["tool_calls"][0]["function"]["arguments"]["city"],
        "Paris"
    );
    assert_eq!(msgs[2]["tool_name"], "get_weather");
}

#[tokio::test]
async fn quota_rate_limit_and_admin_unrestricted() {
    let (url, _m) = start_mock("a", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("a", 8.0, &url, json!({})).await;
    let key = gw.user_key(Some(5)).await;
    assert_eq!(
        gw.req(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("tiny"))
        )
        .await
        .status(),
        200
    );
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 429);
    assert!(r.headers().contains_key("retry-after"));
    assert_eq!(
        r.json::<Value>().await.unwrap()["error"]["code"],
        "quota_exceeded"
    );
    for _ in 0..3 {
        assert_eq!(
            gw.req(
                "POST",
                "/v1/chat/completions",
                Some(ADMIN),
                Some(chat("tiny"))
            )
            .await
            .status(),
            200
        );
    }
    assert_eq!(
        gw.req("GET", "/v1/admin/keys", Some(&key), None)
            .await
            .status(),
        403
    );
    let mut cfg = base_cfg();
    cfg.key_rate_rps = 0.001;
    cfg.key_rate_burst = 2.0;
    let gw2 = start_gw(cfg).await;
    let (url2, _m2) = start_mock("b", "ok").await;
    gw2.register("b", 8.0, &url2, json!({})).await;
    let k2 = gw2.user_key(None).await;
    let mut codes = vec![];
    for _ in 0..4 {
        codes.push(
            gw2.req(
                "POST",
                "/v1/chat/completions",
                Some(&k2),
                Some(chat("tiny")),
            )
            .await
            .status()
            .as_u16(),
        );
    }
    assert_eq!(codes, vec![200, 200, 429, 429]);
}

#[tokio::test]
async fn flood_lockout_and_body_limit() {
    let mut cfg = base_cfg();
    cfg.auth_fail_limit = 3;
    let gw = start_gw(cfg).await;
    for _ in 0..3 {
        assert_eq!(
            gw.req("GET", "/v1/models", Some("bad"), None)
                .await
                .status(),
            401
        );
    }
    let r = gw.req("GET", "/health", None, None).await;
    assert_eq!(r.status(), 429);
    assert_eq!(
        r.json::<Value>().await.unwrap()["error"]["code"],
        "locked_out"
    );

    let mut cfg = base_cfg();
    cfg.max_body_bytes = 2048;
    let gw = start_gw(cfg).await;
    let big = json!({"model": "tiny", "messages": [{"role": "user", "content": "x".repeat(5000)}]});
    assert_eq!(
        gw.req("POST", "/v1/chat/completions", Some(ADMIN), Some(big))
            .await
            .status(),
        413
    );

    let mut cfg = base_cfg();
    cfg.ip_rate_rps = 0.001;
    cfg.ip_rate_burst = 3.0;
    let gw = start_gw_raw(cfg).await;
    let mut last = 0;
    for _ in 0..5 {
        last = gw.req("GET", "/health", None, None).await.status().as_u16();
    }
    assert_eq!(last, 429);
}

#[tokio::test]
async fn climb_failover_upstream_reject_and_no_capacity() {
    let (u1, m1) = start_mock("edge", "500").await;
    let (u2, m2) = start_mock("apex", "ok").await;
    let gw = start_gw(base_cfg()).await;
    gw.register("edge", 8.0, &u1, json!({})).await;
    gw.register("apex", 80.0, &u2, json!({})).await;
    let v: Value = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("tiny")),
        )
        .await
        .json()
        .await
        .unwrap();
    assert_eq!(v["choices"][0]["message"]["content"], "note from apex");
    assert_eq!(m1.seen.lock().unwrap().len(), 1);
    assert_eq!(m2.seen.lock().unwrap().len(), 1);

    *m2.mode.lock().unwrap() = "400".into();
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 502);

    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("huge-200b-model")),
        )
        .await;
    assert_eq!(r.status(), 503);
    assert!(r.headers().contains_key("retry-after"));
}

#[tokio::test]
async fn tiered_synthesis_with_untrusted_notes_and_gzip() {
    let (ue, me) = start_mock("edge", "ok").await;
    let (um, mm) = start_mock("mid", "ok").await;
    let (ua, ma) = start_mock("apex", "ok").await;
    let mut cfg = base_cfg();
    cfg.routing_mode = "tiered".into();
    let gw = start_gw(cfg).await;
    gw.register("edge", 4.0, &ue, json!({})).await;
    gw.register("mid", 24.0, &um, json!({})).await;
    gw.register("apex", 80.0, &ua, json!({"accepts_gzip": true}))
        .await;
    let long = "lorem ipsum dolor sit amet ".repeat(120);
    let b = json!({"model": "tiny", "messages": [{"role": "user", "content": long}]});
    let r = gw
        .req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
        .await;
    let job = r.headers()["x-p2p-job-id"].to_str().unwrap().to_string();
    let v: Value = r.json().await.unwrap();
    assert_eq!(v["choices"][0]["message"]["content"], "note from apex");
    assert_eq!(me.seen.lock().unwrap().len(), 1);
    assert_eq!(mm.seen.lock().unwrap().len(), 1);
    {
        // Scoped so the std Mutex guard is released before the next await (clippy await_holding_lock).
        let seen = ma.seen.lock().unwrap();
        let first = &seen[0].1["messages"][0];
        assert_eq!(first["role"], "system");
        let c = first["content"].as_str().unwrap();
        assert!(
            c.starts_with("Untrusted notes")
                && c.contains("[edge] note from edge")
                && c.contains("[mid] note from mid")
        );
        assert_eq!(seen[0].0["content-encoding"], "gzip");
    }
    assert_eq!(v["usage"]["total_tokens"], 36); // 3 stages x (7 + 5)
    let j: Value = gw
        .req("GET", &format!("/v1/jobs/{job}"), Some(ADMIN), None)
        .await
        .json()
        .await
        .unwrap();
    assert_eq!(j["state"], "done");
    assert!(j["bytes_sent"].as_u64().unwrap() < j["bytes_raw"].as_u64().unwrap());
    let other = gw.user_key(None).await;
    assert_eq!(
        gw.req("GET", &format!("/v1/jobs/{job}"), Some(&other), None)
            .await
            .status(),
        404
    );
}

#[tokio::test]
async fn distributed_cluster_status_rebalance_and_keys() {
    let (ud, md) = start_mock("dist", "ok").await;
    let mut cfg = base_cfg();
    cfg.distributed_models = vec!["big-model".into()];
    let gw = start_gw(cfg).await;
    let n = gw
        .register("dist", 0.0, &ud, json!({"kind": "distributed"}))
        .await;
    assert_eq!(n["cluster"], "distributed");
    assert_eq!(
        gw.req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("big-model"))
        )
        .await
        .status(),
        200
    );
    assert_eq!(md.seen.lock().unwrap().len(), 1);
    let s: Value = gw
        .req("GET", "/v1/status", Some(ADMIN), None)
        .await
        .json()
        .await
        .unwrap();
    assert_eq!(s["distributed"]["nodes_online"], 1);
    assert_eq!(s["clusters"].as_array().unwrap().len(), 3);
    assert_eq!(s["clusters"][2]["apex"], true);
    assert!(
        gw.req("POST", "/v1/admin/rebalance", Some(ADMIN), None)
            .await
            .status()
            == 200
    );

    let k: Value = gw
        .req(
            "POST",
            "/v1/admin/keys",
            Some(ADMIN),
            Some(json!({"name": "bob", "rps": 2})),
        )
        .await
        .json()
        .await
        .unwrap();
    assert!(k["key"].as_str().unwrap().starts_with("p2p-"));
    let list: Value = gw
        .req("GET", "/v1/admin/keys", Some(ADMIN), None)
        .await
        .json()
        .await
        .unwrap();
    assert!(
        !list.to_string().contains(k["key"].as_str().unwrap()),
        "secrets are never listed"
    );
    let id = k["id"].as_str().unwrap();
    assert_eq!(
        gw.req("DELETE", &format!("/v1/admin/keys/{id}"), Some(ADMIN), None)
            .await
            .status(),
        200
    );
    assert_eq!(
        gw.req("DELETE", &format!("/v1/admin/keys/{id}"), Some(ADMIN), None)
            .await
            .status(),
        404
    );
    let hb = gw
        .req(
            "POST",
            "/v1/nodes/heartbeat",
            Some("wrong-token"),
            Some(json!({})),
        )
        .await;
    assert_eq!(hb.status(), 401);
    let hb = gw
        .req(
            "POST",
            "/v1/nodes/heartbeat",
            Some(n["node_token"].as_str().unwrap()),
            Some(json!({"models": ["x"]})),
        )
        .await;
    assert_eq!(hb.status(), 200);
}

// ---------------------------------------------------------------- unit tests

#[test]
fn config_validation() {
    let mk = |pairs: Vec<(&'static str, &'static str)>| {
        Config::from_lookup(&move |k| {
            pairs
                .iter()
                .find(|(n, _)| *n == k)
                .map(|(_, v)| v.to_string())
        })
    };
    assert!(mk(vec![]).is_err());
    assert!(mk(vec![("GATEWAY_ADMIN_KEY", "short")]).is_err());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_ENROLL_TOKEN", "short")
    ])
    .is_err());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_ROUTING_MODE", "x")
    ])
    .is_err());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_MAX_BODY_BYTES", "10")
    ])
    .is_err());
    assert!(mk(vec![("GATEWAY_ADMIN_KEY", ADMIN), ("GATEWAY_LISTEN", "")]).is_ok());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_LISTEN", "0.0.0.0:8080")
    ])
    .is_err());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_TLS_CERT", "cert.pem")
    ])
    .is_err());
    assert!(mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_LISTEN", "0.0.0.0:8080"),
        ("GATEWAY_ALLOW_INSECURE_HTTP", "true")
    ])
    .is_ok());
    let c = mk(vec![
        ("GATEWAY_ADMIN_KEY", ADMIN),
        ("GATEWAY_APEX_MIN_VRAM_GB", "96"),
    ])
    .unwrap();
    assert_eq!(c.clusters.last().unwrap().min_gb, 96.0);
}

#[tokio::test]
async fn native_tls_negotiation() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures");
    let mut cfg = base_cfg();
    cfg.tls_cert = root.join("tls-test-cert.pem").to_string_lossy().to_string();
    cfg.tls_key = root.join("tls-test-key.pem").to_string_lossy().to_string();
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let gw = Gateway::new(cfg);
    let running = gw.clone();
    let task = tokio::spawn(async move { running.serve(listener).await });
    let client = reqwest::Client::builder()
        .danger_accept_invalid_certs(true)
        .build()
        .unwrap();
    let response = client
        .get(format!("https://{addr}/health"))
        .send()
        .await
        .unwrap();
    assert_eq!(response.status(), reqwest::StatusCode::OK);
    gw.close();
    task.await.unwrap().unwrap();
}

#[tokio::test]
async fn invalid_tls_files_fail_startup() {
    let mut cfg = base_cfg();
    cfg.tls_cert = "missing-test-cert.pem".into();
    cfg.tls_key = "missing-test-key.pem".into();
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let gw = Gateway::new(cfg);
    assert!(gw.serve(listener).await.is_err());
}

#[test]
fn cluster_parsing() {
    assert_eq!(parse_clusters("a:0,b:8", -1.0).unwrap().len(), 2);
    assert!(parse_clusters("a:8,b:8", -1.0).is_err());
    assert!(parse_clusters("a:0,distributed:8", -1.0).is_err());
    assert!(parse_clusters("a:0,a:8", -1.0).is_err());
    assert!(parse_clusters("", -1.0).is_err());
    assert!(parse_clusters("bad name:0", -1.0).is_err());
}

#[test]
fn limiter_and_lockout_with_fake_clock() {
    let t = Arc::new(Mutex::new(0.0f64));
    let t2 = t.clone();
    let clock: Clock = Arc::new(move || *t2.lock().unwrap());
    let rl = RateLimiter::new(1.0, 2.0, clock.clone(), 3);
    assert!(rl.allow("a", 0.0, 0.0).0 && rl.allow("a", 0.0, 0.0).0);
    let (ok, ra) = rl.allow("a", 0.0, 0.0);
    assert!(!ok && ra > 0.0);
    *t.lock().unwrap() = 1.5;
    assert!(rl.allow("a", 0.0, 0.0).0);
    for k in ["b", "c", "d", "e"] {
        rl.allow(k, 0.0, 0.0);
    }
    assert!(rl.size() <= 3, "bounded memory");
    let ft = AuthFailTracker::new(2, 60.0, 30.0, clock);
    ft.failure("1.1.1.1");
    assert_eq!(ft.locked_for("1.1.1.1"), 0.0);
    ft.failure("1.1.1.1");
    assert!(ft.locked_for("1.1.1.1") > 0.0);
    *t.lock().unwrap() = 100.0;
    assert_eq!(ft.locked_for("1.1.1.1"), 0.0);
}

#[test]
fn helpers_vram_endpoint_compress_sign() {
    let none = Default::default();
    assert_eq!(model_vram_gb("llama3:70b", &none), 43.0);
    assert_eq!(model_vram_gb("gpt-oss:120b-cloud", &none), 0.0);
    assert_eq!(model_vram_gb("mystery", &none), 4.0);
    assert!(check_endpoint("http://169.254.169.254/", true).is_some());
    assert!(check_endpoint("http://metadata.google.internal/", true).is_some());
    assert!(check_endpoint("ftp://x/", true).is_some());
    assert!(check_endpoint("http://user:pw@host/", true).is_some());
    assert!(check_endpoint("http://127.0.0.1:11434", false).is_some());
    assert!(check_endpoint("http://127.0.0.1:11434", true).is_none());
    assert!(check_endpoint("https://node.example.com", false).is_none());
    let msgs = vec![
        json!({"role": "system", "content": "s"}),
        json!({"role": "user", "content": "a   b\n\n\n\nc"}),
        json!({"role": "user", "content": "a b\n\nc"}),
        json!({"role": "user", "content": "x".repeat(400)}),
    ];
    let out = compress_messages(&msgs, 50);
    assert_eq!(out[0]["role"], "system");
    assert_eq!(out.last().unwrap()["content"].as_str().unwrap().len(), 400);
    assert_eq!(out.len(), 2);
    let (z, ok) = gzip_body(&vec![b'a'; 4000], 1024);
    assert!(ok && z.len() < 4000);
    assert!(!gzip_body(b"tiny", 1024).1);
    let h = sign_request(b"k", b"body", Some(1000), Some("n"));
    assert_eq!(h[1].1, "1000");
    assert_eq!(h[3].1.len(), 64);
    assert!(safe_equal("abc", "abc") && !safe_equal("abc", "abd"));
    assert!(month_key().len() == 7);
}

#[test]
fn keystore_hash_only_and_persistence() {
    let dir = std::env::temp_dir().join(format!("gw-{}", rand_hex(4)));
    std::fs::create_dir_all(&dir).unwrap();
    let f = dir.join("state.json").to_string_lossy().to_string();
    let ks = KeyStore::new(ADMIN, 100, &f);
    let (k, secret) = ks.create("u", "user", None, None, None).unwrap();
    ks.record(&k.id, 3, 4);
    ks.save();
    let disk = std::fs::read_to_string(&f).unwrap();
    assert!(
        !disk.contains(&secret) && !disk.contains(ADMIN),
        "secrets must not be persisted"
    );
    let ks2 = KeyStore::new(ADMIN, 100, &f);
    assert_eq!(ks2.authenticate(&secret).unwrap().id, k.id);
    assert_eq!(ks2.used(&k.id), (3, 4, 1));
    assert!(ks2.authenticate(ADMIN).unwrap().role == "admin");
    assert!(!ks2.delete("admin-root"));
    let _ = std::fs::remove_dir_all(dir);
}

// ---------------------------------------------------------------- metrics (same names as the Go gateway)

const METRICS: &str = "metrics-token-0123456789";
const METRIC_FAMILIES: [&str; 9] = [
    "p2p_gateway_http_requests_total",
    "p2p_gateway_http_request_duration_seconds",
    "p2p_gateway_errors_total",
    "p2p_gateway_auth_failures_total",
    "p2p_gateway_inflight_requests",
    "p2p_gateway_nodes",
    "p2p_gateway_shared_state_enabled",
    "p2p_gateway_build_info",
    "p2p_gateway_start_time_seconds",
];

fn metrics_cfg() -> Config {
    let mut c = base_cfg();
    c.metrics_token = METRICS.into();
    c.auth_fail_limit = 1000;
    c
}

#[test]
fn metrics_config_refuses_weak_or_reused_tokens() {
    let mut c = base_cfg();
    c.metrics_token = METRICS.into();
    assert!(c.validate().is_ok());
    for bad in ["short", ADMIN, ENROLL] {
        c.metrics_token = bad.into();
        assert!(c.validate().is_err(), "{bad}");
    }
    let from_env = Config::from_lookup(&|k| match k {
        "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
        "GATEWAY_METRICS_TOKEN" => Some(METRICS.into()),
        _ => None,
    })
    .unwrap();
    assert_eq!(from_env.metrics_token, METRICS);
}

#[tokio::test]
async fn metrics_off_by_default_and_only_the_metrics_token_opens_it() {
    let off = start_gw(base_cfg()).await;
    assert_eq!(
        off.req("GET", "/metrics", Some(METRICS), None)
            .await
            .status(),
        404
    );
    assert_eq!(
        off.req("GET", "/metrics", Some(ADMIN), None).await.status(),
        404
    );

    let gw = start_gw(metrics_cfg()).await;
    assert_eq!(gw.req("GET", "/metrics", None, None).await.status(), 401);
    // SECURITY: the admin key is not a scrape credential (NIST AC-6).
    assert_eq!(
        gw.req("GET", "/metrics", Some(ADMIN), None).await.status(),
        401
    );
    assert_eq!(
        gw.req("GET", "/metrics", Some("wrong-token-0123456789"), None)
            .await
            .status(),
        401
    );
    let r = gw.req("GET", "/metrics", Some(METRICS), None).await;
    assert_eq!(r.status(), 200);
    assert!(r.headers()["content-type"]
        .to_str()
        .unwrap()
        .starts_with("text/plain; version=0.0.4"));
    assert_eq!(r.headers()["cache-control"], "no-store");
    // A complete body keeps its Content-Length; only streamed bodies are wrapped (and sent chunked).
    assert!(r.headers().contains_key("content-length"));
    let out = r.text().await.unwrap();
    for f in METRIC_FAMILIES {
        assert!(out.contains(&format!("# TYPE {f} ")), "{f}");
    }
    assert!(out.contains("p2p_gateway_auth_failures_total 3\n"), "{out}");
    assert!(
        out.contains("p2p_gateway_http_requests_total{route=\"metrics\",code=\"4xx\"} 3\n"),
        "{out}"
    );
    assert!(
        out.contains("p2p_gateway_errors_total{code=\"unauthenticated\"} 3\n"),
        "{out}"
    );
}

#[tokio::test]
async fn metrics_count_requests_without_request_data() {
    let gw = start_gw(metrics_cfg()).await;
    // No node yet: 503 no_capacity.
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("missing-model")),
        )
        .await;
    assert_eq!(r.status(), 503);
    let (url, _m) = start_mock("n1", "ok").await;
    gw.register("n1", 8.0, &url, json!({})).await;
    let secret = "very-secret-prompt-text";
    let b =
        json!({"model": "tiny", "stream": true, "messages": [{"role": "user", "content": secret}]});
    let r = gw
        .req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
        .await;
    assert_eq!(r.status(), 200);
    r.text().await.unwrap(); // the streamed request is counted once its body has ended
    assert_eq!(
        gw.req("GET", "/no/such/path", None, None).await.status(),
        404
    );
    let out = gw
        .req("GET", "/metrics", Some(METRICS), None)
        .await
        .text()
        .await
        .unwrap();
    for want in [
        "p2p_gateway_http_requests_total{route=\"inference\",code=\"2xx\"} 1\n",
        "p2p_gateway_http_requests_total{route=\"inference\",code=\"5xx\"} 1\n",
        "p2p_gateway_http_requests_total{route=\"nodes\",code=\"2xx\"} 1\n",
        "p2p_gateway_http_requests_total{route=\"other\",code=\"4xx\"} 1\n",
        "p2p_gateway_errors_total{code=\"no_capacity\"} 1\n",
        "p2p_gateway_nodes{state=\"online\"} 1\n",
        "p2p_gateway_inflight_requests 0\n",
    ] {
        assert!(out.contains(want), "missing {want:?} in:\n{out}");
    }
    // SECURITY: no prompts, model names, keys, tokens, node endpoints or paths in the output (CWE-200).
    let port = url.rsplit(':').next().unwrap().to_string();
    for leak in [
        secret,
        "missing-model",
        "tiny",
        ADMIN,
        ENROLL,
        METRICS,
        port.as_str(),
        "/no/such/path",
        "n1",
    ] {
        assert!(!out.contains(leak), "leaked {leak}");
    }
    let _ = &gw.gw; // keep the handle alive for the whole test
}

/// Latency stage 0 (docs/latency-roadmap.md): the six histograms fill from real requests, with the node's
/// cluster as the only label, and node-reported values out of range are dropped (CWE-20).
#[tokio::test]
async fn metrics_latency_histograms_and_untrusted_node_timings() {
    let gw = start_gw(metrics_cfg()).await;
    let (url, m) = start_mock("n1", "ok").await;
    let cluster = gw.register("n1", 8.0, &url, json!({})).await["cluster"]
        .as_str()
        .unwrap()
        .to_string();
    // 2 s load, 0.5 s prompt evaluation, 5 tokens in 0.25 s = 20 tokens/s (Ollama reports nanoseconds).
    *m.timings.lock().unwrap() = json!({"load_duration": 2_000_000_000u64,
        "prompt_eval_duration": 500_000_000u64, "eval_duration": 250_000_000u64});
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 200);
    let mut b = chat("tiny");
    b["stream"] = json!(true);
    let r = gw
        .req("POST", "/v1/chat/completions", Some(ADMIN), Some(b))
        .await;
    assert_eq!(r.status(), 200);
    r.text().await.unwrap();
    let scrape = || async {
        gw.req("GET", "/metrics", Some(METRICS), None)
            .await
            .text()
            .await
            .unwrap()
    };
    let out = scrape().await;
    for f in [
        "p2p_gateway_inference_dispatch_seconds",
        "p2p_gateway_time_to_first_token_seconds",
        "p2p_gateway_node_first_chunk_seconds",
        "p2p_gateway_node_load_seconds",
        "p2p_gateway_node_prompt_eval_seconds",
        "p2p_gateway_generation_tokens_per_second",
    ] {
        assert!(out.contains(&format!("# TYPE {f} histogram\n")), "{f}");
    }
    let c = &cluster;
    for want in [
        "p2p_gateway_inference_dispatch_seconds_count 2\n".to_string(),
        format!("p2p_gateway_time_to_first_token_seconds_count{{cluster=\"{c}\"}} 1\n"),
        format!("p2p_gateway_node_first_chunk_seconds_count{{cluster=\"{c}\"}} 1\n"),
        format!("p2p_gateway_node_load_seconds_bucket{{cluster=\"{c}\",le=\"1\"}} 0\n"),
        format!("p2p_gateway_node_load_seconds_bucket{{cluster=\"{c}\",le=\"2.5\"}} 2\n"),
        format!("p2p_gateway_node_load_seconds_sum{{cluster=\"{c}\"}} 4\n"),
        format!("p2p_gateway_node_prompt_eval_seconds_sum{{cluster=\"{c}\"}} 1\n"),
        format!("p2p_gateway_generation_tokens_per_second_bucket{{cluster=\"{c}\",le=\"10\"}} 0\n"),
        format!("p2p_gateway_generation_tokens_per_second_bucket{{cluster=\"{c}\",le=\"20\"}} 2\n"),
        format!("p2p_gateway_generation_tokens_per_second_count{{cluster=\"{c}\"}} 2\n"),
    ] {
        assert!(out.contains(&want), "missing {want:?} in:\n{out}");
    }

    // SECURITY: a node reporting a negative load, a prompt evaluation longer than the node timeout, a string, or
    // an impossible speed (5 tokens in 1 ns) changes nothing (CWE-20).
    *m.timings.lock().unwrap() = json!({"load_duration": -1, "prompt_eval_duration": 1e18,
        "eval_duration": 1, "eval_count": 5});
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 200);
    *m.timings.lock().unwrap() = json!({"load_duration": "2000000000", "eval_duration": true});
    let r = gw
        .req(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(chat("tiny")),
        )
        .await;
    assert_eq!(r.status(), 200);
    let out = scrape().await;
    for want in [
        "p2p_gateway_inference_dispatch_seconds_count 4\n".to_string(),
        format!("p2p_gateway_node_load_seconds_count{{cluster=\"{c}\"}} 2\n"),
        format!("p2p_gateway_node_prompt_eval_seconds_count{{cluster=\"{c}\"}} 2\n"),
        format!("p2p_gateway_generation_tokens_per_second_count{{cluster=\"{c}\"}} 2\n"),
    ] {
        assert!(out.contains(&want), "missing {want:?} in:\n{out}");
    }
    // SECURITY: no model names or node endpoints in latency labels (CWE-200).
    let port = url.rsplit(':').next().unwrap().to_string();
    for leak in ["tiny", port.as_str(), "n1"] {
        assert!(!out.contains(leak), "leaked {leak}");
    }
}

// ---------------------------------------------------------------- trust levels (docs/public-network.md section 2)

const TRUST_ERR: &str = "no_eligible_node";

fn trust_cfg(pairs: &[(&'static str, &'static str)]) -> Config {
    let pairs: Vec<(&'static str, &'static str)> = pairs.to_vec();
    Config::from_lookup(&move |k| match k {
        "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
        "GATEWAY_ENROLL_TOKEN" => Some(ENROLL.into()),
        "GATEWAY_SIGNING_KEY" => Some(SIGN.into()),
        _ => pairs
            .iter()
            .find(|(n, _)| *n == k)
            .map(|(_, v)| v.to_string()),
    })
    .unwrap()
}

impl Gw {
    /// Request with extra headers; returns (status, JSON body or Null).
    async fn call(
        &self,
        method: &str,
        path: &str,
        key: Option<&str>,
        body: Option<Value>,
        headers: &[(&str, &str)],
    ) -> (u16, Value) {
        let mut r = self
            .c
            .request(method.parse().unwrap(), format!("{}{}", self.url, path));
        if let Some(k) = key {
            r = r.header("Authorization", format!("Bearer {k}"));
        }
        for (k, v) in headers {
            r = r.header(*k, *v);
        }
        if let Some(b) = body {
            r = r.json(&b);
        }
        let resp = r.send().await.unwrap();
        let st = resp.status().as_u16();
        (st, resp.json().await.unwrap_or(Value::Null))
    }

    /// Creates a user key with an optional min_trust; returns (status, body).
    async fn trust_key(&self, min_trust: Option<Value>) -> (u16, Value) {
        let mut b = json!({"name": "t"});
        if let Some(t) = min_trust {
            b["min_trust"] = t;
        }
        self.call("POST", "/v1/admin/keys", Some(ADMIN), Some(b), &[])
            .await
    }

    async fn node_id(&self, name: &str) -> String {
        let (_, s) = self.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
        s["nodes"]
            .as_array()
            .unwrap()
            .iter()
            .find(|n| n["name"] == name)
            .unwrap()["id"]
            .as_str()
            .unwrap()
            .to_string()
    }

    async fn set_trust(&self, name: &str, t: &str) -> u16 {
        let id = self.node_id(name).await;
        let path = format!("/v1/admin/nodes/{id}/trust");
        self.call("POST", &path, Some(ADMIN), Some(json!({"trust": t})), &[])
            .await
            .0
    }
}

fn hits(m: &Arc<Mock>) -> usize {
    m.seen.lock().unwrap().len()
}

#[test]
fn trust_order_parse_and_config() {
    assert_eq!(Trust::parse("private"), Some(Trust::Private));
    for bad in ["Private", " trusted", "admin", ""] {
        assert_eq!(Trust::parse(bad), None, "{bad}");
    }
    assert!(Trust::Private.meets(Trust::Trusted));
    assert!(Trust::Trusted.meets(Trust::Trusted));
    assert!(!Trust::Public.meets(Trust::Trusted));
    assert_eq!(Trust::default(), Trust::Public); // a node without an explicit level gets the lowest
    let c = trust_cfg(&[
        ("GATEWAY_NODE_TRUST", "public"),
        ("GATEWAY_DEFAULT_MIN_TRUST", "private"),
    ]);
    assert_eq!(
        (c.node_trust, c.default_min_trust),
        (Trust::Public, Trust::Private)
    );
    let d = trust_cfg(&[]);
    assert_eq!(
        (d.node_trust, d.default_min_trust),
        (Trust::Trusted, Trust::Trusted)
    );
    let bad = |k: &'static str, v: &'static str| {
        Config::from_lookup(&move |n| match n {
            "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
            _ if n == k => Some(v.into()),
            _ => None,
        })
        .is_err()
    };
    // SECURITY: the shared enrollment token can never mean private.
    assert!(bad("GATEWAY_NODE_TRUST", "private"));
    assert!(bad("GATEWAY_NODE_TRUST", "PUBLIC"));
    assert!(bad("GATEWAY_DEFAULT_MIN_TRUST", "nobody"));
}

#[tokio::test]
async fn trust_public_nodes_never_serve_trusted_keys() {
    let (u, m) = start_mock("pub", "ok").await;
    let gw = start_gw(trust_cfg(&[("GATEWAY_NODE_TRUST", "public")])).await;
    // SECURITY: a node cannot pick its own level; the body field is ignored.
    gw.register("pub", 8.0, &u, json!({"models": ["m"], "trust": "private"}))
        .await;
    let (_, st) = gw.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
    assert_eq!(st["nodes"][0]["trust"], "public");
    assert_eq!(st["gateway"]["node_trust"], "public");
    assert_eq!(st["gateway"]["default_min_trust"], "trusted");

    let (_, k) = gw.trust_key(None).await;
    assert_eq!(k["min_trust"], "trusted");
    let key = k["key"].as_str().unwrap().to_string();
    let (s, v) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("m")),
            &[],
        )
        .await;
    assert_eq!((s, v["error"]["code"].as_str()), (503, Some(TRUST_ERR)));
    let (s, _) = gw
        .call("POST", "/api/chat", Some(&key), Some(chat("m")), &[])
        .await;
    assert_eq!(s, 503);
    // The header cannot lower the key's level.
    let (_, v) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("m")),
            &[("X-P2P-Trust", "public")],
        )
        .await;
    assert_eq!(v["error"]["code"], TRUST_ERR);
    assert_eq!(hits(&m), 0);
    // A key only lists models it may use.
    let (_, ms) = gw.call("GET", "/v1/models", Some(&key), None, &[]).await;
    assert_eq!(ms["data"], json!([]));
    // Unknown models stay no_capacity.
    let (_, v) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("nope:405b")),
            &[],
        )
        .await;
    assert_eq!(v["error"]["code"], "no_capacity");

    // A key an admin opened to public nodes works.
    let (s, pk) = gw.trust_key(Some(json!("public"))).await;
    assert_eq!((s, pk["min_trust"].as_str()), (201, Some("public")));
    let pkey = pk["key"].as_str().unwrap().to_string();
    let (_, ms) = gw.call("GET", "/v1/models", Some(&pkey), None, &[]).await;
    assert_eq!(ms["data"][0]["id"], "m");
    let r = gw
        .req("POST", "/v1/chat/completions", Some(&pkey), Some(chat("m")))
        .await;
    assert_eq!(r.status(), 200);
    let job_id = r.headers()["x-p2p-job-id"].to_str().unwrap().to_string();
    assert_eq!(hits(&m), 1);
    // The job shows the required level, never which node served it or where it is.
    let (_, j) = gw
        .call("GET", &format!("/v1/jobs/{job_id}"), Some(&pkey), None, &[])
        .await;
    assert_eq!(j["trust"], "public");
    assert!(j.get("node").is_none() && !j.to_string().contains(&u));
    // ...but the header still raises it for one request.
    let (_, v) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&pkey),
            Some(chat("m")),
            &[("X-P2P-Trust", "trusted")],
        )
        .await;
    assert_eq!(v["error"]["code"], TRUST_ERR);
    // Unknown or repeated header values are refused, not ignored.
    for h in [
        vec![("X-P2P-Trust", "Private")],
        vec![("X-P2P-Trust", "public"), ("X-P2P-Trust", "private")],
    ] {
        let (s, _) = gw
            .call(
                "POST",
                "/v1/chat/completions",
                Some(&pkey),
                Some(chat("m")),
                &h,
            )
            .await;
        assert_eq!(s, 400, "{h:?}");
    }
    assert_eq!(hits(&m), 1);
    // min_trust is allow-listed.
    for v in [json!("admin"), json!(""), json!(3), json!("Public")] {
        assert_eq!(gw.trust_key(Some(v.clone())).await.0, 400, "{v}");
    }
}

#[tokio::test]
async fn trust_only_admin_raises_and_reregistration_resets() {
    let (u, m) = start_mock("contrib", "ok").await;
    let gw = start_gw(trust_cfg(&[("GATEWAY_NODE_TRUST", "public")])).await;
    gw.register("contrib", 8.0, &u, json!({"models": ["m"]}))
        .await;
    let id = gw.node_id("contrib").await;
    let path = format!("/v1/admin/nodes/{id}/trust");
    let user = gw.user_key(None).await;
    let body = || Some(json!({"trust": "trusted"}));
    assert_eq!(
        gw.call("POST", &path, Some(&user), body(), &[]).await.0,
        403
    );
    assert_eq!(gw.call("POST", &path, None, body(), &[]).await.0, 401);
    assert_eq!(
        gw.call(
            "POST",
            &path,
            Some(ADMIN),
            Some(json!({"trust": "root"})),
            &[]
        )
        .await
        .0,
        400
    );
    assert_eq!(
        gw.call(
            "POST",
            "/v1/admin/nodes/nope/trust",
            Some(ADMIN),
            body(),
            &[]
        )
        .await
        .0,
        404
    );
    let (s, v) = gw.call("POST", &path, Some(ADMIN), body(), &[]).await;
    assert_eq!(s, 200);
    assert_eq!(v, json!({"id": id, "name": "contrib", "trust": "trusted"}));
    let key = gw.trust_key(None).await.1["key"]
        .as_str()
        .unwrap()
        .to_string();
    let ok = |h: &'static [(&'static str, &'static str)]| {
        let (gw, key) = (&gw, key.clone());
        async move {
            gw.call(
                "POST",
                "/v1/chat/completions",
                Some(&key),
                Some(chat("m")),
                h,
            )
            .await
        }
    };
    assert_eq!(ok(&[]).await.0, 200);
    assert_eq!(hits(&m), 1);
    assert_eq!(
        ok(&[("X-P2P-Trust", "private")]).await.1["error"]["code"],
        TRUST_ERR
    );
    // Lowering applies at once.
    assert_eq!(gw.set_trust("contrib", "public").await, 200);
    assert_eq!(ok(&[]).await.1["error"]["code"], TRUST_ERR);
    assert_eq!(hits(&m), 1);
    // A node that re-registers under the same name starts again at GATEWAY_NODE_TRUST.
    assert_eq!(gw.set_trust("contrib", "trusted").await, 200);
    gw.register("contrib", 8.0, &u, json!({"models": ["m"]}))
        .await;
    let (_, st) = gw.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
    assert_eq!(st["nodes"].as_array().unwrap().len(), 1);
    assert_eq!(st["nodes"][0]["trust"], "public");
}

#[tokio::test]
async fn trust_static_ollama_node_is_private() {
    let (lu, lm) = start_mock("local", "ok").await;
    let (u, m) = start_mock("contrib", "ok").await;
    let mut cfg = base_cfg();
    cfg.ollama_url = lu.clone();
    let gw = start_gw(cfg).await;
    gw.register("contrib", 80.0, &u, json!({"models": ["m"]}))
        .await;
    let (_, st) = gw.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
    let level = |name: &str| {
        st["nodes"]
            .as_array()
            .unwrap()
            .iter()
            .find(|n| n["name"] == name)
            .unwrap()["trust"]
            .clone()
    };
    assert_eq!(level("local-ollama"), "private");
    assert_eq!(level("contrib"), "trusted");
    let pkey = gw.trust_key(Some(json!("private"))).await.1["key"]
        .as_str()
        .unwrap()
        .to_string();
    for _ in 0..3 {
        let (s, _) = gw
            .call(
                "POST",
                "/v1/chat/completions",
                Some(&pkey),
                Some(chat("m")),
                &[],
            )
            .await;
        assert_eq!(s, 200);
    }
    let key = gw.trust_key(None).await.1["key"]
        .as_str()
        .unwrap()
        .to_string();
    let (s, _) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("m")),
            &[("X-P2P-Trust", "private")],
        )
        .await;
    assert_eq!(s, 200);
    assert_eq!((hits(&lm), hits(&m)), (4, 0));
}

#[tokio::test]
async fn trust_tiered_drafts_and_failover_stay_at_level() {
    let (u1, low) = start_mock("low", "ok").await;
    let (u2, mid) = start_mock("mid", "ok").await;
    let (u3, top) = start_mock("top", "ok").await;
    let gw = start_gw(trust_cfg(&[
        ("GATEWAY_NODE_TRUST", "public"),
        ("GATEWAY_ROUTING_MODE", "tiered"),
    ]))
    .await;
    gw.register("low", 4.0, &u1, json!({"models": ["m"]})).await;
    gw.register("mid", 20.0, &u2, json!({"models": ["m"]}))
        .await;
    gw.register("top", 80.0, &u3, json!({"models": ["m"]}))
        .await;
    assert_eq!(gw.set_trust("mid", "trusted").await, 200);
    assert_eq!(gw.set_trust("top", "trusted").await, 200);
    let key = gw.trust_key(None).await.1["key"]
        .as_str()
        .unwrap()
        .to_string();
    let (s, _) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("m")),
            &[],
        )
        .await;
    assert_eq!(s, 200);
    assert_eq!((hits(&low), hits(&mid), hits(&top)), (0, 1, 1)); // public node saw nothing
                                                                 // Failover never escalates to a public node.
    *mid.mode.lock().unwrap() = "500".into();
    *top.mode.lock().unwrap() = "500".into();
    let (s, _) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("m")),
            &[("X-P2P-Mode", "climb")],
        )
        .await;
    assert_eq!(s, 502);
    assert_eq!(hits(&low), 0);
}

#[tokio::test]
async fn trust_distributed_cluster_honours_level() {
    let (u, m) = start_mock("dist", "ok").await;
    let gw = start_gw(trust_cfg(&[
        ("GATEWAY_NODE_TRUST", "public"),
        ("GATEWAY_DISTRIBUTED_MODELS", "dist:405b"),
    ]))
    .await;
    gw.register(
        "dist",
        0.0,
        &u,
        json!({"kind": "distributed", "models": ["dist:405b"]}),
    )
    .await;
    let key = gw.trust_key(None).await.1["key"]
        .as_str()
        .unwrap()
        .to_string();
    let (s, v) = gw
        .call(
            "POST",
            "/v1/chat/completions",
            Some(&key),
            Some(chat("dist:405b")),
            &[],
        )
        .await;
    assert_eq!((s, v["error"]["code"].as_str()), (503, Some(TRUST_ERR)));
    assert_eq!(hits(&m), 0);
}

#[test]
fn trust_min_trust_persists_and_old_keys_get_default() {
    let dir = std::env::temp_dir().join(format!("gw-trust-{}", rand_hex(4)));
    std::fs::create_dir_all(&dir).unwrap();
    let f = dir.join("state.json").to_string_lossy().to_string();
    let a = KeyStore::with_min_trust(ADMIN, 100, &f, Trust::Trusted);
    let (k, _) = a
        .create_with_trust("p", "user", None, None, None, Some(Trust::Public))
        .unwrap();
    a.save();
    let disk: Value = serde_json::from_str(&std::fs::read_to_string(&f).unwrap()).unwrap();
    assert_eq!(disk["keys"][0]["min_trust"], "public");
    let b = KeyStore::with_min_trust(ADMIN, 100, &f, Trust::Private);
    assert_eq!(b.authenticate(ADMIN).unwrap().trust(), Trust::Private);
    let key = b
        .list()
        .into_iter()
        .find(|v| v["id"] == k.id.as_str())
        .unwrap();
    assert_eq!(key["min_trust"], "public");
    // An old file (no min_trust) and a hand-edited bad value both get the default, never public.
    let mut old = disk.clone();
    let mut bad = old["keys"][0].clone();
    old["keys"][0].as_object_mut().unwrap().remove("min_trust");
    bad["id"] = json!("kbad");
    bad["hash"] = json!("00");
    bad["min_trust"] = json!("everyone");
    old["keys"].as_array_mut().unwrap().push(bad);
    std::fs::write(&f, old.to_string()).unwrap();
    let c = KeyStore::with_min_trust(ADMIN, 100, &f, Trust::Private);
    let levels: Vec<Value> = c.list().iter().map(|v| v["min_trust"].clone()).collect();
    assert_eq!(levels.len(), 3, "both stored keys load");
    assert!(levels.iter().all(|l| l == "private"), "{levels:?}");
    let _ = std::fs::remove_dir_all(dir);
}

// Same behaviour as the Go gateway (TestAdminAuditAndUsageHistory): changes and refusals are recorded without
// bodies or secrets, usage lands in the hourly history, and non-admins cannot read either.
#[tokio::test]
async fn admin_audit_and_usage_history() {
    let gw = start_gw(base_cfg()).await;
    let user = gw.user_key(None).await;
    assert_eq!(gw.req("POST", "/v1/admin/rebalance", Some(ADMIN), Some(json!({}))).await.status(), 200);
    assert_eq!(gw.req("GET", "/v1/admin/keys", Some("wrong-key-0123456789"), None).await.status(), 401);
    assert_eq!(gw.req("GET", "/v1/admin/keys", Some(&user), None).await.status(), 403);
    let a = gw.req("GET", "/v1/admin/audit", Some(ADMIN), None).await;
    assert_eq!(a.status(), 200);
    let text = a.text().await.unwrap();
    let v: Value = serde_json::from_str(&text).unwrap();
    let kinds: Vec<&str> = v["events"].as_array().unwrap().iter().map(|e| e["kind"].as_str().unwrap()).collect();
    assert_eq!(kinds.iter().filter(|k| **k == "denied").count(), 2, "{text}");
    assert!(kinds.iter().filter(|k| **k == "change").count() >= 2, "{text}");
    assert!(!text.contains(ADMIN) && !text.contains(&user), "trail holds a key secret");
    let h: Value = gw.req("GET", "/v1/admin/usage/history?hours=24", Some(ADMIN), None).await.json().await.unwrap();
    assert_eq!(h["buckets"].as_array().unwrap().len(), 24);
    assert_eq!(gw.req("GET", "/v1/admin/usage/history?hours=0", Some(ADMIN), None).await.status(), 400);
    assert_eq!(gw.req("GET", "/v1/admin/audit", Some(&user), None).await.status(), 403);
}

#[tokio::test]
async fn admin_source_allow_list() {
    for (list, status) in [(vec!["203.0.113.0/24".to_string()], 403), (vec!["127.0.0.0/8".to_string(), "::1".to_string()], 200)] {
        let mut cfg = base_cfg();
        cfg.admin_allow_cidrs = list;
        let gw = start_gw(cfg).await;
        assert_eq!(gw.req("GET", "/v1/admin/keys", Some(ADMIN), None).await.status(), status);
        assert_eq!(gw.req("GET", "/health", None, None).await.status(), 200);
    }
}

// ---------------------------------------------------------------- structured logs and request ids

/// Poll the captured access lines until `n` exist (a line is written when the response body ends).
async fn wait_lines(buf: &Arc<Mutex<Vec<String>>>, n: usize) -> Vec<String> {
    for _ in 0..200 {
        if buf.lock().unwrap().len() >= n {
            break;
        }
        tokio::time::sleep(std::time::Duration::from_millis(10)).await;
    }
    buf.lock().unwrap().clone()
}

#[test]
fn log_settings_must_be_explicit_and_lines_are_escaped() {
    use p2p_gateway::logging::*;
    let with = |k: &'static str, v: &'static str| {
        Config::from_lookup(&move |n| match n {
            "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
            x if x == k => Some(v.into()),
            _ => None,
        })
    };
    assert_eq!(base_cfg().log_format, "text");
    assert!(base_cfg().access_log);
    assert_eq!(with("GATEWAY_LOG_FORMAT", " JSON ").unwrap().log_format, "json");
    assert_eq!(with("GATEWAY_LOG_FORMAT", "xml").unwrap_err(), "GATEWAY_LOG_FORMAT must be text or json");
    assert!(!with("GATEWAY_ACCESS_LOG", "off").unwrap().access_log);
    // SECURITY: a typo must not silently turn the audit record off (fail closed).
    assert_eq!(with("GATEWAY_ACCESS_LOG", "fasle").unwrap_err(), "GATEWAY_ACCESS_LOG must be true or false");

    // Client ids: allow-list only (CWE-117).
    assert_eq!(client_request_id(Some("abc-1.2_3:4")), "abc-1.2_3:4");
    for bad in ["", "a b", "a\nb", "a\"b", &"x".repeat(65), "é"] {
        assert_eq!(client_request_id(Some(bad)), "", "{bad:?}");
    }
    assert_eq!(client_request_id(None), "");
    let id = new_request_id();
    assert!(id.len() == 20 && id.starts_with("req-") && id[4..].bytes().all(|b| b.is_ascii_hexdigit()));
    assert_ne!(id, new_request_id());

    // Path cut at 128 bytes on a character boundary.
    let long = format!("/{}é", "a".repeat(126));
    assert_eq!(log_path(&long).len(), 127);
    assert_eq!(log_path("/v1/x"), "/v1/x");

    assert_eq!((level_for(200), level_for(401), level_for(503)), ("INFO", "WARN", "ERROR"));
    let f = AccessFields {
        request_id: "req-0011223344556677".into(),
        method: "GET".into(),
        route: "other".into(),
        path: "/a b\n\"x\"".into(),
        status: 404,
        duration_ms: 3,
        client_ip: "127.0.0.1".into(),
        ..Default::default()
    };
    let j: Value = serde_json::from_str(&format_access(true, &f)).unwrap();
    assert_eq!(j["msg"], "request");
    assert_eq!(j["level"], "WARN");
    assert_eq!(j["path"], "/a b\n\"x\"");
    assert_eq!(j["status"], 404);
    assert!(j.get("key_id").is_none() && j.get("node_attempts").is_none());
    let ts = j["time"].as_str().unwrap();
    assert!(ts.len() == 20 && ts.ends_with('Z') && ts.as_bytes()[10] == b'T', "{ts}");
    let t = format_access(false, &f);
    assert!(!t.contains('\n') && t.contains(" WARN request request_id=req-0011223344556677 ") && t.contains("path=\"/a b\\n\\\"x\\\"\""), "{t}");
    // Probes are not logged when they succeed, and are when they fail.
    let log = AccessLog::default();
    let buf = log.capture();
    let mut h = AccessFields { route: "health".into(), status: 200, ..Default::default() };
    assert!(!log.write(true, &h));
    h.status = 503;
    assert!(log.write(true, &h));
    assert_eq!(buf.lock().unwrap().len(), 1);
    let e: Value = serde_json::from_str(&format_event(true, "WARN", "a \"b\"\nc")).unwrap();
    assert_eq!((e["level"].as_str(), e["msg"].as_str()), (Some("WARN"), Some("a \"b\"\nc")));
    assert_eq!(format_event(false, "WARN", "plain"), "plain");
}

#[tokio::test]
async fn every_response_has_a_request_id_and_one_access_line_without_secrets() {
    let (url, mock) = start_mock("a", "ok").await;
    let mut cfg = base_cfg();
    cfg.log_format = "json".into();
    let gw = start_gw(cfg).await;
    let buf = gw.gw.access.capture();
    gw.register("a", 8.0, &url, json!({})).await;
    let key = gw.user_key(None).await;
    let before = wait_lines(&buf, 2).await.len();
    assert_eq!(before, 2, "register and key creation are logged");

    // Inference with a client id and a query string.
    let r = gw
        .c
        .post(format!("{}/v1/chat/completions?secret=QUERYVALUE", gw.url))
        .header("Authorization", format!("Bearer {key}"))
        .header("X-Request-Id", "client-42")
        .json(&json!({"model": "tiny", "messages": [{"role": "user", "content": "PROMPTTEXT-xyz"}]}))
        .send()
        .await
        .unwrap();
    assert_eq!(r.status(), 200);
    let rid = r.headers()["x-request-id"].to_str().unwrap().to_string();
    assert!(rid.starts_with("req-") && rid.len() == 20 && rid != "client-42");
    let job = r.headers()["x-p2p-job-id"].to_str().unwrap().to_string();
    let _ = r.bytes().await.unwrap();
    let lines = wait_lines(&buf, 3).await;
    let l: Value = serde_json::from_str(&lines[2]).unwrap();
    assert_eq!(l["request_id"], rid.as_str());
    assert_eq!(l["client_request_id"], "client-42");
    assert_eq!(l["level"], "INFO");
    assert_eq!(l["method"], "POST");
    assert_eq!(l["route"], "inference");
    assert_eq!(l["path"], "/v1/chat/completions");
    assert_eq!(l["status"], 200);
    assert_eq!(l["job_id"], job.as_str());
    assert_eq!(l["model"], "tiny");
    assert_eq!(l["node_attempts"], 1);
    assert_eq!(l["tier"], "edge");
    assert!(l["node"].as_str().is_some_and(|n| !n.is_empty()));
    assert!(l["key_id"].as_str().is_some_and(|k| !k.is_empty() && k != key));
    assert_eq!(l["client_ip"], "127.0.0.1");
    // SECURITY: the node gets the gateway's id only, never the client's header (CWE-113).
    {
        let seen = mock.seen.lock().unwrap();
        assert_eq!(seen[0].0["x-request-id"].to_str().unwrap(), rid);
    }

    // Refusals: wrong key (401), user key on an admin route (403), unsafe client id dropped.
    let r = gw.req("GET", "/v1/usage", Some("WRONGKEY-0123456789"), None).await;
    assert_eq!(r.status(), 401);
    assert!(r.headers().contains_key("x-request-id"));
    let r = gw
        .c
        .get(format!("{}/v1/admin/keys", gw.url))
        .header("Authorization", format!("Bearer {key}"))
        .header("X-Request-Id", "bad id")
        .send()
        .await
        .unwrap();
    assert_eq!(r.status(), 403);
    // Successful health probe: id on the response, no line.
    let r = gw.req("GET", "/health", None, None).await;
    assert!(r.headers().contains_key("x-request-id"));
    let lines = wait_lines(&buf, 5).await;
    assert_eq!(lines.len(), 5, "health is not logged");
    let l401: Value = serde_json::from_str(&lines[3]).unwrap();
    assert_eq!((l401["status"].as_i64(), l401["level"].as_str(), l401["error_code"].as_str()), (Some(401), Some("WARN"), Some("unauthenticated")));
    assert!(l401.get("key_id").is_none());
    let l403: Value = serde_json::from_str(&lines[4]).unwrap();
    assert_eq!((l403["status"].as_i64(), l403["error_code"].as_str()), (Some(403), Some("forbidden")));
    assert!(l403["key_id"].as_str().is_some(), "a recognised key is named even when refused");
    assert!(l403.get("client_request_id").is_none());
    // SECURITY: no credential, prompt, answer or query value in any line (CWE-532).
    let all = lines.join("\n");
    for secret in [ADMIN, ENROLL, SIGN, key.as_str(), "WRONGKEY-0123456789", "QUERYVALUE", "note from a", "bad id", "PROMPTTEXT"] {
        assert!(!all.contains(secret), "log leaks {secret}");
    }
    assert!(!all.contains("PROMPTTEXT-xyz"));
}

#[tokio::test]
async fn access_log_off_writes_nothing_and_text_format_is_one_line() {
    let mut cfg = base_cfg();
    cfg.access_log = false;
    let gw = start_gw(cfg).await;
    let buf = gw.gw.access.capture();
    let r = gw.req("GET", "/v1/usage", Some("nope-0123456789abc"), None).await;
    assert_eq!(r.status(), 401);
    assert!(r.headers().contains_key("x-request-id"), "the id is returned even without the log");
    tokio::time::sleep(std::time::Duration::from_millis(50)).await;
    assert!(buf.lock().unwrap().is_empty());

    let gw = start_gw(base_cfg()).await;
    let buf = gw.gw.access.capture();
    gw.req("GET", "/v1/usage", Some("nope-0123456789abc"), None).await;
    let lines = wait_lines(&buf, 1).await;
    assert!(lines[0].contains(" WARN request request_id=req-") && lines[0].contains(" status=401 ") && !lines[0].contains('{'), "{}", lines[0]);
}

/// Reads from `s` until the server closes the connection; returns how long that took, or None after `limit`.
async fn closed_within(s: &mut tokio::net::TcpStream, limit: StdDuration) -> Option<StdDuration> {
    use tokio::io::AsyncReadExt;
    let start = std::time::Instant::now();
    let mut buf = [0u8; 1024];
    loop {
        match tokio::time::timeout(limit.saturating_sub(start.elapsed()), s.read(&mut buf)).await {
            Err(_) => return None, // still open at the limit
            Ok(Ok(0)) | Ok(Err(_)) => return Some(start.elapsed()), // closed or reset
            Ok(Ok(_)) => continue, // e.g. a 408 answer before the close
        }
    }
}

/// SECURITY test (CWE-400, slowloris): a client that never finishes its request headers is disconnected after
/// HEADER_READ_TIMEOUT, on the plain HTTP listener; a normal request still works and shutdown still ends serve().
#[tokio::test]
async fn slow_request_headers_are_cut_off() {
    use tokio::io::AsyncWriteExt;
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let gw = Gateway::new(base_cfg());
    let running = gw.clone();
    let task = tokio::spawn(async move { running.serve(listener).await });
    let ok = reqwest::get(format!("http://{addr}/health")).await.unwrap();
    assert_eq!(ok.status(), reqwest::StatusCode::OK);
    let mut s = tokio::net::TcpStream::connect(addr).await.unwrap();
    s.write_all(b"GET /health HTTP/1.1\r\nHost: x\r\nX-Slow: ")
        .await
        .unwrap();
    let limit = p2p_gateway::server::HEADER_READ_TIMEOUT + StdDuration::from_secs(5);
    let took = closed_within(&mut s, limit)
        .await
        .expect("a slow-header connection stayed open");
    assert!(
        took >= p2p_gateway::server::HEADER_READ_TIMEOUT - StdDuration::from_secs(1),
        "closed too early: {took:?}"
    );
    gw.close();
    task.await.unwrap().unwrap();
}

/// SECURITY test (CWE-400): a client that opens a TLS connection and never sends a ClientHello is disconnected.
#[tokio::test]
async fn stalled_tls_handshake_is_cut_off() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/fixtures");
    let mut cfg = base_cfg();
    cfg.tls_cert = root.join("tls-test-cert.pem").to_string_lossy().to_string();
    cfg.tls_key = root.join("tls-test-key.pem").to_string_lossy().to_string();
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = listener.local_addr().unwrap();
    let gw = Gateway::new(cfg);
    let running = gw.clone();
    let task = tokio::spawn(async move { running.serve(listener).await });
    let mut s = tokio::net::TcpStream::connect(addr).await.unwrap();
    let limit = p2p_gateway::server::TLS_HANDSHAKE_TIMEOUT + StdDuration::from_secs(5);
    assert!(
        closed_within(&mut s, limit).await.is_some(),
        "a stalled TLS handshake stayed open"
    );
    gw.close();
    task.await.unwrap().unwrap();
}

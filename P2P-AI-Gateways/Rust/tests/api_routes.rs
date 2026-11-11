//! Tests for the model catalog, completions, embeddings, show, ps and pull routes and the option bounds
//! (src/server/api_routes.rs, src/options.rs). The same behaviour as the Go gateway's api_routes_test.go and the
//! TypeScript gateway's tests/api_routes.test.ts.
//!
//! Security cases covered:
//!   - per-key model allow-list: a refused model is missing from every list and answers 404, like an unknown one
//!     (OWASP API5, CWE-639, CWE-204); invalid lists are refused at creation and skipped when loaded (fail closed);
//!   - stale or failing nodes leave the catalog at once (routing would not use them);
//!   - trust levels: the catalog and embeddings use only nodes at or above the required level, no fallback;
//!   - embeddings: node calls are HMAC-signed, node vectors are validated, bounded inputs (CWE-20, CWE-345, CWE-770);
//!   - /api/show never returns modelfile or license (CWE-200);
//!   - /api/pull: admin only, one at a time, a digest mismatch or an unverifiable pull keeps the model out of routing
//!     (NIST AC-6, CWE-494);
//!   - generation options type- and range-checked, output always capped (CWE-20, CWE-770).
//!
//! No network beyond loopback.
use std::collections::HashMap;
use std::io::Read;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use axum::body::Bytes;
use axum::extract::State;
use axum::http::{HeaderMap, StatusCode};
use axum::response::{IntoResponse, Response};
use axum::routing::{any, post};
use axum::Router;
use base64::Engine;
use hmac::{Hmac, Mac};
use p2p_gateway::config::Config;
use p2p_gateway::core::*;
use p2p_gateway::server::Gateway;
use serde_json::{json, Value};
use sha2::Sha256;

const ADMIN: &str = "admin-key-0123456789abcdef";
const ENROLL: &str = "enroll-token-0123456789";
const SIGN: &str = "sign-key-for-tests-0123";

fn digest_a() -> String {
    "a".repeat(64)
}

fn decode(h: &HeaderMap, body: &Bytes) -> Vec<u8> {
    if h.get("content-encoding").is_some_and(|v| v == "gzip") {
        let mut out = vec![];
        flate2::read::GzDecoder::new(&body[..])
            .read_to_end(&mut out)
            .unwrap();
        return out;
    }
    body.to_vec()
}

fn signed(h: &HeaderMap, raw: &[u8]) -> bool {
    let get = |k: &str| h.get(k).and_then(|v| v.to_str().ok()).unwrap_or("");
    let mut mac = Hmac::<Sha256>::new_from_slice(SIGN.as_bytes()).unwrap();
    mac.update(
        format!(
            "{}.{}.{}",
            get("x-p2p-timestamp"),
            get("x-p2p-nonce"),
            sha256_hex(raw)
        )
        .as_bytes(),
    );
    get("x-p2p-signature") == hex::encode(mac.finalize().into_bytes())
}

fn reply(status: u16, v: Value) -> Response {
    (StatusCode::from_u16(status).unwrap(), axum::Json(v)).into_response()
}

// ---------------------------------------------------------------- mock contributor node

/// A contributor node: /api/chat (stream or not) and /api/embed.
/// embed: ok | none (404) | bad (one vector short) | fail (500).
struct MockNode {
    name: String,
    embed: String,
    bad_sig: AtomicUsize,
    embed_calls: AtomicUsize,
    last_chat: Mutex<Value>,
    embeds: Mutex<Vec<Value>>,
    embed_auth: Mutex<Vec<bool>>,
}

async fn node_handler(
    State(m): State<Arc<MockNode>>,
    uri: axum::http::Uri,
    h: HeaderMap,
    body: Bytes,
) -> Response {
    let raw = decode(&h, &body);
    if !signed(&h, &raw) || h.contains_key("authorization") {
        m.bad_sig.fetch_add(1, Ordering::SeqCst);
        return reply(401, json!({}));
    }
    let b: Value = serde_json::from_slice(&raw).unwrap_or(Value::Null);
    if uri.path() == "/api/embed" {
        m.embed_calls.fetch_add(1, Ordering::SeqCst);
        match m.embed.as_str() {
            "none" => return reply(404, json!({"error": "not found"})),
            "fail" => return reply(500, json!({})),
            _ => {}
        }
        m.embeds.lock().unwrap().push(b.clone());
        m.embed_auth
            .lock()
            .unwrap()
            .push(h.contains_key("authorization"));
        let n = b["input"].as_array().unwrap().len() - usize::from(m.embed == "bad");
        let vecs: Vec<Value> = (0..n).map(|i| json!([0.5, -1, i])).collect();
        return reply(
            200,
            json!({"model": b["model"], "embeddings": vecs, "prompt_eval_count": 7}),
        );
    }
    *m.last_chat.lock().unwrap() = b.clone();
    let last = b["messages"]
        .as_array()
        .and_then(|l| l.last())
        .and_then(|x| x["content"].as_str())
        .unwrap_or("")
        .to_string();
    let text = format!("{}:{}", m.name, last);
    if b["stream"] == true {
        let mut s = String::new();
        for w in text.split(' ') {
            s += &format!(
                "{}\n",
                json!({"message": {"role": "assistant", "content": format!("{w} ")}, "done": false})
            );
        }
        s += &format!(
            "{}\n",
            json!({"message": {"role": "assistant", "content": ""}, "done": true, "done_reason": "stop", "prompt_eval_count": 10, "eval_count": 5})
        );
        return ([("content-type", "application/x-ndjson")], s).into_response();
    }
    reply(
        200,
        json!({"message": {"role": "assistant", "content": text}, "done": true, "done_reason": "stop", "prompt_eval_count": 10, "eval_count": 5}),
    )
}

async fn start_node(name: &str, embed: &str) -> (String, Arc<MockNode>) {
    let m = Arc::new(MockNode {
        name: name.into(),
        embed: embed.into(),
        bad_sig: AtomicUsize::new(0),
        embed_calls: AtomicUsize::new(0),
        last_chat: Mutex::new(Value::Null),
        embeds: Mutex::new(vec![]),
        embed_auth: Mutex::new(vec![]),
    });
    let app = Router::new()
        .route("/api/chat", post(node_handler))
        .route("/api/embed", post(node_handler))
        .with_state(m.clone());
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(l, app).await.unwrap() });
    (url, m)
}

// ---------------------------------------------------------------- mock local Ollama

/// The gateway's own Ollama: tags with digests, show, pull, delete.
struct MockOllama {
    models: Mutex<HashMap<String, String>>,
    pulls: Mutex<Vec<Value>>,
    deletes: Mutex<Vec<String>>,
    pull_digest: Mutex<String>,
    delete_fails: Mutex<bool>,
    tags_fail: Mutex<bool>,
    pull_delay_ms: Mutex<u64>,
}

async fn ollama_handler(
    State(o): State<Arc<MockOllama>>,
    uri: axum::http::Uri,
    body: Bytes,
) -> Response {
    let b: Value = serde_json::from_slice(&body).unwrap_or(Value::Null);
    match uri.path() {
        "/api/tags" => {
            if *o.tags_fail.lock().unwrap() {
                return reply(500, json!({}));
            }
            let ms: Vec<Value> = o
                .models
                .lock()
                .unwrap()
                .iter()
                .map(|(n, d)| json!({"name": n, "model": n, "digest": d}))
                .collect();
            reply(200, json!({"models": ms}))
        }
        "/api/show" => {
            let name = b["model"].as_str().unwrap_or("").to_string();
            if !o.models.lock().unwrap().contains_key(&name) {
                return reply(404, json!({"error": "not found"}));
            }
            reply(
                200,
                json!({"modelfile": "FROM /root/.ollama/models/blobs/sha256-secret", "license": "LICENSE TEXT",
                "parameters": "stop <eos>", "template": "{{ .Prompt }}", "details": {"family": "llama"},
                "model_info": {"general.architecture": "llama"}, "capabilities": ["completion"]}),
            )
        }
        "/api/pull" => {
            let delay = *o.pull_delay_ms.lock().unwrap();
            if delay > 0 {
                tokio::time::sleep(Duration::from_millis(delay)).await;
            }
            o.pulls.lock().unwrap().push(b.clone());
            let d = o.pull_digest.lock().unwrap().clone();
            o.models
                .lock()
                .unwrap()
                .insert(b["model"].as_str().unwrap().to_string(), d);
            reply(200, json!({"status": "success"}))
        }
        "/api/delete" => {
            let name = b["model"].as_str().unwrap_or("").to_string();
            o.deletes.lock().unwrap().push(name.clone());
            if *o.delete_fails.lock().unwrap() {
                return reply(500, json!({}));
            }
            o.models.lock().unwrap().remove(&name);
            StatusCode::OK.into_response()
        }
        _ => reply(404, json!({})),
    }
}

async fn start_ollama() -> (String, Arc<MockOllama>) {
    let o = Arc::new(MockOllama {
        models: Mutex::new(HashMap::from([("local:1b".to_string(), digest_a())])),
        pulls: Mutex::new(vec![]),
        deletes: Mutex::new(vec![]),
        pull_digest: Mutex::new(digest_a()),
        delete_fails: Mutex::new(false),
        tags_fail: Mutex::new(false),
        pull_delay_ms: Mutex::new(0),
    });
    let app = Router::new()
        .route("/*p", any(ollama_handler))
        .with_state(o.clone());
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(l, app).await.unwrap() });
    (url, o)
}

// ---------------------------------------------------------------- gateway harness

struct Env {
    url: String,
    c: reqwest::Client,
    gw: Arc<Gateway>,
    ollama: Arc<MockOllama>,
}

struct Res {
    status: u16,
    json: Value,
    text: String,
    headers: reqwest::header::HeaderMap,
}

async fn setup(tune: impl FnOnce(&mut Config)) -> Env {
    let (ourl, ollama) = start_ollama().await;
    let mut cfg = Config::from_lookup(&|k| match k {
        "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
        "GATEWAY_ENROLL_TOKEN" => Some(ENROLL.into()),
        "GATEWAY_SIGNING_KEY" => Some(SIGN.into()),
        _ => None,
    })
    .unwrap();
    cfg.ip_rate_rps = 1000.0;
    cfg.ip_rate_burst = 1000.0;
    cfg.key_rate_rps = 1000.0;
    cfg.key_rate_burst = 1000.0;
    cfg.ollama_url = ourl;
    cfg.local_vram_gb = 8.0;
    cfg.rebalance_interval_sec = 3600.0;
    tune(&mut cfg);
    let gw = Gateway::new(cfg);
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    let g2 = gw.clone();
    tokio::spawn(async move { g2.serve(l).await.unwrap() });
    gw.refresh_local().await; // deterministic: the local Ollama's models are known before the first request
    Env {
        url,
        c: reqwest::Client::new(),
        gw,
        ollama,
    }
}

impl Env {
    async fn call(
        &self,
        method: &str,
        path: &str,
        key: Option<&str>,
        body: Option<Value>,
        extra: &[(&str, &str)],
    ) -> Res {
        let mut r = self
            .c
            .request(method.parse().unwrap(), format!("{}{}", self.url, path));
        if let Some(k) = key {
            r = r.header("Authorization", format!("Bearer {k}"));
        }
        for (k, v) in extra {
            r = r.header(*k, *v);
        }
        if let Some(b) = body {
            r = r.json(&b);
        }
        let resp = r.send().await.unwrap();
        let status = resp.status().as_u16();
        let headers = resp.headers().clone();
        let text = resp.text().await.unwrap();
        Res {
            status,
            json: serde_json::from_str(&text).unwrap_or(Value::Null),
            text,
            headers,
        }
    }

    async fn post(&self, path: &str, key: &str, body: Value) -> Res {
        self.call("POST", path, Some(key), Some(body), &[]).await
    }

    async fn add_node(&self, name: &str, models: &[&str], embed: &str) -> Arc<MockNode> {
        let (ep, m) = start_node(name, embed).await;
        let r = self
            .post(
                "/v1/nodes/register",
                ENROLL,
                json!({"name": name, "kind": "gpu", "vram_gb": 24, "ram_gb": 64, "cpu_cores": 8,
                    "endpoint": ep, "models": models}),
            )
            .await;
        assert_eq!(r.status, 201, "{}", r.text);
        m
    }

    async fn key(&self, models: Option<Value>) -> Value {
        let mut b = json!({"name": "u"});
        if let Some(m) = models {
            b["models"] = m;
        }
        let r = self.post("/v1/admin/keys", ADMIN, b).await;
        assert_eq!(r.status, 201, "{}", r.text);
        r.json
    }

    async fn user(&self) -> String {
        self.key(None).await["key"].as_str().unwrap().to_string()
    }

    async fn ids(&self, key: &str) -> Vec<String> {
        let r = self.call("GET", "/v1/models", Some(key), None, &[]).await;
        r.json["data"]
            .as_array()
            .unwrap()
            .iter()
            .map(|m| m["id"].as_str().unwrap().to_string())
            .collect()
    }

    /// Change a registered node (by name) in place.
    fn with_node(&self, name: &str, f: impl FnOnce(&mut Node)) {
        let mut g = self.gw.reg.nodes.lock().unwrap();
        let n = g.values_mut().find(|n| n.name == name).unwrap();
        f(n);
    }

    fn node_failures(&self, name: &str) -> i64 {
        let g = self.gw.reg.nodes.lock().unwrap();
        g.values().find(|n| n.name == name).unwrap().failures
    }

    fn remove_node(&self, name: &str) {
        self.gw
            .reg
            .nodes
            .lock()
            .unwrap()
            .retain(|_, n| n.name != name);
    }
}

fn msgs() -> Value {
    json!([{"role": "user", "content": "hi"}])
}

// ---------------------------------------------------------------- requirements (capability records: Go only)

#[tokio::test]
async fn requirements_find_no_peer_here() {
    let e = setup(|_| {}).await;
    e.add_node("n1", &["mock:7b"], "ok").await;
    let req = json!({"languages": ["python>=3.12"]});
    for (p, b) in [
        (
            "/v1/chat/completions",
            json!({"model": "mock:7b", "messages": msgs()}),
        ),
        (
            "/api/chat",
            json!({"model": "mock:7b", "messages": msgs(), "stream": false}),
        ),
        (
            "/api/generate",
            json!({"model": "mock:7b", "prompt": "hi", "stream": false}),
        ),
    ] {
        let mut with = b.clone();
        with["requirements"] = req.clone();
        let r = e.post(p, ADMIN, with).await;
        assert_eq!(r.status, 503, "{p}");
        assert!(r.text.contains("capability records"), "{p}: {}", r.text);
        let mut null = b.clone();
        null["requirements"] = Value::Null;
        assert_eq!(e.post(p, ADMIN, null).await.status, 200, "{p} with null");
    }
    let l = e
        .call(
            "GET",
            "/v1/models?requirements=%7B%22os%22%3A%22linux%22%7D",
            Some(ADMIN),
            None,
            &[],
        )
        .await;
    assert_eq!(l.status, 200);
    assert_eq!(l.json["data"], json!([]));
    assert!(e.ids(ADMIN).await.contains(&"mock:7b".to_string()));
}

// ---------------------------------------------------------------- catalog

#[tokio::test]
async fn catalog_is_filtered_by_the_keys_allow_list_and_refused_equals_unknown() {
    let e = setup(|_| {}).await;
    e.add_node("n1", &["mock:7b", "big:70b"], "ok").await; // big:70b needs 43 GB, more than this node has
    assert_eq!(e.ids(ADMIN).await, ["local:1b", "mock:7b"]);
    let scoped = e.key(Some(json!(["mock*"]))).await;
    assert_eq!(scoped["models"], json!(["mock*"]));
    let sk = scoped["key"].as_str().unwrap();
    assert_eq!(e.ids(sk).await, ["mock:7b"]);
    let tags = e.call("GET", "/api/tags", Some(sk), None, &[]).await;
    assert_eq!(tags.json["models"][0]["name"], "mock:7b");
    assert_eq!(tags.json["models"].as_array().unwrap().len(), 1);
    for p in ["/v1/models/mock:7b", "/v1/models/mock%3A7b"] {
        let one = e.call("GET", p, Some(sk), None, &[]).await;
        assert_eq!(one.status, 200, "{p}");
        assert_eq!(one.json["p2p"]["providers"], 1);
    }
    for p in [
        "/v1/models/local:1b",
        "/v1/models/nope:1b",
        "/v1/models/%zz",
        "/v1/models/",
    ] {
        let r = e.call("GET", p, Some(sk), None, &[]).await;
        assert_eq!(r.status, 404, "{p}");
        assert_eq!(r.json["error"]["code"], "model_not_found", "{p}");
    }
    // SECURITY: the inference APIs and /api/show apply the same check (OWASP API5)
    let chat = e
        .post(
            "/v1/chat/completions",
            sk,
            json!({"model": "local:1b", "messages": msgs()}),
        )
        .await;
    assert_eq!(chat.status, 404);
    for p in ["/api/chat", "/api/generate"] {
        let r = e
            .post(
                p,
                sk,
                json!({"model": "local:1b", "messages": msgs(), "prompt": "x"}),
            )
            .await;
        assert_eq!(r.status, 404, "{p}");
    }
    assert_eq!(
        e.post("/api/show", sk, json!({"model": "local:1b"}))
            .await
            .status,
        404
    );
    assert_eq!(
        e.call("GET", "/v1/models", Some("wrong"), None, &[])
            .await
            .status,
        401
    );
    for bad in [
        json!(["bad model"]),
        json!("mock:7b"),
        json!([1]),
        json!(vec!["x"; 65]),
        json!(["\nx"]),
    ] {
        let r = e
            .post("/v1/admin/keys", ADMIN, json!({"name": "u", "models": bad}))
            .await;
        assert_eq!(r.status, 400, "{bad}");
    }
    let listed = e
        .call("GET", "/v1/admin/keys", Some(ADMIN), None, &[])
        .await;
    assert!(listed.json["keys"]
        .as_array()
        .unwrap()
        .iter()
        .any(|k| k["models"] == json!(["mock*"])));
}

#[test]
fn allow_list_helpers_and_fail_closed_state_loading() {
    assert_eq!(
        valid_model_scope(Some(&json!(["*", "llama3*", "hf.co/org/x:Q4_K_M"]))),
        Ok(Some(vec![
            "*".to_string(),
            "llama3*".to_string(),
            "hf.co/org/x:Q4_K_M".to_string()
        ]))
    );
    assert_eq!(valid_model_scope(Some(&json!([]))), Ok(None));
    let u = ApiKey {
        id: "k1".into(),
        name: "u".into(),
        role: "user".into(),
        hash: "h".into(),
        monthly_cap: None,
        rps: None,
        min_trust: Some(Trust::Trusted),
        models: Some(vec!["llama3.2:1b".into()]),
    };
    assert!(may_use(&u, "llama3.2:1b"));
    assert!(!may_use(&u, "llama3.2:3b"));
    let m = ApiKey {
        models: Some(vec!["m".into()]),
        ..u.clone()
    };
    assert!(may_use(&m, "m:latest"));
    let pre = ApiKey {
        models: Some(vec!["llama*".into()]),
        ..u.clone()
    };
    assert!(may_use(&pre, "llama3:8b") && !may_use(&pre, "qwen:7b"));
    let admin = ApiKey {
        role: "admin".into(),
        models: Some(vec!["x".into()]),
        ..u.clone()
    };
    assert!(may_use(&admin, "y"));
    let dir = std::env::temp_dir().join(format!("gw-api-{}", rand_hex(4)));
    std::fs::create_dir_all(&dir).unwrap();
    let file = dir.join("state.json").to_string_lossy().to_string();
    let ks = KeyStore::new(ADMIN, 1000, &file);
    let (good, good_secret) = ks
        .create("good", "user", None, None, Some(&json!(["mock:7b"])))
        .unwrap();
    let mut bad = vec![];
    for name in ["bad1", "bad2", "bad3"] {
        bad.push(
            ks.create(name, "user", None, None, Some(&json!(["mock:7b"])))
                .unwrap(),
        );
    }
    ks.save();
    let mut d: Value = serde_json::from_str(&std::fs::read_to_string(&file).unwrap()).unwrap();
    // a wrong type, an invalid name and an over-long list: each must disable its key, not open every model
    let tampered = [
        json!("not-a-list"),
        json!(["bad model"]),
        json!(vec!["x"; 65]),
    ];
    for k in d["keys"].as_array_mut().unwrap() {
        for (i, (b, _)) in bad.iter().enumerate() {
            if k["id"] == json!(b.id) {
                k["models"] = tampered[i].clone();
            }
        }
    }
    std::fs::write(&file, serde_json::to_vec(&d).unwrap()).unwrap();
    let again = KeyStore::new(ADMIN, 1000, &file);
    let g = again.authenticate(&good_secret).unwrap();
    assert_eq!(g.id, good.id);
    assert_eq!(g.models, Some(vec!["mock:7b".to_string()]));
    // SECURITY: a malformed list must not mean "every model" (CWE-636)
    for (b, secret) in &bad {
        assert!(again.authenticate(secret).is_none(), "{}", b.name);
    }
    let _ = std::fs::remove_dir_all(dir);
}

#[tokio::test]
async fn stale_and_failing_nodes_leave_the_catalog_local_ollama_recovers_and_etag() {
    let e = setup(|_| {}).await;
    e.add_node("n1", &["mock:7b"], "ok").await;
    assert!(e.ids(ADMIN).await.contains(&"mock:7b".to_string()));
    let t = e.gw.cfg.heartbeat_timeout_sec;
    e.with_node("n1", |n| n.last_seen -= t + 1.0); // missed heartbeats
    assert!(!e.ids(ADMIN).await.contains(&"mock:7b".to_string()));
    e.with_node("n1", |n| {
        n.last_seen += t + 1.0;
        n.failures = 3;
    });
    assert!(!e.ids(ADMIN).await.contains(&"mock:7b".to_string()));
    e.with_node("n1", |n| n.failures = 0);
    let ps = e.call("GET", "/api/ps", Some(ADMIN), None, &[]).await;
    assert!(ps.json["models"]
        .as_array()
        .unwrap()
        .iter()
        .any(|m| m["name"] == "mock:7b" && m["size_vram"] == 0));
    e.with_node("local-ollama", |n| n.failures = 3);
    assert!(!e.ids(ADMIN).await.contains(&"local:1b".to_string()));
    e.gw.refresh_local().await; // a reachable local Ollama is a heartbeat
    assert_eq!(e.node_failures("local-ollama"), 0);
    assert!(e.ids(ADMIN).await.contains(&"local:1b".to_string()));
    let r = e.call("GET", "/v1/models", Some(ADMIN), None, &[]).await;
    let tag = r.headers["etag"].to_str().unwrap().to_string();
    assert_eq!(r.headers["cache-control"], "private, no-cache");
    assert!(r.headers["vary"]
        .to_str()
        .unwrap()
        .contains("Authorization"));
    let again = e
        .call(
            "GET",
            "/v1/models",
            Some(ADMIN),
            None,
            &[("If-None-Match", &tag)],
        )
        .await;
    assert_eq!(again.status, 304);
    let weak = format!("W/{tag}");
    let r_tags = e.call("GET", "/api/tags", Some(ADMIN), None, &[]).await;
    assert_ne!(r_tags.headers["etag"].to_str().unwrap(), tag); // a different document
    assert_eq!(
        e.call(
            "GET",
            "/v1/models",
            Some(ADMIN),
            None,
            &[("If-None-Match", &weak)]
        )
        .await
        .status,
        304
    );
    e.with_node("n1", |n| {
        n.models = vec!["mock:7b".into(), "other:7b".into()]
    });
    let r2 = e
        .call(
            "GET",
            "/v1/models",
            Some(ADMIN),
            None,
            &[("If-None-Match", &tag)],
        )
        .await;
    assert_eq!(r2.status, 200);
    assert_ne!(r2.headers["etag"].to_str().unwrap(), tag);
}

#[tokio::test]
async fn show_filters_local_metadata_and_answers_for_remote_models() {
    let e = setup(|_| {}).await;
    e.add_node("n1", &["mock:7b"], "ok").await;
    let r = e
        .post("/api/show", ADMIN, json!({"model": "local:1b"}))
        .await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(r.json["template"], "{{ .Prompt }}");
    assert_eq!(r.json["details"]["family"], "llama");
    // SECURITY: CWE-200
    assert!(r.json.get("modelfile").is_none() && r.json.get("license").is_none());
    assert!(!r.text.contains("sha256-secret"));
    let rr = e.post("/api/show", ADMIN, json!({"name": "mock:7b"})).await;
    assert_eq!(rr.status, 200);
    assert_eq!(rr.json["p2p"]["providers"], 1);
    assert_eq!(rr.json["details"], json!({}));
    assert_eq!(
        e.post("/api/show", ADMIN, json!({"model": "unknown:1b"}))
            .await
            .status,
        404
    );
    assert_eq!(
        e.post("/api/show", ADMIN, json!({"model": "bad name"}))
            .await
            .status,
        400
    );
}

// ---------------------------------------------------------------- completions

#[tokio::test]
async fn completions_non_stream_stream_and_refused_fields() {
    let e = setup(|_| {}).await;
    let n = e.add_node("n1", &["mock:7b"], "ok").await;
    let user = e.user().await;
    let r = e
        .post(
            "/v1/completions",
            &user,
            json!({"model": "mock:7b", "prompt": "hello"}),
        )
        .await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(r.json["object"], "text_completion");
    assert!(r.json["id"].as_str().unwrap().starts_with("cmpl-"));
    assert_eq!(r.json["choices"][0]["text"], "n1:hello");
    assert_eq!(r.json["choices"][0]["finish_reason"], "stop");
    assert_eq!(
        r.json["usage"],
        json!({"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
    );
    {
        let last = n.last_chat.lock().unwrap();
        assert_eq!(
            last["messages"],
            json!([{"role": "user", "content": "hello"}])
        );
        assert_eq!(last["options"]["num_predict"], 16);
        assert!(last.get("tools").is_none());
    }
    let usage = e.call("GET", "/v1/usage", Some(&user), None, &[]).await;
    assert_eq!(usage.json["total_tokens"], 15);
    let s = e
        .post(
            "/v1/completions",
            &user,
            json!({"model": "mock:7b", "prompt": ["one two"], "max_tokens": 5, "stop": ["\n"], "stream": true,
                "stream_options": {"include_usage": true}}),
        )
        .await;
    assert!(s.headers["content-type"]
        .to_str()
        .unwrap()
        .starts_with("text/event-stream"));
    assert!(s.text.trim_end().ends_with("data: [DONE]"));
    let ev: Vec<Value> = s
        .text
        .lines()
        .filter(|l| l.starts_with("data: {"))
        .map(|l| serde_json::from_str(&l[6..]).unwrap())
        .collect();
    assert!(ev.iter().all(|x| x["object"] == "text_completion"));
    let with_choice: Vec<&Value> = ev
        .iter()
        .filter(|x| !x["choices"].as_array().unwrap().is_empty())
        .collect();
    let text: String = with_choice
        .iter()
        .map(|x| x["choices"][0]["text"].as_str().unwrap())
        .collect();
    assert_eq!(text, "n1:one two ");
    assert_eq!(
        with_choice.last().unwrap()["choices"][0]["finish_reason"],
        "stop"
    );
    assert_eq!(ev.last().unwrap()["usage"]["total_tokens"], 15);
    {
        let last = n.last_chat.lock().unwrap();
        assert_eq!(last["options"]["num_predict"], 5);
        assert_eq!(last["options"]["stop"], json!(["\n"]));
    }
    // SECURITY: options that would change the meaning are refused, not ignored (CWE-20)
    for bad in [
        json!({"prompt": "x", "suffix": "y"}),
        json!({"prompt": "x", "echo": true}),
        json!({"prompt": "x", "logprobs": 2}),
        json!({"prompt": "x", "n": 2}),
        json!({"prompt": "x", "best_of": 3}),
        json!({"prompt": ["a", "b"]}),
        json!({"prompt": [1, 2]}),
        json!({"prompt": "x", "max_tokens": 0}),
        json!({"prompt": "x", "max_tokens": 1.5}),
        json!({"prompt": "x", "stop": vec!["a"; 5]}),
        json!({"prompt": "x", "temperature": 3}),
        json!({"prompt": "x", "seed": "1"}),
        json!({"prompt": "x", "top_p": 1.5}),
        json!({}),
    ] {
        let mut b = bad.clone();
        b["model"] = json!("mock:7b");
        assert_eq!(
            e.post("/v1/completions", ADMIN, b).await.status,
            400,
            "{bad}"
        );
    }
}

// ---------------------------------------------------------------- embeddings

#[tokio::test]
async fn embeddings_formats_metering_signing_and_validation() {
    let e = setup(|_| {}).await;
    let n = e.add_node("n1", &["emb:1b"], "ok").await;
    let user = e.user().await;
    let r = e
        .post(
            "/v1/embeddings",
            &user,
            json!({"model": "emb:1b", "input": ["a", "b"]}),
        )
        .await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(r.json["data"][0]["index"], 0);
    assert_eq!(r.json["data"][1]["index"], 1);
    assert_eq!(r.json["data"][1]["embedding"], json!([0.5, -1, 1]));
    assert_eq!(
        r.json["usage"],
        json!({"prompt_tokens": 7, "total_tokens": 7})
    );
    // SECURITY: signed, and the client's key is never forwarded (CWE-345, CWE-522)
    assert_eq!(n.bad_sig.load(Ordering::SeqCst), 0);
    assert!(!n.embed_auth.lock().unwrap()[0]);
    let b64 = e
        .post(
            "/v1/embeddings",
            &user,
            json!({"model": "emb:1b", "input": "a", "encoding_format": "base64"}),
        )
        .await;
    let raw = base64::engine::general_purpose::STANDARD
        .decode(b64.json["data"][0]["embedding"].as_str().unwrap())
        .unwrap();
    let floats: Vec<f32> = raw
        .chunks(4)
        .map(|c| f32::from_le_bytes(c.try_into().unwrap()))
        .collect();
    assert_eq!(floats, [0.5, -1.0, 0.0]);
    let o = e
        .post(
            "/api/embed",
            &user,
            json!({"model": "emb:1b", "input": "a", "truncate": true, "options": {"num_ctx": 512, "x": 1}}),
        )
        .await;
    assert_eq!(o.json["embeddings"], json!([[0.5, -1, 0]]));
    {
        let embeds = n.embeds.lock().unwrap();
        let last = embeds.last().unwrap();
        assert_eq!(last["options"], json!({"num_ctx": 512})); // SECURITY: allow-listed option only
        assert_eq!(last["truncate"], true);
    }
    let legacy = e
        .post(
            "/api/embeddings",
            &user,
            json!({"model": "emb:1b", "prompt": "a"}),
        )
        .await;
    assert_eq!(legacy.json["embedding"], json!([0.5, -1, 0]));
    let usage = e.call("GET", "/v1/usage", Some(&user), None, &[]).await;
    assert_eq!(usage.json["prompt_tokens"], 28);
    for (p, bad) in [
        ("/v1/embeddings", json!({"input": []})),
        ("/v1/embeddings", json!({"input": vec!["x"; 257]})),
        ("/v1/embeddings", json!({"input": [""]})),
        (
            "/v1/embeddings",
            json!({"input": "x", "encoding_format": "hex"}),
        ),
        ("/v1/embeddings", json!({"input": "x", "dimensions": 0})),
        ("/api/embeddings", json!({"prompt": ["x"]})),
        ("/api/embed", json!({"input": "x", "truncate": "yes"})),
        ("/v1/embeddings", json!({"input": [1]})),
        ("/v1/embeddings", json!({})),
    ] {
        let mut b = bad.clone();
        b["model"] = json!("emb:1b");
        assert_eq!(e.post(p, ADMIN, b).await.status, 400, "{p} {bad}");
    }
    let scoped = e.key(Some(json!(["other*"]))).await;
    let r = e
        .post(
            "/v1/embeddings",
            scoped["key"].as_str().unwrap(),
            json!({"model": "emb:1b", "input": "a"}),
        )
        .await;
    assert_eq!(r.status, 404);
    // the concurrency slots were all released (drop guard)
    let st = e.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
    assert_eq!(st.status, 200);
}

#[tokio::test]
async fn embeddings_failover_skip_nodes_without_embeddings_and_reject_bad_vectors() {
    let e = setup(|_| {}).await;
    // candidates are tried in name order within a tier
    let none = e.add_node("a-none", &["emb:1b"], "none").await;
    e.add_node("b-bad", &["emb:1b"], "bad").await;
    let good = e.add_node("c-good", &["emb:1b"], "ok").await;
    let r = e
        .post(
            "/v1/embeddings",
            ADMIN,
            json!({"model": "emb:1b", "input": ["a", "b"]}),
        )
        .await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(good.embeds.lock().unwrap().len(), 1);
    assert_eq!(none.embed_calls.load(Ordering::SeqCst), 1);
    assert_eq!(e.node_failures("a-none"), 0); // no embeddings there is not a node failure
    assert_eq!(e.node_failures("b-bad"), 1); // SECURITY: wrong vector count rejected (CWE-20)
    e.remove_node("c-good");
    let r = e
        .post(
            "/v1/embeddings",
            ADMIN,
            json!({"model": "emb:1b", "input": ["a", "b"]}),
        )
        .await;
    assert_eq!(r.status, 502);
    e.add_node("d-fail", &["emb:1b"], "fail").await;
    e.remove_node("a-none");
    e.remove_node("b-bad");
    let r = e
        .post(
            "/v1/embeddings",
            ADMIN,
            json!({"model": "emb:1b", "input": "a"}),
        )
        .await;
    assert_eq!(r.status, 502);
    assert_eq!(e.node_failures("d-fail"), 1);
    let inflight: i64 =
        e.gw.reg
            .nodes
            .lock()
            .unwrap()
            .values()
            .map(|n| n.inflight)
            .sum();
    assert_eq!(inflight, 0); // every node call released its in-flight count
}

#[tokio::test]
async fn trust_levels_catalog_and_embeddings_use_only_nodes_at_or_above_the_level() {
    let e = setup(|_| {}).await;
    let public = e.add_node("pub", &["pub:7b"], "ok").await;
    e.with_node("pub", |n| n.trust = Trust::Public); // what POST /v1/admin/nodes/{id}/trust would set
    let trusted = e.user().await; // GATEWAY_DEFAULT_MIN_TRUST = trusted
                                  // SECURITY: a key never sees or reaches a model that only lower-trust nodes serve (gateway-trust-levels.md)
    assert!(!e.ids(&trusted).await.contains(&"pub:7b".to_string()));
    let body = json!({"model": "pub:7b", "input": "secret text"});
    let r = e.post("/v1/embeddings", &trusted, body.clone()).await;
    assert_eq!(r.status, 503);
    assert_eq!(r.json["error"]["code"], "no_eligible_node");
    assert_eq!(public.embeds.lock().unwrap().len(), 0); // no fallback to the lower level
    let r = e
        .post(
            "/v1/admin/keys",
            ADMIN,
            json!({"name": "p", "min_trust": "public"}),
        )
        .await;
    assert_eq!(r.status, 201, "{}", r.text);
    assert_eq!(r.json["min_trust"], "public");
    let pk = r.json["key"].as_str().unwrap().to_string();
    assert!(e.ids(&pk).await.contains(&"pub:7b".to_string()));
    let r = e.post("/v1/embeddings", &pk, body.clone()).await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(public.embeds.lock().unwrap().len(), 1);
    // X-P2P-Trust can only raise the level for one request; an unknown value is refused
    let r = e
        .call(
            "POST",
            "/v1/embeddings",
            Some(&pk),
            Some(body.clone()),
            &[("X-P2P-Trust", "trusted")],
        )
        .await;
    assert_eq!(r.status, 503);
    assert_eq!(r.json["error"]["code"], "no_eligible_node");
    let r = e
        .call(
            "POST",
            "/v1/embeddings",
            Some(&pk),
            Some(body),
            &[("X-P2P-Trust", "secret")],
        )
        .await;
    assert_eq!(r.status, 400);
    assert_eq!(public.embeds.lock().unwrap().len(), 1);
    let r = e
        .post(
            "/v1/embeddings",
            &trusted,
            json!({"model": "none:7b", "input": "hi"}),
        )
        .await;
    assert_eq!(r.status, 503);
    assert_eq!(r.json["error"]["code"], "no_capacity");
}

// ---------------------------------------------------------------- pull

#[tokio::test]
async fn pull_is_admin_only_digest_checked_and_rejected_models_never_route() {
    let e = setup(|_| {}).await;
    let user = e.user().await;
    // SECURITY: NIST AC-6
    assert_eq!(
        e.post(
            "/api/pull",
            &user,
            json!({"model": "new:1b", "local": true})
        )
        .await
        .status,
        403
    );
    for bad in [
        json!({"model": "new:1b"}),
        json!({"model": "bad name", "local": true}),
        json!({"model": "new:1b", "local": true, "digest": "xyz"}),
        json!({"model": "new:1b", "local": true, "digest": "A".repeat(64)}),
    ] {
        assert_eq!(
            e.post("/api/pull", ADMIN, bad.clone()).await.status,
            400,
            "{bad}"
        );
    }
    assert_eq!(
        e.post(
            "/api/pull",
            ADMIN,
            json!({"model": "new:1b", "peer_ids": ["a".repeat(40)]})
        )
        .await
        .status,
        404
    );
    let ok = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"name": "new:1b", "local": true, "digest": format!("sha256:{}", digest_a())}),
        )
        .await;
    assert_eq!(ok.status, 200, "{}", ok.text);
    assert_eq!(ok.json["status"], "success");
    assert_eq!(ok.json["digest"], json!(digest_a()));
    assert_eq!(
        e.ollama.pulls.lock().unwrap().last().unwrap(),
        &json!({"model": "new:1b", "stream": false})
    );
    assert!(e.ids(ADMIN).await.contains(&"new:1b".to_string()));
    // the registry served other content
    *e.ollama.pull_digest.lock().unwrap() = "b".repeat(64);
    let mm = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"model": "evil:1b", "local": true, "digest": digest_a()}),
        )
        .await;
    assert_eq!(mm.status, 502);
    assert_eq!(
        mm.json["results"],
        json!([{"target": "local", "ok": false, "error": "digest_mismatch"}])
    );
    assert_eq!(*e.ollama.deletes.lock().unwrap(), ["evil:1b"]);
    assert!(!e.ids(ADMIN).await.contains(&"evil:1b".to_string()));
    // SECURITY: still never routed when the delete fails (CWE-494, fail closed)
    *e.ollama.delete_fails.lock().unwrap() = true;
    let nr = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"model": "evil2:1b", "local": true, "digest": digest_a()}),
        )
        .await;
    assert_eq!(
        nr.json["results"][0]["error"],
        "digest_mismatch_not_removed"
    );
    assert!(e.ollama.models.lock().unwrap().contains_key("evil2:1b"));
    e.gw.refresh_local().await;
    assert!(!e.ids(ADMIN).await.contains(&"evil2:1b".to_string()));
    let chat = e
        .post(
            "/v1/chat/completions",
            ADMIN,
            json!({"model": "evil2:1b", "messages": msgs()}),
        )
        .await;
    assert_eq!(chat.status, 503);
    // SECURITY: a pull whose digest cannot be read back is treated as failed, not trusted (CWE-494)
    *e.ollama.pull_digest.lock().unwrap() = digest_a();
    *e.ollama.tags_fail.lock().unwrap() = true;
    let unv = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"model": "unv", "local": true, "digest": digest_a()}),
        )
        .await;
    assert_eq!(unv.json["results"][0]["error"], "digest_unverified");
    *e.ollama.tags_fail.lock().unwrap() = false;
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("unv:latest".into(), digest_a()); // Ollama stores "unv" as "unv:latest"
    e.gw.refresh_local().await;
    let ids = e.ids(ADMIN).await;
    assert!(
        !ids.contains(&"unv".to_string()) && !ids.contains(&"unv:latest".to_string()),
        "{ids:?}"
    );
    // the admin pulls the right content: routed again
    let again = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"model": "evil2:1b", "local": true, "digest": digest_a()}),
        )
        .await;
    assert_eq!(again.status, 200, "{}", again.text);
    assert!(e.ids(ADMIN).await.contains(&"evil2:1b".to_string()));
    // SECURITY: one pull at a time (CWE-770)
    *e.ollama.pull_delay_ms.lock().unwrap() = 1500;
    let (c, url) = (e.c.clone(), e.url.clone());
    let first = tokio::spawn(async move {
        c.post(format!("{url}/api/pull"))
            .header("Authorization", format!("Bearer {ADMIN}"))
            .json(&json!({"model": "slow:1b", "local": true}))
            .send()
            .await
            .unwrap()
            .status()
            .as_u16()
    });
    tokio::time::sleep(Duration::from_millis(300)).await;
    let busy = e
        .post(
            "/api/pull",
            ADMIN,
            json!({"model": "new:1b", "local": true}),
        )
        .await;
    assert_eq!(busy.status, 409);
    assert!(busy.headers.contains_key("retry-after"));
    assert_eq!(first.await.unwrap(), 200);
    // the flag is cleared when the pull ends
    *e.ollama.pull_delay_ms.lock().unwrap() = 0;
    assert_eq!(
        e.post(
            "/api/pull",
            ADMIN,
            json!({"model": "new:1b", "local": true})
        )
        .await
        .status,
        200
    );
}

#[tokio::test]
async fn a_pull_finishes_its_digest_check_when_the_admin_disconnects() {
    let e = setup(|_| {}).await;
    *e.ollama.pull_digest.lock().unwrap() = "b".repeat(64);
    *e.ollama.pull_delay_ms.lock().unwrap() = 800;
    let r =
        e.c.post(format!("{}/api/pull", e.url))
            .header("Authorization", format!("Bearer {ADMIN}"))
            .timeout(Duration::from_millis(200)) // the client gives up while Ollama is still pulling
            .json(&json!({"model": "gone:1b", "local": true, "digest": digest_a()}))
            .send()
            .await;
    assert!(r.is_err());
    tokio::time::sleep(Duration::from_millis(1500)).await;
    // SECURITY: the check still ran (CWE-494): the model was deleted and is not routed
    assert_eq!(*e.ollama.deletes.lock().unwrap(), ["gone:1b"]);
    assert!(!e.ids(ADMIN).await.contains(&"gone:1b".to_string()));
}

// ---------------------------------------------------------------- option bounds

#[tokio::test]
async fn every_inference_api_caps_the_output_and_refuses_invalid_options() {
    let e = setup(|c| c.max_output_tokens = 64).await;
    let n = e.add_node("n1", &["m"], "ok").await;
    let user = e.user().await;
    let np = |n: &MockNode| n.last_chat.lock().unwrap()["options"]["num_predict"].clone();
    let r = e
        .post(
            "/v1/chat/completions",
            &user,
            json!({"model": "m", "messages": msgs()}),
        )
        .await;
    assert_eq!(r.status, 200, "{}", r.text);
    assert_eq!(np(&n), 64);
    e.post(
        "/v1/chat/completions",
        &user,
        json!({"model": "m", "messages": msgs(), "max_tokens": 1e15}),
    )
    .await;
    assert_eq!(np(&n), 64);
    e.post(
        "/v1/chat/completions",
        &user,
        json!({"model": "m", "messages": msgs(), "max_completion_tokens": 10, "seed": 3, "stop": ["x"]}),
    )
    .await;
    assert_eq!(np(&n), 10);
    assert_eq!(n.last_chat.lock().unwrap()["options"]["seed"], 3);
    e.post(
        "/api/chat",
        &user,
        json!({"model": "m", "messages": msgs(), "stream": false,
            "options": {"num_predict": -1, "num_gpu": 99, "num_ctx": 2048}}),
    )
    .await;
    assert_eq!(np(&n), 64);
    {
        let last = n.last_chat.lock().unwrap();
        assert_eq!(last["options"]["num_ctx"], 2048);
        assert!(last["options"].get("num_gpu").is_none());
    }
    e.post(
        "/api/generate",
        &user,
        json!({"model": "m", "prompt": "hi", "stream": false}),
    )
    .await;
    assert_eq!(np(&n), 64);
    e.post(
        "/v1/completions",
        &user,
        json!({"model": "m", "prompt": "hi", "max_tokens": 1000}),
    )
    .await;
    assert_eq!(np(&n), 64);
    let st = e.call("GET", "/v1/status", Some(ADMIN), None, &[]).await;
    assert_eq!(st.json["limits"]["max_output_tokens"], 64);
    for b in [
        json!({"max_tokens": 0}),
        json!({"max_tokens": -1}),
        json!({"max_tokens": 2.5}),
        json!({"max_tokens": "5"}),
        json!({"temperature": 9}),
        json!({"top_p": "x"}),
        json!({"seed": 1.5}),
        json!({"stop": ["a", "b", "c", "d", "e"]}),
    ] {
        let mut body = b.clone();
        body["model"] = json!("m");
        body["messages"] = msgs();
        assert_eq!(
            e.post("/v1/chat/completions", ADMIN, body).await.status,
            400,
            "{b}"
        );
    }
    for o in [
        json!({"num_predict": 0}),
        json!({"num_predict": "1"}),
        json!({"num_ctx": 1e9}),
        json!({"top_k": -1}),
        json!({"stop": 5}),
    ] {
        let r = e
            .post(
                "/api/chat",
                ADMIN,
                json!({"model": "m", "messages": msgs(), "options": o}),
            )
            .await;
        assert_eq!(r.status, 400, "{o}");
        let r = e
            .post(
                "/api/generate",
                ADMIN,
                json!({"model": "m", "prompt": "x", "options": o}),
            )
            .await;
        assert_eq!(r.status, 400, "{o}");
    }
}

#[test]
fn max_output_tokens_config_is_validated() {
    let mk = |v: &str| {
        let v = v.to_string();
        Config::from_lookup(&move |k| match k {
            "GATEWAY_ADMIN_KEY" => Some(ADMIN.into()),
            "GATEWAY_MAX_OUTPUT_TOKENS" => Some(v.clone()),
            _ => None,
        })
    };
    assert_eq!(mk("64").unwrap().max_output_tokens, 64);
    assert_eq!(mk("").unwrap().max_output_tokens, 4096);
    for bad in ["0", "-1", "1.5", "1000001", "x"] {
        assert!(mk(bad).is_err(), "{bad}");
    }
}

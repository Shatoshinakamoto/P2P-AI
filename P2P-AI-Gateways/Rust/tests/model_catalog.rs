//! Tests for the model catalog (src/model_catalog.rs, GATEWAY_MODEL_CATALOG_FILE). The same rules as the Go
//! gateway's models_catalog_test.go and the Python and TypeScript ports, for this gateway's nodes (the local Ollama
//! reports digests; HTTP-registered and distributed nodes cannot).
//!
//! Security cases covered:
//!   - the file: unknown and repeated keys, wrong types, bad names (URL, upper case, "..", spaces, newline), bad
//!     digests, sources outside allowed_sources, duplicates, size and count caps, and a group-writable file or a FIFO
//!     all stop start-up (CWE-20, CWE-732, CWE-770, CWE-829, fail closed CWE-636); errors never echo file content
//!     (CWE-117);
//!   - routing: an unlisted model answers 404 on every route, like an unknown one (CWE-204); a listed model reaches
//!     only a node that proves the pinned digest, so a tag swap on the local Ollama, HTTP nodes and distributed
//!     workers without a digest get no work (CWE-494, CWE-345);
//!   - /api/pull: only catalog models, always the pinned digest, which is checked after the pull (CWE-494);
//!   - GATEWAY_MODEL_AUTO_PROVISION is refused (it needs attached nodes, Go only).
//!
//! No network beyond loopback.
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};

use axum::body::Bytes;
use axum::extract::State;
use axum::http::StatusCode;
use axum::response::{IntoResponse, Response};
use axum::routing::any;
use axum::Router;
use p2p_gateway::config::Config;
use p2p_gateway::core::rand_hex;
use p2p_gateway::model_catalog::*;
use p2p_gateway::server::Gateway;
use serde_json::{json, Value};

const ADMIN: &str = "admin-key-0123456789abcdef";
const ENROLL: &str = "enroll-token-0123456789";
const SIGN: &str = "sign-key-for-tests-0123";

fn da() -> String {
    "a".repeat(64)
}
fn db() -> String {
    "b".repeat(64)
}

fn doc(models: Value, top: Value) -> String {
    let mut d = json!({"version": 1, "models": models});
    if let Value::Object(o) = top {
        for (k, v) in o {
            d[k] = v;
        }
    }
    d.to_string()
}
fn local_doc() -> String {
    doc(
        json!([{"name": "local:1b", "digest": format!("sha256:{}", da())}]),
        json!({}),
    )
}

/// A fresh directory under the system temp dir (no extra crate); removed by the caller when it matters.
fn temp_dir() -> PathBuf {
    let d = std::env::temp_dir().join(format!("p2p-cat-{}", rand_hex(8)));
    std::fs::create_dir(&d).unwrap();
    d
}

fn write_catalog(dir: &Path, data: &str, mode: u32) -> String {
    let p = dir.join(format!("catalog-{}.json", rand_hex(4)));
    std::fs::write(&p, data).unwrap();
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(&p, std::fs::Permissions::from_mode(mode)).unwrap();
    }
    let _ = mode;
    p.to_string_lossy().into_owned()
}

// ---------------------------------------------------------------- parsing and loading

#[test]
fn parses_a_valid_file() {
    let c = parse_model_catalog(
        doc(
            json!([{"name": "local:1b", "digest": format!("sha256:{}", da()), "vram_gb": 1.5},
                   {"name": "hf.co/org/model:Q4_K_M", "digest": db(), "auto_provision": true}]),
            json!({"allowed_sources": ["registry.ollama.ai", "hf.co"]}),
        )
        .as_bytes(),
    )
    .unwrap();
    assert_eq!(c.sources, vec!["hf.co", "registry.ollama.ai"]);
    assert_eq!(c.lookup("local:1b").unwrap().digest, da());
    assert_eq!(c.lookup("hf.co/org/model:Q4_K_M").unwrap().source, "hf.co");
    assert!(c.lookup("local:3b").is_none());
    assert_eq!(c.sizes(), HashMap::from([("local:1b".to_string(), 1.5)]));
    assert_eq!(
        c.public()[1],
        json!({"name": "local:1b", "digest": format!("sha256:{}", da()), "source": "registry.ollama.ai",
               "auto_provision": false, "vram_gb": 1.5})
    );
    let m = parse_model_catalog(doc(json!([{"name": "m", "digest": da()}]), json!({})).as_bytes())
        .unwrap();
    assert!(
        m.lookup("m:latest").is_some(),
        "m and m:latest are one model"
    );
    assert_eq!(
        m.sources,
        vec!["registry.ollama.ai"],
        "deny by default: only Ollama's registry"
    );
}

#[test]
fn refuses_bad_files() {
    let e = json!({"name": "local:1b", "digest": da()});
    let with = |k: &str, v: Value| {
        let mut x = e.clone();
        x[k] = v;
        doc(json!([x]), json!({}))
    };
    let many: Vec<Value> = (0..=MAX_CATALOG_MODELS)
        .map(|i| json!({"name": format!("m{i}"), "digest": da()}))
        .collect();
    let hosts: Vec<String> = (0..33).map(|i| format!("h{i}.example.org")).collect();
    let bad: Vec<(&str, String)> = vec![
        ("not json", "{".into()),
        ("not an object", "[]".into()),
        ("trailing data", local_doc() + " {}"),
        (
            "unknown top key",
            doc(json!([e]), json!({"allowed_source": ["hf.co"]})),
        ),
        (
            "repeated key",
            format!(r#"{{"version":1,"version":1,"models":[{e}]}}"#),
        ),
        ("version 2", doc(json!([e]), json!({"version": 2}))),
        (
            "version 1.0",
            format!(r#"{{"version":1.0,"models":[{e}]}}"#),
        ),
        ("version true", doc(json!([e]), json!({"version": true}))),
        ("no models", doc(json!([]), json!({}))),
        ("too many models", doc(json!(many), json!({}))),
        (
            "too many sources",
            doc(json!([e]), json!({"allowed_sources": hosts})),
        ),
        (
            "source with scheme",
            doc(json!([e]), json!({"allowed_sources": ["https://hf.co"]})),
        ),
        (
            "source with port",
            doc(json!([e]), json!({"allowed_sources": ["hf.co:443"]})),
        ),
        (
            "source not a list",
            doc(json!([e]), json!({"allowed_sources": "hf.co"})),
        ),
        ("unknown model key", with("url", json!("http://x"))),
        ("model not an object", doc(json!(["local:1b"]), json!({}))),
        (
            "name with scheme",
            with("name", json!("http://evil.example/m")),
        ),
        ("name upper case", with("name", json!("Local:1b"))),
        ("name with dots", with("name", json!("a..b"))),
        ("name with space", with("name", json!("a b"))),
        ("name with newline", with("name", json!("local:1b\n"))),
        (
            "name with credentials",
            with("name", json!("user:pw@hf.co/m")),
        ),
        ("short digest", with("digest", json!("sha256:abc"))),
        (
            "upper-case digest",
            with("digest", json!(da().to_uppercase())),
        ),
        (
            "md5 digest",
            with("digest", json!(format!("md5:{}", "a".repeat(32)))),
        ),
        ("negative vram", with("vram_gb", json!(-1))),
        ("huge vram", with("vram_gb", json!(5000))),
        ("string vram", with("vram_gb", json!("1"))),
        (
            "string auto_provision",
            with("auto_provision", json!("yes")),
        ),
        ("source not allowed", with("name", json!("hf.co/org/m"))),
        (
            "listed twice",
            doc(
                json!([{"name": "m", "digest": da()}, {"name": "m:latest", "digest": db()}]),
                json!({}),
            ),
        ),
    ];
    for (why, data) in bad {
        assert!(parse_model_catalog(data.as_bytes()).is_err(), "{why}");
    }
    assert!(
        parse_model_catalog(&[b'{', 0xff, b'}']).is_err(),
        "invalid UTF-8"
    );
    // SECURITY: messages give positions or indexes, never the rejected value (CWE-117)
    let e1 = parse_model_catalog(with("name", json!("x\r\nFAKE LOG LINE")).as_bytes()).unwrap_err();
    let e2 = parse_model_catalog(doc(json!([e]), json!({"FAKE\nLOG": 1})).as_bytes()).unwrap_err();
    assert!(!e1.contains("FAKE") && !e2.contains("FAKE"), "{e1} / {e2}");
}

#[test]
fn file_checks() {
    assert!(load_model_catalog("").unwrap().is_none());
    let dir = temp_dir();
    let p = write_catalog(&dir, &local_doc(), 0o644);
    assert!(load_model_catalog(&p)
        .unwrap()
        .unwrap()
        .lookup("local:1b")
        .is_some());
    assert!(load_model_catalog(dir.join("missing.json").to_str().unwrap()).is_err());
    assert!(
        load_model_catalog(dir.to_str().unwrap()).is_err(),
        "a directory"
    );
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        // SECURITY: an allow-list others can change is no allow-list (CWE-732)
        for mode in [0o664, 0o646, 0o666] {
            std::fs::set_permissions(&p, std::fs::Permissions::from_mode(mode)).unwrap();
            assert!(load_model_catalog(&p).is_err(), "{mode:o}");
        }
        // SECURITY: a FIFO at the path is refused without blocking start-up (CWE-400)
        let fifo = dir.join("fifo");
        let st = std::process::Command::new("mkfifo")
            .arg("-m")
            .arg("600")
            .arg(&fifo)
            .status()
            .unwrap();
        assert!(st.success());
        assert!(load_model_catalog(fifo.to_str().unwrap()).is_err());
    }
    let big = write_catalog(
        &dir,
        &(local_doc() + &" ".repeat(MAX_CATALOG_FILE_BYTES as usize)),
        0o600,
    );
    assert!(load_model_catalog(&big).is_err(), "CWE-770");
    let _ = std::fs::remove_dir_all(&dir);
}

#[test]
fn configuration() {
    let dir = temp_dir();
    let good = write_catalog(&dir, &local_doc(), 0o600);
    let bad = write_catalog(
        &dir,
        &doc(
            json!([{"name": "m", "digest": da()}]),
            json!({"version": 2}),
        ),
        0o600,
    );
    let cfg = |extra: &[(&str, &str)]| {
        let extra: HashMap<String, String> = extra
            .iter()
            .map(|(k, v)| (k.to_string(), v.to_string()))
            .collect();
        Config::from_lookup(&move |k| {
            if k == "GATEWAY_ADMIN_KEY" {
                return Some(ADMIN.into());
            }
            extra.get(k).cloned()
        })
    };
    let c = cfg(&[("GATEWAY_MODEL_CATALOG_FILE", &good)]).unwrap();
    assert!(c.model_catalog.unwrap().lookup("local:1b").is_some());
    assert!(cfg(&[]).unwrap().model_catalog.is_none());
    let e = cfg(&[("GATEWAY_MODEL_CATALOG_FILE", &bad)]).unwrap_err();
    assert!(e.starts_with("GATEWAY_MODEL_CATALOG_FILE"), "{e}");
    assert!(cfg(&[("GATEWAY_MODEL_CATALOG_FILE", "/nonexistent/catalog.json")]).is_err());
    // needs attached nodes (Go gateway only): refused, not silently ignored
    assert!(cfg(&[("GATEWAY_MODEL_AUTO_PROVISION", "true")]).is_err());
    let _ = std::fs::remove_dir_all(&dir);
}

// ---------------------------------------------------------------- routes

/// The gateway's own Ollama (tags with digests, show, pull, delete) and, on other paths, a contributor node that
/// counts the calls it gets (chat, embed).
struct Mock {
    models: Mutex<HashMap<String, String>>,
    pulls: Mutex<Vec<Value>>,
    pull_digest: Mutex<String>,
    calls: AtomicUsize,
}

fn reply(status: u16, v: Value) -> Response {
    (StatusCode::from_u16(status).unwrap(), axum::Json(v)).into_response()
}

async fn mock_handler(State(o): State<Arc<Mock>>, uri: axum::http::Uri, body: Bytes) -> Response {
    let b: Value = serde_json::from_slice(&body).unwrap_or(Value::Null);
    let model = b["model"].as_str().unwrap_or("").to_string();
    match uri.path() {
        "/api/tags" => {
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
            let has = o.models.lock().unwrap().contains_key(&model);
            reply(if has { 200 } else { 404 }, json!({"details": {}}))
        }
        "/api/pull" => {
            o.pulls.lock().unwrap().push(b.clone());
            let d = o.pull_digest.lock().unwrap().clone();
            o.models.lock().unwrap().insert(model, d);
            reply(200, json!({"status": "success"}))
        }
        "/api/delete" => {
            o.models.lock().unwrap().remove(&model);
            StatusCode::OK.into_response()
        }
        "/api/embed" => {
            o.calls.fetch_add(1, Ordering::SeqCst);
            let n = b["input"].as_array().map(|l| l.len()).unwrap_or(0);
            reply(
                200,
                json!({"model": model, "embeddings": vec![json!([0.5]); n]}),
            )
        }
        _ => {
            o.calls.fetch_add(1, Ordering::SeqCst);
            reply(
                200,
                json!({"message": {"role": "assistant", "content": "hi"}, "done": true, "done_reason": "stop",
                "prompt_eval_count": 1, "eval_count": 1}),
            )
        }
    }
}

async fn start_mock() -> (String, Arc<Mock>) {
    let o = Arc::new(Mock {
        models: Mutex::new(HashMap::from([("local:1b".to_string(), da())])),
        pulls: Mutex::new(vec![]),
        pull_digest: Mutex::new(da()),
        calls: AtomicUsize::new(0),
    });
    let app = Router::new()
        .route("/*p", any(mock_handler))
        .with_state(o.clone());
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    tokio::spawn(async move { axum::serve(l, app).await.unwrap() });
    (url, o)
}

struct Env {
    url: String,
    c: reqwest::Client,
    gw: Arc<Gateway>,
    ollama: Arc<Mock>,
    dir: PathBuf,
}

impl Drop for Env {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.dir);
    }
}

fn catalog_doc() -> String {
    doc(
        json!([{"name": "local:1b", "digest": format!("sha256:{}", da())}, {"name": "mock:7b", "digest": da()},
               {"name": "new:1b", "digest": da()}]),
        json!({}),
    )
}

/// A gateway with a local Ollama (local:1b, digest a...) and the given catalog (None = no catalog file).
async fn setup(catalog: Option<String>, tune: impl FnOnce(&mut Config)) -> Env {
    let (ourl, ollama) = start_mock().await;
    let dir = temp_dir();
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
    // Gateway::new loads the file itself when the Config was built without it (as here).
    cfg.model_catalog_file = catalog
        .map(|c| write_catalog(&dir, &c, 0o600))
        .unwrap_or_default();
    tune(&mut cfg);
    let gw = Gateway::new(cfg);
    let l = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    let g2 = gw.clone();
    tokio::spawn(async move { g2.serve(l).await.unwrap() });
    gw.refresh_local().await;
    Env {
        url,
        c: reqwest::Client::new(),
        gw,
        ollama,
        dir,
    }
}

impl Env {
    async fn call(
        &self,
        method: &str,
        path: &str,
        key: Option<&str>,
        body: Option<Value>,
    ) -> (u16, Value) {
        let mut r = self
            .c
            .request(method.parse().unwrap(), format!("{}{}", self.url, path));
        if let Some(k) = key {
            r = r.header("Authorization", format!("Bearer {k}"));
        }
        if let Some(b) = body {
            r = r.json(&b);
        }
        let resp = r.send().await.unwrap();
        let status = resp.status().as_u16();
        let text = resp.text().await.unwrap();
        (status, serde_json::from_str(&text).unwrap_or(Value::Null))
    }
    async fn ids(&self) -> Vec<String> {
        let (_, j) = self.call("GET", "/v1/models", Some(ADMIN), None).await;
        j["data"]
            .as_array()
            .unwrap()
            .iter()
            .map(|m| m["id"].as_str().unwrap().to_string())
            .collect()
    }
    async fn chat(&self, model: &str) -> (u16, Value) {
        self.call(
            "POST",
            "/v1/chat/completions",
            Some(ADMIN),
            Some(json!({"model": model, "messages": [{"role": "user", "content": "hi"}]})),
        )
        .await
    }
    async fn add_node(&self, name: &str, models: &[&str], kind: &str) -> Arc<Mock> {
        let (ep, m) = start_mock().await;
        let (s, j) = self
            .call(
                "POST",
                "/v1/nodes/register",
                Some(ENROLL),
                Some(json!({"name": name, "kind": kind,
            "vram_gb": 24, "ram_gb": 64, "cpu_cores": 8, "endpoint": ep, "models": models})),
            )
            .await;
        assert_eq!(s, 201, "{j}");
        m
    }
    fn reason(&self, name: &str, model: &str) -> &'static str {
        let n = p2p_gateway::core::lock(&self.gw.reg.nodes)
            .values()
            .find(|n| n.name == name)
            .cloned()
            .unwrap();
        self.gw.reg.catalog_reason(&n, model)
    }
    async fn user_key(&self) -> String {
        let (_, j) = self
            .call(
                "POST",
                "/v1/admin/keys",
                Some(ADMIN),
                Some(json!({"name": "u"})),
            )
            .await;
        j["key"].as_str().unwrap().to_string()
    }
}

#[tokio::test]
async fn pinned_model_and_tag_swap() {
    let e = setup(Some(catalog_doc()), |_| {}).await;
    assert_eq!(e.ids().await, vec!["local:1b"]);
    assert_eq!(e.chat("local:1b").await.0, 200);
    assert_eq!(
        e.call(
            "POST",
            "/api/show",
            Some(ADMIN),
            Some(json!({"model": "local:1b"}))
        )
        .await
        .0,
        200
    );
    assert_eq!(
        e.call("GET", "/v1/models/local:1b", Some(ADMIN), None)
            .await
            .0,
        200
    );
    // SECURITY: the local Ollama now holds other content under the pinned tag (CWE-345)
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("local:1b".into(), db());
    e.gw.refresh_local().await;
    assert!(e.ids().await.is_empty());
    let (s, j) = e.chat("local:1b").await;
    assert_eq!((s, j["error"]["code"].as_str()), (503, Some("no_capacity")));
    assert_eq!(
        e.call(
            "POST",
            "/api/show",
            Some(ADMIN),
            Some(json!({"model": "local:1b"}))
        )
        .await
        .0,
        404
    );
    assert_eq!(
        e.reason("local-ollama", "local:1b"),
        "node's model digest differs from the catalog"
    );
    // a digest that is not sha256-shaped counts as no digest
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("local:1b".into(), "sha256:../../etc".into());
    e.gw.refresh_local().await;
    assert_eq!(
        e.reason("local-ollama", "local:1b"),
        "node does not report the model's digest"
    );
    // SECURITY: hex but too short is not a sha256 digest either, so it is dropped, not compared (CWE-20)
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("local:1b".into(), "sha256:abcd".into());
    e.gw.refresh_local().await;
    assert_eq!(
        e.reason("local-ollama", "local:1b"),
        "node does not report the model's digest"
    );
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("local:1b".into(), da());
    e.gw.refresh_local().await;
    assert_eq!(
        e.chat("local:1b").await.0,
        200,
        "the right content again: routed again"
    );
}

#[tokio::test]
async fn unlisted_model_is_404_everywhere() {
    let e = setup(Some(catalog_doc()), |_| {}).await;
    e.add_node("n1", &["other:7b"], "gpu").await;
    e.ollama
        .models
        .lock()
        .unwrap()
        .insert("other:7b".into(), da()); // even the local Ollama holding it
    e.gw.refresh_local().await;
    assert_eq!(e.ids().await, vec!["local:1b"]);
    let (s, j) = e.chat("other:7b").await;
    assert_eq!(
        (s, j["error"]["code"].as_str()),
        (404, Some("model_not_found"))
    );
    let k = Some(ADMIN);
    assert_eq!(
        e.call(
            "POST",
            "/v1/completions",
            k,
            Some(json!({"model": "other:7b", "prompt": "hi"}))
        )
        .await
        .0,
        404
    );
    assert_eq!(
        e.call(
            "POST",
            "/api/embed",
            k,
            Some(json!({"model": "other:7b", "input": "hi"}))
        )
        .await
        .0,
        404
    );
    assert_eq!(
        e.call("POST", "/api/show", k, Some(json!({"model": "other:7b"})))
            .await
            .0,
        404
    );
    assert_eq!(e.call("GET", "/v1/models/other:7b", k, None).await.0, 404);
}

#[tokio::test]
async fn http_and_distributed_nodes_cannot_prove_a_digest() {
    let e = setup(Some(catalog_doc()), |_| {}).await;
    let n = e.add_node("n1", &["mock:7b"], "gpu").await;
    let d = e.add_node("d1", &["mock:7b"], "distributed").await;
    assert!(!e.ids().await.contains(&"mock:7b".to_string()));
    let (s, j) = e.chat("mock:7b").await;
    assert_eq!((s, j["error"]["code"].as_str()), (503, Some("no_capacity")));
    assert_eq!(
        e.call(
            "POST",
            "/api/embed",
            Some(ADMIN),
            Some(json!({"model": "mock:7b", "input": "hi"}))
        )
        .await
        .0,
        503
    );
    assert_eq!(
        n.calls.load(Ordering::SeqCst) + d.calls.load(Ordering::SeqCst),
        0,
        "the nodes were never asked"
    );
    assert_eq!(
        e.reason("n1", "mock:7b"),
        "node does not report the model's digest"
    );
}

#[tokio::test]
async fn pull_only_catalog_models_with_the_pin() {
    let e = setup(Some(catalog_doc()), |_| {}).await;
    let user = e.user_key().await;
    let pull = |m: &str, extra: Value| {
        let mut b = json!({"model": m, "local": true});
        if let Value::Object(o) = extra {
            for (k, v) in o {
                b[k] = v;
            }
        }
        b
    };
    assert_eq!(
        e.call(
            "POST",
            "/api/pull",
            Some(&user),
            Some(pull("new:1b", json!({})))
        )
        .await
        .0,
        403
    );
    let (s, j) = e
        .call(
            "POST",
            "/api/pull",
            Some(ADMIN),
            Some(pull("evil:1b", json!({}))),
        )
        .await;
    assert_eq!(
        (s, j),
        (404, json!({"error": "model is not in the gateway catalog"}))
    );
    assert_eq!(
        e.call(
            "POST",
            "/api/pull",
            Some(ADMIN),
            Some(pull("new:1b", json!({"digest": db()})))
        )
        .await
        .0,
        400
    );
    assert!(e.ollama.pulls.lock().unwrap().is_empty());
    let (s, j) = e
        .call(
            "POST",
            "/api/pull",
            Some(ADMIN),
            Some(pull("new:1b", json!({}))),
        )
        .await;
    assert_eq!(s, 200, "{j}");
    assert_eq!(j["digest"], json!(da()), "no digest given: the pin is used");
    assert!(e.ids().await.contains(&"new:1b".to_string()));
    // SECURITY: the registry serves other content under the pinned name: deleted again, never routed (CWE-494)
    *e.ollama.pull_digest.lock().unwrap() = db();
    let (s, j) = e
        .call(
            "POST",
            "/api/pull",
            Some(ADMIN),
            Some(pull("new:1b", json!({}))),
        )
        .await;
    assert_eq!(
        (s, j["results"][0]["error"].as_str()),
        (502, Some("digest_mismatch"))
    );
    assert!(!e.ids().await.contains(&"new:1b".to_string()));
}

#[tokio::test]
async fn admin_route_sizes_and_off() {
    let e = setup(Some(catalog_doc()), |_| {}).await;
    let (s, j) = e
        .call("GET", "/v1/admin/models/catalog", Some(ADMIN), None)
        .await;
    assert_eq!(s, 200);
    assert_eq!(
        (j["enabled"].clone(), j["auto_provision"].clone()),
        (json!(true), json!(false))
    );
    assert_eq!(j["allowed_sources"], json!(["registry.ollama.ai"]));
    let names: Vec<&str> = j["models"]
        .as_array()
        .unwrap()
        .iter()
        .map(|m| m["name"].as_str().unwrap())
        .collect();
    assert_eq!(names, vec!["local:1b", "mock:7b", "new:1b"]);
    assert_eq!(j["models"][0]["digest"], json!(format!("sha256:{}", da())));
    assert_eq!(j["provisioning"], json!([]));
    let user = e.user_key().await;
    assert_eq!(
        e.call("GET", "/v1/admin/models/catalog", Some(&user), None)
            .await
            .0,
        403,
        "admin only (NIST AC-6)"
    );
    assert_eq!(
        e.call("GET", "/v1/admin/models/catalog", None, None)
            .await
            .0,
        401
    );
    drop(e);
    // The catalog says local:1b needs 20 GB, more than the 8 GB local Ollama; GATEWAY_MODEL_VRAM_GB wins for x:1b.
    let sized = doc(
        json!([{"name": "local:1b", "digest": da(), "vram_gb": 20}, {"name": "x:1b", "digest": da(), "vram_gb": 20}]),
        json!({}),
    );
    let e = setup(Some(sized), |c| {
        c.model_vram_gb.insert("x:1b".into(), 1.0);
    })
    .await;
    e.ollama.models.lock().unwrap().insert("x:1b".into(), da());
    e.gw.refresh_local().await;
    assert_eq!(e.ids().await, vec!["x:1b"]);
    assert_eq!(
        e.gw.cfg.model_vram_gb,
        HashMap::from([("local:1b".to_string(), 20.0), ("x:1b".to_string(), 1.0)])
    );
    drop(e);
    let e = setup(None, |_| {}).await;
    let (_, j) = e
        .call("GET", "/v1/admin/models/catalog", Some(ADMIN), None)
        .await;
    assert_eq!(
        j,
        json!({"enabled": false, "auto_provision": false, "allowed_sources": [], "models": [], "provisioning": []})
    );
    e.add_node("n1", &["mock:7b"], "gpu").await;
    assert_eq!(
        e.ids().await,
        vec!["local:1b", "mock:7b"],
        "the rules are off: routing by name, as before"
    );
    assert_eq!(e.chat("mock:7b").await.0, 200);
}

#[test]
#[should_panic(expected = "GATEWAY_MODEL_CATALOG_FILE")]
fn gateway_refuses_to_start_with_a_bad_file() {
    let dir = temp_dir();
    let mut cfg =
        Config::from_lookup(&|k| (k == "GATEWAY_ADMIN_KEY").then(|| ADMIN.to_string())).unwrap();
    cfg.model_catalog_file = write_catalog(&dir, "{", 0o600);
    let _ = Gateway::new(cfg); // fail closed: never serve without the configured allow-list
}

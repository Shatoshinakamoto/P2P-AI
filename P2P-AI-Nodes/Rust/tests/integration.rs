//! Integration tests: real Node against mock gateway + mock Ollama (tiny_http). Real Ollama when P2P_REAL_OLLAMA=1.
use ed25519_dalek::{Signer, SigningKey};
use p2pnode::compression::{compress_b64, decompress_b64};
use p2pnode::config;
use p2pnode::crypto::{auth_bytes, base64_encode, envelope_bytes, sha256_hex, verify_signature};
use p2pnode::executor::Executor;
use p2pnode::node::Node;
use p2pnode::ollama::Ollama;
use serde_json::{json, Value};
use std::collections::{BTreeSet, HashMap};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use tiny_http::{Header, Response, Server};

fn d(c: char) -> String {
    c.to_string().repeat(64)
}

fn reply(req: tiny_http::Request, code: u16, body: String) {
    let h = Header::from_bytes("Content-Type", "application/json").unwrap();
    let _ = req.respond(
        Response::from_string(body)
            .with_status_code(code)
            .with_header(h),
    );
}
fn body_of(req: &mut tiny_http::Request) -> Value {
    let mut s = String::new();
    let _ = req.as_reader().read_to_string(&mut s);
    serde_json::from_str(&s).unwrap_or(json!({}))
}
fn nd(objs: &[Value]) -> String {
    objs.iter().map(|o| format!("{o}\n")).collect()
}

/// Writes an NDJSON answer slowly straight to the socket: `hang` before the first line and `delay` after each line (a
/// slow or loading model). tiny_http's own chunked writer buffers 8 KiB, so the raw writer is used and each line is
/// flushed; the body ends when the connection closes. A failed write (the node closed the stream) ends it early.
fn slow_ndjson(req: tiny_http::Request, lines: Vec<String>, hang: Duration, delay: Duration) {
    use std::io::Write;
    let mut w = req.into_writer();
    std::thread::sleep(hang);
    if w.write_all(
        b"HTTP/1.1 200 OK\r\nContent-Type: application/x-ndjson\r\nConnection: close\r\n\r\n",
    )
    .and_then(|_| w.flush())
    .is_err()
    {
        return;
    }
    for l in lines {
        if w.write_all(l.as_bytes()).and_then(|_| w.flush()).is_err() {
            return;
        }
        std::thread::sleep(delay);
    }
}

/// The streamed mock /api/pull (see `OlState::pull_events`), on its own thread.
fn pull_ndjson(
    req: tiny_http::Request,
    events: Vec<Value>,
    delay: Duration,
    st: Arc<Mutex<OlState>>,
    name: String,
) {
    use std::io::Write;
    let mut w = req.into_writer();
    // Chunked, so the node's reader sees the end of the body as soon as the last line is written (tiny_http keeps
    // the connection open after the raw writer is dropped, so "read until close" would wait for the idle limit).
    if w.write_all(b"HTTP/1.1 200 OK\r\nContent-Type: application/x-ndjson\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\n")
        .and_then(|_| w.flush())
        .is_err()
    {
        return;
    }
    for ev in events {
        if ev["status"] == "success" {
            let mut s = st.lock().unwrap();
            s.installed.insert(name.clone(), d('e'));
            let size = if s.pull_size != 0 { s.pull_size } else { 1000 };
            s.sizes.insert(name.clone(), size);
        }
        let line = match ev["__raw"].as_str() {
            Some(raw) => format!("{raw}\n"),
            None => format!("{ev}\n"),
        };
        let chunk = format!("{:x}\r\n{line}\r\n", line.len());
        if w.write_all(chunk.as_bytes())
            .and_then(|_| w.flush())
            .is_err()
        {
            return; // the node dropped the stream: the download stops
        }
        std::thread::sleep(delay);
    }
    let _ = w.write_all(b"0\r\n\r\n").and_then(|_| w.flush());
}

fn wait_for(f: impl Fn() -> bool) {
    let end = Instant::now() + Duration::from_secs(10);
    while Instant::now() < end {
        if f() {
            return;
        }
        std::thread::sleep(Duration::from_millis(20));
    }
    panic!("timeout waiting for condition");
}

struct OlState {
    installed: HashMap<String, String>,
    /// model name -> /api/tags size in bytes (default 1000)
    sizes: HashMap<String, i64>,
    loaded: BTreeSet<String>,
    requests: Vec<Value>,
    /// NODE-SPEC 11 tests: pause between /api/generate lines, and before the first one.
    chunk_delay: Duration,
    hang: Duration,
    /// NODE-SPEC 4.1 tests: a streamed /api/pull sends `pull_events` (None = just success) with `pull_delay` between
    /// them. Like Ollama, the model (with /api/tags size `pull_size`, 0 = 1000) is installed just before the
    /// "success" line, so a stream the node drops earlier installs nothing. `{"__raw": text}` sends a non-JSON line.
    pull_events: Option<Vec<Value>>,
    pull_delay: Duration,
    pull_size: i64,
    /// Added to the final /api/generate chunk (Ollama's backend timings; NODE-SPEC 3.3 tests).
    timings: Value,
}
struct MockOllama {
    url: String,
    st: Arc<Mutex<OlState>>,
}
impl MockOllama {
    fn new(installed: &[(&str, String)]) -> Self {
        let st = Arc::new(Mutex::new(OlState {
            installed: installed
                .iter()
                .map(|(a, b)| (a.to_string(), b.clone()))
                .collect(),
            loaded: BTreeSet::new(),
            requests: vec![],
            sizes: HashMap::new(),
            chunk_delay: Duration::ZERO,
            hang: Duration::ZERO,
            pull_events: None,
            pull_delay: Duration::ZERO,
            pull_size: 0,
            timings: json!({}),
        }));
        let srv = Server::http("127.0.0.1:0").unwrap();
        let url = format!("http://{}", srv.server_addr().to_ip().unwrap());
        let s2 = st.clone();
        std::thread::spawn(move || {
            for mut req in srv.incoming_requests() {
                let path = req.url().to_string();
                let b = body_of(&mut req);
                let mut s = s2.lock().unwrap();
                let out = match path.as_str() {
                    "/api/tags" => json!({"models": s.installed.iter().map(|(n, d)| json!({"name": n, "digest": d, "size": s.sizes.get(n).copied().unwrap_or(1000)})).collect::<Vec<_>>()}).to_string(),
                    "/api/ps" => json!({"models": s.loaded.iter().map(|n| json!({"name": n, "digest": s.installed.get(n), "size": 1000, "size_vram": 500})).collect::<Vec<_>>()}).to_string(),
                    "/api/version" => json!({"version": "mock"}).to_string(),
                    "/api/generate" => {
                        s.requests.push(json!({"path": path, "body": b}));
                        let model = b["model"].as_str().unwrap_or("").to_string();
                        if b["prompt"] == "" {
                            if b["keep_alive"] == 0 {
                                s.loaded.remove(&model);
                            } else {
                                s.loaded.insert(model);
                            }
                            json!({"done": true}).to_string()
                        } else {
                            let text = format!("echo:{}", b["prompt"].as_str().unwrap_or(""));
                            let words: Vec<&str> = text.split(' ').collect();
                            let mut v: Vec<Value> = words.iter().map(|w| json!({"response": format!("{w} "), "done": false})).collect();
                            let mut fin = json!({"response": "", "done": true, "eval_count": words.len()});
                            if let (Some(f), Some(t)) = (fin.as_object_mut(), s.timings.as_object()) {
                                f.extend(t.clone());
                            }
                            v.push(fin);
                            if !s.chunk_delay.is_zero() || !s.hang.is_zero() {
                                // Slow stream on its own thread, so /api/ps and /api/tags still answer meanwhile.
                                let lines: Vec<String> = v.iter().map(|o| format!("{o}\n")).collect();
                                let (hang, delay) = (s.hang, s.chunk_delay);
                                drop(s);
                                std::thread::spawn(move || slow_ndjson(req, lines, hang, delay));
                                continue;
                            }
                            nd(&v)
                        }
                    }
                    "/api/chat" => {
                        if let Some(t) = b["tools"].as_array() {
                            let f = &t[0]["function"]["name"];
                            nd(&[json!({"message": {"role": "assistant", "content": "", "tool_calls": [{"function": {"name": f, "arguments": {"x": 1}}}]}, "done": false}), json!({"done": true, "eval_count": 1})])
                        } else {
                            nd(&[json!({"message": {"content": "hi "}, "done": false}), json!({"message": {"content": "there"}, "done": false}), json!({"done": true, "eval_count": 2})])
                        }
                    }
                    "/api/pull" => {
                        s.requests.push(json!({"path": path, "body": b}));
                        let name = b["model"].as_str().unwrap_or("").to_string();
                        if b["stream"] != true {
                            s.installed.insert(name, d('e'));
                            json!({"status": "success"}).to_string()
                        } else {
                            let events = s.pull_events.clone().unwrap_or_else(|| vec![json!({"status": "success"})]);
                            let (delay, st) = (s.pull_delay, s2.clone());
                            drop(s);
                            std::thread::spawn(move || pull_ndjson(req, events, delay, st, name));
                            continue;
                        }
                    }
                    "/api/delete" => {
                        s.requests.push(json!({"path": path, "body": b}));
                        let name = b["model"].as_str().unwrap_or("").to_string();
                        s.installed.remove(&name);
                        s.sizes.remove(&name);
                        "{}".to_string()
                    }
                    _ => {
                        drop(s);
                        reply(req, 404, "{}".into());
                        continue;
                    }
                };
                drop(s);
                reply(req, 200, out);
            }
        });
        MockOllama { url, st }
    }
    fn set_loaded(&self, names: &[&str]) {
        self.st
            .lock()
            .unwrap()
            .loaded
            .extend(names.iter().map(|s| s.to_string()));
    }
    fn loaded(&self) -> Vec<String> {
        self.st.lock().unwrap().loaded.iter().cloned().collect()
    }
}

#[derive(Default)]
struct GwState {
    gateway_id_rep: String,
    token: String,
    queue: Vec<Value>,
    heartbeats: Vec<Value>,
    events: HashMap<String, Vec<Value>>,
    results: HashMap<String, Value>,
    // NODE-SPEC 11 retry tests: answer the next N terminal events / command results with fail_status.
    fail_terminal: usize,
    fail_results: usize,
    fail_status: u16,
    terminal_attempts: HashMap<String, usize>,
    result_attempts: HashMap<String, usize>,
    caps: Value,
    auth_ok: bool,
    cn: Vec<u8>,
    sn: Vec<u8>,
    npub: Vec<u8>,
}
struct MockGateway {
    url: String,
    key: SigningKey,
    st: Arc<Mutex<GwState>>,
}
#[derive(Default)]
struct EnvOpts {
    issued: i64,
    expires: i64,
    key: Option<SigningKey>,
    gid: Option<&'static str>,
}
fn rand_bytes(n: usize) -> Vec<u8> {
    let mut v = vec![0u8; n];
    rand::RngCore::fill_bytes(&mut rand::thread_rng(), &mut v);
    v
}
fn now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_secs() as i64
}
fn hx(b: &[u8]) -> String {
    hex::encode(b)
}

impl MockGateway {
    fn new() -> Self {
        let key = SigningKey::from_bytes(&rand_bytes(32).try_into().unwrap());
        let st = Arc::new(Mutex::new(GwState {
            gateway_id_rep: "gw-1".into(),
            fail_status: 503,
            ..Default::default()
        }));
        let srv = Server::http("127.0.0.1:0").unwrap();
        let url = format!("http://{}", srv.server_addr().to_ip().unwrap());
        let s2 = st.clone();
        std::thread::spawn(move || {
            for mut req in srv.incoming_requests() {
                let path = req.url().to_string();
                let auth = req
                    .headers()
                    .iter()
                    .find(|h| h.field.equiv("Authorization"))
                    .map(|h| h.value.to_string())
                    .unwrap_or_default();
                let b = body_of(&mut req);
                let mut g = s2.lock().unwrap();
                let (code, out) = match path.as_str() {
                    "/v1/node/hello" => {
                        g.sn = rand_bytes(32);
                        g.cn = hex::decode(b["client_nonce_hex"].as_str().unwrap_or(""))
                            .unwrap_or_default();
                        g.npub =
                            hex::decode(b["identity"]["public_key_hex"].as_str().unwrap_or(""))
                                .unwrap_or_default();
                        (
                            200,
                            json!({"gateway_id": g.gateway_id_rep, "server_nonce_hex": hx(&g.sn)}),
                        )
                    }
                    "/v1/node/auth" => {
                        let sig = hex::decode(b["signature_hex"].as_str().unwrap_or(""))
                            .unwrap_or_default();
                        g.auth_ok =
                            verify_signature(&g.npub, &auth_bytes(&g.cn, &g.sn, "gw-1"), &sig);
                        if g.auth_ok {
                            g.token = hx(&rand_bytes(16));
                            (200, json!({"session_token": g.token}))
                        } else {
                            (401, json!({}))
                        }
                    }
                    _ if auth != format!("Bearer {}", g.token) => (401, json!({})),
                    "/v1/node/capabilities" => {
                        g.caps = b;
                        (200, json!({}))
                    }
                    "/v1/node/heartbeat" => {
                        g.heartbeats.push(b);
                        let q = std::mem::take(&mut g.queue);
                        (200, json!({"commands": q}))
                    }
                    "/v1/node/events" => {
                        let id = b["job_id"].as_str().unwrap_or("").to_string();
                        let t = b["event"]["type"].as_str().unwrap_or("");
                        if t == "completed" || t == "error" {
                            *g.terminal_attempts.entry(id.clone()).or_default() += 1;
                        }
                        if (t == "completed" || t == "error") && g.fail_terminal > 0 {
                            g.fail_terminal -= 1;
                            (g.fail_status, json!({}))
                        } else {
                            g.events.entry(id).or_default().push(b["event"].clone());
                            (200, json!({}))
                        }
                    }
                    "/v1/node/command_result" => {
                        let id = b["command_id"].as_str().unwrap_or("").to_string();
                        *g.result_attempts.entry(id.clone()).or_default() += 1;
                        if g.fail_results > 0 {
                            g.fail_results -= 1;
                            (g.fail_status, json!({}))
                        } else {
                            g.results.insert(id, b);
                            (200, json!({}))
                        }
                    }
                    _ => (404, json!({})),
                };
                drop(g);
                reply(req, code, out.to_string());
            }
        });
        MockGateway { url, key, st }
    }
    fn pub_hex(&self) -> String {
        hx(self.key.verifying_key().as_bytes())
    }
    fn envelope(&self, cmd: &Value, o: EnvOpts) -> Value {
        let issued = if o.issued == 0 { now() } else { o.issued };
        let expires = if o.expires == 0 {
            issued + 60
        } else {
            o.expires
        };
        let gid = o.gid.unwrap_or("gw-1");
        let nonce = rand_bytes(16);
        let payload = cmd.to_string().into_bytes();
        let key = o.key.as_ref().unwrap_or(&self.key);
        let sig = key
            .sign(&envelope_bytes(gid, issued, expires, &nonce, &payload))
            .to_bytes();
        json!({"payload_b64": base64_encode(&payload), "signature_hex": hx(&sig), "gateway_id": gid, "issued_at_unix": issued,
            "expires_at_unix": expires, "nonce_hex": hx(&nonce), "command_id": cmd["command_id"]})
    }
    fn send(&self, cmd: Value, o: EnvOpts) {
        let e = self.envelope(&cmd, o);
        self.st.lock().unwrap().queue.push(e);
    }
    fn result(&self, id: &str) -> Value {
        self.st
            .lock()
            .unwrap()
            .results
            .get(id)
            .cloned()
            .unwrap_or(Value::Null)
    }
    fn events(&self, id: &str) -> Vec<Value> {
        self.st
            .lock()
            .unwrap()
            .events
            .get(id)
            .cloned()
            .unwrap_or_default()
    }
}

fn cmd(id: &str, typ: &str, body: Value) -> Value {
    json!({"command_id": id, "type": typ, typ: body})
}
fn done(ev: &[Value]) -> bool {
    ev.iter()
        .any(|e| e["type"] == "completed" || e["type"] == "error")
}
fn tokens(ev: &[Value]) -> String {
    ev.iter().filter_map(|e| e["token"].as_str()).collect()
}
fn emsg(r: &Value) -> String {
    r["error"]["message"].as_str().unwrap_or("").to_string()
}
fn ecode(r: &Value) -> String {
    r["error"]["code"].as_str().unwrap_or("").to_string()
}

/// Turns the host GPU probe off once, before any test builds a Node, so no test depends on the machine's GPU.
/// The Go, C++ and TypeScript tests do the same, Python passes `"gpus": []`, and CI sets the variable for every
/// job. Without it, `register_and_capabilities` failed on a Windows PC with a GPU (smaller recommended models).
/// Every Node in this file is built from `cfg_json`, so the variable is set before the first `detect()` runs.
/// std's environment lock orders this write against the other test threads' reads.
fn no_host_gpu_probe() {
    static ONCE: std::sync::Once = std::sync::Once::new();
    ONCE.call_once(|| std::env::set_var("P2P_NODE_GPU_PROBE", "0"));
}

fn cfg_json(gw: &MockGateway, ol: &MockOllama) -> Value {
    no_host_gpu_probe();
    let key = std::env::temp_dir().join(format!(
        "p2pnode-rust-test-{}-{}",
        std::process::id(),
        hx(&rand_bytes(4))
    ));
    json!({"node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub_hex(), "identity_key_file": key,
        "ollama_url": ol.url, "status_listen": "", "hardware": {"cpu_cores": 4, "ram_gb": 16}, "compress_min_bytes": 16,
        // cpu_util_pct() samples the real /proc/loadavg (capped at 100) and the policy rejects only when it is
        // strictly greater than this limit, so 100 keeps a busy CI runner from tripping the overload guard.
        // The overload rule itself stays covered by the "infer cpu overloaded" vector in spec/vectors.json (unit.rs).
        "max_cpu_util_pct": 100, "max_ram_util_pct": 100})
}

fn setup() -> (MockGateway, MockOllama, Node) {
    let gw = MockGateway::new();
    let ol = MockOllama::new(&[
        ("llama3.2:1b", d('1')),
        ("llama3.2:3b", d('2')),
        ("qwen2.5:7b", d('3')),
        ("random-model:1", d('f')),
    ]);
    let n = Node::new(config::parse(&cfg_json(&gw, &ol).to_string()).unwrap()).unwrap();
    (gw, ol, n)
}

/// GET /status on the loopback status server returns the full status (the same keys as the other nodes), with
/// `hardware.gpus` as a list of {vendor, model, vram_gb, backend}; unknown paths are 404.
#[test]
fn status_server_full_status_and_gpu_list() {
    use std::io::{Read, Write};
    let gw = MockGateway::new();
    let ol = MockOllama::new(&[("llama3.2:1b", d('1'))]);
    // Reserve a free loopback port, then let the node bind it.
    let port = std::net::TcpListener::bind("127.0.0.1:0")
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let mut c = cfg_json(&gw, &ol);
    c["status_listen"] = json!(format!("127.0.0.1:{port}"));
    c["hardware"]["gpus"] = json!([{"vendor": "nvidia", "model": "Test GPU", "vram_gb": 8.0}]);
    let n = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    assert_eq!(n.run(true), 0);
    let get = |path: &str| -> String {
        let mut s = std::net::TcpStream::connect(("127.0.0.1", port)).unwrap();
        // Two writes on purpose: the server must read the whole request, not just the first segment.
        s.write_all(format!("GET {path} HTTP/1.1\r\n").as_bytes())
            .unwrap();
        s.write_all(b"Host: 127.0.0.1\r\n\r\n").unwrap();
        let mut out = String::new();
        s.read_to_string(&mut out).unwrap();
        out
    };
    let resp = get("/status");
    let missing = get("/statusx");
    // Stop only after both requests: once stopped, the listener closes and new connections are reset.
    n.stop_handle()
        .store(true, std::sync::atomic::Ordering::SeqCst);
    assert!(missing.starts_with("HTTP/1.1 404"), "{missing}");
    assert!(resp.starts_with("HTTP/1.1 200"), "{resp}");
    let body: Value = serde_json::from_str(resp.split("\r\n\r\n").nth(1).unwrap()).unwrap();
    for k in [
        "peer_id",
        "mode",
        "registered",
        "version",
        "hardware",
        "loaded",
        "counters",
        "active_jobs",
    ] {
        assert!(body.get(k).is_some(), "missing {k}: {body}");
    }
    assert_eq!(body["registered"], true);
    assert_eq!(
        body["hardware"]["gpus"],
        json!([{"vendor": "nvidia", "model": "Test GPU", "vram_gb": 8.0, "backend": "cuda"}])
    );
}

fn clear_loaded(ol: &MockOllama) {
    ol.st.lock().unwrap().loaded.clear();
}

/// Docker recovery stage: the provider Ollama restarted, nothing is loaded; with auto_load the
/// node loads its allowed, installed model again by itself.
#[test]
fn auto_load_recovers_after_ollama_restart() {
    let (gw, ol, _) = setup();
    let mut c = cfg_json(&gw, &ol);
    c["auto_load"] = json!(true);
    c["allowed_models"] = json!(["not-installed:1", "llama3.2:3b"]);
    let n = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    n.cycle().unwrap();
    n.wait_jobs();
    assert_eq!(ol.loaded(), vec!["llama3.2:3b".to_string()]);
    clear_loaded(&ol);
    n.cycle().unwrap();
    n.wait_jobs();
    assert_eq!(ol.loaded(), vec!["llama3.2:3b".to_string()]);
}

#[test]
fn auto_load_off_by_default_and_never_pulls() {
    let (gw, ol, n) = setup();
    assert!(!n.cfg.auto_load);
    n.cycle().unwrap();
    n.wait_jobs();
    assert!(ol.loaded().is_empty());
    let mut c = cfg_json(&gw, &ol);
    c["auto_load"] = json!(true);
    c["allow_pull"] = json!(true);
    c["allowed_models"] = json!(["evil-model:1"]);
    let n2 = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    n2.cycle().unwrap();
    n2.wait_jobs();
    assert!(ol.loaded().is_empty());
    assert!(!ol.st.lock().unwrap().installed.contains_key("evil-model:1"));
    c["auto_load"] = json!("yes");
    assert!(config::parse(&c.to_string()).is_err());
}

#[test]
fn auto_load_skipped_without_model_slots() {
    let (gw, ol, _) = setup();
    let mut c = cfg_json(&gw, &ol);
    c["auto_load"] = json!(true);
    c["max_loaded_models"] = json!(0);
    c["allowed_models"] = json!(["llama3.2:1b"]);
    let n = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    n.cycle().unwrap();
    n.wait_jobs();
    assert!(ol.loaded().is_empty());
}

#[test]
fn register_and_capabilities() {
    let (gw, _ol, n) = setup();
    n.cycle().unwrap();
    let g = gw.st.lock().unwrap();
    assert!(g.auth_ok);
    assert_eq!(g.caps["peer_id"], n.ident.peer_id.as_str());
    assert_eq!(g.caps["max_loaded_models"], 2);
    assert_eq!(g.caps["serve_public_network"], false);
    assert_eq!(
        g.caps["recommended_models"],
        json!(["llama3.1:8b", "llama3.2:3b"])
    );
    assert_eq!(g.heartbeats.len(), 1);
}

#[test]
fn gateway_identity_mismatch() {
    let (gw, _ol, n) = setup();
    gw.st.lock().unwrap().gateway_id_rep = "evil".into();
    assert!(n.register().is_err());
}

#[test]
fn load_cap_and_unload() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    for (id, name, dg) in [
        ("l1", "llama3.2:1b", d('1')),
        ("l2", "llama3.2:3b", d('2')),
        ("l3", "qwen2.5:7b", d('3')),
    ] {
        gw.send(
            cmd(
                id,
                "load_model",
                json!({"model": {"name": name, "digest": dg}}),
            ),
            EnvOpts::default(),
        );
    }
    n.cycle().unwrap();
    assert_eq!(gw.result("l1")["ok"], true);
    assert_eq!(gw.result("l2")["ok"], true);
    assert_ne!(gw.result("l3")["ok"], true);
    assert_eq!(emsg(&gw.result("l3")), "too_many_models");
    assert_eq!(ol.loaded(), vec!["llama3.2:1b", "llama3.2:3b"]);
    gw.send(
        cmd("u1", "unload_model", json!({"digest": d('1')})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    assert_eq!(gw.result("u1")["ok"], true);
    assert_eq!(ol.loaded(), vec!["llama3.2:3b"]);
}

#[test]
fn allowlist_denied() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    gw.send(
        cmd(
            "x",
            "load_model",
            json!({"model": {"name": "random-model:1", "digest": d('f')}}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    assert_eq!(ecode(&gw.result("x")), "permission_denied");
    assert!(ol.loaded().is_empty());
}

#[test]
fn bad_envelopes_and_replay() {
    let (gw, _ol, n) = setup();
    n.cycle().unwrap();
    let other = SigningKey::from_bytes(&rand_bytes(32).try_into().unwrap());
    gw.send(
        cmd("e1", "health_check", json!({})),
        EnvOpts {
            issued: 1,
            expires: 2,
            ..Default::default()
        },
    );
    gw.send(
        cmd("e2", "health_check", json!({})),
        EnvOpts {
            gid: Some("other"),
            ..Default::default()
        },
    );
    gw.send(
        cmd("e3", "health_check", json!({})),
        EnvOpts {
            key: Some(other),
            ..Default::default()
        },
    );
    n.cycle().unwrap();
    for k in ["e1", "e2", "e3"] {
        let r = gw.result(k);
        assert!(!r.is_null() && r["ok"] != true, "{k} accepted: {r}");
    }
    gw.send(cmd("ok", "health_check", json!({})), EnvOpts::default());
    let e = gw.envelope(&cmd("r", "health_check", json!({})), EnvOpts::default());
    gw.st.lock().unwrap().queue.extend([e.clone(), e]);
    n.cycle().unwrap();
    assert_eq!(gw.result("ok")["ok"], true);
    assert_eq!(ecode(&gw.result("r")), "replay");
}

#[test]
fn unknown_command_rejected() {
    let (gw, _ol, n) = setup();
    n.cycle().unwrap();
    gw.send(
        cmd("sh", "exec_shell", json!({"cmd": "calc"})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    assert_eq!(ecode(&gw.result("sh")), "invalid_argument");
}

#[test]
fn inference_compressed_with_files() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    gw.send(
        cmd("r1", "run_inference", json!({"job_id": "j1", "model_digest": d('1'), "prompt_gzip_b64": compress_b64("hello world ".repeat(10).as_bytes()),
            "options": {"max_tokens": 64, "temperature": 0.1, "context_tokens": 512},
            "files": [{"name": "f.txt", "gzip_b64": compress_b64(b"FILEBODY"), "sha256": sha256_hex(b"FILEBODY")}]})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("j1")));
    let ev = gw.events("j1");
    assert_eq!(ev[0]["type"], "queued");
    let text = tokens(&ev);
    let last = ev.last().unwrap();
    assert_eq!(last["type"], "completed", "{last}");
    assert!(text.contains("FILEBODY") && text.contains("hello"));
    let back = decompress_b64(last["result_gzip_b64"].as_str().unwrap(), 1 << 20).unwrap();
    assert_eq!(String::from_utf8(back.clone()).unwrap(), text);
    assert_eq!(last["result_sha256"], sha256_hex(&back).as_str());
    let reqs = ol.st.lock().unwrap().requests.clone();
    let opts = reqs.iter().find(|r| r["body"]["prompt"] != "").unwrap()["body"]["options"].clone();
    assert_eq!(
        opts,
        json!({"num_predict": 64, "temperature": 0.1, "num_ctx": 512})
    );
}

/// NODE-SPEC 3.3: Ollama's backend timings reach the gateway in the completed event, checked (CWE-20).
#[test]
fn completed_event_carries_backend_timings() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    let run = |job: &str, body: Value| -> Value {
        let mut b = json!({"job_id": job, "model_digest": d('1')});
        b.as_object_mut()
            .unwrap()
            .extend(body.as_object().unwrap().clone());
        gw.send(
            cmd(&format!("c-{job}"), "run_inference", b),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        wait_for(|| done(&gw.events(job)));
        let last = gw.events(job).last().unwrap().clone();
        assert_eq!(last["type"], "completed", "{last}");
        last
    };
    let picked = |ev: &Value| -> Value {
        let m: serde_json::Map<String, Value> =
            ["load_duration", "prompt_eval_duration", "eval_duration"]
                .iter()
                .filter_map(|f| ev.get(*f).map(|v| (f.to_string(), v.clone())))
                .collect();
        Value::Object(m)
    };
    let good = json!({"load_duration": 1500000, "prompt_eval_duration": 2500000, "eval_duration": 3500000});
    ol.st.lock().unwrap().timings = good.clone();
    assert_eq!(picked(&run("jtime", json!({"prompt": "a b"}))), good);
    // Hostile or broken backend numbers are left out; the job itself still completes.
    ol.st.lock().unwrap().timings =
        json!({"load_duration": -5, "prompt_eval_duration": "soon", "eval_duration": 0.5});
    assert_eq!(picked(&run("jbad", json!({"prompt": "a b"}))), json!({}));
    // The output-token cap stops the stream before Ollama's final chunk: no timings are sent.
    ol.st.lock().unwrap().timings = good;
    let long = (0..40)
        .map(|i| format!("w{i}"))
        .collect::<Vec<_>>()
        .join(" ");
    let capped = run(
        "jcap",
        json!({"prompt": long, "options": {"max_tokens": 3}}),
    );
    assert_eq!(picked(&capped), json!({}));
}

/// serve_public_network (default false): a command with origin `public_network` is refused with origin_denied,
/// also with an error event for inference; other origins and health checks are unaffected; opted in, it is served.
#[test]
fn public_network_origin_refused_unless_opted_in() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    let pn = |id: &str, job: &str, origin: &str| {
        cmd(
            id,
            "run_inference",
            json!({"job_id": job, "model_digest": d('1'), "prompt": "a b", "origin": origin}),
        )
    };
    gw.send(pn("pn1", "jpn1", "public_network"), EnvOpts::default());
    n.cycle().unwrap();
    let r = gw.result("pn1");
    assert_eq!(r["ok"], false, "{r}");
    assert_eq!(r["error"]["message"], "origin_denied");
    assert_eq!(r["error"]["code"], "permission_denied");
    wait_for(|| gw.events("jpn1").iter().any(|e| e["type"] == "error"));
    gw.send(pn("pn3", "jpn3", "owner"), EnvOpts::default());
    gw.send(
        cmd("pn4", "health_check", json!({"origin": "public_network"})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("jpn3")));
    assert_eq!(gw.events("jpn3").last().unwrap()["type"], "completed");
    assert_eq!(gw.result("pn4")["ok"], true);
}

#[test]
fn public_network_origin_served_when_opted_in() {
    let gw = MockGateway::new();
    let ol = MockOllama::new(&[("llama3.2:1b", d('1'))]);
    let mut j = cfg_json(&gw, &ol);
    j["serve_public_network"] = json!(true);
    let n = Node::new(config::parse(&j.to_string()).unwrap()).unwrap();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    gw.send(
        cmd("pn2", "run_inference", json!({"job_id": "jpn2", "model_digest": d('1'), "prompt": "a b", "origin": "public_network"})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("jpn2")));
    assert_eq!(gw.events("jpn2").last().unwrap()["type"], "completed");
}

#[test]
fn serve_public_network_config_is_strict() {
    let gw = MockGateway::new();
    let ol = MockOllama::new(&[("llama3.2:1b", d('1'))]);
    let mut j = cfg_json(&gw, &ol);
    assert!(!config::parse(&j.to_string()).unwrap().serve_public_network);
    j["serve_public_network"] = json!("true");
    assert!(config::parse(&j.to_string()).is_err());
}

/// NODE-SPEC 7: num_predict is always sent (the node's limit when none is given), a bad max_tokens never reaches
/// Ollama, and the node stops reading at the cap when the backend ignores num_predict.
#[test]
fn output_token_cap() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    let long = (0..40)
        .map(|i| format!("w{i}"))
        .collect::<Vec<_>>()
        .join(" ");
    gw.send(cmd("c1", "run_inference", json!({"job_id": "jcap", "model_digest": d('1'), "prompt": long, "options": {"max_tokens": 3}})), EnvOpts::default());
    gw.send(
        cmd(
            "c2",
            "run_inference",
            json!({"job_id": "jdef", "model_digest": d('1'), "prompt": "a b"}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("jcap")) && done(&gw.events("jdef")));
    // Second round: max_concurrent_jobs is 2, so a third job sent at once could be refused as resource_exhausted.
    gw.send(
        cmd(
            "c3",
            "run_inference",
            json!({"job_id": "jbad", "model_digest": d('1'), "prompt": "a b", "options": {"max_tokens": -1}}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("jbad")));
    let ev = gw.events("jcap");
    let last = ev.last().unwrap();
    assert_eq!(last["type"], "completed", "{last}");
    assert_eq!(last["tokens"], 3);
    assert_eq!(tokens(&ev), "echo:w0 w1 w2 "); // the mock prefixes "echo:"
    assert_eq!(ecode(gw.events("jbad").last().unwrap()), "invalid_argument");
    let reqs = ol.st.lock().unwrap().requests.clone();
    let np = |p: &str| -> Vec<Value> {
        reqs.iter()
            .filter(|r| r["body"]["prompt"] == p)
            .map(|r| r["body"]["options"]["num_predict"].clone())
            .collect()
    };
    assert_eq!(np(&long), vec![json!(3)]);
    assert_eq!(np("a b"), vec![json!(4096)]); // one request only: the -1 job never reached Ollama
}

#[test]
fn tool_calls_and_chat() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    gw.send(cmd("t1", "run_inference", json!({"job_id": "jt", "model_digest": d('1'), "prompt": "", "messages": [{"role": "user", "content": "w?"}],
        "tools": [{"type": "function", "function": {"name": "get_weather", "parameters": {}}}]})), EnvOpts::default());
    gw.send(cmd("t2", "run_inference", json!({"job_id": "jc", "model_digest": d('1'), "prompt": "", "messages": [{"role": "user", "content": "hi"}]})), EnvOpts::default());
    n.cycle().unwrap();
    wait_for(|| done(&gw.events("jt")) && done(&gw.events("jc")));
    let found = gw
        .events("jt")
        .iter()
        .any(|e| e["tool_calls"][0]["function"]["name"] == "get_weather");
    assert!(found);
    assert_eq!(tokens(&gw.events("jc")), "hi there");
}

#[test]
fn inference_policy_and_bomb() {
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    gw.send(
        cmd(
            "n1",
            "run_inference",
            json!({"job_id": "jn", "model_digest": d('1'), "prompt": "x"}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    ol.set_loaded(&["llama3.2:1b"]);
    gw.send(cmd("n2", "run_inference", json!({"job_id": "jctx", "model_digest": d('1'), "prompt": "x", "options": {"context_tokens": 1e6}})), EnvOpts::default());
    gw.send(cmd("n3", "run_inference", json!({"job_id": "jbomb", "model_digest": d('1'), "prompt_gzip_b64": compress_b64(&vec![0u8; 20_000_000])})), EnvOpts::default());
    n.cycle().unwrap();
    assert_eq!(emsg(&gw.result("n1")), "not_loaded");
    assert_eq!(emsg(&gw.result("n2")), "context_too_large");
    wait_for(|| done(&gw.events("jbomb")));
    assert_eq!(
        gw.events("jbomb").last().unwrap()["error"]["code"],
        "invalid_argument"
    );
}

#[test]
fn concurrency_limit_and_cancel() {
    let (gw, ol, _n) = setup();
    let mut c = config::parse(&cfg_json(&gw, &ol).to_string()).unwrap();
    c.max_concurrent_jobs = 1;
    let ex = Executor::new(c, Arc::new(Ollama::new(&ol.url)), Box::new(|_, _| {}));
    assert!(ex.admit("a").is_none());
    assert_eq!(ex.admit("b"), Some("resource_exhausted"));
    ex.cancel("a");
    assert!(ex.is_cancelled("a"));
}

#[test]
fn reconcile_hard_cap() {
    let (gw, ol, n) = setup();
    ol.set_loaded(&["llama3.2:1b", "llama3.2:3b", "qwen2.5:7b"]);
    n.cycle().unwrap();
    assert!(ol.loaded().len() <= 2);
    assert!(gw.st.lock().unwrap().heartbeats[0]["status"]
        .get("active_jobs")
        .is_some());
}

#[test]
fn reregister_after_401() {
    let (gw, _ol, n) = setup();
    n.cycle().unwrap();
    gw.st.lock().unwrap().token = "changed".into();
    assert!(n.cycle().is_err() && !n.registered());
    n.cycle().unwrap();
    assert!(n.registered());
}

#[test]
fn run_once_exit_codes() {
    let (gw, ol, n) = setup();
    assert_eq!(n.run(true), 0);
    let mut v = cfg_json(&gw, &ol);
    v["gateway_url"] = json!("http://127.0.0.1:1");
    let n2 = Node::new(config::parse(&v.to_string()).unwrap()).unwrap();
    assert_eq!(n2.run(true), 1);
}

#[test]
fn real_ollama_opt_in() {
    if std::env::var("P2P_REAL_OLLAMA").is_err() {
        eprintln!("skipped: set P2P_REAL_OLLAMA=1");
        return;
    }
    let o = Ollama::new("http://127.0.0.1:11434");
    assert!(o.alive());
    for t in o.tags().unwrap() {
        assert_eq!(t.digest.len(), 64);
    }
}

#[test]
fn http_client_never_follows_redirects() {
    // SECURITY: a 3xx from the gateway or Ollama is an error and the Location is never fetched, so signed requests
    // and prompts can't be bounced to another host (CWE-601). The target counts how often it is hit.
    use p2pnode::http::{Client, HttpErr};
    let hits = Arc::new(Mutex::new(0u32));
    let target = Server::http("127.0.0.1:0").unwrap();
    let target_url = format!("http://{}", target.server_addr().to_ip().unwrap());
    let h2 = hits.clone();
    std::thread::spawn(move || {
        for req in target.incoming_requests() {
            *h2.lock().unwrap() += 1;
            reply(req, 200, r#"{"ok":true}"#.into());
        }
    });
    let redir = Server::http("127.0.0.1:0").unwrap();
    let redir_url = format!("http://{}", redir.server_addr().to_ip().unwrap());
    std::thread::spawn(move || {
        for req in redir.incoming_requests() {
            let loc = Header::from_bytes("Location", format!("{target_url}/stolen")).unwrap();
            let _ = req.respond(
                Response::from_string("")
                    .with_status_code(302)
                    .with_header(loc),
            );
        }
    });
    let c = Client::new(&redir_url, Duration::from_secs(5));
    assert!(matches!(
        c.json(
            "POST",
            "/v1/nodes/register",
            Some(&json!({"a": 1})),
            Some("tok")
        ),
        Err(HttpErr::Status(302))
    ));
    assert!(matches!(
        c.stream("POST", "/api/generate", Some(&json!({})), |_| true),
        Err(HttpErr::Status(302))
    ));
    let p = Client::new_with_policy(&redir_url, Duration::from_secs(5), false);
    assert!(matches!(
        p.json("GET", "/api/tags", None, None),
        Err(HttpErr::Status(302))
    ));
    assert_eq!(*hits.lock().unwrap(), 0);
}

/// NODE-SPEC 4 resource admission: a model that can't fit in free RAM + VRAM, or any new load or job while RAM use is
/// above the limit, is refused with resource_exhausted before Ollama is asked to do anything.
#[test]
fn resource_admission_refuses_overcommit() {
    if p2pnode::mem::ram_status(16 << 30).1 < 0 {
        eprintln!("skipped: no RAM reading on this host");
        return;
    }
    let (gw, ol, n) = setup();
    n.cycle().unwrap();
    // 4 PiB: larger than any test machine's free memory.
    ol.st
        .lock()
        .unwrap()
        .sizes
        .insert("qwen2.5:7b".into(), 1 << 52);
    let load = |id: &str, name: &str, c: char| {
        gw.send(
            cmd(
                id,
                "load_model",
                json!({"model": {"name": name, "digest": d(c)}}),
            ),
            EnvOpts::default(),
        )
    };
    load("big", "qwen2.5:7b", '3');
    load("fits", "llama3.2:1b", '1');
    n.cycle().unwrap();
    wait_for(|| !gw.result("big").is_null() && !gw.result("fits").is_null());
    assert_eq!(
        gw.result("big")["error"],
        json!({"code": "resource_exhausted", "message": "insufficient_memory"})
    );
    assert_eq!(gw.result("fits")["ok"], true);
    assert_eq!(ol.loaded(), vec!["llama3.2:1b".to_string()]); // the big model never reached Ollama
                                                              // A second node on the same Ollama with a 1 % RAM limit (below any real reading): no new load and no job.
    let mut c = cfg_json(&gw, &ol);
    c["max_ram_util_pct"] = json!(1);
    let n2 = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    n2.cycle().unwrap();
    load("hot", "llama3.2:3b", '2');
    gw.send(
        cmd(
            "job",
            "run_inference",
            json!({"job_id": "jram", "model_digest": d('1'), "prompt": "a b"}),
        ),
        EnvOpts::default(),
    );
    load("again", "llama3.2:1b", '1'); // already loaded: a no-op, allowed
    n2.cycle().unwrap();
    wait_for(|| {
        ["hot", "job", "again"]
            .iter()
            .all(|k| !gw.result(k).is_null())
    });
    let overloaded = json!({"code": "resource_exhausted", "message": "overloaded"});
    assert_eq!(gw.result("hot")["error"], overloaded);
    assert_eq!(gw.result("job")["error"], overloaded);
    assert_eq!(
        gw.events("jram").last().unwrap()["error"]["code"],
        "resource_exhausted"
    );
    assert_eq!(gw.result("again")["ok"], true);
    assert_eq!(ol.loaded(), vec!["llama3.2:1b".to_string()]);
}

// ---- NODE-SPEC 11: cancellation, shutdown, retry, reconnect ----

/// Stops the node when dropped, including while a failed assertion unwinds.
struct StopOnDrop<'a>(&'a Node);
impl Drop for StopOnDrop<'_> {
    fn drop(&mut self) {
        self.0.shutdown();
    }
}

fn many_words() -> String {
    vec!["w"; 200].join(" ")
}
fn last(gw: &MockGateway, id: &str) -> Value {
    gw.events(id).last().cloned().unwrap_or(Value::Null)
}
fn has(gw: &MockGateway, id: &str, t: &str) -> bool {
    gw.events(id).iter().any(|e| e["type"] == t)
}

#[test]
fn cancel_job_ends_running_job() {
    let (gw, ol, n) = setup();
    ol.set_loaded(&["llama3.2:1b"]);
    ol.st.lock().unwrap().chunk_delay = Duration::from_millis(50);
    n.cycle().unwrap();
    gw.send(
        cmd(
            "r",
            "run_inference",
            json!({"job_id": "jc", "model_digest": d('1'), "prompt": many_words()}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| has(&gw, "jc", "token"));
    gw.send(
        cmd("c", "cancel_job", json!({"job_id": "jc"})),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| last(&gw, "jc")["type"] == "error");
    assert_eq!(
        last(&gw, "jc")["error"],
        json!({"code": "cancelled", "message": "job cancelled"})
    );
}

#[test]
fn shutdown_ends_running_jobs_with_unavailable() {
    let (gw, ol, mut n) = setup();
    ol.set_loaded(&["llama3.2:1b"]);
    ol.st.lock().unwrap().chunk_delay = Duration::from_millis(50);
    let port = std::net::TcpListener::bind("127.0.0.1:0")
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    n.cfg.status_listen = format!("127.0.0.1:{port}");
    n.cfg.heartbeat_interval_s = 0.05;
    gw.send(
        cmd(
            "r",
            "run_inference",
            json!({"job_id": "js", "model_digest": d('1'), "prompt": many_words()}),
        ),
        EnvOpts::default(),
    );
    let n = &n;
    std::thread::scope(|sc| {
        let h = sc.spawn(|| n.run(false));
        let _guard = StopOnDrop(n); // a failed wait below must not leave run() going, or the scope never ends
        wait_for(|| has(&gw, "js", "token"));
        let t0 = Instant::now();
        n.shutdown();
        assert_eq!(h.join().unwrap(), 0);
        assert!(
            t0.elapsed() < Duration::from_secs(3),
            "stopped at the next chunk, not after the grace period"
        );
    });
    assert!(n.drained());
    assert_eq!(
        last(&gw, "js"),
        json!({"type": "error", "error": {"code": "unavailable", "message": "node shutting down"}})
    );
    let beats = gw.st.lock().unwrap().heartbeats.len();
    std::thread::sleep(Duration::from_millis(200));
    assert_eq!(
        gw.st.lock().unwrap().heartbeats.len(),
        beats,
        "no heartbeat after shutdown"
    );
    std::thread::sleep(Duration::from_millis(100)); // the status thread notices the stop flag within 50 ms
    assert!(
        std::net::TcpStream::connect(("127.0.0.1", port)).is_err(),
        "status server closed"
    );
    // A command still being handled after shutdown began starts no job.
    let env = gw.envelope(
        &cmd(
            "late",
            "run_inference",
            json!({"job_id": "jl", "model_digest": d('1'), "prompt": "x"}),
        ),
        EnvOpts::default(),
    );
    n.handle_envelope(&env);
    assert_eq!(gw.result("late")["error"]["code"], "unavailable");
    assert_eq!(last(&gw, "jl")["error"]["code"], "unavailable");
}

#[test]
fn shutdown_abandons_jobs_stuck_in_ollama() {
    let (gw, ol, mut n) = setup();
    n.set_shutdown_grace(Duration::from_millis(300));
    ol.set_loaded(&["llama3.2:1b"]);
    ol.st.lock().unwrap().hang = Duration::from_secs(2);
    n.cfg.heartbeat_interval_s = 0.05;
    gw.send(
        cmd(
            "r",
            "run_inference",
            json!({"job_id": "jh", "model_digest": d('1'), "prompt": "x"}),
        ),
        EnvOpts::default(),
    );
    let n = &n;
    std::thread::scope(|sc| {
        let h = sc.spawn(|| n.run(false));
        let _guard = StopOnDrop(n); // a failed wait below must not leave run() going, or the scope never ends
        wait_for(|| has(&gw, "jh", "scheduled"));
        let t0 = Instant::now();
        n.shutdown();
        assert_eq!(h.join().unwrap(), 0);
        assert!(t0.elapsed() < Duration::from_secs(2));
    });
    assert!(!n.drained());
    assert_eq!(n.exec.active_jobs(), 1);
}

#[test]
fn terminal_events_and_results_are_retried() {
    let (gw, ol, n) = setup();
    ol.set_loaded(&["llama3.2:1b"]);
    n.cycle().unwrap();
    let set = |t: usize, r: usize, s: u16| {
        let mut g = gw.st.lock().unwrap();
        (g.fail_terminal, g.fail_results, g.fail_status) = (t, r, s);
    };
    let attempts = |j: &str| {
        gw.st
            .lock()
            .unwrap()
            .terminal_attempts
            .get(j)
            .copied()
            .unwrap_or(0)
    };
    set(1, 1, 503);
    gw.send(
        cmd(
            "r1",
            "run_inference",
            json!({"job_id": "j1", "model_digest": d('1'), "prompt": "a b"}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| has(&gw, "j1", "completed"));
    assert_eq!(attempts("j1"), 2);
    assert_eq!(gw.st.lock().unwrap().result_attempts["r1"], 2);
    set(5, 0, 503);
    gw.send(
        cmd(
            "r2",
            "run_inference",
            json!({"job_id": "j2", "model_digest": d('1'), "prompt": "a b"}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| attempts("j2") == 3);
    std::thread::sleep(Duration::from_millis(300));
    assert_eq!(attempts("j2"), 3, "at most 3 attempts");
    assert!(!has(&gw, "j2", "completed"));
    set(1, 0, 404);
    gw.send(
        cmd(
            "r3",
            "run_inference",
            json!({"job_id": "j3", "model_digest": d('1'), "prompt": "a b"}),
        ),
        EnvOpts::default(),
    );
    n.cycle().unwrap();
    wait_for(|| attempts("j3") == 1);
    std::thread::sleep(Duration::from_millis(300));
    assert_eq!(attempts("j3"), 1, "a 404 is final");
    set(0, 0, 503);
}

/// platform_file is sent as "platform" in capabilities; a bad file stops Node::new (fail closed).
#[test]
fn platform_file_in_capabilities() {
    let (gw, ol, n) = setup();
    assert!(n.capabilities().get("platform").is_none());
    let dir = std::env::temp_dir().join(format!("p2pnode-plat-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let pf = dir.join("platform.json");
    std::fs::write(
        &pf,
        r#"{"capabilities_version": 1, "os": {"family": "linux", "arch": "amd64"}}"#,
    )
    .unwrap();
    let mut c = cfg_json(&gw, &ol);
    c["platform_file"] = json!(pf.to_str().unwrap());
    let n2 = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    assert_eq!(n2.capabilities()["platform"]["os"]["family"], "linux");
    std::fs::write(&pf, r#"{"capabilities_version": 2}"#).unwrap();
    assert!(Node::new(config::parse(&c.to_string()).unwrap()).is_err());
}

// ---- NODE-SPEC 4.1: model disk quota on the load_model pull path ----
const GIB: i64 = 1 << 30;

fn pull_node(quota_gb: f64, used: i64) -> (MockGateway, MockOllama, Node) {
    let gw = MockGateway::new();
    let ol = MockOllama::new(&[("llama3.2:1b", d('1'))]);
    ol.st
        .lock()
        .unwrap()
        .sizes
        .insert("llama3.2:1b".into(), used);
    let mut c = cfg_json(&gw, &ol);
    c["allow_pull"] = json!(true);
    c["max_model_disk_gb"] = json!(quota_gb);
    let n = Node::new(config::parse(&c.to_string()).unwrap()).unwrap();
    (gw, ol, n)
}

fn pull_layer(d_: &str, total: i64, done: i64) -> Value {
    json!({"status": "pulling", "digest": format!("sha256:{d_}"), "total": total, "completed": done})
}

/// The same cases as the Python node's test_pull_disk_quota and the Go node's TestPullDiskQuota.
#[test]
fn pull_disk_quota() {
    let la = "a".repeat(64);
    let ok_ev = json!({"status": "success"});
    let mut crossing = vec![
        json!({"status": "pulling manifest"}),
        pull_layer(&la, GIB + 1, 0),
    ];
    for i in 0..20 {
        crossing.push(pull_layer(&la, GIB + 1, i));
    }
    crossing.push(ok_ev.clone());
    // (name, quota GB, used, events, pulled size, code, message, installed, deleted, pulled)
    let cases: Vec<(
        &str,
        f64,
        i64,
        Vec<Value>,
        i64,
        &str,
        &str,
        bool,
        bool,
        bool,
    )> = vec![
        (
            "no quota",
            0.0,
            0,
            vec![ok_ev.clone()],
            1000,
            "permission_denied",
            "disk_quota_unset",
            false,
            false,
            false,
        ),
        (
            "installed models fill the quota",
            1.0,
            GIB,
            vec![ok_ev.clone()],
            1000,
            "resource_exhausted",
            "disk_quota_exceeded",
            false,
            false,
            false,
        ),
        (
            "layer crosses the quota",
            2.0,
            GIB,
            crossing,
            1000,
            "resource_exhausted",
            "disk_quota_exceeded",
            false,
            false,
            true,
        ),
        (
            "ollama error",
            5.0,
            0,
            vec![
                json!({"status": "pulling manifest"}),
                json!({"error": "pull model manifest: file does not exist"}),
            ],
            1000,
            "internal",
            "pull failed",
            false,
            false,
            true,
        ),
        (
            "result above the quota is deleted",
            2.0,
            GIB,
            vec![pull_layer(&la, 10, 0), ok_ev.clone()],
            GIB + 1,
            "resource_exhausted",
            "disk_quota_exceeded",
            false,
            true,
            true,
        ),
        (
            "broken line after success",
            5.0,
            0,
            vec![ok_ev.clone(), json!({"__raw": "not json"})],
            1000,
            "internal",
            "pull failed",
            true,
            false,
            true,
        ),
        (
            "fits",
            2.0,
            GIB,
            vec![pull_layer(&la, GIB / 2, 0), ok_ev.clone()],
            GIB / 2,
            "",
            "",
            true,
            false,
            true,
        ),
    ];
    for (name, quota, used, events, size, code, msg, installed, deleted, pulled) in cases {
        let (gw, ol, n) = pull_node(quota, used);
        {
            let mut s = ol.st.lock().unwrap();
            s.pull_events = Some(events);
            s.pull_size = size;
            s.pull_delay = Duration::from_millis(20);
        }
        n.cycle().unwrap();
        let start = Instant::now();
        gw.send(
            cmd(
                "p",
                "load_model",
                json!({"model": {"name": "llama3.1:8b", "digest": d('e')}}),
            ),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        wait_for(|| !gw.result("p").is_null());
        let elapsed = start.elapsed();
        let r = gw.result("p");
        let s = ol.st.lock().unwrap();
        if code.is_empty() {
            assert_eq!(r["ok"], true, "{name}: {r}");
            assert!(s.loaded.contains("llama3.1:8b"), "{name}");
        } else {
            assert_eq!(
                r["error"],
                json!({"code": code, "message": msg}),
                "{name}: {r}"
            );
            assert!(!s.loaded.contains("llama3.1:8b"), "{name}");
        }
        assert_eq!(
            s.installed.contains_key("llama3.1:8b"),
            installed,
            "{name} installed"
        );
        let pulls: Vec<&Value> = s
            .requests
            .iter()
            .filter(|q| q["path"] == "/api/pull")
            .collect();
        let deletes = s
            .requests
            .iter()
            .filter(|q| q["path"] == "/api/delete")
            .count();
        assert_eq!(pulls.len(), pulled as usize, "{name} pulls");
        for p in pulls {
            assert_eq!(
                p["body"],
                json!({"model": "llama3.1:8b", "stream": true}),
                "{name}"
            );
        }
        assert_eq!(deletes, deleted as usize, "{name} deletes");
        if name == "layer crosses the quota" {
            // SECURITY: stopped at the first layer report, not after the 20 progress lines that follow (CWE-400).
            assert!(
                elapsed < Duration::from_millis(20 * 20),
                "{name}: read the whole stream ({elapsed:?})"
            );
        }
    }
}

/// A pull that sends nothing for the idle limit fails instead of holding the model lock; one that keeps reporting
/// progress may run longer than the limit (NODE-SPEC 4.1).
#[test]
fn pull_idle_limit() {
    let ol = MockOllama::new(&[]);
    let o = Ollama::with_pull_idle(&ol.url, false, Duration::from_millis(150));
    {
        let mut s = ol.st.lock().unwrap();
        s.pull_events = Some(vec![
            json!({"status": "pulling manifest"}),
            json!({"status": "success"}),
        ]);
        s.pull_delay = Duration::from_millis(1500); // silent after the first line
    }
    let start = Instant::now();
    let mut n = 0;
    assert!(
        o.pull_stream("m:1", |_| {
            n += 1;
            true
        })
        .is_err(),
        "a stalled pull must fail"
    );
    assert!(
        start.elapsed() < Duration::from_millis(1200) && n == 1,
        "{:?} {n}",
        start.elapsed()
    );
    {
        let mut s = ol.st.lock().unwrap();
        let mut ev: Vec<Value> = (0..6)
            .map(|i| pull_layer(&"a".repeat(64), 1000, i * 100))
            .collect();
        ev.push(json!({"status": "success"}));
        s.pull_events = Some(ev);
        s.pull_delay = Duration::from_millis(80);
    }
    let mut seen = 0;
    assert!(o
        .pull_stream("m:2", |_| {
            seen += 1;
            true
        })
        .is_ok());
    assert_eq!(seen, 7);
}

/// run_job / cancel_run forwarding to a p2psandbox runner (src/sandbox.rs), against a fake runner on a Unix socket.
///
/// Security coverage: deny by default without sandbox_socket; DISABLED and the mode's origin rule refuse; a
/// public-network job needs serve_public_network while cancel_run does not; the signed envelope reaches the runner
/// unchanged; one job at a time; inputs by reference and workspace snapshots are refused (not advertised); oversized,
/// chunked, non-JSON and unknown-code runner answers become fixed errors; an unreachable runner is "unavailable"; a
/// bad sandbox_socket is a config error.
#[cfg(unix)]
mod sandbox_forwarding {
    use super::*;
    use p2pnode::sandbox;
    use std::io::{Read, Write};
    use std::os::unix::net::{UnixListener, UnixStream};
    use std::sync::Condvar;

    const INFO: &str = r#"{"runner_version": "test", "network": "none", "features": ["inputs_v1"], "platform": {"capabilities_version": 1}}"#;

    #[derive(Default)]
    struct RState {
        seen: Vec<(String, Value)>,
        reply: HashMap<String, (u16, String)>,
        hold: bool,
    }
    /// A p2psandbox stand-in: records each POST body and answers from `reply` (status, raw body) with an HTTP/1.0
    /// answer, as the Go runner does for an HTTP/1.0 request. `hold` blocks POST answers until released.
    struct FakeRunner {
        dir: std::path::PathBuf,
        sock: String,
        st: Arc<(Mutex<RState>, Condvar)>,
    }
    impl FakeRunner {
        fn new() -> FakeRunner {
            // Short folder: a Unix socket path is at most about 100 bytes.
            let dir = std::path::PathBuf::from(format!("/tmp/sbx{}", hx(&rand_bytes(4))));
            std::fs::create_dir(&dir).unwrap();
            let sock = dir.join("s.sock").to_string_lossy().to_string();
            let mut rs = RState::default();
            rs.reply.insert(
                "/v1/sandbox/run".into(),
                (200, json!({"ok": true, "evidence": {"status": "succeeded"}, "artifact_zip_b64": "UEs="}).to_string()),
            );
            rs.reply.insert(
                "/v1/sandbox/cancel".into(),
                (200, r#"{"ok": true, "cancelled": true}"#.into()),
            );
            let st = Arc::new((Mutex::new(rs), Condvar::new()));
            let ln = UnixListener::bind(&sock).unwrap();
            let st2 = st.clone();
            std::thread::spawn(move || {
                for c in ln.incoming() {
                    let Ok(c) = c else { break };
                    let st = st2.clone();
                    std::thread::spawn(move || serve(c, st));
                }
            });
            FakeRunner { dir, sock, st }
        }
        fn set_reply(&self, route: &str, status: u16, body: &str) {
            self.st
                .0
                .lock()
                .unwrap()
                .reply
                .insert(route.into(), (status, body.into()));
        }
        fn seen(&self) -> Vec<(String, Value)> {
            self.st.0.lock().unwrap().seen.clone()
        }
        fn hold(&self, on: bool) {
            self.st.0.lock().unwrap().hold = on;
            self.st.1.notify_all();
        }
    }
    impl Drop for FakeRunner {
        fn drop(&mut self) {
            self.hold(false);
            let _ = std::fs::remove_dir_all(&self.dir);
        }
    }
    fn serve(mut c: UnixStream, st: Arc<(Mutex<RState>, Condvar)>) {
        let mut raw = vec![];
        let mut buf = [0u8; 4096];
        let end = loop {
            if let Some(p) = raw.windows(4).position(|w| w == b"\r\n\r\n") {
                break p;
            }
            match c.read(&mut buf) {
                Ok(0) | Err(_) => return,
                Ok(n) => raw.extend_from_slice(&buf[..n]),
            }
        };
        let head = String::from_utf8_lossy(&raw[..end]).to_string();
        let mut parts = head.split(' ');
        let (method, route) = (
            parts.next().unwrap_or("").to_string(),
            parts.next().unwrap_or("").to_string(),
        );
        let len: usize = head
            .lines()
            .find_map(|l| l.strip_prefix("Content-Length: "))
            .and_then(|v| v.trim().parse().ok())
            .unwrap_or(0);
        while raw.len() < end + 4 + len {
            match c.read(&mut buf) {
                Ok(0) | Err(_) => return,
                Ok(n) => raw.extend_from_slice(&buf[..n]),
            }
        }
        let (status, body) = if method == "GET" {
            (200, INFO.to_string())
        } else {
            let b: Value =
                serde_json::from_slice(&raw[end + 4..end + 4 + len]).unwrap_or(Value::Null);
            let (m, cv) = &*st;
            let mut g = m.lock().unwrap();
            g.seen.push((route.clone(), b));
            while g.hold {
                g = cv.wait(g).unwrap();
            }
            g.reply.get(&route).cloned().unwrap_or((404, "{}".into()))
        };
        let _ = write!(
            c,
            "HTTP/1.0 {status} X\r\nContent-Type: application/json\r\n\r\n{body}"
        );
    }

    fn job(extra: Value) -> Value {
        let mut j = json!({"job_id": "j1", "wall_s": 30, "steps": [{"argv": ["true"]}]});
        for (k, v) in extra.as_object().unwrap() {
            j[k] = v.clone();
        }
        j
    }
    fn make(gw: &MockGateway, ol: &MockOllama, over: Value) -> Node {
        let mut c = cfg_json(gw, ol);
        for (k, v) in over.as_object().unwrap() {
            c[k] = v.clone();
        }
        Node::new(config::parse(&c.to_string()).unwrap()).unwrap()
    }
    fn caps(gw: &MockGateway) -> Value {
        gw.st.lock().unwrap().caps.clone()
    }
    fn last_sent(gw: &MockGateway) -> Value {
        gw.st.lock().unwrap().queue.last().cloned().unwrap()
    }

    #[test]
    fn capabilities_carry_the_runner_record_and_run_job_forwards_unchanged() {
        let (gw, ol, r) = (
            MockGateway::new(),
            MockOllama::new(&[("llama3.2:1b", d('1'))]),
            FakeRunner::new(),
        );
        let n = make(&gw, &ol, json!({"sandbox_socket": r.sock}));
        n.cycle().unwrap();
        assert_eq!(caps(&gw)["sandbox"]["network"], "none");
        assert_eq!(caps(&gw)["sandbox"]["node_features"], json!([]));
        gw.send(cmd("r1", "run_job", job(json!({}))), EnvOpts::default());
        let sent = last_sent(&gw);
        n.cycle().unwrap();
        n.wait_sandbox();
        let res = gw.result("r1");
        assert_eq!(res["ok"], true);
        assert_eq!(
            res["result"],
            json!({"evidence": {"status": "succeeded"}, "artifact_zip_b64": "UEs="})
        );
        assert_eq!(
            r.seen()[0],
            ("/v1/sandbox/run".to_string(), json!({"envelope": sent}))
        );
        gw.send(
            cmd("c1", "cancel_run", json!({"job_id": "j1"})),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        n.wait_sandbox();
        assert_eq!(
            gw.result("c1"),
            json!({"command_id": "c1", "ok": true, "result": {"cancelled": true}})
        );
        assert_eq!(r.seen()[1].0, "/v1/sandbox/cancel");
    }

    #[test]
    fn refusals_no_socket_mode_origin_public_network_inputs_workspace() {
        let (gw, ol, r) = (
            MockGateway::new(),
            MockOllama::new(&[("llama3.2:1b", d('1'))]),
            FakeRunner::new(),
        );
        let off = make(&gw, &ol, json!({}));
        off.cycle().unwrap();
        assert!(caps(&gw).get("sandbox").is_none());
        gw.send(cmd("a", "run_job", job(json!({}))), EnvOpts::default());
        gw.send(
            cmd("b", "cancel_run", json!({"job_id": "j1"})),
            EnvOpts::default(),
        );
        off.cycle().unwrap();
        assert_eq!(
            gw.result("a")["error"],
            json!({"code": "permission_denied", "message": "sandbox_disabled"})
        );
        assert_eq!(emsg(&gw.result("b")), "sandbox_disabled");
        drop(off);

        let dis = make(
            &gw,
            &ol,
            json!({"sandbox_socket": r.sock, "mode": "DISABLED"}),
        );
        dis.cycle().unwrap();
        gw.send(cmd("x", "run_job", job(json!({}))), EnvOpts::default());
        dis.cycle().unwrap();
        assert_eq!(emsg(&gw.result("x")), "disabled");
        drop(dis);

        let n = make(
            &gw,
            &ol,
            json!({"sandbox_socket": r.sock, "mode": "ADMIN_ONLY"}),
        );
        n.cycle().unwrap();
        gw.send(
            cmd("o", "run_job", job(json!({"origin": "owner"}))),
            EnvOpts::default(),
        );
        gw.send(cmd("none", "run_job", job(json!({}))), EnvOpts::default());
        // serve_public_network is off
        gw.send(
            cmd("p", "run_job", job(json!({"origin": "public_network"}))),
            EnvOpts::default(),
        );
        gw.send(
            cmd("i", "run_job", job(json!({"origin": "admin", "inputs": [{"path": "a", "sha256": d('0'), "bytes": 1, "file_id": "f"}], "input_grant": d('0')}))),
            EnvOpts::default(),
        );
        gw.send(
            cmd(
                "w",
                "run_job",
                job(json!({"origin": "admin", "workspace": {"project_id": "p"}})),
            ),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        for id in ["o", "none", "p"] {
            assert_eq!(emsg(&gw.result(id)), "origin_denied", "{id}");
        }
        assert_eq!(ecode(&gw.result("i")), "failed_precondition");
        assert_eq!(ecode(&gw.result("w")), "failed_precondition");
        assert!(r.seen().is_empty(), "nothing reached the runner");
        // cancel_run is not subject to the public-network opt-in (it starts no work)
        gw.send(
            cmd(
                "pc",
                "cancel_run",
                json!({"job_id": "j1", "origin": "public_network"}),
            ),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        n.wait_sandbox();
        assert_eq!(gw.result("pc")["ok"], true);
        // no job starts once shutdown has begun (NODE-SPEC 11)
        n.shutdown();
        n.handle_envelope(&gw.envelope(
            &cmd("s", "run_job", job(json!({"origin": "admin"}))),
            EnvOpts::default(),
        ));
        assert_eq!(ecode(&gw.result("s")), "unavailable");
    }

    #[test]
    fn one_job_at_a_time() {
        let (gw, ol, r) = (
            MockGateway::new(),
            MockOllama::new(&[("llama3.2:1b", d('1'))]),
            FakeRunner::new(),
        );
        let n = make(&gw, &ol, json!({"sandbox_socket": r.sock}));
        n.cycle().unwrap();
        r.hold(true);
        gw.send(cmd("r1", "run_job", job(json!({}))), EnvOpts::default());
        n.cycle().unwrap();
        wait_for(|| r.seen().len() == 1);
        gw.send(
            cmd("r2", "run_job", job(json!({"job_id": "j2"}))),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        assert_eq!(
            gw.result("r2")["error"],
            json!({"code": "resource_exhausted", "message": "sandbox busy"})
        );
        r.hold(false);
        n.wait_sandbox();
        assert_eq!(gw.result("r1")["ok"], true);
        // the flag is clear again
        gw.send(
            cmd("r3", "run_job", job(json!({"job_id": "j3"}))),
            EnvOpts::default(),
        );
        n.cycle().unwrap();
        n.wait_sandbox();
        assert_eq!(gw.result("r3")["ok"], true);
    }

    #[test]
    fn runner_answers_are_bounded_and_codes_allow_listed() {
        let (gw, ol, r) = (
            MockGateway::new(),
            MockOllama::new(&[("llama3.2:1b", d('1'))]),
            FakeRunner::new(),
        );
        let n = make(&gw, &ol, json!({"sandbox_socket": r.sock}));
        n.cycle().unwrap();
        let long = json!({"ok": false, "error": {"code": "evil_code", "message": "x".repeat(300)}})
            .to_string();
        let cases: [(u16, &str, (&str, &str)); 4] = [
            (200, "not json", ("internal", "sandbox answer invalid")),
            (200, "[1]", ("internal", "sandbox answer invalid")),
            (400, &long, ("internal", "sandbox refused the job")),
            (
                403,
                r#"{"ok": false, "error": {"code": "replay", "message": "replay"}}"#,
                ("replay", "replay"),
            ),
        ];
        for (i, (status, body, want)) in cases.iter().enumerate() {
            r.set_reply("/v1/sandbox/run", *status, body);
            let id = format!("r{i}");
            gw.send(
                cmd(&id, "run_job", job(json!({"job_id": format!("j{i}")}))),
                EnvOpts::default(),
            );
            n.cycle().unwrap();
            n.wait_sandbox();
            assert_eq!(
                gw.result(&id)["error"],
                json!({"code": want.0, "message": want.1}),
                "{body}"
            );
        }
        // A lowered bound on a client of its own (a global hook would leak into the tests running in parallel).
        r.set_reply(
            "/v1/sandbox/run",
            200,
            &json!({"ok": true, "evidence": "y".repeat(200)}).to_string(),
        );
        let mut small = sandbox::SandboxClient::new(&r.sock);
        small.max_run = 64;
        let e = small.run(&json!({}), Duration::from_secs(5)).unwrap_err();
        assert_eq!(
            (e.code, e.message.as_str()),
            ("internal", "sandbox answer too large")
        );
    }

    #[test]
    fn unreachable_runner_is_unavailable_and_not_advertised() {
        let (gw, ol, r) = (
            MockGateway::new(),
            MockOllama::new(&[("llama3.2:1b", d('1'))]),
            FakeRunner::new(),
        );
        let missing = r.dir.join("missing.sock").to_string_lossy().to_string();
        let n = make(&gw, &ol, json!({"sandbox_socket": missing}));
        n.cycle().unwrap();
        assert!(caps(&gw).get("sandbox").is_none());
        gw.send(cmd("r", "run_job", job(json!({}))), EnvOpts::default());
        n.cycle().unwrap();
        n.wait_sandbox();
        assert_eq!(
            gw.result("r")["error"],
            json!({"code": "unavailable", "message": "sandbox unreachable"})
        );
    }

    #[test]
    fn bad_sandbox_socket_values_and_wall_timeout() {
        for bad in [
            json!("relative.sock"),
            json!(format!("/{}", "a".repeat(100))),
            json!(5),
            json!("/a\u{0}b"),
        ] {
            let c = json!({"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1", "gateway_public_key_hex": d('0'), "sandbox_socket": bad});
            assert!(config::parse(&c.to_string()).is_err(), "{bad}");
        }
        let c = json!({"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1", "gateway_public_key_hex": d('0'), "sandbox_socket": "/run//p2p/./x/../s.sock"});
        assert_eq!(
            config::parse(&c.to_string()).unwrap().sandbox_socket,
            "/run/p2p/s.sock"
        );
        assert_eq!(
            sandbox::wall_timeout(&json!({"wall_s": 60})),
            Duration::from_secs(90)
        );
        for bad in [
            Value::Null,
            json!(0),
            json!(-1),
            json!(3601),
            json!(true),
            json!("60"),
        ] {
            assert_eq!(
                sandbox::wall_timeout(&json!({"wall_s": bad})),
                Duration::from_secs(3630),
                "{bad}"
            );
        }
    }

    #[test]
    fn answer_parser_refuses_chunked_and_short_bodies() {
        let ok = sandbox::parse_answer(b"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}junk", 64)
            .unwrap();
        assert_eq!(ok, (200, json!({})));
        for bad in [
            &b"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\n{}\r\n0\r\n\r\n"[..],
            b"HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\n{}",
            b"HTTP/1.1 200 OK\r\n{}",
            b"SPDY 200 OK\r\n\r\n{}",
            b"HTTP/1.1 2000 OK\r\n\r\n{}",
        ] {
            assert_eq!(
                sandbox::parse_answer(bad, 64).unwrap_err().message,
                "sandbox answer invalid"
            );
        }
    }
}

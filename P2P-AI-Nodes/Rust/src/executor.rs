//! Job executor: validation, decompression, rate limiting, streaming from Ollama (NODE-SPEC 3.2, 3.3, 6, 7).
use crate::compression::{compress_b64, decompress_b64};
use crate::config::Config;
use crate::crypto::sha256_hex;
use crate::ollama::Ollama;
use serde_json::{json, Value};
use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};

pub struct RateLimiter {
    per_min: f64,
    state: Mutex<(f64, f64)>,
    clock: Box<dyn Fn() -> f64 + Send + Sync>,
}

impl RateLimiter {
    pub fn new(per_min: u32, clock: Option<Box<dyn Fn() -> f64 + Send + Sync>>) -> Self {
        let clock = clock.unwrap_or_else(|| {
            let start = Instant::now();
            Box::new(move || start.elapsed().as_secs_f64())
        });
        let now = clock();
        RateLimiter {
            per_min: per_min as f64,
            state: Mutex::new((per_min as f64, now)),
            clock,
        }
    }
    pub fn allow(&self) -> bool {
        let mut s = self.state.lock().unwrap();
        let now = (self.clock)();
        s.0 = self.per_min.min(s.0 + (now - s.1) * (self.per_min / 60.0));
        s.1 = now;
        if s.0 >= 1.0 {
            s.0 -= 1.0;
            true
        } else {
            false
        }
    }
}

/// Decompresses prompt + files (hash-verified, size-capped) into one prompt string.
pub fn prepare_prompt(body: &Value, max_dec: usize, max_prompt: usize) -> Result<String, String> {
    let mut out = body["prompt"].as_str().unwrap_or("").to_string();
    if let Some(z) = body["prompt_gzip_b64"].as_str().filter(|z| !z.is_empty()) {
        out =
            String::from_utf8(decompress_b64(z, max_dec)?).map_err(|_| "bad utf-8".to_string())?;
    }
    for f in body["files"].as_array().into_iter().flatten() {
        let data = decompress_b64(f["gzip_b64"].as_str().unwrap_or(""), max_dec)?;
        if let Some(h) = f["sha256"].as_str().filter(|h| !h.is_empty()) {
            if sha256_hex(&data) != h {
                return Err("file hash mismatch".into());
            }
        }
        let name: String = f["name"].as_str().unwrap_or("").chars().take(128).collect();
        out.push_str(&format!(
            "\n\n[file: {}]\n{}",
            name,
            String::from_utf8_lossy(&data)
        ));
    }
    if out.len() > max_prompt {
        return Err("prompt too large".into());
    }
    if body["messages"].as_array().map_or(true, |m| m.is_empty()) && out.trim().is_empty() {
        return Err("empty prompt".into());
    }
    Ok(out)
}

pub type Emit = Box<dyn Fn(&str, Value) + Send + Sync>;

pub struct Executor {
    cfg: Config,
    ollama: std::sync::Arc<Ollama>,
    emit: Emit,
    pub limiter: RateLimiter,
    active: Mutex<HashMap<String, bool>>,
    pub counters: Mutex<HashMap<&'static str, u64>>,
}

impl Executor {
    pub fn new(cfg: Config, ollama: std::sync::Arc<Ollama>, emit: Emit) -> Self {
        let limiter = RateLimiter::new(cfg.rate_limit_per_min, None);
        let counters = HashMap::from([("jobs_ok", 0), ("jobs_failed", 0), ("jobs_rejected", 0)]);
        Executor {
            cfg,
            ollama,
            emit,
            limiter,
            active: Mutex::new(HashMap::new()),
            counters: Mutex::new(counters),
        }
    }
    pub fn count(&self, k: &'static str) {
        *self.counters.lock().unwrap().entry(k).or_insert(0) += 1;
    }
    pub fn set_max_concurrent(&mut self, n: usize) {
        self.cfg.max_concurrent_jobs = n;
    }
    /// Returns None when admitted, else the error code.
    pub fn admit(&self, id: &str) -> Option<&'static str> {
        let mut a = self.active.lock().unwrap();
        if a.len() >= self.cfg.max_concurrent_jobs || a.contains_key(id) || !self.limiter.allow() {
            drop(a);
            self.count("jobs_rejected");
            return Some("resource_exhausted");
        }
        a.insert(id.to_string(), false);
        None
    }
    pub fn cancel(&self, id: &str) {
        if let Some(c) = self.active.lock().unwrap().get_mut(id) {
            *c = true;
        }
    }
    pub fn is_cancelled(&self, id: &str) -> bool {
        self.active
            .lock()
            .unwrap()
            .get(id)
            .copied()
            .unwrap_or(false)
    }
    pub fn active_jobs(&self) -> usize {
        self.active.lock().unwrap().len()
    }
    fn fail(&self, id: &str, code: &str, msg: &str) {
        self.count("jobs_failed");
        (self.emit)(
            id,
            json!({"type": "error", "error": {"code": code, "message": msg}}),
        );
    }

    /// Runs an admitted job to completion and always releases its slot.
    pub fn run(&self, id: &str, model: &str, mut body: Value) {
        self.run_inner(id, model, &mut body);
        self.active.lock().unwrap().remove(id);
    }

    fn run_inner(&self, id: &str, model: &str, body: &mut Value) {
        (self.emit)(id, json!({"type": "scheduled"}));
        match prepare_prompt(
            body,
            self.cfg.max_decompressed_bytes,
            self.cfg.max_prompt_bytes,
        ) {
            Ok(p) => body["prompt"] = Value::String(p),
            Err(e) => return self.fail(id, "invalid_argument", &e),
        }
        let mut text = String::new();
        let mut pending: Vec<String> = vec![];
        let mut tokens = 0u64;
        let mut last = Instant::now();
        let mut cancelled = false;
        let r = self.ollama.stream(model, body, |ch| {
            if self.is_cancelled(id) {
                cancelled = true;
                return false;
            }
            let msg = &ch["message"];
            let tok = ch["response"]
                .as_str()
                .filter(|s| !s.is_empty())
                .or_else(|| msg["content"].as_str())
                .unwrap_or("")
                .to_string();
            if let Some(tc) = msg["tool_calls"].as_array().filter(|a| !a.is_empty()) {
                (self.emit)(id, json!({"type": "token", "token": "", "tool_calls": tc}));
            }
            if !tok.is_empty() {
                text.push_str(&tok);
                pending.push(tok);
                tokens += 1;
            }
            let done = ch["done"].as_bool().unwrap_or(false);
            if pending.len() >= 8
                || (!pending.is_empty() && (last.elapsed() > Duration::from_millis(200) || done))
            {
                (self.emit)(id, json!({"type": "token", "token": pending.join("")}));
                pending.clear();
                last = Instant::now();
            }
            if done {
                if let Some(n) = ch["eval_count"].as_u64() {
                    tokens = n;
                }
                return false;
            }
            true
        });
        if cancelled {
            return self.fail(id, "cancelled", "job cancelled");
        }
        if r.is_err() {
            return self.fail(id, "internal", "inference backend error"); // SECURITY: no internals leaked
        }
        if !pending.is_empty() {
            (self.emit)(id, json!({"type": "token", "token": pending.join("")}));
        }
        let raw = text.as_bytes();
        let mut ev =
            json!({"type": "completed", "tokens": tokens, "result_sha256": sha256_hex(raw)});
        if self.cfg.compress_results && raw.len() >= self.cfg.compress_min_bytes {
            ev["result_gzip_b64"] = Value::String(compress_b64(raw));
        }
        (self.emit)(id, ev);
        self.count("jobs_ok");
    }
}

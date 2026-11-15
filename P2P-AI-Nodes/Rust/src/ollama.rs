//! Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).
use crate::http::{Client, HttpErr};
use serde_json::{json, Value};
use std::time::Duration;

#[derive(Clone, Debug)]
pub struct Tag {
    pub name: String,
    pub digest: String,
    /// `size` from /api/tags in bytes; 0 when missing or not a positive whole number.
    pub size: i64,
}
#[derive(Clone, Debug)]
pub struct Running {
    pub name: String,
    pub digest: String,
    pub vram_bytes: i64,
    pub size: i64,
}

/// How long a pull may go without a progress line before the node gives up (NODE-SPEC 4.1).
pub const PULL_IDLE: Duration = Duration::from_secs(1800);

/// Provider-Ollama client. `c` has a 10 minute whole-request timeout; `pc` (pulls only) has none and fails after
/// `PULL_IDLE` without data instead, because a large model download can take hours.
pub struct Ollama {
    c: Client,
    pc: Client,
    // embed only: a 120 s whole-request timeout, so one embed cannot hold an executor slot for long (CWE-400).
    ec: Client,
    // model_info: a 10 s timeout, so a stalled backend frees the slot (CWE-400).
    sc: Client,
    // The checked config URL and address policy, for the stoppable eval request (`generate_stream`).
    base: String,
    allow_remote: bool,
    // One breaker for c, pc, ec and sc (`crate::breaker`): a backend that stops answering makes every call fail at once.
    br: std::sync::Arc<crate::breaker::Breaker>,
}

fn name_of(m: &Value) -> String {
    m.get("name")
        .or_else(|| m.get("model"))
        .and_then(|x| x.as_str())
        .unwrap_or("")
        .to_string()
}
fn digest_of(m: &Value) -> String {
    m.get("digest")
        .and_then(|x| x.as_str())
        .unwrap_or("")
        .to_lowercase()
}

impl Ollama {
    /// Provider-Ollama client, local addresses only (NODE-SPEC 10.1 with `ollama_allow_remote` = false).
    pub fn new(base: &str) -> Self {
        Self::with_policy(base, false)
    }

    /// Provider-Ollama client with the NODE-SPEC 10.1 connect-time address policy.
    /// The URL text itself is checked in `config::parse` (`netpolicy::check_url`).
    pub fn with_policy(base: &str, allow_remote: bool) -> Self {
        Self::with_pull_idle(base, allow_remote, PULL_IDLE)
    }

    /// Same as `with_policy` with another pull idle limit (tests use a short one).
    pub fn with_pull_idle(base: &str, allow_remote: bool, idle: Duration) -> Self {
        // The probe goes through its own client without the breaker, with the same address policy (CWE-918) and a
        // 10 s limit, so one probe of a silent backend cannot hang (CWE-400).
        let probe = Client::new_with_policy(base, Duration::from_secs(10), allow_remote);
        let br = crate::breaker::Breaker::new(move || {
            probe.json("GET", "/api/version", None, None).is_ok()
        });
        Ollama {
            c: Client::new_with_policy(base, Duration::from_secs(600), allow_remote)
                .with_breaker(br.clone()),
            // SECURITY: the same address policy; only the timeout differs.
            pc: Client::new_with_policy_idle(base, idle, allow_remote).with_breaker(br.clone()),
            ec: Client::new_with_policy(base, crate::embed::TIMEOUT, allow_remote)
                .with_breaker(br.clone()),
            sc: Client::new_with_policy(base, crate::model_info::TIMEOUT, allow_remote)
                .with_breaker(br.clone()),
            base: base.to_string(),
            allow_remote,
            br,
        }
    }

    /// True while the breaker is open: the last backend request got no answer and no probe has reached it since.
    pub fn down(&self) -> bool {
        self.br.is_open()
    }
    pub fn tags(&self) -> Result<Vec<Tag>, HttpErr> {
        let r = self.c.json("GET", "/api/tags", None, None)?;
        Ok(r["models"]
            .as_array()
            .map(|a| {
                a.iter()
                    .map(|m| Tag {
                        name: name_of(m),
                        digest: digest_of(m),
                        // SECURITY: 0..=2^51, floored, before the i64 conversion (CWE-190; NODE-SPEC 4.1).
                        size: crate::pull_quota::cap_size(&m["size"]),
                    })
                    .collect()
            })
            .unwrap_or_default())
    }
    pub fn ps(&self) -> Result<Vec<Running>, HttpErr> {
        let r = self.c.json("GET", "/api/ps", None, None)?;
        Ok(r["models"]
            .as_array()
            .map(|a| {
                a.iter()
                    .map(|m| Running {
                        name: name_of(m),
                        digest: digest_of(m),
                        vram_bytes: m["size_vram"].as_i64().unwrap_or(0),
                        size: m["size"].as_i64().unwrap_or(0),
                    })
                    .collect()
            })
            .unwrap_or_default())
    }
    fn keep(&self, name: &str, ka: i64) -> Result<(), HttpErr> {
        self.c
            .json(
                "POST",
                "/api/generate",
                Some(&json!({"model": name, "prompt": "", "keep_alive": ka, "stream": false})),
                None,
            )
            .map(|_| ())
    }
    /// Embedding vectors from /api/embed for the checked fields of `embed::parse` (NODE-SPEC 3.2). The answer is
    /// read up to the client's 64 MiB response bound and returned as is; the caller checks it (`embed::pack`).
    /// SECURITY: only the allow-listed fields are sent, with the node's own model name (CWE-20).
    pub fn embed(&self, name: &str, req: &Value) -> Result<Value, HttpErr> {
        let mut body = req.clone();
        body["model"] = Value::String(name.to_string());
        self.ec.json("POST", "/api/embed", Some(&body), None)
    }
    /// Model metadata from /api/show (NODE-SPEC 3.2 "Model metadata"), read up to 4 MiB (CWE-400) and returned as
    /// is; the caller reduces it to the allow-list (`model_info::reduce`). SECURITY: only the node's own model name.
    pub fn show(&self, name: &str) -> Result<Value, HttpErr> {
        self.sc.json_limit(
            "POST",
            "/api/show",
            Some(&json!({"model": name})),
            None,
            crate::model_info::MAX_BYTES,
        )
    }
    pub fn load(&self, name: &str) -> Result<(), HttpErr> {
        self.keep(name, -1)
    }
    pub fn unload(&self, name: &str) -> Result<(), HttpErr> {
        self.keep(name, 0)
    }
    /// Pulls `name` with `"stream": true` and calls `f` per progress object (NODE-SPEC section 4.1). `f` returning
    /// false stops reading and drops the connection, which makes Ollama stop the download. A status >= 300, a read
    /// error, a line that is not JSON or `PULL_IDLE` without data is an error.
    pub fn pull_stream(&self, name: &str, f: impl FnMut(Value) -> bool) -> Result<(), HttpErr> {
        self.pc.stream(
            "POST",
            "/api/pull",
            Some(&json!({"model": name, "stream": true})),
            f,
        )
    }
    /// Removes an installed model (used when a finished pull leaves the models above the disk quota).
    pub fn delete(&self, name: &str) -> Result<(), HttpErr> {
        self.c
            .json("DELETE", "/api/delete", Some(&json!({"model": name})), None)
            .map(|_| ())
    }
    pub fn alive(&self) -> bool {
        self.c.json("GET", "/api/version", None, None).is_ok()
    }

    /// Streams one idle-time eval prompt from /api/generate (NODE-SPEC section 3.2) over a connection `abort` can
    /// end at once (`crate::abortable`).
    ///
    /// The body is fixed: the node's own model name, the gateway's prompt, `num_predict` (1-256, validated by the
    /// caller), temperature 0 and seed 42 so answers are comparable between runs, and keep_alive -1 so the eval does
    /// not change how long the model stays loaded. No tools, files, format or system prompt (ADR-004).
    /// SECURITY: the same NODE-SPEC 10.1 address policy as every other Ollama call (CWE-918).
    pub fn generate_stream(
        &self,
        name: &str,
        prompt: &str,
        num_predict: u64,
        abort: &crate::abortable::AbortHandle,
    ) -> Result<crate::abortable::NdjsonStream, HttpErr> {
        let body = json!({"model": name, "prompt": prompt, "stream": true, "keep_alive": -1,
            "options": {"num_predict": num_predict, "temperature": 0, "seed": 42}});
        crate::abortable::post_ndjson(
            &self.base,
            self.allow_remote,
            "/api/generate",
            &body,
            Duration::from_secs(600),
            abort,
        )
    }

    /// Maps a run_inference body to /api/chat (messages/tools) or /api/generate; f is called per chunk.
    ///
    /// `num_predict` is the output-token cap from `executor::output_token_limit` (>= 1). It is always sent, because
    /// Ollama's own default is to generate until the model stops (CWE-770). `f` returning false stops reading.
    pub fn stream(
        &self,
        name: &str,
        cmd: &Value,
        num_predict: u64,
        f: impl FnMut(Value) -> bool,
    ) -> Result<(), HttpErr> {
        let o = &cmd["options"];
        let mut options = serde_json::Map::new();
        options.insert("num_predict".into(), json!(num_predict));
        if let Some(v) = o["temperature"].as_f64() {
            options.insert("temperature".into(), json!(v));
        }
        if let Some(v) = o["context_tokens"].as_f64().filter(|v| *v != 0.0) {
            options.insert("num_ctx".into(), json!(v as i64));
        }
        let msgs = cmd["messages"].as_array().filter(|a| !a.is_empty());
        let tools = cmd["tools"].as_array().filter(|a| !a.is_empty());
        if msgs.is_some() || tools.is_some() {
            let m = msgs
                .cloned()
                .unwrap_or_else(|| vec![json!({"role": "user", "content": cmd["prompt"]})]);
            let mut body = json!({"model": name, "messages": m, "stream": true, "keep_alive": -1, "options": options});
            if let Some(t) = tools {
                body["tools"] = json!(t);
            }
            return self.c.stream("POST", "/api/chat", Some(&body), f);
        }
        self.c.stream("POST", "/api/generate", Some(&json!({"model": name, "prompt": cmd["prompt"], "stream": true, "keep_alive": -1, "options": options})), f)
    }
}

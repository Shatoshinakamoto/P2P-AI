//! Forwards gateway-signed `run_job` and `cancel_run` commands to a p2psandbox runner (NODE-SPEC section 3.2).
//!
//! Purpose: the Rust counterpart of the Go node's `sandbox_client.go`, the Python node's `sandbox.py` and the
//! TypeScript node's `sandbox.ts` (docs/features/sandbox-runner.md). The node never runs job code itself. With
//! `sandbox_socket` set it passes the gateway's signed envelope, unchanged, over a Unix socket to the runner
//! container, which verifies the signature again and runs the steps; the node relays the evidence to the gateway as
//! the command result. Without `sandbox_socket` every `run_job` is refused.
//!
//! Inputs/outputs and trust boundaries: the envelope (verified by `EnvelopeVerifier` before it gets here) goes out
//! over a local Unix socket shared with a separate, locked-down container; the runner's JSON answer comes back and is
//! treated as untrusted data: size-bounded here and re-validated by the gateway. No network connection is opened.
//!
//! Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin rule as for
//! `run_inference` (NIST AC-3); one forwarded job at a time (CWE-770, enforced by the caller); bounded answers and a
//! deadline on every call (CWE-770, CWE-400); fixed error codes and texts, never the runner's raw output, in failures
//! (CWE-209). Inputs by reference and workspace snapshots are not implemented here and not advertised in
//! `node_features`, so a correct gateway never sends them; a job that carries them is refused.
//!
//! Dependencies: the standard library only (`std::os::unix::net::UnixStream` and a minimal HTTP/1.0 client). HTTP/1.0
//! is used on purpose: the runner (Go net/http) then answers without chunked encoding and closes the connection, so
//! the answer is simply read to EOF within the byte bound. On non-Unix hosts the client always reports
//! "unavailable" (config refuses `sandbox_socket` there anyway).
use serde_json::{json, Value};
use std::time::Duration;

/// The runner's answer: evidence plus a base64 zip (default limits give about 20 MiB; room for raised limits).
pub const MAX_RUN_RESPONSE: usize = 96 << 20;
/// GET /v1/sandbox/info and POST /v1/sandbox/cancel answers are small.
pub const MAX_SMALL_RESPONSE: usize = 64 << 10;
/// Upper bound on the answer's status line and headers.
const MAX_HEADER_BYTES: usize = 16 << 10;
pub const CANCEL_TIMEOUT: Duration = Duration::from_secs(10);
pub const INFO_TIMEOUT: Duration = Duration::from_secs(3);
/// Error codes the runner may report that pass on to the gateway; anything else becomes "internal".
pub const VALID_CODES: [&str; 8] = [
    "invalid_argument",
    "permission_denied",
    "unauthenticated",
    "expired",
    "replay",
    "resource_exhausted",
    "internal",
    "unavailable",
];

/// A forwarded call failed; `code` is a NODE-SPEC error code and `message` a fixed text (CWE-209).
#[derive(Debug, Clone, PartialEq)]
pub struct SandboxError {
    pub code: &'static str,
    pub message: String,
}

fn err(code: &'static str, message: &str) -> SandboxError {
    SandboxError {
        code,
        message: message.to_string(),
    }
}
fn unreachable_err() -> SandboxError {
    err("unavailable", "sandbox unreachable")
}
fn valid_code(c: &str) -> Option<&'static str> {
    VALID_CODES.iter().copied().find(|v| *v == c)
}

/// Calls a p2psandbox runner on the Unix socket `path` (config `sandbox_socket`).
pub struct SandboxClient {
    pub path: String,
    /// Bound on a run answer's body; MAX_RUN_RESPONSE unless a test lowers it.
    pub max_run: usize,
}

impl SandboxClient {
    pub fn new(path: &str) -> SandboxClient {
        SandboxClient {
            path: path.to_string(),
            max_run: MAX_RUN_RESPONSE,
        }
    }

    /// Sends one request and returns (status, decoded JSON object).
    ///
    /// `body` is sent as JSON when given; the whole exchange must finish within `timeout`. Security: at most
    /// `limit` body bytes (plus `MAX_HEADER_BYTES`) are read (CWE-770); a larger, chunked, non-JSON or non-object
    /// answer is a SandboxError with a fixed message; a socket error or a missed deadline is "unavailable".
    #[cfg(unix)]
    fn call(
        &self,
        method: &str,
        route: &str,
        body: Option<&Value>,
        timeout: Duration,
        limit: usize,
    ) -> Result<(u16, Value), SandboxError> {
        use std::io::{Read, Write};
        use std::os::unix::net::UnixStream;
        let deadline = std::time::Instant::now() + timeout;
        let left = || {
            deadline
                .checked_duration_since(std::time::Instant::now())
                .filter(|d| !d.is_zero())
        };
        let mut s = UnixStream::connect(&self.path).map_err(|_| unreachable_err())?;
        let data = body.map(|b| b.to_string()).unwrap_or_default();
        // The route is one of three fixed strings from this module, never from the network (CWE-113).
        let mut req = format!("{method} {route} HTTP/1.0\r\nHost: sandbox\r\n");
        if body.is_some() {
            req.push_str(&format!(
                "Content-Type: application/json\r\nContent-Length: {}\r\n",
                data.len()
            ));
        }
        req.push_str("\r\n");
        req.push_str(&data);
        s.set_write_timeout(left()).map_err(|_| unreachable_err())?;
        s.write_all(req.as_bytes()).map_err(|_| unreachable_err())?;
        // SECURITY: the read is bounded in bytes and in time; a runner that streams forever or never answers cannot
        // hold memory or this thread past the limit and deadline (CWE-400, CWE-770).
        let cap = limit + MAX_HEADER_BYTES;
        let mut raw: Vec<u8> = Vec::with_capacity(8192.min(cap + 1));
        let mut buf = [0u8; 65536];
        loop {
            let Some(d) = left() else {
                return Err(unreachable_err());
            };
            s.set_read_timeout(Some(d)).map_err(|_| unreachable_err())?;
            match s.read(&mut buf) {
                Ok(0) => break,
                Ok(n) => {
                    raw.extend_from_slice(&buf[..n]);
                    if raw.len() > cap {
                        return Err(err("internal", "sandbox answer too large"));
                    }
                }
                Err(e) if e.kind() == std::io::ErrorKind::Interrupted => continue,
                Err(_) => return Err(unreachable_err()),
            }
        }
        parse_answer(&raw, limit)
    }

    #[cfg(not(unix))]
    fn call(
        &self,
        _method: &str,
        _route: &str,
        _body: Option<&Value>,
        _timeout: Duration,
        _limit: usize,
    ) -> Result<(u16, Value), SandboxError> {
        Err(unreachable_err())
    }

    /// The runner's GET /v1/sandbox/info, or None when it does not answer (sent as `sandbox` in capabilities).
    pub fn info(&self) -> Option<Value> {
        match self.call(
            "GET",
            "/v1/sandbox/info",
            None,
            INFO_TIMEOUT,
            MAX_SMALL_RESPONSE,
        ) {
            Ok((200, v)) => Some(v),
            _ => None,
        }
    }

    /// Forwards a signed run_job envelope; returns {"evidence", "artifact_zip_b64"} or a SandboxError.
    ///
    /// Security: the envelope is passed unchanged, so the runner verifies the gateway's signature itself (CWE-345).
    /// On a refusal only a known code passes through, and the runner's message only when it is at most 200
    /// characters (its messages are fixed texts; CWE-209).
    pub fn run(&self, envelope: &Value, timeout: Duration) -> Result<Value, SandboxError> {
        let (status, out) = self.call(
            "POST",
            "/v1/sandbox/run",
            Some(&json!({"envelope": envelope})),
            timeout,
            self.max_run,
        )?;
        if out["ok"] != json!(true) || status != 200 {
            let mut e = err("internal", "sandbox refused the job");
            let em = &out["error"];
            if em.is_object() {
                if let Some(c) = em["code"].as_str().and_then(valid_code) {
                    e.code = c;
                }
                if let Some(m) = em["message"].as_str().filter(|m| m.chars().count() <= 200) {
                    e.message = m.to_string();
                }
            }
            return Err(e);
        }
        Ok(json!({"evidence": out["evidence"], "artifact_zip_b64": out["artifact_zip_b64"]}))
    }

    /// Forwards a signed cancel_run envelope; true when the job was running and is being stopped.
    ///
    /// Security: the runner decides which job stops from the signed envelope (CWE-345, CWE-284); a refusal carries a
    /// fixed message, never the runner's text (CWE-209).
    pub fn cancel(&self, envelope: &Value) -> Result<bool, SandboxError> {
        let (status, out) = self.call(
            "POST",
            "/v1/sandbox/cancel",
            Some(&json!({"envelope": envelope})),
            CANCEL_TIMEOUT,
            MAX_SMALL_RESPONSE,
        )?;
        if out["ok"] != json!(true) || status != 200 {
            let code = out["error"]["code"]
                .as_str()
                .and_then(valid_code)
                .unwrap_or("internal");
            return Err(err(code, "sandbox refused the cancel"));
        }
        Ok(out["cancelled"] == json!(true))
    }
}

/// Splits a raw HTTP/1.x answer into (status, JSON object).
///
/// Security: the answer is untrusted. Headers are bounded (`MAX_HEADER_BYTES`), a chunked answer is refused rather
/// than decoded (the runner never sends one to an HTTP/1.0 request), a Content-Length is honoured but must not claim
/// more than arrived, and the body must be a JSON object of at most `limit` bytes (CWE-20, CWE-770).
pub fn parse_answer(raw: &[u8], limit: usize) -> Result<(u16, Value), SandboxError> {
    let invalid = || err("internal", "sandbox answer invalid");
    let Some(end) = raw.windows(4).position(|w| w == b"\r\n\r\n") else {
        return Err(invalid());
    };
    if end > MAX_HEADER_BYTES {
        return Err(invalid());
    }
    let head = std::str::from_utf8(&raw[..end]).map_err(|_| invalid())?;
    let mut lines = head.split("\r\n");
    let status_line = lines.next().unwrap_or("");
    let mut parts = status_line.split(' ');
    let proto = parts.next().unwrap_or("");
    let status: u16 = parts
        .next()
        .filter(|c| c.len() == 3)
        .and_then(|c| c.parse().ok())
        .ok_or_else(invalid)?;
    if !proto.starts_with("HTTP/1.") {
        return Err(invalid());
    }
    let mut body = &raw[end + 4..];
    for l in lines {
        let Some((k, v)) = l.split_once(':') else {
            continue;
        };
        let (k, v) = (k.trim(), v.trim());
        if k.eq_ignore_ascii_case("transfer-encoding") && !v.eq_ignore_ascii_case("identity") {
            return Err(invalid());
        }
        if k.eq_ignore_ascii_case("content-length") {
            let n: usize = v.parse().map_err(|_| invalid())?;
            if n > body.len() {
                return Err(invalid());
            }
            body = &body[..n];
        }
    }
    if body.len() > limit {
        return Err(err("internal", "sandbox answer too large"));
    }
    let out: Value = serde_json::from_slice(body).map_err(|_| invalid())?;
    if !out.is_object() {
        return Err(invalid());
    }
    Ok((status, out))
}

/// Mode -> origins it serves, as for run_inference (Go node policy.go originAllowed). PUBLIC serves anyone.
fn origin_allowed(mode: &str, origin: &str) -> bool {
    match mode {
        "PRIVATE" => origin == "owner",
        "TRUSTED" => origin == "owner" || origin == "trusted",
        "ADMIN_ONLY" => origin == "admin",
        _ => true,
    }
}

/// JSON truthiness as in the Python node (`bool(x)`): null, false, 0, "", [] and {} are false.
fn truthy(v: &Value) -> bool {
    match v {
        Value::Null => false,
        Value::Bool(b) => *b,
        Value::Number(n) => n.as_f64().is_some_and(|x| x != 0.0),
        Value::String(s) => !s.is_empty(),
        Value::Array(a) => !a.is_empty(),
        Value::Object(o) => !o.is_empty(),
    }
}

/// The node's own checks of a run_job body before it is forwarded; None or (code, message).
///
/// `socket` is config `sandbox_socket`, `mode` config `mode`. Security: deny by default without a socket (NIST
/// CM-7); DISABLED refuses; the mode's origin rule (an absent origin counts as "public"; NIST AC-3); inputs by
/// reference and workspace snapshots are refused because this node does not implement them.
pub fn run_job_refusal(
    socket: &str,
    mode: &str,
    body: &Value,
) -> Option<(&'static str, &'static str)> {
    if socket.is_empty() {
        return Some(("permission_denied", "sandbox_disabled"));
    }
    if mode == "DISABLED" {
        return Some(("permission_denied", "disabled"));
    }
    let origin = body["origin"]
        .as_str()
        .filter(|o| !o.is_empty())
        .unwrap_or("public");
    if !origin_allowed(mode, origin) {
        return Some(("permission_denied", "origin_denied"));
    }
    if truthy(&body["inputs"]) {
        return Some((
            "failed_precondition",
            "inputs by reference are not supported on this node",
        ));
    }
    if !body["workspace"].is_null() {
        return Some(("failed_precondition", "workspace sync is off on this node"));
    }
    None
}

/// How long to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result.
/// A boolean, string, non-positive or out-of-range wall_s counts as absent.
pub fn wall_timeout(body: &Value) -> Duration {
    let w = body["wall_s"]
        .as_f64()
        .filter(|w| w.is_finite() && *w > 0.0 && *w <= 3600.0)
        .map(|w| w.trunc() as u64)
        .unwrap_or(3600);
    Duration::from_secs(w + 30)
}

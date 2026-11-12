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
//! (CWE-209).
//!
//! Inputs by reference (feature "inputs_v1", advertised in `node_features`): a job may list input files as
//! {path, sha256, bytes, file_id} plus one `input_grant`. The node checks the list (count, sizes, hex formats) before
//! any download (`parse_run_inputs`), fetches each file from its own gateway with the session token and the grant
//! (`fetch_run_inputs`: GET /v1/node/files/{id}, header X-P2P-Grant), reads at most the signed size plus one byte,
//! checks size and SHA-256, and passes the content as `input_data` (base64, in the signed order) next to the
//! unchanged envelope. The runner checks every hash again against the signed envelope (CWE-345, NIST SI-7). Nothing
//! is written to disk on the node. Workspace snapshots are not implemented here and not advertised, so a job that
//! carries one is refused.
//!
//! Dependencies: `sha2`, `base64` (already used by the node) and the standard library
//! (`std::os::unix::net::UnixStream` and a minimal HTTP/1.0 client). HTTP/1.0
//! is used on purpose: the runner (Go net/http) then answers without chunked encoding and closes the connection, so
//! the answer is simply read to EOF within the byte bound. On non-Unix hosts the client always reports
//! "unavailable" (config refuses `sandbox_socket` there anyway).
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::{Duration, Instant};

/// `node_features` entry for inputs by reference (same name as the runner's feature and the Go node's).
pub const RUN_INPUTS_FEATURE: &str = "inputs_v1";
/// Limits the node applies before any download (as the Go and Python nodes): at most 256 files, 64 MiB in total.
pub const MAX_RUN_INPUTS: usize = 256;
pub const MAX_RUN_INPUT_BYTES: u64 = 64 << 20;
/// A download may take 60 s plus one second per 64 KiB; 429/503 is retried at most 5 times, waiting at most 30 s.
pub const MIN_FETCH_RATE: u64 = 64 << 10;
pub const MAX_FETCH_ATTEMPTS: u32 = 5;
pub const MAX_RETRY_WAIT: Duration = Duration::from_secs(30);

/// One checked input: the signed digest, size and the gateway's file id (the path is the runner's business).
#[derive(Debug, Clone, PartialEq)]
pub struct RunInput {
    pub sha256: String,
    pub bytes: u64,
    pub file_id: String,
}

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
    ///
    /// `input_data`: the downloaded inputs in base64, in the signed order; sent only when the job has inputs.
    pub fn run(
        &self,
        envelope: &Value,
        timeout: Duration,
        input_data: &[String],
    ) -> Result<Value, SandboxError> {
        let mut req = json!({"envelope": envelope});
        if !input_data.is_empty() {
            req["input_data"] = json!(input_data);
        }
        let (status, out) =
            self.call("POST", "/v1/sandbox/run", Some(&req), timeout, self.max_run)?;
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

/// The node's own checks of a run_job body before it is forwarded; None or (code, message).
///
/// `socket` is config `sandbox_socket`, `mode` config `mode`. Security: deny by default without a socket (NIST
/// CM-7); DISABLED refuses; the mode's origin rule (an absent origin counts as "public"; NIST AC-3); workspace
/// snapshots are refused because this node does not implement them. Inputs are checked by `parse_run_inputs`.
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
    if !body["workspace"].is_null() {
        return Some(("failed_precondition", "workspace sync is off on this node"));
    }
    None
}

fn is_hex(s: &str, n: usize) -> bool {
    s.len() == n
        && s.bytes()
            .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
}

/// Validates the optional `inputs` and `input_grant` of a run_job body; returns the inputs in the signed order (empty
/// when the job has none) and the grant ("" then).
///
/// Errors: `invalid_argument` with a fixed text for a list that is not a list of at most 256 objects, a grant that
/// is not 64 lowercase hex characters, a digest that is not 64 hex, a file id that is not 32 hex, a size that is not
/// a non-negative whole number (JSON integer), or more than 64 MiB in total.
/// Security: everything is checked before any download (CWE-20, CWE-770). The paths are not used on the node: the
/// runner validates them against its own rules.
pub fn parse_run_inputs(body: &Value) -> Result<(Vec<RunInput>, String), SandboxError> {
    let raw = &body["inputs"];
    if raw.is_null() {
        return Ok((vec![], String::new()));
    }
    let list = match raw.as_array() {
        Some(a) if a.len() <= MAX_RUN_INPUTS => a,
        _ => {
            return Err(err(
                "invalid_argument",
                "inputs must be a list of at most 256",
            ))
        }
    };
    if list.is_empty() {
        return Ok((vec![], String::new()));
    }
    let grant = match body["input_grant"].as_str() {
        Some(g) if is_hex(g, 64) => g.to_string(),
        _ => return Err(err("invalid_argument", "input_grant is invalid")),
    };
    let mut out = Vec::with_capacity(list.len());
    let mut total: u64 = 0;
    for item in list {
        if !item.is_object() {
            return Err(err("invalid_argument", "inputs[] must be objects"));
        }
        // SECURITY: a JSON integer >= 0 only (a float, string, bool or negative number is refused; CWE-20).
        let Some(size) = item["bytes"].as_u64() else {
            return Err(err("invalid_argument", "inputs[].bytes is invalid"));
        };
        let (sha, fid) = (item["sha256"].as_str(), item["file_id"].as_str());
        let (Some(sha), Some(fid)) = (sha, fid) else {
            return Err(err(
                "invalid_argument",
                "inputs[] has an invalid sha256 or file_id",
            ));
        };
        if !is_hex(sha, 64) || !is_hex(fid, 32) {
            return Err(err(
                "invalid_argument",
                "inputs[] has an invalid sha256 or file_id",
            ));
        }
        total = total.saturating_add(size);
        if total > MAX_RUN_INPUT_BYTES {
            return Err(err(
                "invalid_argument",
                "inputs are larger than this node accepts",
            ));
        }
        out.push(RunInput {
            sha256: sha.to_string(),
            bytes: size,
            file_id: fid.to_string(),
        });
    }
    Ok((out, grant))
}

/// Wait from a Retry-After header: whole seconds 1-30, else 1 s (an HTTP date is not followed); at most `cap`.
pub fn retry_after(value: &str, cap: Duration) -> Duration {
    let s = value.trim().parse::<u64>().unwrap_or(1).clamp(1, 30);
    Duration::from_secs(s).min(cap)
}

/// Sleeps `d` in 100 ms steps; true when `stop` was set meanwhile (a shutdown ends the wait early).
fn wait_unless_stopped(d: Duration, stop: &AtomicBool) -> bool {
    let end = Instant::now() + d;
    while Instant::now() < end {
        if stop.load(Ordering::SeqCst) {
            return true;
        }
        std::thread::sleep((end - Instant::now()).min(Duration::from_millis(100)));
    }
    stop.load(Ordering::SeqCst)
}

/// Result of one download: (status, body, Retry-After) or a transport error text (never shown to anyone).
pub type Download = Result<(u16, Vec<u8>, String), String>;

/// Downloads the inputs of one job; returns their content in base64, in the signed order.
///
/// `download(path, limit, timeout)` performs one GET against the node's own gateway with the session token and the
/// job's grant (`node::Gateway::download`, which also marks the node unregistered on a 401). `stop` is set when the
/// node shuts down; `max_wait` caps one retry wait (`MAX_RETRY_WAIT`; tests lower it).
/// Errors: `aborted` when an input changed, went away or is no longer granted (403, 404, 409, a size or digest
/// mismatch); `unavailable` for an unreachable gateway, an expired session, repeated 429/503, a shutdown or another
/// status. Fixed texts only (CWE-209).
/// Security: the read stops at the signed size plus one byte (CWE-400) and the content must match the signed size and
/// SHA-256 (CWE-345); the grant goes only to the configured gateway, in a header (never in a URL or a log).
pub fn fetch_run_inputs(
    inputs: &[RunInput],
    stop: &AtomicBool,
    max_wait: Duration,
    mut download: impl FnMut(&str, u64, Duration) -> Download,
) -> Result<Vec<String>, SandboxError> {
    let changed = || err("aborted", "a run input changed or is no longer granted");
    let failed = || err("unavailable", "run inputs could not be downloaded");
    let mut data = Vec::with_capacity(inputs.len());
    for f in inputs {
        let timeout = Duration::from_secs(60 + f.bytes.div_ceil(MIN_FETCH_RATE));
        let path = format!("/v1/node/files/{}", f.file_id);
        let mut attempt = 0;
        loop {
            attempt += 1;
            if stop.load(Ordering::SeqCst) {
                return Err(err("unavailable", "shutting down"));
            }
            let (status, body, wait) = download(&path, f.bytes, timeout).map_err(|_| failed())?;
            match status {
                200 => {
                    // SECURITY: exactly the signed size and digest, or the runner never sees it (CWE-345).
                    if body.len() as u64 != f.bytes
                        || hex::encode(Sha256::digest(&body)) != f.sha256
                    {
                        return Err(changed());
                    }
                    data.push(crate::crypto::base64_encode(&body));
                    break;
                }
                429 | 503 if attempt < MAX_FETCH_ATTEMPTS => {
                    if wait_unless_stopped(retry_after(&wait, max_wait), stop) {
                        return Err(err("unavailable", "shutting down"));
                    }
                }
                401 => return Err(err("unavailable", "gateway session expired")),
                403 | 404 | 409 => return Err(changed()),
                _ => return Err(failed()),
            }
        }
    }
    Ok(data)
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

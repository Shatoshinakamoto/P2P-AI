//! host -- what this computer already has, so the app can say what is missing before Set up
//! (docs/features/desktop-app.md section 4, "Check this computer"; restructure step 6).
//!
//! Purpose: the volunteer setup needs Docker, and uses an Ollama already on this computer first (ADR-025, host
//! Ollama first). This module asks a local Ollama for its version and reads Docker's answer to
//! `docker version --format {{.Server.Version}}` (the shell runs that program; this module only parses it).
//!
//! Inputs and trust boundaries: whatever answers on 127.0.0.1:11434 (any local program could listen there) and
//! Docker's output. Both are treated as untrusted text: answers are read up to 4 KB with a 2 s limit and only a
//! version made of digits, letters, `.`, `-` and `+` (at most 40 characters) is kept (CWE-20, CWE-400).
//! Security: the request goes only to the loopback address, never to a host from input (CWE-918); nothing is sent
//! but a fixed `GET /api/version`; the result is a version string or nothing, shown as text (CWE-79).
//! Dependencies: the standard library only (one plain HTTP request needs no client library).

use std::io::{Read, Write};
use std::net::{SocketAddr, TcpStream};
use std::time::Duration;

/// Where a local Ollama listens by default.
pub const OLLAMA_ADDR: &str = "127.0.0.1:11434";
/// Longest answer read. SECURITY: bounds memory (CWE-400).
const MAX_ANSWER: u64 = 4096;
/// Time limit for connecting, writing and reading each. SECURITY: a silent listener cannot hold the app (CWE-400).
const LIMIT: Duration = Duration::from_secs(2);

/// True for a version string worth showing: 1 to 40 of digits, letters, `.`, `-`, `+`.
pub fn version_ok(v: &str) -> bool {
    !v.is_empty()
        && v.len() <= 40
        && v.bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'.' || b == b'-' || b == b'+')
}

/// The version in Docker's answer to `docker version --format {{.Server.Version}}`, when the engine answered.
/// An engine that is not running makes Docker print an error instead, which gives None.
pub fn docker_version(stdout: &str) -> Option<String> {
    let v = stdout.trim();
    version_ok(v).then(|| v.to_string())
}

/// The `version` field of an Ollama `/api/version` HTTP answer (status line, headers, JSON body).
pub fn parse_ollama_answer(raw: &str) -> Option<String> {
    let (head, body) = raw.split_once("\r\n\r\n")?;
    if !head.starts_with("HTTP/1.1 200") && !head.starts_with("HTTP/1.0 200") {
        return None;
    }
    let v: serde_json::Value = serde_json::from_str(body.trim()).ok()?;
    let ver = v.get("version")?.as_str()?;
    version_ok(ver).then(|| ver.to_string())
}

/// Asks the Ollama at `addr` (a loopback address) for its version; None when nothing usable answers in time.
///
/// Security: `addr` is a fixed constant in the app ([`OLLAMA_ADDR`]); a non-loopback address is refused here so the
/// check can never be turned into a request to another machine (CWE-918).
pub fn ollama_version(addr: &str) -> Option<String> {
    let sa: SocketAddr = addr.parse().ok()?;
    if !sa.ip().is_loopback() {
        return None;
    }
    let mut s = TcpStream::connect_timeout(&sa, LIMIT).ok()?;
    s.set_read_timeout(Some(LIMIT)).ok()?;
    s.set_write_timeout(Some(LIMIT)).ok()?;
    s.write_all(b"GET /api/version HTTP/1.0\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
        .ok()?;
    let mut buf = Vec::new();
    s.take(MAX_ANSWER).read_to_end(&mut buf).ok()?;
    parse_ollama_answer(&String::from_utf8_lossy(&buf))
}

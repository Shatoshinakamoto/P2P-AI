//! A small HTTP/1.1 client for one streamed NDJSON request that another thread can stop at once.
//!
//! Purpose: the idle-time eval worker (`selftrain_eval.rs`, ADR-023 slice S2b) must end a running backend request
//! itself when real work arrives, the machine stops being idle or the node shuts down; NODE-SPEC section 3.2 says the
//! node "ends the running backend request itself and does not wait for the next token". The crate's ureq client
//! hides its socket, so a blocked read there can only end when the backend sends something or a timeout fires. This
//! client owns its socket: [`AbortHandle::abort`] shuts it down, and reads also wake every 100 ms to look at the
//! abort flag (the portable backstop: Windows does not wake a blocked read on shutdown). The 100 ms read timeout is
//! set on the very handle that reads, below TLS, so the TLS handshake and every response read wait the same way.
//!
//! Inputs and trust boundaries: the provider Ollama URL from the operator config (checked again here with the
//! NODE-SPEC 10.1 policy), a request body the node built, and the backend's response (untrusted bytes: every part
//! is bounded and parsed strictly).
//! Output: [`NdjsonStream`], one decoded JSON value per line.
//!
//! Security controls:
//! - the same connect-time address policy as every other Ollama call: each resolved address must pass
//!   `netpolicy::filter_addrs`, so the request cannot be steered to metadata or remote hosts (CWE-918, CWE-367);
//! - certificate verification is always on for https (`tls::client_config` with the built-in roots; CWE-295);
//! - bounded reads: 16 KiB of response head, 1 KiB chunk-size lines, 1 MiB per NDJSON line, a 5 s connect timeout
//!   per address and an idle limit on every read (CWE-400, CWE-770);
//! - a status other than 2xx is an error; redirects are never followed (CWE-601);
//! - strict framing: chunk sizes are 1-16 hex digits, a bad chunk terminator or a short body is an error, so a
//!   confused backend cannot make the node read one response as another (CWE-444).
//!
//! Dependencies: std, serde_json and rustls (already used by the crate).
use crate::http::HttpErr;
use crate::netpolicy;
use serde_json::Value;
use std::io::{self, BufRead, BufReader, Read, Write};
use std::net::{Shutdown, SocketAddr, TcpStream, ToSocketAddrs};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

/// Longest wait for one TCP connect, per resolved address.
pub const CONNECT_TIMEOUT: Duration = Duration::from_secs(5);
/// Longest wait for the TLS handshake and the request write.
const SETUP_TIMEOUT: Duration = Duration::from_secs(10);
/// How often a blocked read wakes to look at the abort flag.
const POLL: Duration = Duration::from_millis(100);
const MAX_HEAD: u64 = 16 * 1024;
const MAX_CHUNK_LINE: u64 = 1024;
const MAX_TRAILER_LINES: usize = 64;
/// Longest NDJSON line accepted.
pub const MAX_LINE: u64 = 1 << 20;

#[derive(Default)]
struct AbortState {
    aborted: bool,
    sock: Option<TcpStream>,
}

/// Stops a request from another thread. Cloning gives another handle to the same request.
#[derive(Clone, Default)]
pub struct AbortHandle(Arc<Mutex<AbortState>>);

impl AbortHandle {
    pub fn new() -> Self {
        Self::default()
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, AbortState> {
        self.0.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// Ends the request now: a read in progress returns at once (or within 100 ms), and a request that has not
    /// connected yet never sends anything. Safe to call more than once and after the request ended.
    pub fn abort(&self) {
        let mut s = self.lock();
        s.aborted = true;
        if let Some(t) = s.sock.take() {
            let _ = t.shutdown(Shutdown::Both);
        }
    }

    /// Whether `abort` was called.
    pub fn is_aborted(&self) -> bool {
        self.lock().aborted
    }

    /// Registers the connected socket, or refuses it when the request was already aborted.
    fn attach(&self, t: &TcpStream) -> Result<(), HttpErr> {
        let mut s = self.lock();
        if s.aborted {
            let _ = t.shutdown(Shutdown::Both);
            return Err(aborted());
        }
        s.sock = Some(t.try_clone().map_err(io_err)?);
        Ok(())
    }
}

/// `d` in whole milliseconds, at least 1 (0 would end every read at once) and saturating.
fn millis(d: Duration) -> u64 {
    u64::try_from(d.as_millis()).unwrap_or(u64::MAX).max(1)
}

fn aborted() -> HttpErr {
    HttpErr::Other("aborted".into())
}
fn io_err(e: io::Error) -> HttpErr {
    HttpErr::Other(e.to_string())
}
fn bad(msg: &str) -> io::Error {
    io::Error::new(io::ErrorKind::InvalidData, msg.to_string())
}

/// A connection: plain TCP or TLS over TCP.
trait Conn: Read + Write + Send {}
impl<T: Read + Write + Send> Conn for T {}

/// The response reader: the connection (TLS over [`Patient`], or [`Patient`] alone) behind a buffer.
type Reader = BufReader<Box<dyn Conn>>;

/// The TCP connection, whose read timeout is [`POLL`]: a read wakes every [`POLL`] to look at the abort flag, and a
/// read that waits longer than the idle limit fails. Timeouts never reach the layers above (TLS, the HTTP framing),
/// so their partial state is never lost. The limit is shared so that it can change once the request is sent:
/// [`SETUP_TIMEOUT`] for the TLS handshake, the caller's `idle` for the response.
struct Patient<C> {
    inner: C,
    abort: AbortHandle,
    /// The idle limit in milliseconds.
    idle_ms: Arc<AtomicU64>,
}

impl<C: Write> Write for Patient<C> {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        self.inner.write(buf)
    }
    fn flush(&mut self) -> io::Result<()> {
        self.inner.flush()
    }
}

impl<C: Read> Read for Patient<C> {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        let start = Instant::now();
        let idle = Duration::from_millis(self.idle_ms.load(Ordering::SeqCst));
        loop {
            if self.abort.is_aborted() {
                // Not ErrorKind::Interrupted: std's helpers would retry that.
                return Err(io::Error::other("aborted"));
            }
            match self.inner.read(buf) {
                Err(e)
                    if matches!(
                        e.kind(),
                        io::ErrorKind::WouldBlock | io::ErrorKind::TimedOut
                    ) =>
                {
                    if start.elapsed() >= idle {
                        return Err(io::Error::new(io::ErrorKind::TimedOut, "backend idle"));
                    }
                }
                r => return r,
            }
        }
    }
}

enum Framing {
    /// `left` bytes remain in the current chunk; `done` after the last chunk and its trailers.
    Chunked { left: u64, done: bool },
    /// `Content-Length`: bytes still to come.
    Length(u64),
    /// Until the backend closes the connection (`Connection: close`, no length).
    Eof,
}

/// The response body with the framing removed.
struct Body {
    r: Reader,
    f: Framing,
}

/// One line of at most `cap` bytes, CRLF or LF ended; errors when longer or cut off.
fn small_line(r: &mut Reader, cap: u64) -> io::Result<Vec<u8>> {
    let mut line = Vec::new();
    r.take(cap).read_until(b'\n', &mut line)?;
    if line.last() != Some(&b'\n') {
        return Err(bad("line too long or cut off"));
    }
    line.pop();
    if line.last() == Some(&b'\r') {
        line.pop();
    }
    Ok(line)
}

/// The size of the next chunk: 1-16 hex digits, extensions after `;` ignored.
fn chunk_size(r: &mut Reader) -> io::Result<u64> {
    let line = small_line(r, MAX_CHUNK_LINE)?;
    let text = std::str::from_utf8(&line).map_err(|_| bad("bad chunk size"))?;
    let hex = text
        .split(';')
        .next()
        .unwrap_or("")
        .trim_matches([' ', '\t']);
    if hex.is_empty() || hex.len() > 16 || !hex.bytes().all(|c| c.is_ascii_hexdigit()) {
        return Err(bad("bad chunk size"));
    }
    u64::from_str_radix(hex, 16).map_err(|_| bad("bad chunk size"))
}

impl Read for Body {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        let Body { r, f } = self;
        match f {
            Framing::Eof => r.read(buf),
            Framing::Length(left) => {
                if *left == 0 || buf.is_empty() {
                    return Ok(0);
                }
                let n = r.take(*left).read(buf)?;
                if n == 0 {
                    return Err(io::Error::new(io::ErrorKind::UnexpectedEof, "body cut off"));
                }
                *left -= n as u64;
                Ok(n)
            }
            Framing::Chunked { left, done } => {
                if *done || buf.is_empty() {
                    return Ok(0);
                }
                if *left == 0 {
                    let size = chunk_size(r)?;
                    if size == 0 {
                        // Trailers end with an empty line; bounded in count and size.
                        for _ in 0..MAX_TRAILER_LINES {
                            if small_line(r, MAX_CHUNK_LINE)?.is_empty() {
                                *done = true;
                                return Ok(0);
                            }
                        }
                        return Err(bad("too many trailers"));
                    }
                    *left = size;
                }
                let n = r.take(*left).read(buf)?;
                if n == 0 {
                    return Err(io::Error::new(
                        io::ErrorKind::UnexpectedEof,
                        "chunk cut off",
                    ));
                }
                *left -= n as u64;
                if *left == 0 {
                    let mut crlf = [0u8; 2];
                    r.read_exact(&mut crlf)?;
                    if &crlf != b"\r\n" {
                        return Err(bad("bad chunk terminator"));
                    }
                }
                Ok(n)
            }
        }
    }
}

/// The lines of a streamed NDJSON response.
pub struct NdjsonStream {
    body: BufReader<Body>,
    abort: AbortHandle,
}

impl NdjsonStream {
    /// The next JSON value, `Ok(None)` at the end of the body. Blank lines are skipped. After `abort` every call
    /// returns an error, so an aborted request can never look like one that ended normally.
    pub fn next_value(&mut self) -> Result<Option<Value>, HttpErr> {
        loop {
            let mut line = Vec::new();
            let r = (&mut self.body)
                .take(MAX_LINE + 1)
                .read_until(b'\n', &mut line);
            if self.abort.is_aborted() {
                return Err(aborted());
            }
            let n = r.map_err(io_err)?;
            if n == 0 {
                return Ok(None);
            }
            if line.len() as u64 > MAX_LINE {
                return Err(HttpErr::Other("line too long".into()));
            }
            let t = line.trim_ascii();
            if t.is_empty() {
                continue;
            }
            return serde_json::from_slice(t)
                .map(Some)
                .map_err(|e| HttpErr::Other(e.to_string()));
        }
    }
}

/// Parses the response head: the status code and the body framing.
fn read_head(r: &mut Reader) -> Result<(u16, Framing), HttpErr> {
    let mut used: u64 = 0;
    let mut next = |r: &mut Reader| -> Result<Vec<u8>, HttpErr> {
        let left = MAX_HEAD.saturating_sub(used);
        let line = small_line(r, left.max(1)).map_err(io_err)?;
        used += line.len() as u64 + 2;
        if used > MAX_HEAD {
            return Err(HttpErr::Other("response head too large".into()));
        }
        Ok(line)
    };
    let status = next(r)?;
    let status = String::from_utf8_lossy(&status);
    let mut parts = status.splitn(3, ' ');
    let (ver, code) = (parts.next().unwrap_or(""), parts.next().unwrap_or(""));
    if !ver.starts_with("HTTP/1.") || code.len() != 3 || !code.bytes().all(|c| c.is_ascii_digit()) {
        return Err(HttpErr::Other("bad status line".into()));
    }
    let code: u16 = code
        .parse()
        .map_err(|_| HttpErr::Other("bad status line".into()))?;
    let (mut chunked, mut length): (bool, Option<u64>) = (false, None);
    loop {
        let line = next(r)?;
        if line.is_empty() {
            break;
        }
        let line = String::from_utf8_lossy(&line);
        let Some((name, value)) = line.split_once(':') else {
            return Err(HttpErr::Other("bad header line".into()));
        };
        let (name, value) = (name.trim().to_ascii_lowercase(), value.trim());
        if name == "transfer-encoding" {
            // The last coding decides; only chunked is understood (Ollama sends nothing else).
            let last = value
                .rsplit(',')
                .next()
                .unwrap_or("")
                .trim()
                .to_ascii_lowercase();
            if last != "chunked" {
                return Err(HttpErr::Other("unsupported transfer coding".into()));
            }
            chunked = true;
        } else if name == "content-length" {
            if value.is_empty() || value.len() > 15 || !value.bytes().all(|c| c.is_ascii_digit()) {
                return Err(HttpErr::Other("bad content-length".into()));
            }
            let n: u64 = value
                .parse()
                .map_err(|_| HttpErr::Other("bad content-length".into()))?;
            // SECURITY: two different lengths are a smuggling attempt or a broken proxy (CWE-444).
            if length.is_some_and(|l| l != n) {
                return Err(HttpErr::Other("conflicting content-length".into()));
            }
            length = Some(n);
        }
    }
    if !(200..300).contains(&code) {
        return Err(HttpErr::Status(code));
    }
    // RFC 9112 section 6.3: chunked wins over a length.
    let f = if chunked {
        Framing::Chunked {
            left: 0,
            done: false,
        }
    } else if let Some(n) = length {
        Framing::Length(n)
    } else {
        Framing::Eof
    };
    Ok((code, f))
}

/// POSTs `body` as JSON to `path` on the provider Ollama at `base` and returns its NDJSON response.
///
/// `allow_remote` is config `ollama_allow_remote`; `idle` bounds how long one read may wait for the backend.
/// `abort` stops the request at any point: before the connect nothing is sent, during the connect it takes effect as
/// soon as the connect ends (at most [`CONNECT_TIMEOUT`]), afterwards at once.
/// Errors: `HttpErr::Status` for a non-2xx answer, `HttpErr::Other` for everything else, including `"aborted"`.
pub fn post_ndjson(
    base: &str,
    allow_remote: bool,
    path: &str,
    body: &Value,
    idle: Duration,
    abort: &AbortHandle,
) -> Result<NdjsonStream, HttpErr> {
    if abort.is_aborted() {
        return Err(aborted());
    }
    // SECURITY: the NODE-SPEC 10.1 grammar and name blocklist again, then the address policy on every resolved
    // address, so this client reaches exactly what the ureq client may reach (CWE-918).
    let u = netpolicy::check_url(base, allow_remote).map_err(HttpErr::Other)?;
    let addrs: Vec<SocketAddr> = match u.addr {
        Some(ip) => vec![SocketAddr::new(ip, u.port)],
        None => (u.host.as_str(), u.port)
            .to_socket_addrs()
            .map_err(io_err)?
            .collect(),
    };
    let addrs = netpolicy::filter_addrs(addrs, u.scheme, allow_remote).map_err(io_err)?;
    let mut tcp = None;
    let mut last = String::from("no address");
    for a in addrs {
        if abort.is_aborted() {
            return Err(aborted());
        }
        match TcpStream::connect_timeout(&a, CONNECT_TIMEOUT) {
            Ok(t) => {
                tcp = Some(t);
                break;
            }
            Err(e) => last = e.to_string(),
        }
    }
    let tcp = tcp.ok_or(HttpErr::Other(last))?;
    abort.attach(&tcp)?;
    // SECURITY: the timeouts are set on the handle that reads and writes, before it moves into the connection. The PC
    // test machine (Windows, 2026-11-12) showed reads that never woke on the poll while the timeout was set through a
    // try_clone()d handle, and a shutdown does not wake them there either; set here, the poll does not depend on how a
    // platform shares socket options between handles (NODE-SPEC 3.2, CWE-400).
    tcp.set_read_timeout(Some(POLL)).map_err(io_err)?;
    tcp.set_write_timeout(Some(SETUP_TIMEOUT)).map_err(io_err)?;
    let _ = tcp.set_nodelay(true);
    let idle_ms = Arc::new(AtomicU64::new(millis(SETUP_TIMEOUT)));
    let tcp = Patient {
        inner: tcp,
        abort: abort.clone(),
        idle_ms: idle_ms.clone(),
    };
    let mut conn: Box<dyn Conn> = if u.scheme == "https" {
        // SECURITY: full WebPKI verification with the built-in roots (CWE-295).
        let cfg = crate::tls::client_config(&Default::default()).map_err(HttpErr::Other)?;
        let name = rustls::pki_types::ServerName::try_from(u.host.clone())
            .map_err(|_| HttpErr::Other("bad server name".into()))?;
        let c =
            rustls::ClientConnection::new(cfg, name).map_err(|e| HttpErr::Other(e.to_string()))?;
        Box::new(rustls::StreamOwned::new(c, tcp))
    } else {
        Box::new(tcp)
    };
    let host = if u.host.contains(':') {
        format!("[{}]", u.host)
    } else {
        u.host.clone()
    };
    let default_port = if u.scheme == "https" { 443 } else { 80 };
    let host = if u.port == default_port {
        host
    } else {
        format!("{host}:{}", u.port)
    };
    let payload = serde_json::to_vec(body).map_err(|e| HttpErr::Other(e.to_string()))?;
    // `path` and `host` are the node's own constants and the checked config URL; no request data reaches the head.
    let head = format!(
        "POST {path} HTTP/1.1\r\nHost: {host}\r\nUser-Agent: p2pnode-rust/{}\r\nAccept: application/x-ndjson\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
        crate::config::VERSION,
        payload.len()
    );
    let sent = conn
        .write_all(head.as_bytes())
        .and_then(|_| conn.write_all(&payload))
        .and_then(|_| conn.flush());
    if abort.is_aborted() {
        return Err(aborted());
    }
    sent.map_err(io_err)?;
    // From here a read may wait for the backend up to the caller's idle limit (still waking every POLL).
    idle_ms.store(millis(idle), Ordering::SeqCst);
    let mut r: Reader = BufReader::new(conn);
    let head = read_head(&mut r);
    if abort.is_aborted() {
        return Err(aborted());
    }
    let (_, f) = head?;
    Ok(NdjsonStream {
        body: BufReader::new(Body { r, f }),
        abort: abort.clone(),
    })
}

// The backstop that `Patient` adds cannot be seen through a real socket on Linux: there `shutdown` already wakes a
// blocked read. These tests drive it with a connection that never wakes (the behaviour the backstop exists for).
#[cfg(test)]
mod tests {
    use super::*;

    /// A connection whose reads time out forever and never see the shutdown, like a platform that does not wake a
    /// blocked read when another thread shuts the socket down.
    struct Deaf;
    impl Read for Deaf {
        fn read(&mut self, _: &mut [u8]) -> io::Result<usize> {
            std::thread::sleep(Duration::from_millis(10));
            Err(io::Error::from(io::ErrorKind::WouldBlock))
        }
    }
    impl Write for Deaf {
        fn write(&mut self, b: &[u8]) -> io::Result<usize> {
            Ok(b.len())
        }
        fn flush(&mut self) -> io::Result<()> {
            Ok(())
        }
    }

    #[test]
    fn a_read_that_never_wakes_still_ends_on_abort() {
        // SECURITY: stopping idle work must not depend on the platform waking the read (NODE-SPEC 3.2, CWE-400).
        let abort = AbortHandle::new();
        let mut p = Patient {
            inner: Deaf,
            abort: abort.clone(),
            idle_ms: Arc::new(AtomicU64::new(30_000)),
        };
        let a = abort.clone();
        let stopper = std::thread::spawn(move || {
            std::thread::sleep(Duration::from_millis(150));
            a.abort();
        });
        let t0 = Instant::now();
        let e = p.read(&mut [0u8; 8]).unwrap_err();
        stopper.join().unwrap();
        assert_eq!(e.to_string(), "aborted");
        assert!(
            t0.elapsed() < Duration::from_secs(2),
            "took {:?}",
            t0.elapsed()
        );
    }

    #[test]
    fn a_read_that_never_wakes_ends_at_the_idle_limit() {
        let mut p = Patient {
            inner: Deaf,
            abort: AbortHandle::new(),
            idle_ms: Arc::new(AtomicU64::new(200)),
        };
        let e = p.read(&mut [0u8; 8]).unwrap_err();
        assert_eq!(
            (e.kind(), e.to_string()),
            (io::ErrorKind::TimedOut, "backend idle".to_string())
        );
    }
}

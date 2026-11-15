//! Tests for the backend circuit breaker (src/breaker.rs, wired into src/http.rs and src/ollama.rs): after a backend
//! request that got no answer, every backend call fails at once until a probe reaches the backend again. The same
//! cases as the Go node's backend_breaker_test.go and the Python node's test_backend_breaker.py.
//! Security: bounded waits on a dead backend (NIST SC-5, CWE-400); an HTTP error from a live backend never opens it.
use p2pnode::breaker::{DOWN, PROBE_EVERY_MS};
use p2pnode::http::HttpErr;
use p2pnode::ollama::Ollama;
use std::io::{Read, Write};
use std::net::TcpListener;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant};

/// A minimal backend on `addr`: every request answers `status` with an empty model list and `Connection: close`,
/// until `stop` is set; then the listener is dropped. None when `addr` cannot be bound. One request per connection, so no pooled keep-alive connection
/// outlives the backend (a killed container closes its sockets too).
fn serve(addr: &str, status: u16) -> Option<(String, Arc<AtomicBool>)> {
    let l = TcpListener::bind(addr).ok()?;
    l.set_nonblocking(true).unwrap();
    let url = format!("http://{}", l.local_addr().unwrap());
    let stop = Arc::new(AtomicBool::new(false));
    let s2 = stop.clone();
    std::thread::spawn(move || loop {
        if s2.load(Ordering::SeqCst) {
            return; // drops the listener: new connects are refused
        }
        match l.accept() {
            Ok((mut s, _)) => {
                let _ = s.set_nonblocking(false);
                let _ = s.set_read_timeout(Some(Duration::from_secs(2)));
                let (mut got, mut buf) = (Vec::new(), [0u8; 4096]);
                while !got.windows(4).any(|w| w == b"\r\n\r\n") {
                    match s.read(&mut buf) {
                        Ok(0) | Err(_) => break,
                        Ok(n) => got.extend_from_slice(&buf[..n]),
                    }
                }
                let body = r#"{"models":[],"version":"x"}"#;
                let _ = write!(
                    s,
                    "HTTP/1.1 {status} X\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                    body.len()
                );
            }
            Err(_) => std::thread::sleep(Duration::from_millis(10)),
        }
    });
    Some((url, stop))
}

/// Waits until the server thread has dropped its listener (connects are then refused).
fn wait_closed(url: &str) {
    let hp = url.trim_start_matches("http://").to_string();
    let end = Instant::now() + Duration::from_secs(5);
    while std::net::TcpStream::connect(&hp).is_ok() {
        assert!(Instant::now() < end, "the mock backend did not close");
        std::thread::sleep(Duration::from_millis(20));
    }
}

fn fast_probe() {
    PROBE_EVERY_MS.store(50, Ordering::Relaxed);
}

#[test]
fn an_unreachable_backend_fails_at_once_and_recovers() {
    fast_probe();
    let (url, stop) = serve("127.0.0.1:0", 200).unwrap();
    let o = Ollama::new(&url);
    assert!(o.tags().unwrap().is_empty());
    assert!(!o.down());
    stop.store(true, Ordering::SeqCst); // the backend is gone
    wait_closed(&url);
    assert!(o.tags().is_err());
    assert!(o.down(), "the breaker did not open after a transport error");
    let t0 = Instant::now();
    match o.ps() {
        Err(HttpErr::Other(m)) => assert_eq!(m, DOWN),
        other => panic!("open breaker: {other:?}"),
    }
    assert!(
        t0.elapsed() < Duration::from_millis(50),
        "an open breaker still waited"
    );
    assert!(!o.alive());
    // The backend comes back on the same address: the probe closes the breaker.
    let addr = url.trim_start_matches("http://").to_string();
    let Some(srv) = serve(&addr, 200) else {
        return; // the port was taken meanwhile: recovery cannot be shown here
    };
    let end = Instant::now() + Duration::from_secs(5);
    while o.down() {
        assert!(
            Instant::now() < end,
            "the breaker did not close after the backend came back"
        );
        std::thread::sleep(Duration::from_millis(20));
    }
    assert!(o.tags().unwrap().is_empty());
    srv.1.store(true, Ordering::SeqCst);
}

#[test]
fn an_http_error_does_not_open_the_breaker() {
    fast_probe();
    let (url, stop) = serve("127.0.0.1:0", 500).unwrap();
    let o = Ollama::new(&url);
    assert!(matches!(o.tags(), Err(HttpErr::Status(500))));
    assert!(!o.down(), "an HTTP 500 opened the breaker");
    stop.store(true, Ordering::SeqCst);
}

#[test]
fn a_free_port_that_never_answered_opens_the_breaker() {
    fast_probe();
    let port = std::net::TcpListener::bind("127.0.0.1:0")
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let o = Ollama::new(&format!("http://127.0.0.1:{port}"));
    assert!(o.tags().is_err());
    assert!(o.down());
}

/// An address the NODE-SPEC 10.1 policy refused is a configuration (or DNS rebinding) problem, not an outage: the
/// caller sees the policy error and the breaker stays closed. 192.0.2.1 (TEST-NET-1) is a remote address, refused
/// for a plain-http local-only client before any connect.
#[test]
fn a_policy_refusal_does_not_open_the_breaker() {
    fast_probe();
    let o = Ollama::new("http://192.0.2.1:11434");
    match o.tags() {
        Err(HttpErr::Other(m)) => assert!(
            m.contains(p2pnode::netpolicy::POLICY_REFUSED),
            "want the policy error, got {m}"
        ),
        other => panic!("want the policy error, got {other:?}"),
    }
    assert!(!o.down(), "a policy refusal opened the breaker");
}

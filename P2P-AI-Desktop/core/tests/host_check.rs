//! Tests for the Docker and Ollama check (src/host.rs). A throwaway listener on 127.0.0.1 plays Ollama, so no real
//! Ollama is needed or touched.
//!
//! Trust boundary exercised: anything answering on the loopback port is untrusted; only a short, plain version
//! string is kept (CWE-20), long or slow answers are bounded (CWE-400), and only loopback addresses are asked (CWE-918).

use p2p_desktop_core::host::{docker_version, ollama_version, parse_ollama_answer, version_ok};
use std::io::{Read, Write};
use std::net::TcpListener;

fn serve_once(answer: &'static [u8]) -> String {
    let l = TcpListener::bind("127.0.0.1:0").unwrap();
    let addr = l.local_addr().unwrap().to_string();
    std::thread::spawn(move || {
        if let Ok((mut c, _)) = l.accept() {
            let mut req = [0u8; 512];
            let _ = c.read(&mut req);
            let _ = c.write_all(answer);
        }
    });
    addr
}

#[test]
fn versions_are_plain_and_short() {
    assert!(version_ok("0.12.3"));
    assert!(version_ok("29.1.0-rc.1+abc"));
    assert!(!version_ok(""));
    assert!(!version_ok("<script>"));
    assert!(!version_ok(&"9".repeat(41)));
    assert_eq!(docker_version("29.1.0\n").as_deref(), Some("29.1.0"));
    assert_eq!(
        docker_version("").as_deref(),
        None,
        "engine not running prints nothing on stdout"
    );
    assert_eq!(
        parse_ollama_answer(
            "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"version\":\"0.12.3\"}"
        )
        .as_deref(),
        Some("0.12.3")
    );
    assert_eq!(
        parse_ollama_answer("HTTP/1.1 404 Not Found\r\n\r\n{\"version\":\"1\"}"),
        None
    );
    assert_eq!(
        parse_ollama_answer("HTTP/1.1 200 OK\r\n\r\n{\"version\":\"<b>x</b>\"}"),
        None
    );
}

#[test]
fn local_listener_answers_or_not() {
    let ok = serve_once(
        b"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"version\":\"0.12.3\"}",
    );
    assert_eq!(ollama_version(&ok).as_deref(), Some("0.12.3"));
    let other = serve_once(b"SSH-2.0-OpenSSH_9.9\r\n");
    assert_eq!(
        ollama_version(&other),
        None,
        "something else on the port is not Ollama"
    );
    // A closed port: bind, learn the address, drop the listener.
    let closed = TcpListener::bind("127.0.0.1:0")
        .unwrap()
        .local_addr()
        .unwrap()
        .to_string();
    assert_eq!(ollama_version(&closed), None);
    assert_eq!(
        ollama_version("192.0.2.1:11434"),
        None,
        "never asks another machine"
    );
    assert_eq!(ollama_version("not an address"), None);
}

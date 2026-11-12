//! Gateway TLS tests for the Rust node (NODE-SPEC section 10, `tls{ca_file, client_cert_file, client_key_file,
//! pin_sha256}`): CA trust, host-name check, leaf pin and mutual TLS, against a real rustls server on 127.0.0.1.
//!
//! Inputs / trust boundaries: certificates and keys are generated per test run with `rcgen` and written to a fresh
//! folder under the OS temp dir, so no key material is committed (CWE-798). The test server listens on loopback only.
//!
//! Security controls under test:
//! - Chain verification stays on with and without `ca_file`; a wrong CA, a wrong host name or the built-in roots
//!   refuse the self-made gateway certificate (CWE-295, CWE-297).
//! - The pin is checked *in addition to* the chain: a correct pin never rescues an untrusted chain (CWE-295).
//! - A gateway that requires a client certificate refuses a node without one, and accepts one from its client CA
//!   (NIST SP 800-53 IA-3, CWE-287).
//! - Config errors (TLS on an `http://` gateway, key without certificate, malformed pin, unreadable or empty PEM,
//!   mismatched key) fail at start (fail closed).
//!
//! Dependencies: `rcgen` 0.14 (dev-only, ring backend) for certificates; `rustls` 0.23 (already a dependency) for the
//! test server; `sha2` and `hex` (already dependencies) for the pin.
use p2pnode::config;
use p2pnode::http::Client;
use p2pnode::node::Node;
use p2pnode::tls::{client_config, normalize_pin, TlsSettings};
use rcgen::{
    BasicConstraints, CertificateParams, DnType, ExtendedKeyUsagePurpose, IsCa, Issuer, KeyPair,
    KeyUsagePurpose,
};
use rustls::pki_types::pem::PemObject;
use rustls::pki_types::{CertificateDer, PrivateKeyDer};
use serde_json::json;
use sha2::{Digest, Sha256};
use std::io::{Read, Write};
use std::net::TcpListener;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU32, Ordering};
use std::sync::Arc;
use std::time::Duration;

/// A throwaway certificate authority: its PEM certificate and the issuer that signs leaves.
struct Ca {
    pem: String,
    issuer: Issuer<'static, KeyPair>,
}

/// A leaf certificate: PEM certificate, its DER (for the pin and the server), and its PEM private key.
struct Leaf {
    pem: String,
    der: Vec<u8>,
    key_pem: String,
}

/// Creates a CA (P-256, basic constraints CA, keyCertSign) with common name `cn`.
fn new_ca(cn: &str) -> Ca {
    let mut p = CertificateParams::new(Vec::<String>::new()).unwrap();
    p.is_ca = IsCa::Ca(BasicConstraints::Unconstrained);
    p.distinguished_name.push(DnType::CommonName, cn);
    p.key_usages = vec![
        KeyUsagePurpose::KeyCertSign,
        KeyUsagePurpose::CrlSign,
        KeyUsagePurpose::DigitalSignature,
    ];
    let key = KeyPair::generate().unwrap();
    let cert = p.self_signed(&key).unwrap();
    Ca {
        pem: cert.pem(),
        issuer: Issuer::new(p, key),
    }
}

/// Creates a leaf signed by `ca` for the given SANs (DNS names or IP addresses) and extended key usage.
fn new_leaf(ca: &Ca, sans: &[&str], eku: ExtendedKeyUsagePurpose) -> Leaf {
    let mut p =
        CertificateParams::new(sans.iter().map(|s| s.to_string()).collect::<Vec<_>>()).unwrap();
    p.distinguished_name.push(DnType::CommonName, "p2p-ai test");
    p.extended_key_usages = vec![eku];
    p.key_usages = vec![KeyUsagePurpose::DigitalSignature];
    let key = KeyPair::generate().unwrap();
    let cert = p.signed_by(&key, &ca.issuer).unwrap();
    Leaf {
        pem: cert.pem(),
        der: cert.der().to_vec(),
        key_pem: key.serialize_pem(),
    }
}

/// A fresh, empty folder for one test's PEM files.
fn temp_dir() -> PathBuf {
    static N: AtomicU32 = AtomicU32::new(0);
    let d = std::env::temp_dir().join(format!(
        "p2pnode-tls-{}-{}",
        std::process::id(),
        N.fetch_add(1, Ordering::SeqCst)
    ));
    let _ = std::fs::remove_dir_all(&d);
    std::fs::create_dir_all(&d).unwrap();
    d
}

fn write(dir: &Path, name: &str, text: &str) -> PathBuf {
    let p = dir.join(name);
    std::fs::write(&p, text).unwrap();
    p
}

/// Starts an HTTPS server on 127.0.0.1 that answers every request with `{"ok":true}`.
/// `client_ca` set: the server requires a client certificate issued by that CA (mutual TLS).
/// Returns the port. Failed handshakes just drop the connection, as a real gateway would.
fn start_server(leaf: &Leaf, client_ca: Option<&Ca>) -> u16 {
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let builder = rustls::ServerConfig::builder_with_provider(provider.clone())
        .with_protocol_versions(&[&rustls::version::TLS13, &rustls::version::TLS12])
        .unwrap();
    let builder = match client_ca {
        Some(ca) => {
            let mut roots = rustls::RootCertStore::empty();
            roots
                .add(CertificateDer::from_pem_slice(ca.pem.as_bytes()).unwrap())
                .unwrap();
            let v = rustls::server::WebPkiClientVerifier::builder_with_provider(
                Arc::new(roots),
                provider,
            )
            .build()
            .unwrap();
            builder.with_client_cert_verifier(v)
        }
        None => builder.with_no_client_auth(),
    };
    let key = PrivateKeyDer::from_pem_slice(leaf.key_pem.as_bytes()).unwrap();
    let cfg = Arc::new(
        builder
            .with_single_cert(vec![CertificateDer::from(leaf.der.clone())], key)
            .unwrap(),
    );
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let port = listener.local_addr().unwrap().port();
    std::thread::spawn(move || {
        for sock in listener.incoming() {
            let Ok(sock) = sock else { continue };
            let cfg = cfg.clone();
            std::thread::spawn(move || {
                let _ = sock.set_read_timeout(Some(Duration::from_secs(5)));
                let Ok(conn) = rustls::ServerConnection::new(cfg) else {
                    return;
                };
                let mut tls = rustls::StreamOwned::new(conn, sock);
                // Read the request headers (bounded), then answer.
                let mut buf = Vec::new();
                let mut b = [0u8; 512];
                while !buf.windows(4).any(|w| w == b"\r\n\r\n") {
                    match tls.read(&mut b) {
                        // A refused handshake: rustls has already written its alert. Close gracefully so the
                        // node reads that alert (the reason the test checks) and not a TCP reset.
                        Ok(0) | Err(_) => return drain_and_close(&mut tls.sock),
                        Ok(n) => buf.extend_from_slice(&b[..n]),
                    }
                    if buf.len() > 8192 {
                        return;
                    }
                }
                let body = r#"{"ok":true}"#;
                let _ = write!(
                    tls,
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}",
                    body.len(),
                    body
                );
                tls.conn.send_close_notify();
                let _ = tls.flush();
            });
        }
    });
    port
}

/// Ends a refused connection with a FIN, after reading what the client already sent (at most 64 KiB, within the
/// socket's 5 s read timeout). In TLS 1.3 the client sends its request right after its Finished message, before
/// the server has checked the client certificate. If the server closes with those bytes unread, Windows answers
/// with a reset, and the client gets WSAECONNABORTED (os error 10053) instead of the `certificate_required` alert,
/// so the test can no longer tell why it was refused. Linux usually delivered the alert first, which hid this.
fn drain_and_close(sock: &mut std::net::TcpStream) {
    let _ = sock.shutdown(std::net::Shutdown::Write);
    let mut b = [0u8; 512];
    let mut total = 0usize;
    while total < 65536 {
        match sock.read(&mut b) {
            Ok(0) | Err(_) => break,
            Ok(n) => total += n,
        }
    }
}

/// One GET through the node's gateway client. Ok(()) only when the TLS handshake and the request both succeed.
fn get(port: u16, t: &TlsSettings) -> Result<(), String> {
    let c = Client::new_gateway(
        &format!("https://127.0.0.1:{port}"),
        Duration::from_secs(5),
        t,
    )?;
    let v = c
        .json("GET", "/v1/ping", None, None)
        .map_err(|e| format!("{e:?}"))?;
    if v["ok"] == true {
        Ok(())
    } else {
        Err(format!("unexpected body {v}"))
    }
}

/// Asserts that the request fails, and for the expected TLS reason (so a refused case can't pass by accident, e.g.
/// on a closed port).
fn refused(port: u16, t: &TlsSettings, why: &str) {
    let e = get(port, t).unwrap_err();
    assert!(e.contains(why), "expected {why:?}, got {e}");
}

fn pin_of(der: &[u8]) -> String {
    hex::encode(Sha256::digest(der))
}

/// The common setup: a gateway CA, a gateway leaf for 127.0.0.1, its PEM files and a running server.
struct Gw {
    dir: PathBuf,
    ca: Ca,
    leaf: Leaf,
    ca_file: PathBuf,
}

fn gateway() -> Gw {
    let dir = temp_dir();
    let ca = new_ca("p2p-ai test gateway CA");
    let leaf = new_leaf(&ca, &["127.0.0.1"], ExtendedKeyUsagePurpose::ServerAuth);
    let ca_file = write(&dir, "ca.pem", &ca.pem);
    Gw {
        dir,
        ca,
        leaf,
        ca_file,
    }
}

#[test]
fn ca_file_trusts_the_private_gateway_ca() {
    let g = gateway();
    let port = start_server(&g.leaf, None);
    let t = TlsSettings {
        ca_file: g.ca_file.clone(),
        ..Default::default()
    };
    get(port, &t).unwrap();
}

#[test]
fn built_in_roots_refuse_a_private_ca() {
    // SECURITY: no tls settings = Mozilla roots; a self-made CA must not be trusted (CWE-295).
    let g = gateway();
    let port = start_server(&g.leaf, None);
    refused(port, &TlsSettings::default(), "UnknownIssuer");
}

#[test]
fn wrong_ca_is_refused() {
    let g = gateway();
    let port = start_server(&g.leaf, None);
    let other = new_ca("some other CA");
    let t = TlsSettings {
        ca_file: write(&g.dir, "other.pem", &other.pem),
        ..Default::default()
    };
    refused(port, &t, "UnknownIssuer");
}

#[test]
fn host_name_mismatch_is_refused() {
    // SECURITY: a certificate from the trusted CA for another host is still refused (CWE-297).
    let g = gateway();
    let wrong = new_leaf(
        &g.ca,
        &["gateway.example.org"],
        ExtendedKeyUsagePurpose::ServerAuth,
    );
    let port = start_server(&wrong, None);
    let t = TlsSettings {
        ca_file: g.ca_file.clone(),
        ..Default::default()
    };
    refused(port, &t, "not valid for name");
}

#[test]
fn pin_match_and_mismatch() {
    let g = gateway();
    let port = start_server(&g.leaf, None);
    let good = TlsSettings {
        ca_file: g.ca_file.clone(),
        pin_sha256: pin_of(&g.leaf.der),
        ..Default::default()
    };
    get(port, &good).unwrap();
    // Colon-separated upper-case form (as `openssl x509 -fingerprint -sha256` prints it) is accepted too.
    let colons = pin_of(&g.leaf.der)
        .to_uppercase()
        .as_bytes()
        .chunks(2)
        .map(|c| std::str::from_utf8(c).unwrap())
        .collect::<Vec<_>>()
        .join(":");
    let norm = TlsSettings {
        ca_file: g.ca_file.clone(),
        pin_sha256: normalize_pin(&colons).unwrap(),
        ..Default::default()
    };
    get(port, &norm).unwrap();
    let bad = TlsSettings {
        ca_file: g.ca_file.clone(),
        pin_sha256: "0".repeat(64),
        ..Default::default()
    };
    let e = get(port, &bad).unwrap_err();
    assert!(e.contains("pin"), "{e}");
}

#[test]
fn backup_pins() {
    // NODE-SPEC 10: pin_sha256 may list the current certificate and backups; any listed pin passes, a list without
    // the leaf fails. Same cases as the Go node's TestBackupPins.
    let g = gateway();
    let port = start_server(&g.leaf, None);
    let leaf = pin_of(&g.leaf.der);
    let (other, other2) = ("0".repeat(64), "1".repeat(64));
    let with = |pins: String| TlsSettings {
        ca_file: g.ca_file.clone(),
        pin_sha256: normalize_pin(&pins).unwrap(),
        ..Default::default()
    };
    get(port, &with(format!("{other}, {}", leaf.to_uppercase()))).unwrap();
    get(port, &with(format!("{leaf},{other}"))).unwrap();
    let e = get(port, &with(format!("{other},{other2}"))).unwrap_err();
    assert!(e.contains("pin"), "{e}");
    // A list built in code (not through node.json) is normalised and checked the same way.
    let raw = TlsSettings {
        ca_file: g.ca_file.clone(),
        pin_sha256: format!("{other},bad"),
        ..Default::default()
    };
    assert!(client_config(&raw).is_err());
}

#[test]
fn pin_list_forms() {
    let (a, b) = ("a".repeat(64), "b".repeat(64));
    assert_eq!(normalize_pin("").unwrap(), "");
    assert_eq!(
        normalize_pin(&format!(" {} , {b}", a.to_uppercase())).unwrap(),
        format!("{a},{b}")
    );
    assert_eq!(
        normalize_pin(&vec![a.clone(); 4].join(",")).unwrap().len(),
        4 * 64 + 3
    );
    for bad in [
        format!("{a},"),
        format!("{a},bad"),
        vec![a.clone(); 5].join(","),
        a[1..].to_string(),
    ] {
        assert!(normalize_pin(&bad).is_err(), "{bad}");
    }
}

#[test]
fn pin_never_replaces_chain_verification() {
    // SECURITY: the right pin on an untrusted chain (built-in roots, private CA) is still refused (CWE-295).
    let g = gateway();
    let port = start_server(&g.leaf, None);
    let t = TlsSettings {
        pin_sha256: pin_of(&g.leaf.der),
        ..Default::default()
    };
    refused(port, &t, "UnknownIssuer");
}

#[test]
fn mutual_tls_requires_a_client_certificate() {
    let g = gateway();
    let client_ca = new_ca("p2p-ai test client CA");
    let port = start_server(&g.leaf, Some(&client_ca));
    // No client certificate: the gateway refuses the handshake (IA-3).
    let none = TlsSettings {
        ca_file: g.ca_file.clone(),
        ..Default::default()
    };
    refused(port, &none, "CertificateRequired");
    // A certificate from a CA the gateway does not trust is refused too.
    let rogue_ca = new_ca("rogue client CA");
    let rogue = new_leaf(&rogue_ca, &["node-1"], ExtendedKeyUsagePurpose::ClientAuth);
    let rogue_t = TlsSettings {
        ca_file: g.ca_file.clone(),
        client_cert_file: write(&g.dir, "rogue.pem", &rogue.pem),
        client_key_file: write(&g.dir, "rogue.key", &rogue.key_pem),
        ..Default::default()
    };
    refused(port, &rogue_t, "UnknownCA");
    // Separate certificate and key files.
    let cl = new_leaf(&client_ca, &["node-1"], ExtendedKeyUsagePurpose::ClientAuth);
    let sep = TlsSettings {
        ca_file: g.ca_file.clone(),
        client_cert_file: write(&g.dir, "client.pem", &cl.pem),
        client_key_file: write(&g.dir, "client.key", &cl.key_pem),
        pin_sha256: pin_of(&g.leaf.der),
    };
    get(port, &sep).unwrap();
    // Certificate and key in one file (client_key_file empty), as the Go node allows.
    let both = TlsSettings {
        ca_file: g.ca_file.clone(),
        client_cert_file: write(&g.dir, "both.pem", &format!("{}{}", cl.pem, cl.key_pem)),
        ..Default::default()
    };
    get(port, &both).unwrap();
}

#[test]
fn bad_files_fail_at_start() {
    let g = gateway();
    let cl = new_leaf(&g.ca, &["node-1"], ExtendedKeyUsagePurpose::ClientAuth);
    let other = new_leaf(&g.ca, &["node-2"], ExtendedKeyUsagePurpose::ClientAuth);
    let missing = g.dir.join("missing.pem");
    let empty = write(&g.dir, "empty.pem", "no PEM here\n");
    let cert = write(&g.dir, "c.pem", &cl.pem);
    let wrong_key = write(&g.dir, "wrong.key", &other.key_pem);
    let cases = [
        TlsSettings {
            ca_file: missing.clone(),
            ..Default::default()
        },
        TlsSettings {
            ca_file: empty.clone(),
            ..Default::default()
        },
        TlsSettings {
            client_cert_file: missing,
            ..Default::default()
        },
        // Certificate file without a key and no key file.
        TlsSettings {
            client_cert_file: cert.clone(),
            ..Default::default()
        },
        // Key that does not belong to the certificate.
        TlsSettings {
            client_cert_file: cert,
            client_key_file: wrong_key,
            ..Default::default()
        },
        TlsSettings {
            client_key_file: empty,
            ..Default::default()
        },
    ];
    for (i, t) in cases.iter().enumerate() {
        assert!(client_config(t).is_err(), "case {i} should fail: {t:?}");
    }
    // The node refuses to start with an unreadable CA file.
    let mut c = config::parse(&cfg_text("https://127.0.0.1:1", json!({}))).unwrap();
    c.tls.ca_file = g.dir.join("missing.pem");
    assert!(Node::new(c).is_err());
}

fn cfg_text(url: &str, tls: serde_json::Value) -> String {
    json!({
        "node_name": "n",
        "gateway_url": url,
        "gateway_id": "g",
        "gateway_public_key_hex": "a".repeat(64),
        "tls": tls,
    })
    .to_string()
}

#[test]
fn config_tls_rules() {
    let ok = config::parse(&cfg_text(
        "https://gw.example.org",
        json!({"ca_file": "ca.pem", "client_cert_file": "c.pem", "client_key_file": "c.key",
               "pin_sha256": "AB:".repeat(31) + "AB"}),
    ))
    .unwrap();
    assert_eq!(ok.tls.ca_file, PathBuf::from("ca.pem"));
    assert_eq!(ok.tls.pin_sha256, "ab".repeat(32));
    // An empty block is the same as no block.
    assert!(!config::parse(&cfg_text("http://x", json!({})))
        .unwrap()
        .tls
        .any());
    let bads = [
        // SECURITY: TLS settings on a plain-HTTP gateway would silently do nothing, so they are refused.
        cfg_text("http://gw.example.org", json!({"ca_file": "ca.pem"})),
        cfg_text("https://gw", json!({"client_key_file": "c.key"})),
        cfg_text("https://gw", json!({"pin_sha256": "abcd"})),
        cfg_text("https://gw", json!({"pin_sha256": "z".repeat(64)})),
        cfg_text(
            "https://gw",
            json!({"pin_sha256": "a".repeat(64) + ",abcd"}),
        ),
        cfg_text("https://gw", json!({"ca_file": 5})),
        cfg_text("https://gw", json!("ca.pem")),
    ];
    for b in bads {
        assert!(config::parse(&b).is_err(), "{b}");
    }
}

#[test]
fn config_load_resolves_tls_paths_next_to_node_json() {
    let dir = temp_dir();
    // An absolute path is kept as it is. "/abs/c.pem" has no drive letter, so it is not absolute on Windows
    // (it resolves to the config folder's drive there), and the test uses a drive path instead.
    let abs = if cfg!(windows) {
        r"C:\abs\c.pem"
    } else {
        "/abs/c.pem"
    };
    let f = write(
        &dir,
        "node.json",
        &cfg_text(
            "https://gw.example.org",
            json!({"ca_file": "certs/ca.pem", "client_cert_file": abs}),
        ),
    );
    let c = config::load(Some(f.to_str().unwrap())).unwrap();
    assert_eq!(
        c.tls.ca_file,
        dir.canonicalize().unwrap().join("certs/ca.pem")
    );
    assert_eq!(c.tls.client_cert_file, PathBuf::from(abs));
}

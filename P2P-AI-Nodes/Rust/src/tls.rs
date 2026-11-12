//! Gateway TLS settings for the Rust node: CA file, client certificate (mTLS) and leaf pin (NODE-SPEC section 10,
//! `tls{ca_file, client_cert_file, client_key_file, pin_sha256}`), with the same meaning as the Go, Python,
//! TypeScript and C++ nodes.
//!
//! Inputs / trust boundaries: the operator's `node.json` (paths and pin) and the files it names; the gateway's
//! certificate chain during the TLS handshake (untrusted until verified).
//! Output: a `rustls::ClientConfig` that ureq uses for every gateway request.
//!
//! Security controls:
//! - Chain and host-name verification are always on: `ca_file` replaces the built-in Mozilla roots, it never
//!   turns verification off (CWE-295, CWE-297). There is no insecure option.
//! - `pin_sha256` (SHA-256 of the leaf certificate DER) is checked *in addition to* the chain, compared in
//!   constant time (CWE-295, CWE-208).
//! - Optional client certificate for mutual TLS (NIST SP 800-53 IA-3, CWE-287).
//! - TLS 1.2 minimum, TLS 1.3 preferred, rustls safe cipher suites only (NIST SP 800-52r2, SC-8, SC-13).
//! - Unreadable files, PEM without certificates or keys, and a bad pin all fail at start (fail closed).
//!
//! Dependencies: `rustls` 0.23 with the `ring` provider (the version and features ureq already uses, so no second
//! TLS stack), `webpki-roots` (Mozilla roots, already pulled in by ureq), `sha2` (already a dependency).
use rustls::client::danger::{HandshakeSignatureValid, ServerCertVerified, ServerCertVerifier};
use rustls::client::WebPkiServerVerifier;
use rustls::pki_types::pem::PemObject;
use rustls::pki_types::{CertificateDer, PrivateKeyDer, ServerName, UnixTime};
use rustls::{DigitallySignedStruct, SignatureScheme};
use sha2::{Digest, Sha256};
use std::path::{Path, PathBuf};
use std::sync::Arc;

/// The `tls` block of `node.json`. Empty paths / pin mean "not set".
#[derive(Clone, Debug, Default, PartialEq)]
pub struct TlsSettings {
    pub ca_file: PathBuf,
    pub client_cert_file: PathBuf,
    pub client_key_file: PathBuf,
    /// One or more pins (current plus backups), each 64 lowercase hex characters without colons, joined by
    /// commas (see `normalize_pin`); empty when not set.
    pub pin_sha256: String,
}

impl TlsSettings {
    /// True when any TLS setting is given.
    pub fn any(&self) -> bool {
        !self.ca_file.as_os_str().is_empty()
            || !self.client_cert_file.as_os_str().is_empty()
            || !self.client_key_file.as_os_str().is_empty()
            || !self.pin_sha256.is_empty()
    }

    /// Resolves relative file paths against `base` (the folder of `node.json`), like the identity key path.
    pub fn resolve_relative(&mut self, base: &Path) {
        for p in [
            &mut self.ca_file,
            &mut self.client_cert_file,
            &mut self.client_key_file,
        ] {
            if !p.as_os_str().is_empty() && !p.is_absolute() {
                *p = base.join(&*p);
            }
        }
    }
}

/// The current certificate's pin plus up to three backups (NODE-SPEC section 10).
pub const MAX_PINS: usize = 4;

/// Normalises `tls.pin_sha256`: one pin ("AB:CD:..." or "abcd...") or up to `MAX_PINS` separated by commas, to
/// 64 lowercase hex characters each, joined by commas. A second pin is a backup, so the next gateway certificate
/// can be pinned before the gateway switches to it. An empty value stays empty (no pin).
///
/// SECURITY: strict format and a bounded count; any bad entry (including an empty one) is an error, so a typo
/// never turns into "no pin" (fail closed, CWE-295, CWE-20).
pub fn normalize_pin(pin: &str) -> Result<String, String> {
    if pin.trim().is_empty() {
        return Ok(String::new());
    }
    let parts: Vec<&str> = pin.split(',').collect();
    if parts.len() > MAX_PINS {
        return Err(format!(
            "tls.pin_sha256 holds at most {MAX_PINS} pins (comma-separated)"
        ));
    }
    let mut out = Vec::with_capacity(parts.len());
    for part in parts {
        let p: String = part
            .trim()
            .chars()
            .filter(|c| *c != ':')
            .map(|c| c.to_ascii_lowercase())
            .collect();
        if p.len() != 64 || !p.bytes().all(|b| b.is_ascii_hexdigit()) {
            return Err(
                "tls.pin_sha256 must be a 32-byte SHA-256 hex digest, or several separated by commas"
                    .into(),
            );
        }
        out.push(p);
    }
    Ok(out.join(","))
}

/// Builds the rustls client configuration for the gateway connection.
///
/// `ca_file` empty: the Mozilla roots from `webpki-roots` (what ureq uses by default). `client_cert_file` set: its
/// certificates plus the key from `client_key_file`, or from the same file when the key file is empty (as the Go
/// node does). `pin_sha256` set: the leaf must also match one of the pins.
pub fn client_config(t: &TlsSettings) -> Result<Arc<rustls::ClientConfig>, String> {
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let mut roots = rustls::RootCertStore::empty();
    if t.ca_file.as_os_str().is_empty() {
        roots.extend(webpki_roots::TLS_SERVER_ROOTS.iter().cloned());
    } else {
        let certs = read_certs(&t.ca_file, "tls.ca_file")?;
        for c in certs {
            roots
                .add(c)
                .map_err(|_| "tls.ca_file holds an invalid certificate".to_string())?;
        }
    }
    // SECURITY: the WebPKI verifier checks the chain, validity dates and the host name on every handshake.
    let webpki = WebPkiServerVerifier::builder_with_provider(Arc::new(roots), provider.clone())
        .build()
        .map_err(|e| format!("tls: cannot build the certificate verifier: {e}"))?;
    let builder = rustls::ClientConfig::builder_with_provider(provider)
        .with_protocol_versions(&[&rustls::version::TLS13, &rustls::version::TLS12])
        .map_err(|e| format!("tls: {e}"))?;
    let builder = if t.pin_sha256.is_empty() {
        builder.with_webpki_verifier(webpki)
    } else {
        // Normalise again so a TlsSettings built in code gets the same checks as one from node.json.
        let pins = normalize_pin(&t.pin_sha256)?
            .split(',')
            .map(|p| hex::decode(p).map_err(|_| "tls.pin_sha256 is not hex".to_string()))
            .collect::<Result<Vec<_>, _>>()?;
        // SECURITY: "dangerous" is rustls' name for any custom verifier. This one runs the full WebPKI check first
        // and only then compares the pin, so it is strictly stricter than the default (CWE-295).
        builder
            .dangerous()
            .with_custom_certificate_verifier(Arc::new(PinnedVerifier {
                inner: webpki,
                pins,
            }))
    };
    let cfg = if t.client_cert_file.as_os_str().is_empty() {
        if !t.client_key_file.as_os_str().is_empty() {
            return Err("tls.client_key_file needs tls.client_cert_file".into());
        }
        builder.with_no_client_auth()
    } else {
        let certs = read_certs(&t.client_cert_file, "tls.client_cert_file")?;
        let key_path = if t.client_key_file.as_os_str().is_empty() {
            &t.client_cert_file
        } else {
            &t.client_key_file
        };
        let key = PrivateKeyDer::from_pem_file(key_path)
            .map_err(|_| "tls: cannot read a private key from tls.client_key_file".to_string())?;
        builder.with_client_auth_cert(certs, key).map_err(|e| {
            format!("tls: client certificate and key do not match or are unusable: {e}")
        })?
    };
    Ok(Arc::new(cfg))
}

/// Reads every certificate from a PEM file; errors when the file is unreadable or holds none.
fn read_certs(path: &Path, what: &str) -> Result<Vec<CertificateDer<'static>>, String> {
    let certs: Vec<CertificateDer<'static>> = CertificateDer::pem_file_iter(path)
        .map_err(|_| format!("cannot read TLS file {what}"))?
        .collect::<Result<_, _>>()
        .map_err(|_| format!("{what} is not valid PEM"))?;
    if certs.is_empty() {
        return Err(format!("{what} holds no certificate"));
    }
    Ok(certs)
}

/// Constant-time equality for two byte strings (the length is not secret).
fn ct_eq(a: &[u8], b: &[u8]) -> bool {
    if a.len() != b.len() {
        return false;
    }
    a.iter().zip(b).fold(0u8, |acc, (x, y)| acc | (x ^ y)) == 0
}

/// Server verifier = WebPKI chain + host-name check, then the leaf pin (any of the current and backup pins).
#[derive(Debug)]
struct PinnedVerifier {
    inner: Arc<WebPkiServerVerifier>,
    pins: Vec<Vec<u8>>,
}

impl ServerCertVerifier for PinnedVerifier {
    fn verify_server_cert(
        &self,
        end_entity: &CertificateDer<'_>,
        intermediates: &[CertificateDer<'_>],
        server_name: &ServerName<'_>,
        ocsp_response: &[u8],
        now: UnixTime,
    ) -> Result<ServerCertVerified, rustls::Error> {
        // SECURITY: chain, dates and host name first; the pin never replaces them.
        self.inner.verify_server_cert(
            end_entity,
            intermediates,
            server_name,
            ocsp_response,
            now,
        )?;
        let got = Sha256::digest(end_entity.as_ref());
        // SECURITY: constant time per pin (CWE-208); the number of pins is not secret.
        if self.pins.iter().any(|p| ct_eq(&got, p)) {
            Ok(ServerCertVerified::assertion())
        } else {
            Err(rustls::Error::General("certificate pin mismatch".into()))
        }
    }

    fn verify_tls12_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        self.inner.verify_tls12_signature(message, cert, dss)
    }

    fn verify_tls13_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        self.inner.verify_tls13_signature(message, cert, dss)
    }

    fn supported_verify_schemes(&self) -> Vec<SignatureScheme> {
        self.inner.supported_verify_schemes()
    }
}

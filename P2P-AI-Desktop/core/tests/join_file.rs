//! Tests for the join file import (`p2p-join/1`) and its path to setup arguments.
//!
//! Trust boundary exercised: a join file from another person (CWE-20); the token kept out of output and errors
//! (CWE-214, CWE-532) and written owner-only (CWE-522). The token here is a fixed dummy, not a real secret.

use p2p_desktop_core::join::parse_utc;
use p2p_desktop_core::{build_args, Catalog, JoinError, JoinFile, Request};
use serde_json::{json, Value};

const TOKEN: &str = "dummy-enroll-token-not-a-secret-0123456789";
const NOW: i64 = 1_794_758_400; // 2026-11-15T16:00:00Z

fn good() -> Value {
    json!({
        "format": "p2p-join/1",
        "gateway_id": "p2p-gateway",
        "gateway_url": "https://gw.example.org:8090",
        "gateway_pubkey_hex": "a".repeat(64),
        "tls_pins": ["b".repeat(64), "c".repeat(64)],
        "ca_pem": "-----BEGIN CERTIFICATE-----\nMIIBszCCAVmgAwIBAgIUZm9v\n-----END CERTIFICATE-----\n",
        "enroll_token": TOKEN,
        "created": "2026-11-15T12:00:00Z",
        "expires": "2026-11-16T12:00:00Z"
    })
}

fn parse(v: &Value) -> Result<JoinFile, JoinError> {
    JoinFile::parse(&v.to_string(), NOW)
}

fn with(f: impl Fn(&mut Value)) -> Result<JoinFile, JoinError> {
    let mut v = good();
    f(&mut v);
    parse(&v)
}

#[test]
fn utc_times() {
    assert_eq!(parse_utc("1970-01-01T00:00:00Z"), Some(0));
    assert_eq!(parse_utc("2026-11-15T16:00:00Z"), Some(NOW));
    assert_eq!(parse_utc("2024-02-29T00:00:00Z"), Some(1_709_164_800));
    for bad in [
        "2025-02-29T00:00:00Z",
        "2026-13-01T00:00:00Z",
        "2026-11-15 16:00:00Z",
        "2026-11-15T16:00:00+01:00",
        "2026-11-15T24:00:00Z",
        "",
    ] {
        assert_eq!(parse_utc(bad), None, "{bad}");
    }
}

#[test]
fn a_good_file_becomes_node_arguments_with_the_token_in_a_private_file() {
    let j = parse(&good()).unwrap();
    // SECURITY: debug output never shows the token (CWE-532).
    assert!(!format!("{j:?}").contains(TOKEN));
    let dir = std::env::temp_dir().join(format!("p2p-join-test-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).unwrap();
    let values = j.write_and_choices(&dir).unwrap();
    let token_path = dir.join("enroll_token");
    assert_eq!(std::fs::read_to_string(&token_path).unwrap(), TOKEN);
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        assert_eq!(
            std::fs::metadata(&token_path).unwrap().permissions().mode() & 0o777,
            0o600
        );
        assert_eq!(
            std::fs::metadata(dir.join("gateway-ca.pem"))
                .unwrap()
                .permissions()
                .mode()
                & 0o777,
            0o600
        );
    }
    assert!(!values
        .values()
        .any(|v| v.as_str().is_some_and(|s| s.contains(TOKEN))));

    let cat = Catalog::from_json(
        &std::fs::read_to_string(concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../../deploy/volunteer/options.json"
        ))
        .unwrap(),
    )
    .unwrap();
    let args = build_args(
        &cat,
        &Request {
            role: "node".into(),
            values,
            ..Default::default()
        },
    )
    .unwrap();
    assert!(!args.iter().any(|a| a.contains(TOKEN)));
    let pos = |f: &str| {
        args.iter()
            .position(|a| a == f)
            .unwrap_or_else(|| panic!("{f} missing in {args:?}"))
    };
    assert_eq!(
        args[pos("--gateway-url") + 1],
        "https://gw.example.org:8090"
    );
    assert_eq!(args[pos("--gateway-id") + 1], "p2p-gateway");
    assert_eq!(args[pos("--pubkey") + 1], "a".repeat(64));
    assert_eq!(
        args[pos("--pin") + 1],
        format!("{},{}", "b".repeat(64), "c".repeat(64))
    );
    assert_eq!(args[pos("--token-file") + 1], token_path.to_str().unwrap());
    assert!(args[pos("--ca-file") + 1].ends_with("gateway-ca.pem"));
    // A second import replaces the files instead of failing.
    parse(&good()).unwrap().write_and_choices(&dir).unwrap();
    std::fs::remove_dir_all(&dir).unwrap();
}

#[test]
fn bad_fields_are_refused_without_echoing_them() {
    let cases: Vec<(&str, Value, JoinError)> = vec![
        ("format", json!("p2p-join/2"), JoinError::Format),
        ("gateway_id", json!("gw; id"), JoinError::Field("gateway id")),
        ("gateway_id", json!("--force"), JoinError::Field("gateway id")),
        ("gateway_url", json!("http://gw.example.org:8090"), JoinError::Field("gateway URL")),
        ("gateway_url", json!("https://gw.example.org:99999"), JoinError::Field("gateway URL")),
        ("gateway_url", json!("https://user@gw.example.org"), JoinError::Field("gateway URL")),
        ("gateway_url", json!("https://gw.example.org/path?x=1"), JoinError::Field("gateway URL")),
        ("gateway_pubkey_hex", json!("A".repeat(64)), JoinError::Field("gateway public key")),
        ("tls_pins", json!([]), JoinError::Field("TLS pins")),
        ("tls_pins", json!(vec!["b".repeat(64); 5]), JoinError::Field("TLS pins")),
        ("ca_pem", json!("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"), JoinError::Field("CA certificate")),
        ("ca_pem", json!("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n-----END CERTIFICATE-----"), JoinError::Field("CA certificate")),
        ("enroll_token", json!("short"), JoinError::Field("enrollment token")),
        ("enroll_token", json!("has a space in the middle of it"), JoinError::Field("enrollment token")),
        ("expires", json!("2026-12-31T00:00:00Z"), JoinError::Field("expiry")),
        ("expires", json!("2026-11-15T11:00:00Z"), JoinError::Field("expiry")),
        ("created", json!("yesterday"), JoinError::Field("creation time")),
    ];
    for (k, v, want) in cases {
        let got = with(|j| j[k] = v.clone()).unwrap_err();
        assert_eq!(got, want, "{k} = {v}");
        if let Some(s) = v.as_str() {
            assert!(!got.to_string().contains(s), "error text echoes {k}");
        }
    }
    // Expired at import time.
    assert_eq!(
        JoinFile::parse(
            &good().to_string(),
            parse_utc("2026-11-16T12:00:00Z").unwrap()
        )
        .unwrap_err(),
        JoinError::Expired
    );
    // Extra fields (for example a private key someone added) are refused, as are huge files.
    assert_eq!(
        with(|j| j["gateway_private_key"] = json!("x")).unwrap_err(),
        JoinError::Parse
    );
    assert_eq!(
        JoinFile::parse(&" ".repeat(70_000), NOW).unwrap_err(),
        JoinError::TooLarge
    );
    // No CA is fine (a gateway with a public certificate).
    assert!(with(|j| {
        j.as_object_mut().unwrap().remove("ca_pem");
    })
    .is_ok());
}

#[test]
fn the_folder_must_be_absolute_and_exist() {
    let j = parse(&good()).unwrap();
    assert_eq!(
        j.write_and_choices(std::path::Path::new("relative"))
            .unwrap_err(),
        JoinError::Write("the setup folder")
    );
    assert_eq!(
        j.write_and_choices(std::path::Path::new("/nonexistent/p2p-join"))
            .unwrap_err(),
        JoinError::Write("the setup folder")
    );
}

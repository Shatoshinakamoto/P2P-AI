//! Tests for GATEWAY_<NAME>_FILE secrets (config.rs, CWE-526): the file supplies the value; both forms, a missing
//! file, a directory, an empty file and an oversize file stop start-up; errors never echo the content (CWE-209).
use std::collections::HashMap;
use std::fs;

use p2p_gateway::config::Config;

fn lookup(m: HashMap<String, String>) -> impl Fn(&str) -> Option<String> {
    move |k| m.get(k).cloned()
}

fn tmp(name: &str, body: &str) -> String {
    let d = std::env::temp_dir().join(format!("gwsecret-{}-{name}", std::process::id()));
    fs::write(&d, body).unwrap();
    d.to_string_lossy().to_string()
}

#[test]
fn file_supplies_value() {
    let p = tmp("ok", "admin-key-0123456789abc\n");
    let m = HashMap::from([("GATEWAY_ADMIN_KEY_FILE".to_string(), p)]);
    let c = Config::from_lookup(&lookup(m)).unwrap();
    assert_eq!(c.admin_key, "admin-key-0123456789abc");
}

#[test]
fn bad_inputs_are_refused_without_leaking() {
    let good = tmp("good", "admin-key-0123456789abc");
    let dir = std::env::temp_dir().to_string_lossy().to_string();
    let cases: Vec<(&str, HashMap<String, String>)> = vec![
        ("both", HashMap::from([("GATEWAY_ADMIN_KEY_FILE".into(), good.clone()), ("GATEWAY_ADMIN_KEY".into(), "x".into())])),
        ("missing", HashMap::from([("GATEWAY_ADMIN_KEY_FILE".into(), format!("{good}.nope"))])),
        ("dir", HashMap::from([("GATEWAY_ADMIN_KEY_FILE".into(), dir)])),
        ("empty", HashMap::from([("GATEWAY_ADMIN_KEY_FILE".into(), tmp("empty", "\n"))])),
        ("big", HashMap::from([("GATEWAY_ADMIN_KEY_FILE".into(), tmp("big", &"a".repeat(4097)))])),
    ];
    for (name, m) in cases {
        let e = Config::from_lookup(&lookup(m)).expect_err(name);
        assert!(!e.contains("admin-key-0123"), "{name}: leaks content");
    }
}

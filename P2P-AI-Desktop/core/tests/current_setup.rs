//! Tests for reading an existing setup's choices back from its `.env` (src/current.rs), against the real
//! deploy/volunteer/options.json.
//!
//! Trust boundary exercised: `.env` is untrusted text; only listed keys are read, each value must pass the options
//! list's allow-list for its option and role (CWE-20), and a damaged file gives no role rather than a guess.

use p2p_desktop_core::current::from_env;
use p2p_desktop_core::{build_args, Catalog, Request};
use serde_json::json;

fn catalog() -> Catalog {
    let p = concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../../deploy/volunteer/options.json"
    );
    Catalog::from_json(&std::fs::read_to_string(p).unwrap()).unwrap()
}

#[test]
fn roles_and_values_come_back() {
    let cat = catalog();
    let both = "# comment\nCOMPOSE_PROFILES=gateway,probe\nP2P_NODE_SCALE=1\nP2P_NODE_NAME=alice-pc\n\
                P2P_GATEWAY_ID=home-gw\nP2P_PUBLIC_HOST=\nP2P_NODE_MODELS=qwen2.5-coder:7b,embeddinggemma:latest\n\
                P2P_HARDWARE_PROFILE=gpu-large\nP2P_GATEWAY_NODE_URL=https://gateway:8090\n";
    let c = from_env(&cat, both).unwrap();
    assert_eq!(c.role, "both");
    assert_eq!(c.values["name"], json!("alice-pc"));
    assert_eq!(c.values["gateway-id"], json!("home-gw"));
    assert_eq!(c.values["hardware"], json!("gpu-large"));
    assert_eq!(
        c.values["models"],
        json!("qwen2.5-coder:7b,embeddinggemma:latest")
    );
    assert!(
        !c.values.contains_key("public-host"),
        "empty stays the default"
    );
    assert!(
        !c.values.contains_key("gateway-url"),
        "the role both does not offer it"
    );
    // What comes back is a valid request as it stands.
    let req = Request {
        role: c.role.clone(),
        values: c.values.clone(),
        ..Default::default()
    };
    assert!(build_args(&cat, &req).is_ok());

    let gw = from_env(&cat, "COMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_PUBLIC_HOST=gw.example.org\nP2P_NODE_NAME=x\n").unwrap();
    assert_eq!(gw.role, "gateway");
    assert_eq!(gw.values["public-host"], json!("gw.example.org"));
    assert!(!gw.values.contains_key("name"), "a gateway runs no node");

    let pin = "a".repeat(64);
    let node = from_env(&cat, &format!("COMPOSE_PROFILES=probe\nP2P_GATEWAY_NODE_URL=https://gw.example.org:8090\nP2P_NODE_TLS_PIN_SHA256={pin}\n")).unwrap();
    assert_eq!(node.role, "node");
    assert_eq!(
        node.values["gateway-url"],
        json!("https://gw.example.org:8090")
    );
    assert_eq!(node.values["pin"], json!(pin));
}

#[test]
fn edited_or_foreign_files_fail_closed() {
    let cat = catalog();
    assert!(from_env(&cat, "").is_none(), "not a setup's .env");
    assert!(from_env(&cat, "SOMETHING=else\n").is_none());
    let bad = "COMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_NODE_NAME=--force\nP2P_HARDWARE_PROFILE=quantum\n\
               P2P_GATEWAY_ID=a b;rm -rf /\nP2P_NODE_MODELS=$(id)\n";
    let c = from_env(&cat, bad).unwrap();
    assert!(
        c.values.is_empty(),
        "every refused value keeps the default: {:?}",
        c.values
    );
    // The last line for a key wins, as in Compose.
    let twice = from_env(
        &cat,
        "COMPOSE_PROFILES=gateway\nP2P_NODE_NAME=old\nP2P_NODE_NAME=new\n",
    )
    .unwrap();
    assert_eq!(twice.values["name"], json!("new"));
}

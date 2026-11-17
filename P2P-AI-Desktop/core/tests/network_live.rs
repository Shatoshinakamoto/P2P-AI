//! Live check of the Network page's node link (src/network.rs) on a `.env` that setup.sh wrote on a real machine,
//! ignored by default.
//!
//! Purpose: unit tests use hand-written lines; this proves `link_from_env` reads what setup.sh really writes and
//! drops nothing from it. Copy the `.env` of a real setup (it holds no secrets) and run:
//!
//! ```text
//! P2P_LIVE_ENV=/path/to/.env P2P_LIVE_ROLE=both cargo test --test network_live -- --ignored --nocapture
//! ```
//!
//! `P2P_LIVE_ROLE` is the role setup was run with (node, both or gateway).
//! Security: reads only that file; prints the shape-checked link, never a secret (`.env` holds none).

use p2p_desktop_core::network::link_from_env;

#[test]
#[ignore = "needs a .env written by setup.sh: P2P_LIVE_ENV"]
fn real_env_gives_a_complete_link() {
    let Ok(path) = std::env::var("P2P_LIVE_ENV") else {
        eprintln!("P2P_LIVE_ENV is not set; nothing checked");
        return;
    };
    let env = std::fs::read_to_string(path).expect(".env");
    let role = std::env::var("P2P_LIVE_ROLE").unwrap_or_else(|_| "both".into());
    let l = link_from_env(&env);
    println!("{l:?}");
    assert_eq!(l.has_node, role != "gateway", "has_node follows the role");
    if l.has_node {
        // Everything setup writes must pass the allow-lists: no value dropped.
        assert!(l.notes.is_empty(), "values dropped: {:?}", l.notes);
        assert!(!l.gateway_id.is_empty() && !l.address.is_empty() && !l.tls.is_empty());
        assert!(matches!(l.path.as_str(), "local" | "remote"));
    }
}

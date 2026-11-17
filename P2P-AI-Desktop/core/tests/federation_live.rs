//! Live test of the federation write controls (src/federation.rs) against a real hub and member gateway, ignored by
//! default.
//!
//! Purpose: proves what unit tests cannot: the routes and bodies match the Go gateway, a join token file the app
//! writes is accepted by a real member gateway, and the gateway's refusals come back as the plain messages. Two
//! phases, because the member gateway can only start once the token file exists:
//!
//! ```text
//! P2P_LIVE_HUB_DIR=/path/hub-setup P2P_LIVE_TOKEN_PATH=/path/new-token-file \
//!   cargo test --test federation_live -- --ignored --test-threads=1 setup
//! # start the member gateway with GATEWAY_FEDERATION_TOKEN_FILE pointing at that file, then:
//! P2P_LIVE_HUB_DIR=... P2P_LIVE_MEMBER_DIR=/path/member-setup \
//!   cargo test --test federation_live -- --ignored --test-threads=1 manage
//! ```
//!
//! Each setup folder holds `.env` (GATEWAY_API_PORT), `secrets/admin_key` and `tls/ca/ca.pem`, like a real setup.
//! Security: run only against throwaway gateways; nothing here prints an admin key or the join token (CWE-532).

use p2p_desktop_core::admin::{Admin, AdminError};
use p2p_desktop_core::federation as fed;
use p2p_desktop_core::insight;
use std::path::PathBuf;
use std::time::{Duration, Instant};

fn admin(var: &str) -> Admin {
    let dir = PathBuf::from(std::env::var(var).unwrap_or_else(|_| panic!("{var} is not set")));
    Admin::from_setup(&dir).expect("setup folder")
}

#[test]
#[ignore = "needs a live hub gateway (P2P_LIVE_HUB_DIR, P2P_LIVE_TOKEN_PATH)"]
fn setup() {
    let hub = admin("P2P_LIVE_HUB_DIR");
    let path = PathBuf::from(std::env::var("P2P_LIVE_TOKEN_PATH").expect("P2P_LIVE_TOKEN_PATH"));
    let l = fed::hub_lists(&hub).expect("lists");
    println!(
        "start: {} token(s), {} cluster(s)",
        l.tokens.len(),
        l.clusters.len()
    );
    assert!(l.tokens.is_empty() && l.clusters.is_empty());

    fed::create_cluster(&hub, "eu", "Europe").expect("cluster");
    let e = fed::create_cluster(&hub, "eu", "again").unwrap_err();
    println!("same cluster again: {e}");
    assert!(e.to_string().contains("exists"));

    let row = fed::create_token(&hub, "member-a", &path).expect("token");
    println!("token row: {row:?}");
    let text = std::fs::read_to_string(&path).expect("token file");
    assert!(text.trim().starts_with("p2pfed_") && text.trim().len() == 71);
    assert!(
        !format!("{row:?}").contains("p2pfed_"),
        "the token is not in the row"
    );
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let mode = std::fs::metadata(&path).unwrap().permissions().mode() & 0o777;
        println!("token file mode {mode:o}");
        assert_eq!(mode, 0o600);
    }
    // An existing file is refused before any token is made.
    let e = fed::create_token(&hub, "dup", &path).unwrap_err();
    println!("existing path: {e}");
    let spare =
        fed::create_token(&hub, "spare", &path.with_extension("spare")).expect("spare token");
    let l = fed::hub_lists(&hub).expect("lists");
    assert_eq!(l.tokens.len(), 2, "the refused path made no token");
    assert!(l
        .tokens
        .iter()
        .all(|t| t.member_id.is_empty() && !t.revoked));
    fed::revoke_token(&hub, &spare.token_id).expect("revoke unused token");
    let l = fed::hub_lists(&hub).expect("lists");
    assert!(l
        .tokens
        .iter()
        .any(|t| t.token_id == spare.token_id && t.revoked));
    println!("setup phase done");
}

#[test]
#[ignore = "needs a live hub and member gateway (P2P_LIVE_HUB_DIR, P2P_LIVE_MEMBER_DIR)"]
fn manage() {
    let hub = admin("P2P_LIVE_HUB_DIR");
    let member = admin("P2P_LIVE_MEMBER_DIR");
    // The member appears after its first hello and auth with the token file the app wrote.
    let t = Instant::now();
    let mid = loop {
        let f = insight::federation(&hub).expect("federation view");
        if let Some(m) = f
            .hub
            .and_then(|h| h.members.into_iter().find(|m| m.status == "pending"))
        {
            break m.member_id;
        }
        assert!(
            t.elapsed() < Duration::from_secs(60),
            "the member never asked to join"
        );
        std::thread::sleep(Duration::from_millis(500));
    };
    println!(
        "pending member {mid} after {:.1} s",
        t.elapsed().as_secs_f64()
    );

    // Refused before sending (CWE-20).
    assert!(matches!(
        fed::approve_member(&hub, &mid, "private"),
        Err(AdminError::Invalid(_))
    ));
    assert!(matches!(
        fed::move_member(&hub, &mid, "../x"),
        Err(AdminError::Invalid(_))
    ));

    fed::approve_member(&hub, &mid, "trusted").expect("approve");
    fed::move_member(&hub, &mid, "eu").expect("move");
    let e = fed::move_member(&hub, &mid, "nope").unwrap_err();
    println!("move to a missing cluster: {e}");
    let l = fed::hub_lists(&hub).expect("lists");
    let eu = l.clusters.iter().find(|c| c.name == "eu").expect("eu");
    assert_eq!(eu.members, vec![mid.clone()]);
    assert!(
        l.tokens
            .iter()
            .any(|t| t.label == "member-a" && t.member_id == mid),
        "token used by the member"
    );
    let e = fed::delete_cluster(&hub, "eu").unwrap_err();
    println!("delete a cluster with members: {e}");
    assert!(e.to_string().contains("still has members"));
    let f = insight::federation(&hub).expect("view");
    let m = f
        .hub
        .unwrap()
        .members
        .into_iter()
        .find(|m| m.member_id == mid)
        .unwrap();
    println!(
        "member after approve and move: status={} trust={} cluster={}",
        m.status, m.trust, m.cluster
    );
    assert_eq!(
        (m.status.as_str(), m.trust.as_str(), m.cluster.as_str()),
        ("approved", "trusted", "eu")
    );

    // The member side: its view, then leaving.
    let mv = insight::federation(&member).expect("member view");
    println!(
        "member link state before leave: {}",
        mv.member.as_ref().map_or("-", |m| m.state.as_str())
    );
    fed::leave(&member).expect("leave");
    let mv = insight::federation(&member).expect("member view");
    let st = mv.member.map(|m| m.state).unwrap_or_default();
    println!("member link state after leave: {st}");
    assert_eq!(st, "left");
    fed::leave(&member).expect("leaving twice is fine");

    // Back on the hub: revoke the member, then the now-empty cluster can go.
    fed::revoke_member(&hub, &mid).expect("revoke");
    let e = fed::approve_member(&hub, &mid, "public").unwrap_err();
    println!("approve a revoked member: {e}");
    assert!(e.to_string().contains("revoked"));
    fed::delete_cluster(&hub, "eu").expect("delete empty cluster");
    let l = fed::hub_lists(&hub).expect("lists");
    assert!(l.clusters.is_empty());
    assert!(
        l.tokens.iter().all(|t| t.revoked),
        "revoking the member revoked its token"
    );
    // A gateway that is not a hub says so plainly.
    let e = fed::hub_lists(&member).unwrap_err();
    println!("lists on a non-hub: {e}");
    println!("manage phase done");
}

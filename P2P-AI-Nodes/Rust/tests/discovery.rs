//! Discovery suggest mode: shared protocol vector, strict parsing, filters, ranking, hysteresis, SSRF rules.
use base64::{engine::general_purpose::STANDARD as B64, Engine};
use ed25519_dalek::{Signer, SigningKey};
use p2pnode::discovery::*;
use serde_json::{json, Value};
use sha2::{Digest, Sha256};

fn vectors() -> Value {
    let p = concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../../decentralized/protocol/vectors/vectors.json"
    );
    serde_json::from_str(&std::fs::read_to_string(p).unwrap()).unwrap()
}

#[test]
fn shared_vector_verifies_and_canonical_form_reproduces_it() {
    let v = vectors();
    let (text, now) = (v["advert"].as_str().unwrap(), v["now"].as_i64().unwrap());
    let a = verify_advert(text, now, false).expect("vector must verify");
    assert_eq!(a.gateway_id, v["probe"]["gateway_id"].as_str().unwrap());
    assert_eq!(canon_json(&parse_strict(text).unwrap(), 0).unwrap(), text);
    let p = &v["probe"];
    assert!(verify_probe_reply(
        &p.to_string(),
        p["nonce"].as_str().unwrap(),
        &a,
        p["ts"].as_i64().unwrap()
    ));
    assert!(!verify_probe_reply(
        &json!({"gateway_id": p["gateway_id"], "nonce": "ff", "ts": p["ts"], "sig": p["sig"]})
            .to_string(),
        "ff",
        &a,
        p["ts"].as_i64().unwrap()
    ));
}

#[test]
fn refusals() {
    let v = vectors();
    let (text, now) = (v["advert"].as_str().unwrap(), v["now"].as_i64().unwrap());
    let mutate = |f: &dyn Fn(&mut Value)| {
        let mut m: Value = serde_json::from_str(text).unwrap();
        f(&mut m);
        m.to_string()
    };
    let cases: Vec<(&str, String, &str)> = vec![
        (
            "tamper",
            mutate(&|m| m["offers_public"] = json!(true)),
            "bad_signature",
        ),
        (
            "wrong id",
            mutate(&|m| m["gateway_id"] = json!("0".repeat(40))),
            "bad_id",
        ),
        (
            "unknown field",
            mutate(&|m| m["extra"] = json!(1)),
            "bad_shape",
        ),
        (
            "bad node key",
            mutate(&|m| m["node_public_key"] = json!("zz")),
            "bad_shape",
        ),
        (
            "bad enrollment",
            mutate(&|m| m["enrollment"] = json!("anyone")),
            "bad_enrollment",
        ),
        (
            "http endpoint",
            mutate(&|m| m["endpoints"]["api"] = json!("http://gw.example.org/")),
            "bad_endpoint",
        ),
        (
            "private probe",
            mutate(&|m| m["endpoints"]["probe"] = json!("https://127.0.0.1/")),
            "bad_endpoint",
        ),
        (
            "hub url alone",
            mutate(&|m| m["hub_url"] = json!("https://gw.example.org:8443/")),
            "bad_shape",
        ),
        (
            "hub key alone",
            mutate(&|m| m["hub_public_key"] = json!("22".repeat(32))),
            "bad_shape",
        ),
        (
            "no signature",
            mutate(&|m| {
                m.as_object_mut().unwrap().remove("sig");
            }),
            "bad_signature",
        ),
        ("duplicate key", "{\"v\":1,\"v\":1}".to_string(), "bad_json"),
        ("float", "{\"seq\":1.5}".to_string(), "bad_json"),
        ("not json", "not json".to_string(), "bad_json"),
    ];
    for (name, t, want) in cases {
        assert_eq!(verify_advert(&t, now, false).err(), Some(want), "{name}");
    }
    assert_eq!(
        verify_advert(text, 1800003600, false).err(),
        Some("expired")
    );
    assert_eq!(
        verify_advert(text, 1800000000 - 500, false).err(),
        Some("bad_time")
    );
}

#[test]
fn url_rules() {
    for (u, ok) in [
        ("https://gw.example.org", true),
        ("http://gw.example.org", false),
        ("https://localhost", false),
        ("https://127.0.0.1", false),
        ("https://10.0.0.5", false),
        ("https://169.254.169.254", false),
        ("https://[2001:db8::1]", false),
        ("https://2130706433", false),
        ("https://u:p@gw.example.org", false),
        ("https://gw.example.org#x", false),
        ("https://x.internal", false),
        ("https://8.8.8.8", true),
    ] {
        assert_eq!(valid_ad_url(u, false).is_some(), ok, "{u}");
    }
}

#[test]
fn config_rules() {
    let ok = DiscoveryConfig {
        mode: "suggest".into(),
        directories: vec!["https://dir.example.org".into()],
        ..Default::default()
    };
    assert!(validate_config(&ok).is_ok());
    for bad in [
        DiscoveryConfig {
            mode: "bogus".into(),
            ..ok.clone()
        },
        DiscoveryConfig {
            directories: vec![],
            ..ok.clone()
        },
        DiscoveryConfig {
            directories: vec!["http://x.org".into()],
            ..ok.clone()
        },
        DiscoveryConfig {
            probes: 0,
            ..ok.clone()
        },
        DiscoveryConfig {
            denylist: vec!["".into()],
            ..ok.clone()
        },
    ] {
        assert!(validate_config(&bad).is_err());
    }
    assert!(validate_config(&DiscoveryConfig {
        mode: "off".into(),
        directories: vec!["junk".into()],
        ..Default::default()
    })
    .is_ok());
}

fn entry(id: &str, ms: f64) -> DiscoveryEntry {
    DiscoveryEntry {
        gateway_id: id.into(),
        api: String::new(),
        attach: String::new(),
        enrollment: String::new(),
        region: String::new(),
        terms_url: String::new(),
        models: vec![],
        median_ms: ms,
        public_key: String::new(),
        node_gateway_id: String::new(),
        node_public_key: String::new(),
    }
}

#[test]
fn hysteresis() {
    let r = vec![entry("a", 30.0), entry("b", 100.0), entry("c", 45.0)];
    assert_eq!(select_gateway("", &r).unwrap().gateway_id, "a");
    assert_eq!(select_gateway("b", &r).unwrap().gateway_id, "a");
    assert_eq!(select_gateway("c", &r).unwrap().gateway_id, "c");
    assert_eq!(select_gateway("gone", &r).unwrap().gateway_id, "a");
    assert!(select_gateway("a", &[]).is_none());
}

fn signed(key: &SigningKey, seq: i64, enrollment: &str) -> (String, String) {
    let pk = key.verifying_key().to_bytes();
    let gid = hex::encode(Sha256::digest(pk))[..40].to_string();
    let host = &gid[..6];
    let mut m = json!({"v": 1, "gateway_id": gid, "public_key": B64.encode(pk),
        "endpoints": {"api": format!("https://{host}.example.org/"), "attach": format!("https://{host}.example.org:8090/"), "probe": format!("https://{host}.example.org/v1/probe")},
        "seq": seq, "issued_at": 1800000000 - 100, "expires_at": 1800000000 + 3000, "node_gateway_id": "gw-1", "node_public_key": "11".repeat(32),
        "enrollment": enrollment, "offers_public": false, "hub_url": "", "hub_public_key": "",
        "summary": {"models": ["m"], "nodes": {"private": 0, "trusted": 1, "public": 0}, "region": "eu"}, "terms_url": "", "contact": ""});
    let body = canon_json(&m, 0).unwrap();
    m["sig"] = json!(B64.encode(key.sign(format!("P2PAD-V1\n{body}").as_bytes()).to_bytes()));
    (gid, canon_json(&m, 0).unwrap())
}

#[test]
fn discover_ranks_filters_and_probes() {
    const NOW: i64 = 1800000000;
    let (fast, slow, closed) = (
        SigningKey::from_bytes(&[1; 32]),
        SigningKey::from_bytes(&[2; 32]),
        SigningKey::from_bytes(&[3; 32]),
    );
    let (gf, tf) = signed(&fast, 5, "open");
    let (gs, ts) = signed(&slow, 5, "open");
    let (gc, tc) = signed(&closed, 5, "closed");
    let (_, old) = signed(&fast, 4, "open");
    let keys = vec![(gf.clone(), fast), (gs.clone(), slow)];
    let adverts = json!({"adverts": [tf, old, ts, tc, "garbage"]}).to_string();
    let slow_id = gs.clone();
    let fetch = move |url: &str, _max: u64| -> Result<String, String> {
        if url.ends_with("/v1/adverts") {
            return Ok(adverts.clone());
        }
        let (gid, key) = keys
            .iter()
            .find(|(g, _)| url.starts_with(&format!("https://{}.example.org", &g[..6])))
            .ok_or("unknown")?;
        let nonce = url.split("nonce=").nth(1).unwrap();
        if *gid == slow_id {
            std::thread::sleep(std::time::Duration::from_millis(40));
        }
        let sig = B64.encode(
            key.sign(format!("P2PPROBE-V1\n{nonce}\n{NOW}\n{gid}").as_bytes())
                .to_bytes(),
        );
        Ok(json!({"gateway_id": gid, "nonce": nonce, "ts": NOW, "sig": sig}).to_string())
    };
    let cfg = DiscoveryConfig {
        mode: "suggest".into(),
        directories: vec!["https://dir.example.org".into()],
        probes: 3,
        ..Default::default()
    };
    let (list, rejected) = discover(&cfg, NOW, &fetch);
    assert_eq!(
        list.iter()
            .map(|e| e.gateway_id.clone())
            .collect::<Vec<_>>(),
        vec![gf.clone(), gs.clone()]
    );
    assert_eq!(rejected[&gc], "enrollment closed (no token)");
    assert!(!format!("{rejected:?}").contains("garbage"));
    let (list, rejected) = discover(
        &DiscoveryConfig {
            denylist: vec![gf.clone()],
            ..cfg.clone()
        },
        NOW,
        &fetch,
    );
    assert_eq!(list.len(), 1);
    assert_eq!(rejected[&gf], "denylisted");
    let (list, _) = discover(
        &DiscoveryConfig {
            allow_regions: vec!["us".into()],
            ..cfg.clone()
        },
        NOW,
        &fetch,
    );
    assert!(list.is_empty());
    assert_eq!(
        discover(
            &DiscoveryConfig {
                mode: "off".into(),
                ..cfg
            },
            NOW,
            &fetch
        )
        .1["discovery"],
        "off"
    );
}

#[test]
fn node_config_rejects_bad_discovery() {
    let dir = std::env::temp_dir().join(format!("p2pdisc-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let f = dir.join("c.json");
    std::fs::write(&f, json!({"gateway_url": "https://g.example.org", "gateway_id": "g", "gateway_public_key_hex": "00".repeat(32), "discovery": "auto"}).to_string()).unwrap();
    assert!(p2pnode::config::load(Some(f.to_str().unwrap())).is_err());
}

#[test]
fn auto_config_rules() {
    let dir = std::env::temp_dir().join(format!("p2pauto-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let f = dir.join("c.json");
    let ok = json!({"node_name": "n", "discovery": "auto", "discovery_directories": ["https://dir.example.org"]});
    std::fs::write(&f, ok.to_string()).unwrap();
    assert!(p2pnode::config::load(Some(f.to_str().unwrap())).is_ok());
    for extra in [
        json!({"gateway_url": "https://g.example.org"}),
        json!({"gateway_id": "g"}),
        json!({"enroll_token_file": "t"}),
        json!({"node_name": ""}),
    ] {
        let mut v = ok.clone();
        for (k, x) in extra.as_object().unwrap() {
            v[k] = x.clone();
        }
        std::fs::write(&f, v.to_string()).unwrap();
        assert!(
            p2pnode::config::load(Some(f.to_str().unwrap())).is_err(),
            "{extra}"
        );
    }
}

#[test]
fn resolve_auto_rejects_non_auto_mode() {
    let cfg = DiscoveryConfig {
        mode: "suggest".into(),
        directories: vec!["https://dir.example.org".into()],
        ..Default::default()
    };
    let fetch = |_: &str, _: u64| -> Result<String, String> { Err("x".into()) };
    assert!(resolve_auto(&cfg, 0, &fetch).is_err());
    let auto = DiscoveryConfig {
        mode: "auto".into(),
        ..cfg
    };
    assert!(resolve_auto(&auto, 0, &fetch).is_err());
}

#[test]
fn reselect_auto_switches_only_when_worth_it() {
    const NOW: i64 = 1800000000;
    let (fast, slow) = (
        SigningKey::from_bytes(&[1; 32]),
        SigningKey::from_bytes(&[2; 32]),
    );
    let (gf, tf) = signed(&fast, 5, "open");
    let (gs, ts) = signed(&slow, 5, "open");
    let keys = vec![(gf.clone(), fast), (gs.clone(), slow)];
    let adverts = json!({"adverts": [tf, ts]}).to_string();
    let slow_id = gs.clone();
    let fetch = move |url: &str, _max: u64| -> Result<String, String> {
        if url.ends_with("/v1/adverts") {
            return Ok(adverts.clone());
        }
        let (gid, key) = keys
            .iter()
            .find(|(g, _)| url.starts_with(&format!("https://{}.example.org", &g[..6])))
            .ok_or("unknown")?;
        let nonce = url.split("nonce=").nth(1).unwrap();
        if *gid == slow_id {
            std::thread::sleep(std::time::Duration::from_millis(80));
        }
        let sig = B64.encode(
            key.sign(format!("P2PPROBE-V1\n{nonce}\n{NOW}\n{gid}").as_bytes())
                .to_bytes(),
        );
        Ok(json!({"gateway_id": gid, "nonce": nonce, "ts": NOW, "sig": sig}).to_string())
    };
    let cfg = DiscoveryConfig {
        mode: "auto".into(),
        directories: vec!["https://dir.example.org".into()],
        probes: 2,
        ..Default::default()
    };
    let mut h = GatewayHistory::default();
    let (p, changed) = reselect_auto_with(&cfg, &gs, NOW, &fetch, &mut h).unwrap();
    assert!(
        !changed && p.gateway_id == gs,
        "one good round is not enough to move"
    );
    let (p, changed) = reselect_auto_with(&cfg, &gs, NOW, &fetch, &mut h).unwrap();
    assert!(
        changed && p.gateway_id == gf,
        "a clearly faster gateway that answered twice wins"
    );
    let (p, changed) = reselect_auto_with(&cfg, &gf, NOW, &fetch, &mut h).unwrap();
    assert!(!changed && p.gateway_id == gf, "the best gateway stays");
    let (p, changed) = reselect_auto_with(&cfg, "gone", NOW, &fetch, &mut h).unwrap();
    assert!(
        changed && p.gateway_id == gf,
        "the current gateway left the list"
    );
    let down = |_: &str, _: u64| -> Result<String, String> { Err("down".into()) };
    assert!(
        reselect_auto(&cfg, &gf, NOW, &down).is_err(),
        "a failed discovery never switches"
    );
}

#[test]
fn switch_candidates_use_history() {
    let e = |id: &str, ms: f64| DiscoveryEntry {
        gateway_id: id.into(),
        median_ms: ms,
        enrollment: "open".into(),
        ..Default::default()
    };
    let up = vec![e("flaky", 5.0), e("steady", 100.0)];
    let mut fail = std::collections::BTreeMap::new();
    fail.insert("flaky".to_string(), "probe failed".to_string());
    let none = std::collections::BTreeMap::new();
    let mut h = GatewayHistory::default();
    for (open, rej) in [
        (&up[..], &none),
        (&up[1..], &fail),
        (&up[..], &none),
        (&up[..], &none),
        (&up[..], &none),
    ] {
        h.record(open, rej);
        let c = switch_candidates("steady", open, &h);
        assert_eq!(
            select_gateway("steady", &c).unwrap().gateway_id,
            "steady",
            "recent failure: stay"
        );
    }
    assert_eq!(h.get("flaky"), "0111");
    h.record(&up, &none);
    let c = switch_candidates("steady", &up, &h);
    assert_eq!(select_gateway("steady", &c).unwrap().gateway_id, "flaky");
    let mut h2 = GatewayHistory::default();
    h2.record(&up[1..], &none);
    let with_new = vec![e("new", 5.0), e("steady", 100.0)];
    h2.record(&with_new, &none);
    assert_eq!(
        select_gateway("gone", &switch_candidates("gone", &with_new, &h2))
            .unwrap()
            .gateway_id,
        "steady"
    );
    assert_eq!(
        select_gateway(
            "",
            &switch_candidates("", &with_new, &GatewayHistory::default())
        )
        .unwrap()
        .gateway_id,
        "new"
    );
    let mut h3 = GatewayHistory::default();
    for i in 0..HISTORY_MAX_GATEWAYS + 10 {
        h3.record(&[e(&format!("g{i}"), 1.0)], &none);
    }
    assert_eq!(h3.len(), HISTORY_MAX_GATEWAYS);
    assert_eq!(h3.get("g0"), "");
}

/// ADR-026 (2026-11-16): the relayed advert verifies; every refusal case fails with the reference error code.
#[test]
fn reach_vectors_verify_and_refuse_like_the_reference() {
    let v = vectors();
    let now = v["now"].as_i64().unwrap();
    let a = verify_advert(v["advert_reach"].as_str().unwrap(), now, false)
        .expect("reach vector must verify");
    assert_eq!(a.relays, vec!["https://relay.example.org/".to_string()]);
    assert_eq!(a.rendezvous, vec!["https://hub.example.org/".to_string()]);
    assert!(a.attach.ends_with(".reach.p2p-ai.invalid:8090/"));
    let cases = v["advert_reach_refused"].as_array().unwrap();
    assert_eq!(cases.len(), 11);
    for c in cases {
        let got = verify_advert(c["text"].as_str().unwrap(), now, false).err();
        assert_eq!(got, Some(c["error"].as_str().unwrap()), "{}", c["name"]);
    }
    let plain = verify_advert(v["advert"].as_str().unwrap(), now, false).unwrap();
    assert!(plain.relays.is_empty() && plain.rendezvous.is_empty());
}

/// ADR-028 client side (2026-11-17): the listed-for-users advert verifies; every refused client_access fails with the
/// reference error code; a plain advert is not listed for users.
#[test]
fn client_access_vectors_verify_and_refuse_like_the_reference() {
    let v = vectors();
    let now = v["now"].as_i64().unwrap();
    let a = verify_advert(v["advert_client"].as_str().unwrap(), now, false)
        .expect("client vector must verify");
    assert!(a.client_access);
    let cases = v["advert_client_refused"].as_array().unwrap();
    assert_eq!(cases.len(), 14);
    for c in cases {
        let got = verify_advert(c["text"].as_str().unwrap(), now, false).err();
        assert_eq!(got, Some(c["error"].as_str().unwrap()), "{}", c["name"]);
    }
    let plain = verify_advert(v["advert"].as_str().unwrap(), now, false).unwrap();
    assert!(!plain.client_access);
}

/// ADR-037 P3c (2026-12-01): the own-sandbox vector verifies with offers_sandbox; each refused offers case fails like
/// the reference.
#[test]
fn offers_vectors_verify_and_refuse_like_the_reference() {
    let v = vectors();
    let now = v["now"].as_i64().unwrap();
    let a = verify_advert(v["advert_offers"].as_str().unwrap(), now, false)
        .expect("offers vector must verify");
    assert!(a.offers_sandbox);
    let cases = v["advert_offers_refused"].as_array().unwrap();
    assert_eq!(cases.len(), 5);
    for c in cases {
        let got = verify_advert(c["text"].as_str().unwrap(), now, false).err();
        assert_eq!(got, Some(c["error"].as_str().unwrap()), "{}", c["name"]);
    }
    let plain = verify_advert(v["advert"].as_str().unwrap(), now, false).unwrap();
    assert!(!plain.offers_sandbox);
}

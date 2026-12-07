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

/// Added 2026-11-17: the website, its admin e-mail and the Windows VM's settings come back from `.env`, so Set up
/// again with Replace keeps them (before, the form fell back to "no website" and setup dropped it).
#[test]
fn website_and_windows_choices_come_back() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml:compose.website.yml:compose.windows.yml\nCOMPOSE_PROFILES=gateway,windows,windows-prepare\n\
               P2P_NODE_SCALE=1\nWEBSITE_ADMIN_EMAIL=admin@example.org\nP2P_WINDOWS_VERSION=11\nP2P_WINDOWS_RAM_GB=12\n\
               P2P_WINDOWS_CPUS=6\nP2P_WINDOWS_DISK_GB=96\nP2P_WINDOWS_TOOLKITS=git,pwsh\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.role, "both");
    assert_eq!(c.values["website"], json!(true));
    assert_eq!(c.values["website-admin-email"], json!("admin@example.org"));
    assert_eq!(c.values["windows"], json!(true));
    assert_eq!(c.values["windows-ram"], json!(12));
    assert_eq!(c.values["windows-cpus"], json!(6));
    assert_eq!(c.values["windows-disk"], json!(96));
    assert_eq!(c.values["windows-git"], json!(true));
    assert_eq!(c.values["windows-pwsh"], json!(true));
    assert!(!c.values.contains_key("windows-python"));
    assert!(
        !c.values.contains_key("browser"),
        "its overlay is not in COMPOSE_FILE"
    );
    let req = Request {
        role: c.role.clone(),
        values: c.values.clone(),
        // The Windows VM opens something, so the person still confirms it in the form.
        confirmed: ["windows".to_string()].into(),
        ..Default::default()
    };
    let args = build_args(&cat, &req).unwrap();
    assert!(args
        .windows(2)
        .any(|w| w == ["--website-admin-email", "admin@example.org"]));
    assert!(args.contains(&"--website".to_string()));

    // An e-mail without the website overlay is dropped (setup would refuse it), and so is a bad one, an out-of-range
    // number and an unknown toolkit name (CWE-20).
    let c = from_env(
        &cat,
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nWEBSITE_ADMIN_EMAIL=admin@example.org\n\
         P2P_WINDOWS_RAM_GB=12\nP2P_WINDOWS_TOOLKITS=git\n",
    )
    .unwrap();
    assert!(c.values.is_empty(), "{:?}", c.values);
    let c = from_env(
        &cat,
        "COMPOSE_FILE=compose.yml:compose.website.yml:compose.windows.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\n\
         WEBSITE_ADMIN_EMAIL=not an email\nP2P_WINDOWS_RAM_GB=100000\nP2P_WINDOWS_CPUS=-1\nP2P_WINDOWS_TOOLKITS=$(id),evil\n",
    )
    .unwrap();
    assert_eq!(c.values["website"], json!(true));
    assert_eq!(c.values["windows"], json!(true));
    assert_eq!(c.values.len(), 2, "{:?}", c.values);
}

/// Added 2026-11-21 (container engines W3): the engine the setup was made with comes back, so Set up again with
/// Replace keeps Podman; a value outside the options list's choices is dropped (the form keeps `auto`).
#[test]
fn engine_comes_back_and_bad_values_are_dropped() {
    let cat = catalog();
    let c = from_env(
        &cat,
        "COMPOSE_PROFILES=gateway\nP2P_CONTAINER_ENGINE=podman\n",
    )
    .unwrap();
    assert_eq!(c.values["engine"], json!("podman"));
    let req = Request {
        role: c.role.clone(),
        values: c.values.clone(),
        ..Default::default()
    };
    let args = build_args(&cat, &req).unwrap();
    assert!(args.windows(2).any(|w| w == ["--engine", "podman"]));
    for bad in ["/usr/bin/podman", "podman --privileged", "nerdctl"] {
        let c = from_env(
            &cat,
            &format!("COMPOSE_PROFILES=gateway\nP2P_CONTAINER_ENGINE={bad}\n"),
        )
        .unwrap();
        assert!(
            !c.values.contains_key("engine"),
            "{bad:?} must not come back"
        );
    }
}

/// ADR-032: an opt-out of the master gateway and the chosen STUN servers come back from `.env`, so Set up again with
/// Replace never quietly turns sharing back on or drops the STUN list; a damaged value keeps the default.
#[test]
fn master_opt_out_and_stun_servers_come_back() {
    let cat = catalog();
    let env =
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_MASTER=off\n\
               P2P_REACH_STUN_SERVERS=stun.cloudflare.com:3478,stun.nextcloud.com:3478\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["master"], json!("off"));
    assert_eq!(
        c.values["stun-servers"],
        json!("stun.cloudflare.com:3478,stun.nextcloud.com:3478")
    );
    // ADR-037: a setup from before P2P_REACH_STUN_MODE with a typed list comes back as "custom".
    assert_eq!(c.values["stun"], json!("custom"));
    let bad = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_MASTER=--force\n\
               P2P_REACH_STUN_SERVERS=stun:x;id\n";
    let c = from_env(&cat, bad).unwrap();
    assert!(!c.values.contains_key("master") && !c.values.contains_key("stun-servers"));
}

/// ADR-037: setup writes the public set into P2P_REACH_STUN_SERVERS too; with mode public (or off) the list never
/// comes back as a typed list, so Replace keeps "public" and does not send a list setup would refuse.
#[test]
fn stun_mode_comes_back_and_public_list_is_not_typed() {
    let cat = catalog();
    let env =
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_MASTER=on\n\
               P2P_REACH_STUN_MODE=public\n\
               P2P_REACH_STUN_SERVERS=stun.l.google.com:19302,stun.cloudflare.com:3478\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["master"], json!("on"));
    assert!(!c.values.contains_key("stun-servers"));
    assert_eq!(c.values["stun"], json!("public"));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_REACH_STUN_MODE=off\n\
               P2P_REACH_STUN_SERVERS=\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["stun"], json!("off"));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_REACH_STUN_MODE=google\n";
    assert!(!from_env(&cat, env).unwrap().values.contains_key("stun"));
}

#[test]
fn split_model_choices_come_back() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml:compose.split.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\n\
               P2P_SPLIT_MODEL_FILE=D:/models/qwen2.5-32b.gguf\nP2P_SPLIT_AT=46\nP2P_SPLIT_GPUS=0,1\nP2P_SPLIT_BACKEND=vulkan\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["split-model"], json!(true));
    assert_eq!(
        c.values["split-model-file"],
        json!("D:/models/qwen2.5-32b.gguf")
    );
    assert_eq!(c.values["split-at"], json!("46"));
    assert_eq!(c.values["split-gpus"], json!("0,1"));
    // Without the overlay the settings are dropped (they need split-model), and bad values never come back.
    let off =
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_SPLIT_AT=46\n";
    assert!(!from_env(&cat, off).unwrap().values.contains_key("split-at"));
    let bad =
        "COMPOSE_FILE=compose.yml:compose.split.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\n\
               P2P_SPLIT_AT=0\nP2P_SPLIT_GPUS=0;1\nP2P_SPLIT_BACKEND=--x\n";
    let c = from_env(&cat, bad).unwrap();
    assert!(["split-at", "split-gpus", "split-backend"]
        .iter()
        .all(|k| !c.values.contains_key(*k)));
}

/// --windows-auto (2026-11-23): a VM setup left out for lack of KVM still reads back as "Windows on", and its
/// toolkit choices stay, so Replace keeps asking for the VM once virtualization is turned on.
#[test]
fn windows_auto_comes_back_even_when_the_vm_was_left_out() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway,probe\nP2P_NODE_SCALE=1\nP2P_WINDOWS_AUTO=1\n\
               P2P_WINDOWS_TOOLKITS=git,pwsh\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["windows"], json!(true));
    assert_eq!(c.values["windows-git"], json!(true));
    assert_eq!(c.values["windows-pwsh"], json!(true));
    let off = from_env(
        &cat,
        &env.replace("P2P_WINDOWS_AUTO=1", "P2P_WINDOWS_AUTO=0"),
    )
    .unwrap();
    assert!(!off.values.contains_key("windows"));
    assert!(
        !off.values.contains_key("windows-git"),
        "toolkits need the VM option on"
    );
}

/// ADR-037 P2: where Windows jobs run comes back, so Replace keeps the Codex runner node; with codex-elevated the
/// Windows VM choices (which require windows-jobs = vm) are dropped, so the form never sends both; an unknown value
/// is ignored (allow-list, CWE-20).
#[test]
fn windows_jobs_comes_back_and_drops_the_vm() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml:compose.windows-host.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\n\
               P2P_WINDOWS_JOBS=codex-elevated\nP2P_WINDOWS_AUTO=1\nP2P_WINDOWS_VERSION=11\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["windows-jobs"], json!("codex-elevated"));
    assert!(!c.values.contains_key("windows"));
    assert!(!c.values.contains_key("windows-version"));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_WINDOWS_AUTO=1\n";
    let c = from_env(&cat, env).unwrap();
    assert!(
        !c.values.contains_key("windows-jobs"),
        "old setups keep the default (vm)"
    );
    assert_eq!(c.values["windows"], json!(true));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_WINDOWS_JOBS=codex-restricted\n";
    assert!(!from_env(&cat, env)
        .unwrap()
        .values
        .contains_key("windows-jobs"));
}

/// ADR-037 P3: the node role, the gateway's own tools node and the tool host come back, so Replace keeps them; the
/// node role is not offered for a gateway-only setup and unknown values are ignored (allow-list, CWE-20).
#[test]
fn node_role_and_gateway_sandbox_come_back() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml:compose.gateway-sandbox.yml\nCOMPOSE_PROFILES=gateway,gateway-sandbox\n\
               P2P_NODE_SCALE=1\nP2P_NODE_ROLE=tools\nP2P_GATEWAY_SANDBOX=tools-node\nGATEWAY_TOOL_HOST=gateway\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.values["node-role"], json!("tools"));
    assert_eq!(c.values["gateway-sandbox"], json!("tools-node"));
    assert_eq!(c.values["tool-host"], json!("gateway"));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_NODE_ROLE=both\n\
               GATEWAY_TOOL_HOST=tools-node\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.role, "gateway");
    assert!(
        !c.values.contains_key("node-role"),
        "a gateway-only setup runs no node"
    );
    assert_eq!(c.values["tool-host"], json!("tools-node"));
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=\nP2P_NODE_ROLE=all\nGATEWAY_TOOL_HOST=everywhere\n";
    let c = from_env(&cat, env).unwrap();
    assert!(!c.values.contains_key("node-role"));
    assert!(!c.values.contains_key("tool-host"));
}

/// ADR-037 P4: serving the public network comes back only from exactly "1", and not for a gateway-only setup.
#[test]
fn serve_public_network_comes_back() {
    let cat = catalog();
    let on = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_NODE_SERVE_PUBLIC_NETWORK=1\n";
    assert_eq!(
        from_env(&cat, on).unwrap().values["serve-public-network"],
        json!(true)
    );
    for env in [
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_NODE_SERVE_PUBLIC_NETWORK=0\n",
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=1\nP2P_NODE_SERVE_PUBLIC_NETWORK=yes\n",
        "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_NODE_SERVE_PUBLIC_NETWORK=1\n",
    ] {
        assert!(!from_env(&cat, env)
            .unwrap()
            .values
            .contains_key("serve-public-network"));
    }
}

/// ADR-037 P4: a node set up with --join auto comes back as join=auto with its directories and want-sandbox, and the
/// picked gateway's address, id and pin (all from the advert) are dropped, because they need join=file: Set up again
/// ("Find again") then runs a fresh pick instead of pinning the old gateway.
#[test]
fn join_auto_comes_back_without_the_old_pick() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml:compose.remote-gateway.yml\nCOMPOSE_PROFILES=\nP2P_NODE_SCALE=1\n\
P2P_GATEWAY_NODE_URL=https://picked.example.org:8090\nP2P_GATEWAY_ID=picked-gw\nP2P_NODE_TLS_PIN_SHA256=cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc\n\
P2P_JOIN=auto\nP2P_DISCOVERY_DIRECTORIES=https://dir.example.org,https://dir2.example.org\nP2P_WANT_SANDBOX=1\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.role, "node");
    assert_eq!(c.values["join"], json!("auto"));
    assert_eq!(
        c.values["join-directories"],
        json!("https://dir.example.org,https://dir2.example.org")
    );
    assert_eq!(c.values["want-sandbox"], json!(true));
    for gone in [
        "gateway-url",
        "gateway-id",
        "pin",
        "advert-directories",
        "open-enrollment",
    ] {
        assert!(!c.values.contains_key(gone), "{gone} came back");
    }
    // A file join keeps the address and has no discovery values.
    let file = "COMPOSE_FILE=compose.yml:compose.remote-gateway.yml\nCOMPOSE_PROFILES=\nP2P_NODE_SCALE=1\n\
P2P_GATEWAY_NODE_URL=https://gw.example.org:8090\nP2P_JOIN=file\nP2P_DISCOVERY_DIRECTORIES=\nP2P_WANT_SANDBOX=0\n";
    let c = from_env(&cat, file).unwrap();
    assert_eq!(
        c.values["gateway-url"],
        json!("https://gw.example.org:8090")
    );
    assert!(!c.values.contains_key("join-directories"));
    assert!(!c.values.contains_key("want-sandbox"));
}

/// ADR-037 P4: "Let nodes from the public network join" and its directories come back for an own gateway only.
#[test]
fn open_enrollment_comes_back_for_the_own_gateway() {
    let cat = catalog();
    let env = "COMPOSE_FILE=compose.yml\nCOMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_PUBLIC_HOST=gw.example.org\n\
P2P_OPEN_ENROLLMENT=1\nP2P_DISCOVERY_DIRECTORIES=https://dir.example.org\nP2P_JOIN=file\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.role, "gateway");
    assert_eq!(c.values["open-enrollment"], json!(true));
    assert_eq!(
        c.values["advert-directories"],
        json!("https://dir.example.org")
    );
    assert!(!c.values.contains_key("join-directories"));
    // Directories without the switch are dropped (they need open-enrollment on).
    let off = env.replace("P2P_OPEN_ENROLLMENT=1", "P2P_OPEN_ENROLLMENT=0");
    let c = from_env(&cat, &off).unwrap();
    assert!(!c.values.contains_key("advert-directories"));
    assert!(!c.values.contains_key("open-enrollment"));
}

/// ADR-039 M4: a Dev-Orchestrator's switch and slot caps come back, and build the same setup arguments.
#[test]
fn dev_orchestrator_comes_back() {
    let cat = catalog();
    let env = "COMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_PUBLIC_HOST=orch.example.org\n\
               P2P_GATEWAY_ROLE=dev-orchestrator\nP2P_ORCH_SLOTS=big-ollama=2,tools=4\n";
    let c = from_env(&cat, env).unwrap();
    assert_eq!(c.role, "gateway");
    assert_eq!(c.values["dev-orchestrator"], json!(true));
    assert_eq!(c.values["slots"], json!("big-ollama=2,tools=4"));
    let req = Request {
        role: c.role.clone(),
        values: c.values.clone(),
        confirmed: ["dev-orchestrator".to_string()].into_iter().collect(),
        ..Default::default()
    };
    let args = build_args(&cat, &req).unwrap();
    assert!(args.contains(&"--dev-orchestrator".to_string()));
    let i = args.iter().position(|a| a == "--slots").unwrap();
    assert_eq!(args[i + 1], "big-ollama=2,tools=4");
    // SECURITY: only the exact value ticks it; a damaged value or a plain gateway leaves it off (CWE-20).
    for bad in [
        "P2P_GATEWAY_ROLE=Dev-Orchestrator\n",
        "P2P_GATEWAY_ROLE=gateway\n",
        "",
    ] {
        let c = from_env(
            &cat,
            &format!("COMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\n{bad}"),
        )
        .unwrap();
        assert!(!c.values.contains_key("dev-orchestrator"), "{bad}");
    }
    // A slot list setup.sh would refuse in shape is dropped.
    let c = from_env(
        &cat,
        "COMPOSE_PROFILES=gateway\nP2P_NODE_SCALE=0\nP2P_GATEWAY_ROLE=dev-orchestrator\nP2P_ORCH_SLOTS=tools=1;x\n",
    )
    .unwrap();
    assert!(!c.values.contains_key("slots"));
}

//! CLI: p2pnode --config node.json [--once] [--print-capabilities] [--version]
use p2pnode::{config, lifecycle, node::Node};

fn main() {
    std::process::exit(run());
}

fn run() -> i32 {
    let args: Vec<String> = std::env::args().skip(1).collect();
    if args.iter().any(|a| a == "--version") {
        println!("p2pnode-rust {}", config::VERSION);
        return 0;
    }
    let mut cfg_path: Option<String> = None;
    let (mut once, mut caps, mut disc) = (false, false, false);
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--config" if i + 1 < args.len() => {
                cfg_path = Some(args[i + 1].clone());
                i += 1;
            }
            "--once" => once = true,
            "--print-capabilities" => caps = true,
            "--discover" => disc = true,
            _ => {
                eprintln!(
                    "usage: p2pnode --config <file> [--once] [--print-capabilities] [--discover] [--version]"
                );
                return 2;
            }
        }
        i += 1;
    }
    let mut cfg = match config::load(cfg_path.as_deref()) {
        Ok(c) => c,
        Err(e) => {
            eprintln!("config error: {e}");
            return 2;
        }
    };
    if disc {
        // Suggest mode only: list, never connect (docs/features/node-discovery.md).
        if cfg.discovery.mode != "suggest" && cfg.discovery.mode != "auto" {
            eprintln!("discovery is off: set \"discovery\": \"suggest\" and \"discovery_directories\" in the config");
            return 2;
        }
        let now = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map(|d| d.as_secs() as i64)
            .unwrap_or(0);
        let fetch = p2pnode::discovery::real_fetch(false);
        let (list, rejected) = p2pnode::discovery::discover(&cfg.discovery, now, &fetch);
        println!(
            "{}",
            serde_json::to_string_pretty(&p2pnode::discovery::to_json(&list, &rejected)).unwrap()
        );
        return 0;
    }
    if cfg.discovery.mode == "auto" {
        // Retry with backoff (5 s doubling to 5 min) until a verified open gateway qualifies; chosen once per start.
        let fetch = p2pnode::discovery::real_fetch(false);
        let mut wait = 5u64;
        loop {
            let now = std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map(|d| d.as_secs() as i64)
                .unwrap_or(0);
            match p2pnode::discovery::resolve_auto(&cfg.discovery, now, &fetch) {
                Ok(p) => {
                    eprintln!(
                        "discovery auto: gateway {} ({:.0} ms)",
                        p.gateway_id, p.median_ms
                    );
                    cfg.gateway_url = p.attach.trim_end_matches('/').to_string();
                    cfg.gateway_id = p.node_gateway_id;
                    cfg.gateway_public_key_hex = p.node_public_key;
                    break;
                }
                Err(e) => {
                    eprintln!("discovery auto: {e}; retrying in {wait} s");
                    std::thread::sleep(std::time::Duration::from_secs(wait));
                    wait = (wait * 2).min(300);
                }
            }
        }
    }
    let node = match Node::new(cfg) {
        Ok(n) => n,
        Err(e) => {
            eprintln!("init error: {e}");
            return 2;
        }
    };
    if caps {
        println!(
            "{}",
            serde_json::to_string_pretty(&node.capabilities()).unwrap()
        );
        return 0;
    }
    // NODE-SPEC 11: SIGINT/SIGTERM (Windows: Ctrl+C, Ctrl+Break) start a graceful shutdown. The handler only sets a
    // flag; this watcher copies it into the node's stop flag.
    lifecycle::install_signal_handlers();
    let stop = node.stop_handle();
    std::thread::spawn(move || loop {
        if lifecycle::signalled() {
            stop.store(true, std::sync::atomic::Ordering::SeqCst);
            return;
        }
        std::thread::sleep(std::time::Duration::from_millis(50));
    });
    let code = node.run(once);
    // After a drained shutdown every job has ended; after an abandoned one, process::exit ends the stuck jobs so the
    // shutdown stays bounded (their Ollama connections close with the process).
    if node.drained() {
        node.wait_jobs();
    }
    code
}

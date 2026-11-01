//! CLI: p2pnode --config node.json [--once] [--print-capabilities] [--version]
use p2pnode::{config, node::Node};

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
    let (mut once, mut caps) = (false, false);
    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--config" if i + 1 < args.len() => {
                cfg_path = Some(args[i + 1].clone());
                i += 1;
            }
            "--once" => once = true,
            "--print-capabilities" => caps = true,
            _ => {
                eprintln!(
                    "usage: p2pnode --config <file> [--once] [--print-capabilities] [--version]"
                );
                return 2;
            }
        }
        i += 1;
    }
    let cfg = match config::load(cfg_path.as_deref()) {
        Ok(c) => c,
        Err(e) => {
            eprintln!("config error: {e}");
            return 2;
        }
    };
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
    let code = node.run(once);
    node.wait_jobs();
    code
}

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

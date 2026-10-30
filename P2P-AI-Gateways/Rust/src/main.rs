//! Gateway binary. Configuration: GATEWAY_* environment variables (see ../SPEC.md).
use p2p_gateway::config::Config;
use p2p_gateway::server::Gateway;

#[tokio::main]
async fn main() {
    let cfg = match Config::from_env() {
        Ok(c) => c,
        Err(e) => {
            eprintln!("configuration error: {e}");
            std::process::exit(2);
        }
    };
    let listener = match tokio::net::TcpListener::bind(&cfg.listen).await {
        Ok(l) => l,
        Err(e) => {
            eprintln!("cannot listen on {}: {e}", cfg.listen);
            std::process::exit(1);
        }
    };
    let gw = Gateway::new(cfg.clone());
    let g2 = gw.clone();
    tokio::spawn(async move {
        let _ = tokio::signal::ctrl_c().await;
        g2.close();
    });
    println!("p2p-gateway listening on {}", cfg.listen);
    if let Err(e) = gw.serve(listener).await {
        eprintln!("server error: {e}");
        std::process::exit(1);
    }
}

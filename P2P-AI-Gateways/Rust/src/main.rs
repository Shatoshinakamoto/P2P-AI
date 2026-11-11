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
    // Free-text messages follow GATEWAY_LOG_FORMAT from here on (JSON objects under json).
    p2p_gateway::logging::setup_logging(cfg.log_format == "json");
    let listener = match tokio::net::TcpListener::bind(&cfg.listen).await {
        Ok(l) => l,
        Err(e) => {
            p2p_gateway::logging::event("ERROR", &format!("cannot listen on {}: {e}", cfg.listen));
            std::process::exit(1);
        }
    };
    let gw = Gateway::new(cfg.clone());
    let g2 = gw.clone();
    tokio::spawn(async move {
        let _ = tokio::signal::ctrl_c().await;
        g2.close();
    });
    p2p_gateway::logging::event("INFO", &format!("p2p-gateway listening on {}", cfg.listen));
    if let Err(e) = gw.serve(listener).await {
        p2p_gateway::logging::event("ERROR", &format!("server error: {e}"));
        std::process::exit(1);
    }
}

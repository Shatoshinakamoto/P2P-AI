# P2P node — Rust

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Dependencies are pinned in `Cargo.lock` (ureq, rustls, webpki-roots; tiny_http and rcgen for tests).

```
cargo build --release
cargo test
cargo run --release -- --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json).

TLS: `gateway_url` may be `https://`, and `tls.ca_file`, `tls.client_cert_file`/`client_key_file` (mTLS) and `tls.pin_sha256` (SHA-256 of the leaf DER) work as in the Go, Python and C++ nodes (rustls, TLS 1.2 minimum). Chain and host-name verification are always on, and the pin is checked in addition to the chain. `tests/tls.rs` runs them against a local rustls gateway with certificates generated per run. See [docs/features/node-gateway-tls.md](../../docs/features/node-gateway-tls.md).

`P2P_REAL_OLLAMA=1` enables the real-Ollama test.

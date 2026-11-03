# P2P node — Rust

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Dependencies are pinned in `Cargo.lock` (ureq/rustls, tiny_http for tests).

```
cargo build --release
cargo test
cargo run --release -- --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json).

Limitation: `tls.*` settings (CA file, client cert, pinning) are **rejected** by the config loader; https uses the built-in web roots. Use a sidecar for mTLS. `P2P_REAL_OLLAMA=1` enables the real-Ollama test.

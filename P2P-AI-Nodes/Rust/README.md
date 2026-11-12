# P2P node — Rust

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Dependencies are pinned in `Cargo.lock` (ureq, rustls, webpki-roots; tiny_http and rcgen for tests).

```
cargo build --release
cargo test
cargo run --release -- --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json).

TLS: `gateway_url` may be `https://`, and `tls.ca_file`, `tls.client_cert_file`/`client_key_file` (mTLS) and `tls.pin_sha256` (SHA-256 of the leaf DER) work as in the Go, Python and C++ nodes (rustls, TLS 1.2 minimum). Chain and host-name verification are always on, and the pin is checked in addition to the chain. `tests/tls.rs` runs them against a local rustls gateway with certificates generated per run. See [docs/features/node-gateway-tls.md](../../docs/features/node-gateway-tls.md).

Idle-time self-training (off by default): `"self_training": {"enabled": true}` in `node.json` lets the node report when it is idle and answer short evaluation questions for a loaded model while nothing else runs (`src/selftrain.rs`, `src/selftrain_eval.rs`; NODE-SPEC 3.2 and 10). `GET /status` shows `self_training.idle_blocked_by`, the reasons it is not idle. The node reads the power source from `/sys/class/power_supply` on Linux and with `GetSystemPowerStatus` on Windows, and the time since the last keyboard or mouse input with `GetLastInputInfo` on Windows; on macOS the power source is unknown, so with the default `never_on_battery: true` the node is never idle there. The eval request goes through `src/abortable.rs`, a small HTTP/1.1 client that another thread can stop at once, so real work never waits for the model's next token. `tests/selftrain.rs` runs the 238 shared `self_training` cases of `spec/vectors.json`. Guide: [`../../docs/features/network-self-training.md`](../../docs/features/network-self-training.md) section 2.3d.

`P2P_REAL_OLLAMA=1` enables the real-Ollama test.

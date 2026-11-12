# Notes for 2026-11-12_173048Z_rust-gateway-timeouts_2c1e501

## 2026-11-12 17:32 UTC

Rust gateway cargo test, all suites pass incl. slow_request_headers_are_cut_off and stalled_tls_handshake_is_cut_off (36 in e2e). Mutation without the plain-listener limit fails the slow-header test.

# Notes for 2026-11-17_130645Z_gateway_b721890

## 2026-11-17 13:10 UTC

Real defect in the PR: the TLS test pair was deleted with the Rust gateway (git did not keep the move, *.pem is ignored), and the Go tests still read ../../../Rust/tests/fixtures. Fixed by the merger: pair restored at decentralized/gateway-core/tests/fixtures with a .gitignore exception, Go tests repointed. Re-run follows.

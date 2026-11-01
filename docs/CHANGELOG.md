# Changelog

## 2026-11-01
### Added
- `P2P-AI-Gateways/NodeBridge`: protocol bridge between NODE-SPEC nodes and the gateway `/v1/nodes/*` + `/api/chat` contract.
- `scripts/e2e_check.py`, `scripts/e2e-matrix.ps1`: live gateway × node e2e (20/20 pass).
- Merged local nodes branch (`p2pnode` for Python/TS/Go/Rust/C++, nodes docs).
### Changed
- `scripts/test-all.{ps1,sh}` run the real per-component commands (CMake/ctest for C++); optional `-E2e`/`--e2e`.
- CI: Go matrix now Gateways/Go, Nodes/Go, worker (legacy gateway excluded); added TypeScript job, CMake/ctest steps, web `npm test`.
- STATUS, NEXT_TODO, production-readiness, traceability updated with evidence and gaps.
### Known issues
- Legacy `p2p-ai-model-network/gateway` does not compile; runtime `Makefile` needs OpenSSL headers.

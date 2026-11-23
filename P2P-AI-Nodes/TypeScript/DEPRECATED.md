# Deprecated: the TypeScript node

Since 2026-11-23 ([ADR-034](../../docs/DECISIONS.md#adr-034--go-nodes-only-in-setups-deprecate-the-python-typescript-rust-and-c-nodes-keep-their-code)) every P2P-AI setup runs the **Go node** only, while the full network layout is tested. This TypeScript node is **deprecated, not deleted**: its code and tests stay so it can be ported forward later.

- No setup offers it: the desktop app and `deploy/volunteer` are Go only, and `deploy/peer-node/setup.sh --lang` refuses it unless `P2P_ALLOW_DEPRECATED_NODE=1` (set only by our own tests).
- It still builds in the developer and test stacks (`docker-compose.yml`, `deploy/compose.yml`) for the tests that use it.
- New node features land in Go first ([`../Go/`](../Go/README.md)). Bringing this node back into setups means catching up with the Go node (gateway relay, instant pickup, workspace tools) and passing the node conformance vectors and the per-language load runs again.

Security: a deprecated node gets no new hardening. Do not run it on a network you do not control; its dependencies are still scanned while it stays in the repository (NIST SI-2, SP 800-161).

# protocol: shared wire schemas

This folder holds the language-neutral schemas that more than one project reads. It has one schema today.

| Folder | What it is | Who reads it |
|---|---|---|
| [`control/`](control/) | `control.proto`, the control-plane schema between gateways and nodes (identity, capabilities, typed commands, signed envelopes, job events) | Every node and gateway uses its JSON mapping over HTTPS ([NODE-SPEC](../P2P-AI-Nodes/spec/NODE-SPEC.md)). No code is generated from it yet. |

`control/` moved here from `p2p-ai-model-network/protocol/` on 2026-11-12, when that legacy folder was removed. The
file itself did not change: `buf breaking` against the old copy on `main` found no difference.

The C++ sharded runtime has its own wire format, which lives next to its code in
[`P2P-AI-Distributed/CPP/protocol/`](../P2P-AI-Distributed/CPP/protocol/protocol-v0.1.md).

## Check the schema

```bash
cd protocol/control
npm ci --ignore-scripts      # the pinned buf CLI, integrity-checked, no install scripts
npm run lint                 # buf build + buf lint
git fetch origin main && npm run breaking   # fails on a change that would break existing readers
```

Every flag and rule: [docs/commands/proto-lint.md](../docs/commands/proto-lint.md) and
[docs/configuration/protocol-buf-yaml.md](../docs/configuration/protocol-buf-yaml.md).

## How it is secure

* The schema has no shell, exec or file command. A node accepts only the typed commands listed in it (ADR-004, CWE-78).
* Models are named by SHA-256 digest, and every command is a signed envelope that the node checks (ADR-005, ADR-006).
* `buf breaking` uses the strictest rule set, so a field cannot be renumbered silently and read as another (CWE-1287).
* The buf CLI is pinned by exact version and integrity hash in `package-lock.json`, and installed without scripts
  (NIST SP 800-161, SLSA).

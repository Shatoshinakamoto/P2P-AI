# `deploy/nexus/profile-contract.json`: P2P-AI ↔ NEXUS Engine profile contract

Added 2026-12-04 (Pass 8, ADR-052). The facts about NEXUS Engine's `p2p-ai` profile that P2P-AI's Go node and Go
gateway rely on, pinned at nexus-engine commit `nexus_ref`. Checked by
[`scripts/nexus_profile_contract.py`](../commands/nexus-profile-contract.md). Read by no running program: it is review
and CI data, so a wrong value cannot change behaviour, only fail the check.

## Format

| Key | Meaning |
|---|---|
| `format` | Always 1. |
| `comment` | Free text. |
| `nexus_ref` | The 40-hex nexus-engine commit the values were read from. |
| `profile` | `name` (`p2p-ai`), `version` (1), `handshake_path`, `min_token_bytes` (32), `max_token_file_bytes` (4096). |
| `services` | Per service (`nexus-proxy`, `nexus-runtime`): handshake `features`, and for the proxy its `routes`. |
| `limits` | `max_tokens`, `max_body_bytes`, `max_concurrent`: `default`, `min`, `max` and the proxy's `env` variable. The node's `nexus_max_*` keys use the same values. |
| `tools` | `known_copies` (`universal`, `linux`, `windows`, `macos`, `gateway`), `max_request_tools` (256), `p2p.stage` caps. |
| `telemetry_headers` | The proxy's `x-nexus-*` response headers. |
| `advert_sandbox_os` | The advert's `offers.sandbox_os` names (`linux`, `windows`, `mac`, `universal`). |
| `p2p_ai` | What P2P-AI uses: the service the node requires, the feature the gateway needs for tool requests, the ledger headers, its tool prefixes and flow copy kinds, and the `mac` → `macos` mapping. |

## Changing it

Change it only together with the code, in a reviewed pull request, after `nexus_profile_contract.py show --nexus-src`
on the new nexus-engine commit; update `nexus_ref`, run `check --nexus-src` and archive the run in `HistoryTest/`. A
profile version change needs an ADR, because the node accepts only version 1.

## Risks of misconfiguring it

A value edited to match a broken source hides real drift until the integration fails at runtime (a node falling back
to Ollama, or tool requests skipping Nexus nodes). Review contract changes like code.

# `scripts/nexus_profile_contract.py`: P2P-AI ↔ NEXUS Engine profile contract check

Added 2026-12-04 (Pass 8, ADR-054). Compares [`deploy/nexus/profile-contract.json`](../files/nexus-profile-contract.md)
with the constants in the P2P-AI Go node, Go gateway and flow schema and, with `--nexus-src`, with a nexus-engine
checkout. Python 3.11+ standard library only. No network access, no code execution: it reads source text (at most
4 MiB per file, paths kept inside their root) and parses numbers such as `4 * 1024 * 1024` without `eval`.
Guide: [features/nexus-model-engine.md](../features/nexus-model-engine.md) §2.1.

## `check`

| Option | Default | Meaning |
|---|---|---|
| `--contract PATH` | `deploy/nexus/profile-contract.json` | The contract file. Parsed strictly: exact top-level keys, `format` 1, a 40-hex `nexus_ref`, whole limits with `min ≤ default ≤ max`. |
| `--repo DIR` | this checkout | The P2P-AI tree to compare. |
| `--nexus-src DIR` | none | A nexus-engine checkout to compare too. Without it only the P2P-AI side and the contract's own consistency are checked. |

What it compares: profile name, version, handshake path and token length rules; each service's features (and the
proxy's routes); the three C8 limits (default and range); the tool copy names and `p2p.stage` caps; the `x-nexus-*`
response headers; the advert `sandbox_os` names (node, gateway and nexus-engine); the P2P-AI tool prefixes and flow copy
kinds. It also checks the contract against itself: every P2P-AI prefix and copy kind must be a NEXUS Engine copy, every
advert OS name must map to one, and every service must offer `tool-calls-out`.

## `show`

Same options. Prints the facts read from the sources as JSON, for review when the contract has to change.

## Environment, exit codes, output

* Exit 0: everything matches. Exit 1: one `DRIFT <where>: sources say …, contract says …` line per difference, then a
  count. Exit 2: the contract cannot be read or is malformed (`error: …` on stderr).
* A constant that cannot be found is reported as drift ("not found in the sources"), never as a match.
* `NEXUS_SRC` is read only by the unit tests (`scripts/test_nexus_profile_contract.py`) to add the real-checkout test.

## Examples

```sh
# Basic: P2P-AI side only (also what CI can run without a nexus-engine checkout)
python3 scripts/nexus_profile_contract.py check
# Common: both repositories side by side
python3 scripts/nexus_profile_contract.py check --nexus-src ../nexus-engine
# Advanced: in the nexus-engine repository, with a copy of the contract
python3 path/to/nexus_profile_contract.py check --repo path/to/P2P-AI --nexus-src . --contract path/to/profile-contract.json
```

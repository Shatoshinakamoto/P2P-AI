# `scripts/setup-ps1-pc-check.sh` - Windows `setup.ps1` check against a TLS gateway

## Purpose

`deploy/peer-node/setup.ps1` is how Windows compute suppliers set up a node. Cloud checks cannot run PowerShell, so
this script is the only end-to-end check of its start path. It runs
[testing/setup-ps1-pc-check-plan.md](../testing/setup-ps1-pc-check-plan.md) on one Windows PC and plays both hosts:

* **gateway host:** `deploy/gateway/compose.yml` (TLS on both ports, approval on, `GATEWAY_EXEC=all`) with a throwaway
  CA, as Compose project `p2p-pc-gw`;
* **node host:** a fresh clone of the repository, `setup.ps1` run by Windows PowerShell 5.1 and PowerShell 7, pointing at
  `https://host.docker.internal:18090`. The node reaches the gateway only through the port the gateway publishes on
  the host, never over a shared Docker network.

It is the closest one machine gets to stage 2 of [testing/two-host-tls-test-plan.md](../testing/two-host-tls-test-plan.md);
it does not replace a run with two machines.

```
bash scripts/setup-ps1-pc-check.sh [--multi-os] [--model M] [--keep] [--editions "powershell pwsh"]
```

**Privileges.** The current Windows user with Docker Desktop access, in Git Bash. Never Administrator.

## How it works

```mermaid
flowchart LR
  subgraph GW["Compose project p2p-pc-gw (gateway host)"]
    G["Go gateway\nAPI 127.0.0.1:18081 (TLS)\nnode port :18090 (TLS)"]
  end
  subgraph PN["Compose project p2p-peer-node (node host, fresh clone)"]
    N["p2p-node"] --> OG["ollama-guard"]
  end
  OG --> HO["host Ollama\n127.0.0.1:11434"]
  N -->|"https://host.docker.internal:18090\nverified against the test CA"| G
  H["harness: curl + openssl\nadmin API over TLS"] --> G
```

1. Makes a P-256 test CA and a gateway certificate (SAN `host.docker.internal`, `localhost`, `127.0.0.1`), fresh secrets
   and an enrollment token in a 0700 temp folder.
2. Builds the gateway as `p2p-ai/gateway:pc-check` and the Go node as `p2p-ai/node:pc-check`, so shared tags that other
   batches use are not changed, and starts the gateway. Since 2026-11-12 it also builds the gateway relay image as
   `p2p-ai/egress:dev` (the tag `setup.ps1 -Image` needs; this one does re-tag a shared image, so keep to the PC rule of
   one Docker run at a time).
3. Checks the node port: TLS 1.2 or 1.3 with the test certificate, TLS 1.1 refused, plain http not served.
4. For each PowerShell edition, in its own clone:
   * refusals: `http://` URL (exit 2), wrong key (exit 4, message names the mismatch), wrong pin (exit 4, names the pin),
     a token on the command line (exit 1), a private gateway address without `-GatewayOnLan` and `127.0.0.1` even with
     it (exit 2, since 2026-11-12), four bad sandbox combinations (exit 1 or 2), and no `.env` written; then
     `-Lang rust -CaFile -NoStart` is accepted (since #450) and gets `compose.direct-gateway.yml` and the relay warning;
   * single node with `-HostOllama -CaFile -GatewayOnLan` (`host.docker.internal` is a private address): exit 0,
     `p2p-node`, `ollama-guard` and `gateway-relay` running, the node on `backend` and `relay_internal` only, the relay
     on `relay_internal` and `gateway_egress`, `.env` naming the relay target and `P2P_RELAY_ALLOW_PRIVATE=1`, no
     published ports, token not in `.env`, the `secrets` folder ACL has one rule, the gateway lists
     `pc-<edition>-<6 hex>` (so the node attached through the relay);
   * chat: 503 before approval, 200 with a non-empty answer from the host's model after approval, 503 after revoking;
   * with `--multi-os`: `-Preset dev-all` starts 8 services (with the relay), every runner has only `lo`, and the gateway lists three
     nodes with three peer ids named `-debian12`, `-ubi9`, `-ubuntu2604`.
5. Stops both projects and deletes the temp folder (unless `--keep`).

## Options

| Option | Type, default | What it does |
|---|---|---|
| `--multi-os` | flag | Also run plan steps 6 to 9 (needs `p2p-ai/sandbox:dev-core-debian12`, `-ubi9`, `-ubuntu2604` on the PC). |
| `--model` | name, `llama3.2:1b` | A model the host Ollama already has. Letters, digits and `._:/-`. |
| `--keep` | flag | Leave both projects and the temp folder for inspection; prints the folder. Remove them with `docker compose down -v` in each. |
| `--editions` | list, `"powershell pwsh"` | Which PowerShell executables run `setup.ps1`. |

**Exit codes.** 0 every check passed; 1 a check failed; 2 bad usage; 3 a missing tool, or the gateway or node image did
not start or build. Output: one `PASS` or `FAIL` line per check and `RESULT: N passed, M failed`.

**Environment.** None read. Needs Docker Desktop, Git Bash (`bash`, `openssl`, `curl`, `cygpath`), Python 3, `git`, and
the host Ollama with `--model` pulled.

## How it is secure

* **TEST ONLY.** Throwaway CA, key, secrets and token in a 0700 temp folder, deleted at exit; nothing is written into
  the repository under test (CWE-798, CWE-552). The token reaches `setup.ps1` only through `-TokenFile` (CWE-214).
* TLS verification is never turned off: `setup.ps1`, the node and every request verify against the test CA (CWE-295).
  **SECURITY-WARNING:** the harness's curl calls pass `--ssl-no-revoke`, because the Windows (schannel) curl asks the CA
  for revocation data and a throwaway CA has none; chain and host name are still checked.
* **SECURITY-WARNING:** the gateway's node port is published on all interfaces while the test runs (the shipped default,
  which the path through `host.docker.internal` needs). It is TLS only, needs the fresh token, and new nodes get no
  work until approved. The API stays on loopback.
* Shared image tags are not re-tagged (own `:pc-check` tags).

## Examples

```
# Basic: both editions, single node only.
bash scripts/setup-ps1-pc-check.sh

# Common: the whole plan, steps 1 to 10.
bash scripts/setup-ps1-pc-check.sh --multi-os

# Advanced: one edition with another model, keep everything for inspection.
bash scripts/setup-ps1-pc-check.sh --editions pwsh --model qwen2.5:3b --keep
```

## Results

| Date | Run | Result |
|---|---|---|
| 2026-11-12 | [2026-11-12_213251Z_peer-node_7b393c2](../../HistoryTest/runs/2026-11-12_213251Z_peer-node_7b393c2/RUN.md) | partial, 73 of 77, PowerShell 5.1 and 7, `--multi-os`, PR #460: every gateway relay check passed; the 4 failures were the script's stale expectation that `-Lang rust` with `-CaFile` is refused (accepted since #450), fixed in the script |
| 2026-11-12 | [2026-11-12_084500Z_peer-node_03f85a6](../../HistoryTest/runs/2026-11-12_084500Z_peer-node_03f85a6/RUN.md) | **65 of 65**, PowerShell 5.1 and 7, `--multi-os`, host Ollama with `llama3.2:1b` |
| 2026-11-12 | [2026-11-12_082000Z_peer-node_f3c9086](../../HistoryTest/runs/2026-11-12_082000Z_peer-node_f3c9086/RUN.md) | 53 of 59: `-HostOllama` with `-Preset dev-all` refused by Compose (fixed: `compose.host-ollama.os.<os>.yml`) |
| 2026-11-12 | [2026-11-12_074500Z_peer-node_1e01729](../../HistoryTest/runs/2026-11-12_074500Z_peer-node_1e01729/RUN.md) | on main: the Go node advertised the PC owner's own model on the host Ollama (fixed in the Go node) |

The time in two of those run ids is wrong (entered by hand); each run's NOTES.md has the real time.

## Limitations

* One machine: no second network, no NAT, no public certificate (two-host stages 2 and 3 stay open).
* Not covered from the two-host plan: a packet capture, a gateway restart with re-attachment, and a node restart keeping
  its peer id.
* Node language Go only (the setup scripts' default); `-Lang rust` is only checked for its refusal of `-CaFile`.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `the gateway did not start` | Read `gw-up.log` in the kept folder (`--keep`). A port 18081 or 18090 already in use is the usual cause. |
| Chat checks answer 400 | A carriage return in a value; the harness strips Python's CRLF output (`pyq`). Check edits to it. |
| `node did not attach` | The node cannot reach `host.docker.internal:18090`: Docker Desktop's host networking, or a firewall rule. |
| `-Preset dev-all` exits 5 | A runner image is missing; build `p2p-ai/sandbox:dev-core-<os>` first. |

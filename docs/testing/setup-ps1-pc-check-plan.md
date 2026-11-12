# Check plan: `setup.ps1` on the Windows PC (single node and multi-OS)

* **Status:** run 2026-11-12 on the maintainer's PC with `scripts/setup-ps1-pc-check.sh` ([commands/setup-ps1-pc-check.md](../commands/setup-ps1-pc-check.md)): **65 of 65 passed** in Windows PowerShell 5.1 and PowerShell 7, steps 1 to 10, with the gateway as a second Compose project on the same PC ([run](../../HistoryTest/runs/2026-11-12_084500Z_peer-node_03f85a6/RUN.md)). Two faults found on the way were fixed first (see the command page). Written 2026-11-10 as a plan, not run. Written so the PC Docker pass is one sitting. Cloud checks cannot run PowerShell, so this is the only check of `setup.ps1`'s start path and of its multi-OS list.
* **Sources:** `docs/MASTER-TODO.md` section 1 (full Windows start, multi-OS), [commands/peer-node-setup.md](../commands/peer-node-setup.md), [two-host-tls-test-plan.md](two-host-tls-test-plan.md) stage 2.

## Goal

Show on Windows 11 with Docker Desktop that `deploy\peer-node\setup.ps1` (a) refuses bad input, (b) starts a node attached to a TLS gateway, and (c) starts three node + runner pairs with `-Sandbox` as a list. Run it in Windows PowerShell 5.1 and in PowerShell 7.

## Preconditions

* A gateway reachable over TLS: the Linux host of the two-host plan (stage 2), or `deploy/gateway/compose.yml` on the PC itself with a test CA. Its node address, id, public key and token, and `GATEWAY_EXEC=all` plus approval on, for step 5.
* A fresh copy of the repository in its own folder (not your working copy) so `deploy\peer-node` has no `.env`.
* The three runner images (`p2p-ai/sandbox:dev-core-debian12`, `-ubi9`, `-ubuntu2604`) built by the PC pass or pulled; without them step 6 builds them (slow).
* Fresh test secrets; delete them afterwards.

## Steps and pass criteria

| # | Command (run from the repo folder) | Pass when |
|---|---|---|
| 1 | `.\deploy\peer-node\setup.ps1 -GatewayUrl http://gw:8090 ... -NoStart` | exit 2 (http refused); same for a wrong `-PubKey` (exit 4 with the live gateway) and a wrong `-Pin` (exit 4) |
| 2 | `... -Token abc` | exit 1, token not accepted on the command line |
| 3 | `-Sandbox dev-core-ubi9,dev-core-ubi9`, `-Sandbox dev-core-debian12,base`, `-Sandbox dev-core-debian12,evil`, `-Sandbox a,b -SandboxImage x/y:1`, `-Lang rust -Sandbox dev-core-ubi9` | each exits 1 or 2 with a one-line message, no files written |
| 4 | Single node: `-TokenFile ... -Name pc-test -Force` (no sandbox) | exit 0; `docker compose ps` shows `p2p-node` and `ollama` running; `secrets` ACL has one rule and no inheritance; token not in `.env`; the gateway lists `pc-test-<6 hex>` |
| 5 | Approve it on the gateway, send a chat | the answer comes back; revoke, the next chat is 503 |
| 6 | `docker compose down`, then `-Preset dev-all -Name pc-test -Force` | exit 0; `docker compose ps` lists `ollama` and six more services running (`p2p-node`, `sandbox`, `p2p-node-ubi9`, `sandbox-ubi9`, `p2p-node-ubuntu2604`, `sandbox-ubuntu2604`) |
| 7 | `docker compose exec sandbox-ubi9 python3 -c "import os;print(os.listdir('/sys/class/net'))"` for each runner | only `lo` |
| 8 | Gateway `GET /v1/admin/nodes/attached` | three nodes `pc-test-debian12-...`, `pc-test-ubi9-...`, `pc-test-ubuntu2604-...` with three different peer ids |
| 9 | Approve all three; `POST /v1/runs` with `"requirements": {"distro": "rhel"}`, then `"ubuntu"`, then `"debian"`, each running `cat /etc/os-release` | each run's output names the matching OS, and `requirements` for an OS not started is 503 |
| 10 | Run steps 4 to 9 again in the other PowerShell edition | same results |

Record the date, Windows and Docker versions, PowerShell edition, commit and each result in `STATUS.md`, tick the two Windows items in `docs/MASTER-TODO.md` section 1, and add a row to the Verification section of [commands/peer-node-setup.md](../commands/peer-node-setup.md).

## Security of the test

* Fresh secrets and a test CA; never a production token. Never switch off certificate verification to get past a failure; record it.
* Do not run it in your own repository folder or beside your running dev stack.

## Rollback

`docker compose down -v` in `deploy\peer-node` removes containers, volumes and the node identities; delete the folder (it holds the test token).

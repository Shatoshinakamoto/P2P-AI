# Desktop Commander upstream, opt-in: the real server in its own runner image

Added 2026-11-14 (toolkit `dc-upstream` 0.1.0). Code: `P2P-AI-Gateways/Go/internal/gateway/desktop_commander_tools.go`,
`deploy/desktop-commander/`, `deploy/Dockerfile.sandbox.desktop-commander-debian12`. Decision of the card "Bundle the
real Desktop Commander, or give the same tools from our own code?" (asked 2026-11-12, settled 2026-11-14 with the
recommended option, "ours now, upstream opt-in later", after Pheonix asked every waiting thread to keep moving).

## 1. Overview

There are two ways to give a model Desktop Commander's tools:

| | `desktop-commander` bundle (default) | `dc-upstream` toolkit (this page, opt-in) |
|---|---|---|
| What runs | this network's own sandbox tools under Desktop Commander's names ([tool-bundles.md](tool-bundles.md) 1.1) | the real upstream server, `@wonderwhy-er/desktop-commander` 0.3.1 |
| Tools | 16: terminal, process and file tools, read and write | 4, read only: `dc_read_file`, `dc_list_directory`, `dc_get_file_info`, `dc_search` |
| Extra on the node | nothing | the `desktop-commander-debian12` runner image: 630 npm packages, about 280 MB |
| Gain | | the upstream readers: PDF, Word (`.docx`) and Excel (`.xlsx`) files as text; ripgrep search |

The upstream server's write, process, settings, telemetry and feedback tools are not reachable. Writes and processes
stay with the bundle's own tools, which keep their approvals.

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -->|dc_read_file path| G[gateway]
  G -->|run_job: desktop-commander read_file JSON| N[volunteer node]
  N -->|Unix socket| R[runner, desktop-commander-debian12]
  R -->|fixed client| C[desktop-commander]
  C -->|stdio JSON-RPC, tool list pinned| S[upstream server 0.3.1]
  S -->|reads| W[(snapshot of the copy)]
```

1. The gateway checks the call like every sandbox tool (editor role, `GATEWAY_EXEC`, argument allow-list, workspace
   paths), then builds one fixed step: `desktop-commander <tool> <json>`. The JSON is marshalled from checked values only.
2. It sends the step only when the copy's runner lists the javascript tool `desktop-commander` in its capability record
   (`deploy/probe-platform.sh` lists it when the program exists). Otherwise the call is `409 tool_unavailable`.
3. The runner runs the step on a snapshot of the copy, with no network, as UID 10002, confined to the snapshot.
4. The client (`deploy/desktop-commander/desktop-commander-call.py`) checks the arguments again, resolves every path
   inside the snapshot (symbolic links followed), writes the server's settings into a private HOME (telemetry off,
   `allowedDirectories` the snapshot), starts the server, and compares the SHA-256 of the server's tool list (names and
   input schemas) with the digest reviewed at build time. It calls one tool, prints its text and stops the server's
   process group. `dc_search` runs `start_search` and reads the results until the search is complete.
5. The gateway returns the output as a `workspace.tool_result` with `untrusted: true`.

The client's exit codes: 0 answered, 1 the tool answered with an error, 2 bad arguments, 3 the tool list is not the
reviewed one, 4 the server failed or timed out.

## 3. How it is secure

Threat model: the server and its packages are third-party code (supply chain); the project's files and file names
are untrusted; the model's arguments are untrusted.

| Threat | Control | Reference |
|---|---|---|
| A changed or malicious package | lockfile with integrity hashes, `npm ci`, resolved as of 2026-11-02 12:00Z, security overrides ([desktop-commander-pin.md](../files/desktop-commander-pin.md)) | CWE-494, SLSA, NIST SP 800-161 |
| Install scripts (telemetry, browser download) | `npm ci --ignore-scripts` | CWE-829 |
| A server update that changes its tools ("rug pull", tool poisoning) | tool-list digest checked at build (`--network=none`) and at every call | OWASP LLM03, CWE-494 |
| The server writes, runs programs or changes its settings | only four read tools are mapped; the client refuses every other name | NIST CM-7 |
| Usage reporting, feature-flag fetches | telemetry off in the settings file; the runner has no network | CWE-200 |
| Path traversal, links out of the snapshot | gateway workspace paths, then the client's real-path check, then the server's `allowedDirectories` | CWE-22, CWE-59 |
| A URL read | `isUrl` is never sent as true; the argument is not offered | CWE-918 |
| Option or JSON injection | typed values only; one argv entry, never a shell string | CWE-78, CWE-88, CWE-20 |
| Oversized input or output | bounds on every argument, 50 s deadline, 1 MiB output, the runner's limits | CWE-400, CWE-770 |
| A hostile document attacks a parser | the parsers run inside the runner (no network, read-only root, no capabilities, UID 10002, limits) | NIST SC-39 |
| The answer steers the model | untrusted data, self-reported | OWASP LLM01 |

Accepted risk: `zod` 3.25.76 carries GHSA-mrhx-c7xc-m3w5 (high, CVSS 7.5, memory exhaustion while validating
oversized constrained collections). No 3.x release fixes it, and overriding zod 4 empties the server's input schemas
(tested 2026-11-14). The gateway and the client bound every argument before the server sees it, so no caller can send an
oversized collection, and the runner's memory limit caps the job. Recorded in [SECURITY-LOG](../SECURITY-LOG.md).

Following these standards does not by itself make a system compliant; formal compliance needs an assessment.

## 4. How to use it

On a Linux volunteer host:

```bash
# Build and start the runner with the opt-in image (alone, like dev-web)
deploy/peer-node/setup.sh --sandbox desktop-commander-debian12 ...
# or with the main compose file
SANDBOX_TOOLKIT=desktop-commander-debian12 docker compose -f deploy/compose.yml --profile sandbox build sandbox
```

On the gateway, `GATEWAY_EXEC` must allow the key (as for every sandbox tool). Then, on a project copied to that node:

```bash
curl -s -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$PID/workspace/tools/dc_read_file" \
  -d '{"arguments": {"path": "docs/report.pdf"}}'
curl -s -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$PID/workspace/tools/dc_search" \
  -d '{"arguments": {"pattern": "TODO", "file_pattern": "*.py"}}'
```

In an agent run, name the tools: `{"tools": ["dc_read_file", "dc_search"]}`. They are read class (no approval).

| Tool | Arguments |
|---|---|
| `dc_read_file` | `path` (required), `offset` (-100000..10000000, default 0; negative from the end), `length` (1..5000, default 1000), `sheet` (Excel, up to 128 bytes) |
| `dc_list_directory` | `path` (default the root), `depth` (1..5, default 2) |
| `dc_get_file_info` | `path` (required; `""` is the root) |
| `dc_search` | `pattern` (required, up to 256 bytes), `path`, `search_type` (`content` default, or `files`), `file_pattern` (glob), `ignore_case` (default true), `literal` (default false), `max_results` (1..200, default 50) |

`setup.ps1` (Windows) does not offer the image yet; the tools are Linux only.

## 5. Dependencies

| Name | Version | Purpose | Check |
|---|---|---|---|
| `@wonderwhy-er/desktop-commander` | 0.3.1 (MIT) | the upstream server | `npm audit` 2026-11-14: 2 high, both zod (accepted risk above); 0 moderate after the overrides. 0.3.2 and 0.3.3 still pin zod 3 |
| its tree | 630 packages, lockfile | PDF, Office and Markdown readers, MCP SDK, ripgrep | [2026-11-14_124520Z_desktop-commander-deps_a708aea](../../HistoryTest/runs/2026-11-14_124520Z_desktop-commander-deps_a708aea/RUN.md) |
| Node.js | 22 (the dev-core image's) | runs the server | as in [dev-images.md](dev-images.md) |

No Go or Python dependency was added: the gateway code and the client use the standard library only.

## 6. Limitations and known risks

- Linux only, one image (Debian 12); not in the signed release set yet (built locally).
- Read only. A write or a process through the upstream server would need approvals and a kept copy; use the bundle.
- One server start per call (about 1.4 s); the server cannot keep state between calls.
- The distribution and the tool in a runner's record are the runner's claim; a runner that lies gets a job that fails.
- The runner's own `.tmp` folder appears in `dc_list_directory` (the server's private HOME inside it is hidden).
- The release image itself has not been built in the cloud container (its dev-core part needs pip behind the proxy);
  the checks used a TEST ONLY stand-in with the same Desktop Commander layers. Build it on a Linux host and run
  `scripts/desktop_commander_stack_e2e.py` with its default image.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `409 tool_unavailable` "does not have this tool's program" | the copy is on a runner without the image; copy the project to a node with `desktop-commander-debian12` |
| exit code 3 "tool list is not the reviewed one" | the server in the image is not the reviewed one; rebuild from the committed lockfile |
| build fails at the digest step | the lockfile changed the server; review the new tool list and move `DC_TOOLS_SHA256` together with it |
| exit code 4 | the server did not answer within 50 s or stopped; check the runner's memory limit |
| a PDF read answers "still loading" | only if the call's deadline ran out first; call again |

## 8. Test evidence

- Gateway module with the new tools (`TestDesktopCommanderTools*`: deny on a runner without the server, the fixed
  step and its JSON for each tool, 17 hostile argument sets refused before any job, read class):
  [2026-11-14_124245Z_gateway-go_a708aea](../../HistoryTest/runs/2026-11-14_124245Z_gateway-go_a708aea/RUN.md) (pass).
- Client unit tests (allow-list, bounds, symbolic link out of the workspace, digest):
  [2026-11-14_124414Z_desktop-commander-client_a708aea](../../HistoryTest/runs/2026-11-14_124414Z_desktop-commander-client_a708aea/RUN.md) (pass, 6 tests).
- Real stack (Go gateway, Go node, hardened runner of a TEST ONLY stand-in image):
  [2026-11-14_124428Z_desktop-commander_a708aea](../../HistoryTest/runs/2026-11-14_124428Z_desktop-commander_a708aea/RUN.md) (pass, 17 of 17).
- Supply chain: [2026-11-14_124507Z_desktop-commander-deps_a708aea](../../HistoryTest/runs/2026-11-14_124507Z_desktop-commander-deps_a708aea/RUN.md)
  (fail: npm audit's exit code on the accepted zod finding stopped the script) and
  [2026-11-14_124520Z_desktop-commander-deps_a708aea](../../HistoryTest/runs/2026-11-14_124520Z_desktop-commander-deps_a708aea/RUN.md) (complete).
- Not run yet: the release image on a Linux host.

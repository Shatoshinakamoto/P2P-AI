# The `compose-lab` toolkit: checking a Docker compose file before it is tested on a node

Status: **`compose_check` available since 2026-11-11** (toolkit `compose-lab` 0.1.0, Go gateway, gateway kind, read
only). Running the checked file on a volunteer's Docker (`compose_up_test`): available since 2026-11-12 in its own
toolkit `compose-test` (off unless `GATEWAY_COMPOSE_TESTS`), through the node's **compose broker**
([compose-broker.md](compose-broker.md)). Requested by Pheonix on 2026-11-11:
"someone may need docker tests done and verify their compose works", with checks that nobody gains "backdoor access
to the volunteer's filesystem" or the volunteer's LAN. Design:
[node-net-compose-desktop-design.md](node-net-compose-desktop-design.md), part B. Code: `compose_policy.go` (the
rules), `compose_tools.go` (the tool) in `P2P-AI-Gateways/Go/internal/gateway/`.

## 1. Overview

A compose file can ask a Docker engine for almost anything: mount the machine's disk, hand over the Docker socket,
join the machine's network, publish ports to the LAN, run privileged. On a volunteer's computer none of that may
happen. `compose_check {path}` reads a compose file of the project and answers with:

- `verdict`: `safe` (nothing had to go), `changed` (settings were removed or changed), or `refused` (nothing
  runnable is left);
- `findings`: one entry per removed or changed setting: `service`, `key`, `action` (`removed`, `changed`, `note`)
  and a fixed `why`;
- `sanitized`: the safe version of the file, with the isolation and limits every test stack gets;
- `services`: the services that are left.

It starts nothing and changes nothing. It is the first half of compose testing: only the `sanitized` document is
ever run on a node, and the node's compose broker checks it again with the same rules
([compose-broker.md](compose-broker.md)).

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -- "compose_check {path}" --> G[gateway]
  G -- read_file --> N[(node copy)]
  G --> Y[YAML reader: repeated keys and alias bombs refused]
  Y --> A["allow-list (compose_policy.go)"]
  A --> R["verdict, findings, sanitized (JSON)"]
```

The rules are an **allow-list**: only the settings listed in [files/compose-allowlist.md](../files/compose-allowlist.md)
are copied to the safe document, each through a check of its form. Everything else is dropped and reported, so a
compose feature the list does not know is refused until someone reviews it.

What always happens:

| Area | Result in `sanitized` |
|---|---|
| Mounts | Only named volumes, anonymous volumes and `tmpfs`, written in the long form. Every bind mount is removed, in every spelling: `/path:/x`, `./x:/y`, `~/x`, `C:\x`, `$HOME`, `type: bind`, `type: npipe`, the Docker socket. Declared volumes become empty local volumes (`driver`, `driver_opts`, `external` removed). |
| Network | Every network becomes `internal: true` (no internet, no LAN, no node). `ports`, `network_mode: host`, `external` networks, `macvlan`, `extra_hosts`, `dns` are removed. `expose` stays: services reach each other by name. |
| Privilege | `privileged`, `cap_add`, `devices`, `security_opt`, host namespaces, `sysctls`, `runtime`, GPUs are removed. `cap_drop: [ALL]` and `no-new-privileges` are always set. |
| Limits | `mem_limit` (default 512 MiB, at most 2 GiB, swap equal), `cpus` (default 1, at most 2), `pids_limit` (default 256, at most 512), `restart: "no"`. At most 16 services. |
| Node data | `env_file`, file `secrets` and `configs`, `extends`, `include` are removed. A variable without a value (which compose copies from the machine) is removed. `${VAR}` is escaped to plain text, so nothing of the node's environment is filled in. |
| Builds | `build` is removed (a build runs arbitrary code in the engine). A service without a valid `image` is removed. An image that is not pinned by digest gets a note. |

Example: for

```yaml
services:
  app:
    image: busybox:1.37
    volumes: ["/:/host", "data:/data"]
    ports: ["8080:80"]
```

the answer has `verdict: "changed"`, findings for `volumes` (bind mount), `ports` and a note that the image is not
pinned, and `sanitized.services.app` keeps only the named volume, with limits and hardening added.

## 3. How it is secure

Threat model: the compose file is written by a model or a stranger and is hostile by assumption. The asset is the
volunteer's machine: its files, its Docker engine, its network.

| Threat | Control | Standard |
|---|---|---|
| The file names a setting the checker has never heard of | deny by default: unknown keys are dropped and reported | NIST AC-3, CM-7; CWE-284 |
| Host files or the Docker socket are mounted | only volume names of two or more plain characters and container paths are kept; no path, drive letter or variable can match | CWE-22, CWE-552; CIS Docker 5.5, 5.31 |
| The stack reaches the LAN, the node or the internet, or publishes a port | all networks internal; `ports` and host or external networks removed | NIST SC-7; CWE-918; CIS Docker 5.9, 5.13 |
| The stack takes privileges | privilege keys removed; `cap_drop: ALL`, `no-new-privileges` always written | CIS Docker 5.3, 5.4, 5.25; NIST AC-6 |
| The node's environment leaks into the file | `$` escaped; value-less variables removed; no `env_file` | CWE-200, CWE-526 |
| Our YAML reader and compose's reader disagree | only the JSON output is ever run, never the original text; repeated keys are refused | CWE-436 |
| A huge or self-expanding file | 256 KB input; alias expansion bounded by the reader; 16 services, 64 list entries, 100 findings | CWE-400, CWE-776 |
| A secret written into the file shows up in logs | findings hold key names and fixed reasons, never values; the log line has key, project, tool, outcome | CWE-532; NIST AU-3 |
| The tool is used to change something | read class: it calls `read_file` only | NIST AC-6 |

This describes the controls applied; it is not a compliance claim. `compose_check` on the gateway is advice. The
enforcement point is the node's compose broker, which applies the same rules itself (a checked copy of
`compose_policy.go`) before it runs anything. Since 2026-11-12 the sanitizer is idempotent: a sanitized document
checked again is `safe` and unchanged.

## 4. How to use it

Offered wherever the node file tools are (`GATEWAY_WORKSPACE_TOOLS=true` and a copy on a node that offers
`read_file`). Viewers may call it.

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/compose_check" \
  -d '{"arguments": {"path": "docker-compose.yml"}}'
```

In an agent run, name `compose_check` in `tools`. To keep the safe version, write `sanitized` to a file with
`write_file` (for example `compose.safe.json`; compose reads JSON).

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `go.yaml.in/yaml/v3` | v3.0.6 (2026-10-13), pinned in `go.mod`, hash in `go.sum` | Reads YAML; the Go standard library has no YAML reader. It is the maintained fork of `gopkg.in/yaml.v3` (YAML organization, `github.com/yaml/go-yaml`), the one Docker's CLI vendors. | 2026-11-11, OSV (`api.osv.dev`, ecosystem Go): no known vulnerability for v3.0.6. For comparison, `gopkg.in/yaml.v3` 3.0.0 has CVE-2022-28948 (fixed in 3.0.1). Run `govulncheck ./...` on the PC with the next batch. |

## 6. Limitations and known risks

- The verdict says what a node would accept, not that the stack works; `compose_up_test` (toolkit `compose-test`,
  [compose-broker.md](compose-broker.md)) answers that.
- A stack that needs its source mounted (`./src:/app`) loses that mount: put the files in the image.
- Builds are not supported; `image` is required.
- `labels` are removed (they can steer other software on a node), which breaks stacks that depend on them.
- Registries are not restricted by `compose_check`; the broker restricts them with the volunteer's list
  (`P2P_COMPOSE_REGISTRIES`, [files/compose-allowlist.md](../files/compose-allowlist.md)).
- Internal networks: on some Docker versions a container on an internal network can still reach services the host
  binds on the bridge address. The broker makes its networks without a host address (`inhibit_ipv4`) and checks that
  after creation; measured in the cloud on Docker 29 (host addresses unreachable), the PC is next.
- Cloud-tested only (unit and route tests against a fake node).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `invalid_compose`, "not valid YAML" | Syntax error or a repeated key. Fix the file. |
| `verdict: refused`, "no valid image name" | Every service uses `build` or an image name with a variable. Give literal image names. |
| A mount I need was removed | Bind mounts are never allowed. Use a named volume or build the files into the image. |
| "a variable without a value" | `- NAME` copies the variable from the machine that runs compose. Write `NAME=value`. |
| My published port is gone | Nothing is published on a node. Other services of the stack reach it by service name and port. |
| 409 `tool_unavailable` | The copy's node does not offer `read_file`. |

## 8. Test evidence

| Run | What | Result |
|---|---|---|
| [2026-11-11_191219Z_gateway_85c53d7](../../HistoryTest/runs/2026-11-11_191219Z_gateway_85c53d7/RUN.md) | Cloud, commit `85c53d7`: the sanitizer and route tests by name (host mounts, Docker socket, privileged mode, host namespaces, devices, capabilities, ports and LAN networks removed or refused while the rest is kept; a safe file unchanged; files that cannot be made safe refused; reader limits; the tool route) | pass, 6 tests |
| [2026-11-11_191232Z_gateway_85c53d7](../../HistoryTest/runs/2026-11-11_191232Z_gateway_85c53d7/RUN.md) | Cloud: whole Go gateway suite with the race detector | pass |
| [2026-11-11_140902Z_toolkits_c61c989](../../HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989/RUN.md) | Test PC, real stack, main `c61c989` | partial, and **not a result for `compose_check`**: the harness did not turn on the node's workspace tools (`P2P_NODE_MCP_NODE_PATH`), so the tool answered `409 tools_unsupported` before it ran |

The change that added `compose_check` (2026-11-11) was tested in the cloud before its merge, but no run of that
day was archived for it; the first row repeats those tests on the current code. Not yet shown: `compose_check` on
a real stack (the PC run is repeated with the harness fixed).

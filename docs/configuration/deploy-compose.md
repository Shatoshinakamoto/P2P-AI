# `deploy/compose.yml` (integration test stack)

## Location, format and loading

* **File:** `deploy/compose.yml`. Compose Specification (YAML), project name `p2p-ai-integration`.
* **Used by:** `deploy/smoke.py` runs ([commands/compose-smoke.md](../commands/compose-smoke.md)), the Docker test
  matrix on the maintainer's PC (`run_deploy.py` with an ephemeral-ports override), and developers testing one node
  language against the Go gateway.
* **Precedence:** values in the file win over image defaults. `${VAR}` is filled from the shell, then from the file
  given with `--env-file` (normally `deploy/.env`, written by `python deploy/generate_env.py`; never commit it).
  `${VAR:?message}` makes a variable required, `${VAR:-x}` gives a default.
* **Reload:** `docker compose -f deploy/compose.yml --env-file deploy/.env up -d --build <service>` recreates a changed
  service. Environment changes need a recreate, not a restart.
* **Real Ollama instead of the mock:** add `-f deploy/compose.ollama.yml` (and `deploy/gpu/nvidia.yml` or `amd.yml`); see [../tutorials/gpu-ollama.md](../tutorials/gpu-ollama.md). Quit any Ollama running outside Docker first: it can clash on port 11434 and GPU memory.
* **Purpose:** a **development and integration** stack: Go gateway, one node, a mock Ollama, and optionally the
  sandbox runner. CPU only. Not a public or volunteer deployment: use
  [peer-node-compose.md](peer-node-compose.md) for a compute supplier and `deploy/gateway/compose.yml` for a public
  gateway.

```sh
python deploy/generate_env.py
docker compose -f deploy/compose.yml --env-file deploy/.env up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile test run --rm smoke
```

## Variables

| Variable | Type | Default | Required | Used by | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_ADMIN_KEY` | secret string | none | yes | gateway, smoke | Admin bearer key, at least 16 characters (the gateway refuses shorter). From `generate_env.py` or a secrets manager (CWE-798) |
| `GATEWAY_ENROLL_TOKEN` | secret string | none | yes | gateway, node | Token a node must present to attach. The node's entrypoint moves it to an owner-only tmpfs file. **INSECURE, DEV ONLY:** `docker inspect` shows it in the node's environment (CWE-526); production uses a secret file |
| `GATEWAY_SIGNING_KEY` | secret string | none | yes | gateway | HMAC key for HTTP-registered nodes (not used by attached nodes) |
| `GATEWAY_NODE_REQUIRE_APPROVAL` | `true`, `false` | `false` | no | gateway, smoke | `true`: the node gets no work until approved; the smoke then tests approval ([features/node-approval.md](../features/node-approval.md)) |
| `GATEWAY_EXEC` | `off`, `admin`, `all` | `off` | no | gateway | Who may call `POST /v1/runs` ([features/sandbox-runner.md](../features/sandbox-runner.md)). `off` answers 404. Secure value: `off`, or `admin` outside a test |
| `GATEWAY_WORKSPACE_SYNC` | `true`, `false` | `false` | no | gateway | Copy projects to the attached Go node ([features/node-workspace-sync.md](../features/node-workspace-sync.md)). Secure value: `false` unless projects are copied to nodes (NIST CM-7) |
| `GATEWAY_WORKSPACE_TOOLS` | `true`, `false` | `false` | no | gateway | Workspace tools on a project's node copy; needs `GATEWAY_WORKSPACE_SYNC`. The sandbox tools (`run_command`, `run_tests`, git) also need `GATEWAY_EXEC` and the `sandbox` profile ([features/sandbox-workspace-tools.md](../features/sandbox-workspace-tools.md)). Secure value: `false` unless used |
| `GATEWAY_RUN_PROBE` | `on`, `off` | `on` | no | gateway | With runs on, probe each runner's claimed toolchains and match run `requirements` only on what the probe confirmed ([features/probe-jobs.md](../features/probe-jobs.md)). `off` matches the self-reported record. Secure value: `on` (CWE-345) |
| `GATEWAY_TOOLCHAIN_MANIFEST_FILE` | path | empty | no | gateway | Signed toolchain manifest; with `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE` (the release `cosign.pub`) and an optional `GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE` it raises probed runners with a listed image digest to the level `manifest` ([features/toolchain-manifests.md](../features/toolchain-manifests.md)). Not passed by this test stack; set it in `.env` for a gateway that should use it. Secure value: set, with the key pinned from a trusted source (CWE-347) |
| `NODE_LANG` | `python`, `go`, `rust`, `typescript`, `cpp` | `python` | no | node | Which node image to build and run (`deploy/Dockerfile.node.<lang>`). The sandbox needs `go` |
| `P2P_MODEL` | model tag | `mock-model:1b` | no | mock-ollama, node, smoke | The model the mock serves and the node allows |
| `P2P_NODE_PLATFORM` | `auto`, `off`, absolute path | `auto` | no | node | Capability record v1 ([features/peer-capabilities.md](../features/peer-capabilities.md)); a routing hint only |
| `P2P_NODE_MAX_CPU_UTIL_PCT` | 1-100 | `100` | no | node | The node's overload threshold. 100 here because image builds share the host; real nodes keep 95 |
| `P2P_NODE_RAM_GB` | number | `4` | no | node | RAM the node advertises for models. The models run in the mock Ollama, not in the node's 512 MiB container, so the node must not report its own limit (the gateway would then size every model as too big and answer 503). Real stacks report the Ollama host's memory |
| `P2P_NODE_SANDBOX_SOCKET` | absolute path | empty | no | node | Empty: the node refuses `run_job`. With the `sandbox` profile and `NODE_LANG=go`, `python`, `typescript` or `rust`: `/run/p2p-sandbox/sandbox.sock`. The entrypoint refuses it for `cpp` |
| `SANDBOX_TOOLKIT` | empty, `dev-core-debian12`, `dev-core-ubi9`, `dev-core-ubuntu2604` | empty | no | sandbox | Which runner image the `sandbox` service builds: empty is `deploy/Dockerfile.sandbox` (sh, coreutils, Python 3.13); a name is `deploy/Dockerfile.sandbox.<name>` with git, gcc/g++/make, Python with pytest and Node.js ([features/dev-images.md](../features/dev-images.md)). Tools only: the isolation is the same. A name with no Dockerfile fails the build |
| `SMOKE_SANDBOX` | `0`, `1` | `0` | no | smoke | `1` runs the `/v1/runs` checks (needs `NODE_LANG=go`, `python`, `typescript` or `rust`, `GATEWAY_EXEC` and `P2P_NODE_SANDBOX_SOCKET` above) |
| `SMOKE_SANDBOX_NO_INPUTS` | `0`, `1` | `0` | no | smoke | `1` (with `SMOKE_SANDBOX=1`) when the node does not download run inputs by reference (`NODE_LANG=python`, `typescript` or `rust`): the inputs check then expects `503` for a run with inputs instead of running it |
| `SMOKE_SANDBOX_DEV_CORE` | `0`, `1` | `0` | no | smoke | `1` also runs the dev-core checks: C and C++ through make, Node.js, pytest and git in one job, and routing by requirements. Needs a `dev-core-*` `SANDBOX_TOOLKIT` |
| `SMOKE_WORKSPACE_TOOLS` | `0`, `1` | `0` | no | smoke | `1` (with `SMOKE_SANDBOX=1`, `GATEWAY_WORKSPACE_SYNC=true`, `GATEWAY_WORKSPACE_TOOLS=true`) copies a project to the node and checks the sandbox workspace tools: the copy's files, writes that stay in the sandbox, no network, the project's tests, argv only, editors only |

No value in this file is a real secret: the three required secrets come from `deploy/.env`, which `generate_env.py`
fills with random values. Rotate them if the file is ever shared.

## Services

### Shared hardening (`x-hardening`, used by `mock-ollama`, `gateway`, `node`, `smoke`)

| Key | Value | Security effect |
|---|---|---|
| `cap_drop` | `[ALL]` | No Linux capabilities (CIS Docker 5.3) |
| `security_opt` | `no-new-privileges:true` | setuid files cannot raise privileges (CIS Docker 5.25) |
| `read_only` | `true` | Immutable root filesystem (CIS Docker 5.12) |
| `tmpfs` | `/tmp` | Scratch space that never reaches disk |
| `restart` | `"no"` | A test stack: a crash stays visible |
| `networks` | `[p2p]` | One private bridge network; only the gateway API port is published, on loopback |

Each service also has its own resource limits (CIS Docker 5.10, 5.11, 5.28; NIST SC-5), checked by
`scripts/compose-hardening-check.py` ([commands/compose-hardening-check.md](../commands/compose-hardening-check.md)):

| Service | `mem_limit` (= `memswap_limit`) | `cpus` | `pids_limit` |
|---|---|---|---|
| `mock-ollama` | 128m | 1 | 64 |
| `gateway` | 512m | 2 | 256 |
| `node` | 512m | no cap | 256 |
| `smoke` | 256m | 1 | 64 |
| `sandbox` | 1g | 2 | 256 |

### `gateway`

Go gateway image (`deploy/Dockerfile.gateway`). Listens on 8080 (API, published as `127.0.0.1:8080`) and 8090 (node
attachment, not published). Keeps its node-signing key on `gateway_data` and writes only the public key to
`gateway_pub`. `GATEWAY_P2P_ONLY=true` (it never talks to Ollama itself) and `GATEWAY_ALLOW_PRIVATE_NODES=false`
(SSRF guard). **INSECURE, DEV ONLY:** `GATEWAY_ALLOW_INSECURE_HTTP=true`, plaintext on the private network; use TLS for
anything reachable from other hosts. Healthy once `/health` answers.

### `node`

The node of `NODE_LANG`. Waits for a healthy gateway and mock Ollama, and for a healthy `sandbox` when that profile is
on (`required: false`, so it is skipped otherwise). Volumes: `gateway_pub` read-only at `/keys`, `node_data` at `/data`
(its identity key), `sandbox_sock` **read-only** at `/run/p2p-sandbox` (it can connect to the socket but cannot create
or remove files there).

### `mock-ollama`

A test-only Ollama stand-in (`deploy/mock_ollama.py`) that serves `P2P_MODEL`.

### `smoke` (profile `test`)

Runs `deploy/smoke.py` once against the gateway ([commands/compose-smoke.md](../commands/compose-smoke.md)).

### `sandbox` (profile `sandbox`)

The `p2psandbox` runner (`deploy/Dockerfile.sandbox`, or `deploy/Dockerfile.sandbox.<SANDBOX_TOOLKIT>` for a dev-core
image; [commands/p2psandbox.md](../commands/p2psandbox.md), [features/dev-images.md](../features/dev-images.md)). The
image is tagged `p2p-ai/sandbox:<SANDBOX_TOOLKIT>` (`p2p-ai/sandbox:dev` for the base). Every key below is part of the
isolation; do not remove any of them.

| Key | Value | Security effect |
|---|---|---|
| `network_mode` | `none` | No network interface but loopback; the runner also checks this and refuses to start otherwise (NIST SC-7) |
| `cap_drop` | `[ALL]` | No capabilities (CIS Docker 5.3) |
| `security_opt` | `no-new-privileges:true` | No privilege gain through setuid (CIS Docker 5.25). Docker's default seccomp profile stays on: never add `seccomp=unconfined` (CIS Docker 5.21) |
| `read_only` | `true` | Jobs cannot change the image's files (CIS Docker 5.12) |
| `user` | `"10002:10001"` | Not root, and not the node's UID 10001; the shared group lets the node use the 0660 socket (CWE-250) |
| `init` | `false` | The runner must be PID 1 to kill leftover job processes; it refuses to start otherwise |
| `pids_limit` | `256` | Fork-bomb bound for the whole container (CIS Docker 5.28) |
| `mem_limit`, `memswap_limit` | `1g` | Memory bound, no extra swap (CIS Docker 5.10) |
| `cpus` | `2` | CPU bound (CIS Docker 5.11) |
| `ulimits.core` | `0` | No core dumps (they could hold job data) |
| `tmpfs /work` | `rw,exec,nosuid,nodev,size=512m,uid=10002,gid=10001,mode=0700` | Job workspaces in memory, size-bounded. `exec` is written out because Docker mounts a tmpfs `noexec` by default, which would stop a job from running a program it compiled. `nosuid` and `nodev` stay |
| `tmpfs /tmp` | `rw,nosuid,nodev,noexec,size=16m,...,mode=0700` | Small scratch space; jobs use the workspace's own `.tmp` |
| `environment` | `P2P_SANDBOX_GATEWAY_ID: p2p-gateway`, `P2P_SANDBOX_GATEWAY_PUBKEY_FILE: /keys/gateway_public_key_hex` | The gateway whose signature the runner accepts |
| `volumes` | `gateway_pub:/keys:ro`, `sandbox_sock:/run/p2p-sandbox` | The public key (read-only) and the socket directory |
| `healthcheck` | Python connects to the socket every 3 s | Healthy once the runner serves |
| `restart` | `"no"` | Exit 3 (socket replaced by a job) stays visible in a test run. A production deployment restarts it |

## Networks

`p2p`: one bridge network for `mock-ollama`, `gateway`, `node` and `smoke`. The sandbox is on no network.

## Volumes

| Volume | Holds | Notes |
|---|---|---|
| `gateway_data` | The gateway's node-signing key (owner-only) and state | Secret key material: never mount it into another service |
| `gateway_pub` | `gateway_public_key_hex`, public | Read-only in the node and the sandbox |
| `node_data` | The node's identity key | Owner-only file inside |
| `sandbox_sock` | The runner's socket | `driver_opts`: tmpfs, `size=1m,uid=10002,gid=10001,mode=0750`: owned by the runner, searchable by the node's group, nobody else |

## Example: test the sandbox runner

```sh
export NODE_LANG=go GATEWAY_EXEC=all P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock SMOKE_SANDBOX=1
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test down -v
```

To also test the sandbox workspace tools on a project copy, add
`GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true SMOKE_WORKSPACE_TOOLS=1` to the `export` line.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `required variable GATEWAY_ADMIN_KEY is missing` | Run `python deploy/generate_env.py` and pass `--env-file deploy/.env` |
| `sandbox` exits 2 | Read `docker compose logs sandbox`: usually the network check (keep `network_mode: none`) or an `init: true` override |
| Node exits 2 "not supported by the C++ node" | `P2P_NODE_SANDBOX_SOCKET` is set with `NODE_LANG=cpp` |
| Smoke `/v1/runs` checks get 404 | `GATEWAY_EXEC` was not passed to the gateway (export it before `up`) |

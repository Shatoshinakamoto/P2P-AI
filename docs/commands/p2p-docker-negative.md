# Negative Docker test (`scripts/p2p.py docker-negative`)

## Purpose
Shows in Docker that forged, replayed or disallowed traffic is refused on both sides of the node port, and that a node that goes stale cannot hold a user's request:

```mermaid
flowchart LR
  R[rogue-gateway<br/>test only] -- "forged and disallowed commands" --> N[node under test]
  N --> M[(mock-ollama)]
  S[smoke-negative] -. "GET /rogue/report" .-> R
  S -. "GET /mock/stats" .-> M
  S -- "rogue node: bad hellos, forged and replayed auth, stale node" --> G[real gateway]
```

It has three parts:
* **Node side.** The node under test (any of the five languages) attaches to a test-only rogue gateway (`deploy/rogue_gateway.py`) instead of the real one. The rogue holds the key the node trusts and sends it forged and disallowed commands. The node must refuse each one with the right code. It must still serve two valid jobs, and only those two may reach its Ollama.
* **Gateway side.** The smoke acts as a rogue node against the real gateway's node port. A missing or wrong enrollment token, a peer id that does not match the key, an auth signed by another key, a replayed auth and a made-up session token must all be refused.
* **Stale node.** A node attaches, polls once and then goes silent. A job sent to it must fail within the heartbeat timeout, the node must then be shown offline, and the next request must fail at once. A model no node offers must be refused.

This covers the NEXT_TODO P0.2 negative item and MASTER-TODO section 2 "Negative tests in Docker". The Ollama is the test-only mock, so the test needs no model download.

Files:
* `deploy/compose.negative.yml`, the overlay on `deploy/compose.yml` ([configuration/compose-negative.md](../configuration/compose-negative.md));
* `deploy/rogue_gateway.py`, the rogue gateway (test only, described below);
* `deploy/smoke_negative.py`, the checks;
* `scripts/p2p.py`, function `docker_negative`, the runner.

## Synopsis
```
python scripts/p2p.py docker-negative [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]
bash scripts/p2p.sh docker-negative [--node-lang LANG] [--no-build] [--keep] [--report FILE] [--logs DIR]     # Linux/macOS wrapper
```

## Privileges
The same as [p2p-docker-multi.md](p2p-docker-multi.md):
* a user who can run Docker;
* every container non-root, with all capabilities dropped, `no-new-privileges`, a read-only root, a tmpfs `/tmp` and resource limits;
* no internet access once the images are built.

## Options

| Option | Type | Default | Allowed values | What it does and its security effect |
|---|---|---|---|---|
| `--node-lang` | string | `python` | `python`, `go`, `rust`, `typescript`, `cpp` | The node implementation under test (`deploy/Dockerfile.node.<lang>`, image `p2p-ai/node:<lang>`). Allow-listed because it becomes part of a Dockerfile path and an image tag (CWE-22, CWE-73). |
| `--no-build` | flag | off | | Use the `p2p-ai/node:dev`, `p2p-ai/node:<lang>` and `p2p-ai/gateway:dev` images already on the host. The report records `build: false`. |
| `--keep` | flag | off | | Leave the containers, volumes and the private env file in place; the runner prints the env file path and the `down` command. |
| `--report` | file path | none | a file in an existing directory, not a symbolic link | Write a JSON test report, secrets redacted. See [p2p-test-report.md](p2p-test-report.md). |
| `--logs` | directory path | none | a directory, not a symbolic link | Save every container log to `DIR/<project>.log` before cleanup, secrets redacted, owner-only. |
| `--help`, `-h` | flag | | | Print usage and exit 0. |

### Environment variables
The runner removes ambient credentials, model names and Compose overrides from the environment it gives Docker. The list is `ISOLATED_ENV_DROP` in `scripts/p2p.py`, the same as for `docker-multi`. It then sets `NODE_LANG` and `GATEWAY_NODE_REQUIRE_APPROVAL=false`.

`deploy/smoke_negative.py` reads these inside the `smoke-negative` container:

| Variable | Default | Allowed values | Meaning |
|---|---|---|---|
| `SMOKE_GATEWAY`, `GATEWAY_ADMIN_KEY` | as for `deploy/smoke.py` | | The real gateway's API and its admin key. |
| `SMOKE_ENROLL_TOKEN` | none (required) | | The gateway's enrollment token. The smoke needs it to act as a node. It is sent only as a bearer header. |
| `SMOKE_NODE_PORT_URL` | `http://gateway:8090` | `http://` or `https://`, no user info | The real gateway's node port. |
| `SMOKE_ROGUE_URL` | `http://rogue-gateway:8090` | the same | The rogue gateway, for its report. |
| `SMOKE_MOCK_OLLAMA_URL` | set by `compose.yml` | the same | The node's mock Ollama, for its generation count. Without it, that one check is skipped. |
| `SMOKE_MODEL` | `mock-model:1b` (from `compose.yml`) | | The node's model. |
| `SMOKE_STALE_WAIT_S` | `45` | 10-300 | The longest a job on the stale node may take to fail. The gateway's heartbeat timeout is 30 s by default. |

`deploy/rogue_gateway.py` reads `ROGUE_GATEWAY_ID` (default `p2p-gateway`, the id the node trusts), `ROGUE_PUB_FILE` (default `/pub/gateway_public_key_hex`) and `ROGUE_PORT` (default 8090, 1-65535, anything else exits 2).

### Exit codes
* `0`: every check passed.
* `1`: a check failed.
* `2`: a bad option, an invalid or missing `SMOKE_*` value, or a passing run whose `--report` could not be written.
* Anything else: the exit code of the first failing Docker step.

A failed cleanup prints a warning and keeps the env file, as for `docker-multi`.

## What it does, in order
1. **Per-run project and secrets** (`p2p-ai-neg-<12 hex>`), as for `docker-multi`.
2. **`config --quiet`**, then **`build`** unless `--no-build`.
3. **`up --wait`**: the gateway, the mock, the rogue gateway and the node. The node waits for the rogue to be healthy, which means its public key has been written.
4. **The rogue gateway drives the node.** Each step is one command per heartbeat. For each command it waits up to 20 s for the node's `command_result`.
   1. The node's first hello is answered with another gateway's id (`rogue-impostor`). The node must not go on to `/v1/node/auth`; it must start again with a new hello.
   2. `control-1`: a valid `run_inference`, which the node must complete with text.
   3. Sixteen commands the node must refuse. The code in the table is what the node must return in `command_result.error.message`:

      | Command | Expected code |
      |---|---|
      | signed with another key | `bad_signature` |
      | payload changed after signing | `bad_signature` |
      | expired | `expired` |
      | issued 120 s in the future | `from_future` |
      | lifetime of 3600 s (more than 300) | `ttl_too_long` |
      | another gateway id, signed with the trusted key | `untrusted_gateway` |
      | a 4-byte nonce | `bad_signature` |
      | a payload that is not base64 | `invalid_argument` |
      | a valid envelope with `signature_hex` left out (a missing field is never read as empty) | `invalid_argument` |
      | the exact `control-1` envelope again | `replay` |
      | `control-1` again with its `nonce_hex` in upper case (hex is case-insensitive, so it is the same nonce) | `replay` |
      | `run_inference` for a model the node does not have | `not_loaded` |
      | `load_model` with a malformed digest | `bad_digest` |
      | `load_model` for a model it may not load | `model_not_allowed` |
      | an unknown command type (`run_shell`) | `unknown_op` |
      | a context of 10,000,000 tokens | `context_too_large` |

   4. `control-2`: a valid `run_inference` again, which the node must complete.
5. **`run --rm --no-deps smoke-negative`** checks the following:
   * The rogue's report: all of the above. The mock must have served exactly 2 generations, so no refused command reached Ollama.
   * Rogue-node checks against the real gateway's node port. Expected statuses:
     * hello without a token: 401;
     * hello with a wrong token: 401;
     * peer id not equal to `sha256(public key)[:40]`: 400;
     * auth signed by another key: 401;
     * the same correct auth sent twice: 200, then 401;
     * capabilities with a made-up session token: 401.
   * The stale node. Its session from the replay check publishes a model (`stale-model:1b`) and polls once; it must be listed online. A chat request for that model must then fail with 5xx within `SMOKE_STALE_WAIT_S`. The node must be shown offline, the next request must get 503 in under 5 s, and a request for `no-such-model:1b` must not get 200.
6. **Cleanup** in a `finally` block, as for `docker-multi`.

The smoke uses five auth failures from one address, below the gateway's per-address lockout (`GATEWAY_AUTH_FAIL_LIMIT`, 10 per minute). Raising the number of failing checks past that limit would lock the smoke out of the real gateway, including the revocation of its own key.

## Examples
Basic run:
```
python scripts/p2p.py docker-negative
```
The Go node, with a report and the logs:
```
python scripts/p2p.py docker-negative --node-lang go --report out/negative-go.json --logs out/
```
Every node language, one after another (Bash):
```
for l in python go rust typescript cpp; do python scripts/p2p.py docker-negative --node-lang $l --report out/neg-$l.json || break; done
```

## How it is secure
* **The rogue gateway exists only on the test network.** No port is published (the gateway's is reset as well). Its two keys are random per run and stay in memory; only the trusted public key is written, to its own volume, which the node mounts read-only.
* **It stores no secret.** The node's enrollment token is neither checked nor kept. The session token is stored as a SHA-256 hash and compared in constant time (CWE-208). `GET /rogue/report` holds codes and counts only, no prompts or tokens. Request bodies are capped at 1 MiB and every stored map is bounded (CWE-770). Request lines are not logged.
* **The smoke's enrollment token is visible to `docker inspect`** on the smoke container for the run's lifetime (INSECURE — DEV ONLY, CWE-526). It is random per run and dies with the project.
* **Plain HTTP on the test network** (INSECURE — DEV ONLY), as in every mock stack.
* **What it proves.** The shipped node images enforce the NODE-SPEC 3.1 envelope checks and the section 4 policy end to end, report each refusal, and never call Ollama for one (NIST SP 800-53 SC-23, SI-10, AC-3). The gateway enforces enrollment and key proof at the node port (IA-3, IA-5; CWE-287, CWE-294, CWE-306). A stale node fails fast instead of holding the request (SC-5; CWE-400). These are engineering checks, not a compliance claim.

## Verification (2026-11-08 and 2026-11-09)
* On the maintainer's Windows PC (Docker Desktop), 2026-11-09 03:46 to 03:58 UTC, on `5a4b6df` (this branch with `main` `02c3921`), images built from the repository's Dockerfiles: 37/37 with each of the five node images (Python, Go, Rust, TypeScript, C++), exit 0, and nothing was left behind. The same run passed `scripts/test_p2p_runner.py` (32 tests, 1 POSIX-only test skipped on Windows) and `scripts/test_mock_ollama.py` (9 tests). After `main` `d8e2be9` was merged in (`036e170`), the cloud container ran it again with the Python node: 37/37.
* With the two cases added after PR #44 (no `signature_hex`, upper-case replay), on `main` `75aa79b`: Docker in the cloud container, Python node, `--no-build`: 37/37, and nothing was left behind. The other four node images ran it on the PC (first bullet).
* Before those two cases (14 refusals, 35 checks): natively (the real Go gateway, the rogue gateway, the mock and the node as processes) 35/35 with each of the five nodes, Python, Go, Rust, TypeScript and C++.
* Docker in the cloud container, Python node, `--no-build`: 35/35, and cleanup left no containers or volumes. At that point the other four node images had not run it in Docker: the cloud container cannot build them offline.
* Nine mutants each make the test fail:
  * five in the Python node: no signature check, no replay cache, no expiry check, ignoring the hello's gateway id, no context limit;
  * four in the gateway: a hello without the enrollment token, an unchecked peer id, a reusable auth nonce, and a stale node that holds the job for the full job timeout.
* `scripts/test_p2p_runner.py`: three tests of the runner (bad node language refused, step order with the overlay and no secret on a command line, cleanup after a failing smoke).

## Limitations
* The rogue gateway checks only the codes of the NODE-SPEC. A node that refused a command but reported another code fails the test. That is on purpose: the codes are part of the spec.
* The policy cases use the node's defaults (mode `PUBLIC`, `allow_pull` false). The `origin_denied` and `overloaded` paths are covered by the shared spec vectors, not here.
* The gateway-side checks stay below the per-address lockout, so the lockout itself is not tested here.
* One node at a time; run the command once per language for the matrix.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `FAIL rogue gateway finished its scenarios` | The node never attached to the rogue. Read the `node` and `rogue-gateway` logs: a wrong `P2P_NODE_GATEWAY_ID`, or the key file was not readable. |
| `FAIL node refuses <case> (<code>)` with `got: false` | The node sent no `command_result` within 20 s. Every node must report a refused envelope (NODE-SPEC 3.1). |
| `FAIL node refuses <case>` with `ok: true` or another code | The node accepted a forged or disallowed command, or reported the wrong code. Treat an accepted command as a security bug. |
| `FAIL only the two valid jobs reached the node's Ollama` | A refused command still reached Ollama. Treat it as a security bug. |
| `FAIL a job for the stale node fails with 5xx within 45 s` | The gateway waited for longer than its heartbeat timeout. Check `GATEWAY_HEARTBEAT_TIMEOUT_SEC` and `GATEWAY_NODE_TIMEOUT_SEC`. |
| Many gateway-side checks fail with 429 | The smoke hit the per-address lockout, usually because another test shares the address. Run one test at a time. |

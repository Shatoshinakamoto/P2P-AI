# scripts/pull_heartbeat_e2e.py

Native end-to-end check that a node stays routable while it downloads a model (NODE-SPEC 3.2 "Model commands",
[../features/node-lifecycle.md](../features/node-lifecycle.md) step 7). Added 2026-11-12 after the five nodes moved
`load_model` off their heartbeat loop (PRs #386 #387 #388 #390).

It builds the Go gateway and a node from the checkout (the same builds as
[selftrain-e2e.md](selftrain-e2e.md), shared code in `scripts/selftrain_e2e.py`), starts them with the test-only mock
Ollama as plain processes on loopback, and then:

1. waits until the node is online in the gateway's `GET /v1/status`;
2. sends an admin `POST /api/pull` for `mock-big:70b` with the mock's digest to that node (a signed `load_model`);
3. polls `GET /v1/status` every second while the mock streams the download for `--pull-seconds`;
4. checks that the pull succeeded, took about `--pull-seconds`, that **every** sample showed the node online, and
   that the model is listed for the node afterwards.

The gateway's heartbeat timeout is 6 s (`GATEWAY_HEARTBEAT_TIMEOUT_SEC=6`) and the node heartbeats every second, so a
node whose loop waits for the download shows offline within seconds. Checked 2026-11-12 in the cloud: the Go and
Python nodes pass (6 of 6); the Python node with the old inline handling fails the "stayed online" check (11 of 18
samples offline). Nothing is downloaded: the mock (`deploy/mock_ollama.py` with `MOCK_OLLAMA_SLOW_PULL_S`) streams
progress lines 0.5 s apart.

```
python3 scripts/pull_heartbeat_e2e.py [--node go|python|typescript|rust|cpp] [--cpp-bin FILE] [--pull-seconds S] [--keep]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--node` | `go` | `go`, `python`, `typescript`, `rust`, `cpp` | Which node runs against the Go gateway; built exactly as in selftrain-e2e (GPU probe off for the non-Go nodes). | none |
| `--cpp-bin` | none | a file | With `--node cpp`: run this already built `p2pnode` binary instead of building one. | Give it a binary you built from this checkout. |
| `--pull-seconds` | 60 | 10-600 | How long the mock download takes. | none |
| `--keep` | off | | Keep the work folder (logs, configs) and print its path. | It holds throw-away keys of the run; delete it when done. |
| `-h`, `--help` | | | Usage. | none |

Needs: Python 3.9+ and the Go toolchain; per `--node` the same as selftrain-e2e (`cryptography` for Python, `npm ci`
for TypeScript, `cargo` for Rust, CMake or `--cpp-bin` for C++). No root, no Docker, loopback only.

Environment variables read: `PATH` (and `SYSTEMROOT` on Windows). Every child gets an environment built from scratch
(`child_env`), so no key or proxy setting from your shell reaches it.

Exit codes: `0` every check passed, `1` a check failed, `2` setup error (bad flag, build failure, a process did not
start).

Output: `PASS:`/`FAIL:` lines and `pull-heartbeat-e2e (<node> node): N passed, M failed`.

Examples:

```
python3 scripts/pull_heartbeat_e2e.py                          # Go node, 60 s pull
python3 scripts/pull_heartbeat_e2e.py --node python --pull-seconds 15
python3 scripts/pull_heartbeat_e2e.py --node cpp --cpp-bin build/p2pnode --pull-seconds 120 --keep
```

## Security
- Loopback only, ephemeral ports; keys and tokens per run from a CSPRNG, never printed (CWE-532), in a 0700 folder
  removed afterwards unless `--keep`.
- Argument lists, never a shell (CWE-78); children terminated in a `finally` block.
- `MOCK_OLLAMA_SLOW_PULL_S` is validated (0-900) by the test-only mock; the mock refuses any bind address but
  `0.0.0.0` and `127.0.0.1`.

## Limitations
- The download is simulated. A real large pull (real Ollama, a real digest) checks Ollama's own behaviour too; the
  routability part is the same.
- On a busy machine the 6 s heartbeat timeout can, in rare cases, count one sample offline even for a fixed node.
  Run again before concluding; a node with the old behaviour fails with many offline samples.

## Troubleshooting
- `the gateway did not start`: run with `--keep` and read `gateway.log`.
- `the node attached and is online` fails: read `node.log`; the node may not reach the gateway's node port.

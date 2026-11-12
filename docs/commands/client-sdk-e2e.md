# scripts/client_sdk_e2e.py

End-to-end check of the Go client library and the `p2pai` CLI ([../features/client-sdk-go.md](../features/client-sdk-go.md),
[p2pai.md](p2pai.md)) against a real gateway. Added 2026-11-12 with the client.

It builds the Go gateway, the Go node (the same builds as [selftrain-e2e.md](selftrain-e2e.md), shared code in
`scripts/selftrain_e2e.py`) and the `p2pai` CLI from the checkout. It makes a private CA and a gateway certificate for
`127.0.0.1` and `localhost` with `openssl`, starts the gateway **with TLS on both its API and node listeners**, the
node (which verifies the gateway with the same CA) and the test-only mock Ollama, as plain processes on loopback. Then
it creates a user key, writes it to a 0600 file and drives the CLI:

1. `health` over verified TLS, `models` lists the node's model;
2. `chat` (arguments), `chat --stream` (prompt on stdin), `--json chat` (token usage), `embed` (the mock's vectors);
3. `usage` (requests and the key's cap);
4. `files upload`, `list`, `get` (the gateway's SHA-256 equals the local one), `download` (same bytes, a new 0600
   file; the mode is not checked on Windows, where NTFS has no POSIX mode bits), a second `download` to the same file is refused, `delete` (then 404);
5. `projects create`, `list` (the key is owner), `get`, `delete`;
6. failure paths: without the CA file the certificate is refused; a wrong key gets 401; `--key` does not exist; an id
   holding a path is refused before any request;
7. no key or token appears in any CLI output or process log, and no prompt text in the gateway, node or mock logs.

With `--client python` the same calls go through the Python library
([../features/client-sdk-python.md](../features/client-sdk-python.md)): the script runs
`P2P-AI-Clients/Python/tests/e2e_driver.py` with `python -I`, which prints one JSON line per check (the same 16
checks as the TypeScript driver, with the upload streamed from a file object).

With `--client typescript` the same calls go through the TypeScript library instead
([../features/client-sdk-typescript.md](../features/client-sdk-typescript.md)): the script compiles
`P2P-AI-Clients/TypeScript` into the work folder with the compiler `npm ci` installed there, and runs
`test/e2e_driver.ts`, which prints one JSON line per check (health, models, model, chat, chatStream, embeddings,
usage, upload and SHA-256, list, download, delete and 404, projects, raw, no CA refused, wrong key 401, bad id refused).

Checked 2026-11-12 in the cloud: Go 25 of 25, TypeScript 21 of 21, Python 21 of 21.

```
python3 scripts/client_sdk_e2e.py [--client go|typescript|python] [--keep]
```

| Flag | Default | What it does | Security |
|---|---|---|---|
| `--client` | `go` | `go`: the `p2pai` CLI built on the Go library; `typescript`: the TypeScript library through its driver (needs Node.js and `npm ci` once in `P2P-AI-Clients/TypeScript`); `python`: the Python library through its driver. | none |
| `--keep` | off | Keep the work folder (logs, configs, the run's CA) and print its path. | It holds throw-away keys of the run and the CA key; delete it when done. |
| `-h`, `--help` | | Usage. | none |

Needs: Python 3.9+, the Go toolchain and the `openssl` command; with `--client typescript` also Node.js 20+. No root, no Docker, loopback only.

Environment variables read: `PATH` (and `SYSTEMROOT` on Windows). Every child, the CLI included, gets an environment
built from scratch (`child_env`) plus `P2P_AI_URL`, `P2P_AI_KEY_FILE`, `P2P_AI_CA_FILE` and `P2P_AI_MODEL`.

Exit codes: `0` every check passed, `1` a check failed, `2` setup error (build failure, openssl failure, a process did
not start).

Output: `PASS:`/`FAIL:` lines and `client-sdk-e2e (<client> client): N passed, M failed`.

Examples:

```
python3 scripts/client_sdk_e2e.py
python3 scripts/client_sdk_e2e.py --keep      # keep gateway.log, node.log, mock-ollama.log
python3 scripts/client_sdk_e2e.py --client typescript
python3 scripts/client_sdk_e2e.py --client python
python3 scripts/history_test.py run --area client-sdk --kind e2e --machine cloud --branch-or-pr main \
  --by "<thread>" -- python3 scripts/client_sdk_e2e.py
```

## Security
- TLS everywhere the client talks: a P-256 CA and leaf made per run (two days, SHA-256, leaf limited to serverAuth),
  verified by the CLI and the node (CWE-295, CWE-319).
- Loopback only, ephemeral ports; keys and tokens per run from a CSPRNG, never on a command line (CWE-214) or printed
  (CWE-532); a 0700 work folder removed afterwards unless `--keep`.
- Argument lists, never a shell (CWE-78); children terminated in a `finally` block.

## Limitations
- `p2pai run` is not driven here: it needs a sandbox runner and `GATEWAY_EXEC`. The run route is covered by the
  library's unit tests and by [sandbox-session-e2e.md](sandbox-session-e2e.md) for the runner itself.
- The mock answers "hi there" and fixed vectors; a real model checks Ollama's own behaviour too.

## Troubleshooting
- `the openssl command is required`: install OpenSSL (on Windows it ships with Git for Windows).
- `the gateway did not start`: run with `--keep` and read `gateway.log`.
- `the node attached over TLS` fails: read `node.log`; the node must verify the gateway with `tls.ca_file`.

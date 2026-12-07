# `scripts/native_sandbox_e2e.py` — end-to-end check of the built-in native sandbox

## Purpose and privileges

Proves on a real Linux or Windows 11 computer, with no container engine, that a gateway places a project's copy on a
`p2psandbox` runner using the built-in native sandbox (`linux-native` or `windows-mxc`, ADR-057) and that workspace
tools run confined there. Run it as an **ordinary user** (on Linux the runner refuses root). TEST ONLY; not shipped.

## Synopsis

```text
python3 -I scripts/native_sandbox_e2e.py --helper <absolute path of p2p-nativebox[.exe]> [--keep]
```

## Options

| Option | Argument | Default | What it does | Security notes |
|---|---|---|---|---|
| `--helper` | absolute path | required | The helper build; it is copied into the private work folder | The copy is owner-writable only |
| `--keep` | none | off | Keeps the work folder and logs (`$TMPDIR/native-e2e-*`) | Holds per-run random keys; delete afterwards |

## What it does

1. Builds the Go gateway, node and `p2psandbox` from the checkout; starts the test-only mock Ollama.
2. Starts the gateway on loopback with workspace sync, tools, `GATEWAY_EXEC=all` and `GATEWAY_ACCEPT_HOST_RUNNERS=true`.
3. Starts the runner the way the desktop's Built-in engine does (Linux: `P2P_SANDBOX_SOCKET`,
   `P2P_SANDBOX_CONFINE=require`; Windows: `P2P_SANDBOX_LISTEN`), then the node with `sandbox_socket`/`sandbox_addr`.
4. Checks (10): runner record `host-os`/native backend; node attached; files committed; copy placed (Linux: the
   default copy; Windows: `os: windows` with a flow `windows.backends: [windows-mxc]`) and ready; `run_command`
   reads `a.txt`; a secret beside the work folder cannot be read; a file outside cannot be written; no loopback
   connection to the gateway; the copies list names the backend.

## Environment variables read

`PATH` (to find `go`); on Windows `SYSTEMROOT`, `LOCALAPPDATA`, `USERPROFILE`, `TEMP`, `TMP` for the runner. Every
other child gets an environment built from scratch.

## Exit codes and output

`PASS:`/`FAIL:` lines and `summary: N passed, M failed`. Exit 0 all passed, 1 a check failed, 2 setup error.

## Examples

```sh
cd P2P-AI-Nodes/nativebox && cargo build --release --locked && cd ../..
python3 -I scripts/native_sandbox_e2e.py --helper "$PWD/P2P-AI-Nodes/nativebox/target/release/p2p-nativebox"
```

Archive runs with `scripts/history_test.py run --area native-sandbox --kind e2e -- python3 scripts/native_sandbox_e2e.py ...`.

# `scripts/native_sandbox_e2e.py` — end-to-end check of the built-in native sandbox

## Purpose and privileges

Proves on a real Linux or Windows 11 computer, with no container engine, that a gateway places a project's copy on a
`p2psandbox` runner using the built-in native sandbox (`linux-native` or `windows-mxc`, ADR-057) and that workspace
tools run confined there. Run it as an **ordinary user** (on Linux the runner refuses root). TEST ONLY; not shipped.

## Synopsis

```text
python3 -I scripts/native_sandbox_e2e.py --helper <absolute path of p2p-nativebox[.exe]> [--keep] [--packs-dir <absolute folder>] [--web brokered|unsandboxed]
```

## Options

| Option | Argument | Default | What it does | Security notes |
|---|---|---|---|---|
| `--helper` | absolute path | required | The helper build; it is copied into the private work folder | The copy is owner-writable only |
| `--keep` | none | off | Keeps the work folder and logs (`$TMPDIR/native-e2e-*`) | Holds per-run random keys; delete afterwards |
| `--packs-dir` | absolute folder | off | Installs the `node` toolchain pack there with `p2psandbox --install-packs --packs node` (downloads it once; kept for later runs) and starts the runner with `P2P_SANDBOX_PACKS_DIR`. Adds 4 checks: the install, the record lists the node toolchain, `node` from the pack runs inside the sandbox, and a step cannot write into the packs folder | The only step that uses the network (HTTPS to nodejs.org, SHA-256 checked against the pin); keep the folder owner-only |
| `--web` | `brokered` or `unsandboxed` | off | Linux only (ADR-057 NB7, [features/native-web-tools.md](../features/native-web-tools.md)). Builds `p2pweb` (CGO off), starts the gateway with `GATEWAY_NET_TOOLS=all` (and `GATEWAY_NET_ACCEPT_UNCONFINED=true` for `unsandboxed`), starts `p2pweb --native-host` in that mode and gives the node `web_socket` (and `web_allow_unconfined` for `unsandboxed`). Adds 3 checks: the runner reports network `internal` (`unconfined`), `web_fetch` of `https://docs.python.org/3/` through the in-process proxy, and a private address is refused | Uses the network (one public documentation page). `unsandboxed` turns on the INSECURE opt-ins for this test only |

## What it does

1. Builds the Go gateway, node and `p2psandbox` from the checkout; starts the test-only mock Ollama.
2. Starts the gateway on loopback with workspace sync, tools, `GATEWAY_EXEC=all` and `GATEWAY_ACCEPT_HOST_RUNNERS=true`.
3. Starts the runner the way the desktop's Built-in engine does (Linux: `P2P_SANDBOX_SOCKET`,
   `P2P_SANDBOX_CONFINE=require`; Windows: `P2P_SANDBOX_LISTEN`), then the node with `sandbox_socket`/`sandbox_addr`.
4. Checks (10): runner record `host-os`/native backend; node attached; files committed; copy placed (Linux: the
   default copy; Windows: `os: windows` with a flow `windows.backends: [windows-mxc]`) and ready; `run_command`
   reads `a.txt`; a secret beside the work folder cannot be read; a file outside cannot be written; no loopback
   connection to the gateway; the copies list names the backend. With `--packs-dir` 14 checks (see the option); with `--web` 13.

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

With toolchain packs (ADR-057 NB5): add `--packs-dir "$HOME/p2p-packs"`.

Archive runs with `scripts/history_test.py run --area native-sandbox --kind e2e -- python3 scripts/native_sandbox_e2e.py ...`.

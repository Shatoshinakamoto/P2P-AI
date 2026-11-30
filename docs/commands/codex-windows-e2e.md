# `scripts/codex_windows_e2e.py` — native end-to-end check of the Codex Windows sandbox

## Purpose and privileges

Proves on a real Windows 10/11 computer that the whole path works with OpenAI Codex's elevated sandbox (ADR-036):
a gateway places a project's Windows copy on a Windows runner (`p2psandbox.exe`, backend `codex-elevated`) that a
native Go node reaches over loopback (`sandbox_addr`), and a workspace tool runs there as the sandbox account.
Run it as the **normal user** (no administrator): `p2p-winbox-codex --setup` must have been done once before.
TEST ONLY; it is not shipped.

## Synopsis

```text
python -I scripts/codex_windows_e2e.py --helper <absolute path of p2p-winbox-codex.exe> [--keep]
```

## Options

| Option | Argument | Default | What it does | Security notes |
|---|---|---|---|---|
| `--helper` | absolute path | required | The helper build to use; `codex-command-runner.exe` and `codex-windows-sandbox-setup.exe` must be beside it | Setup must be complete; the script never elevates |
| `--keep` | none | off | Keeps the temporary work folder and every log (`%TEMP%\codex-windows-e2e-*`) for debugging | The folder holds per-run keys and tokens (random, test-only); delete it afterwards |

## What it does

1. Builds the Go gateway, the Go node and `p2psandbox.exe` from the checkout; starts the test-only mock Ollama.
2. Starts the gateway on loopback with workspace sync, workspace tools, `GATEWAY_EXEC=all`, agent runs and host
   runners accepted, with a fresh enroll token and keys.
3. Starts the runner: `P2P_SANDBOX_BACKEND=codex-elevated`, the helper, a fresh user-only work root under
   `%LOCALAPPDATA%\P2P-AI\codex-e2e-<hex>`, `P2P_SANDBOX_LISTEN=127.0.0.1:<port>`. The runner's start-up proof
   runs first (setup complete, another account, no sibling writes, no loopback connect).
4. Starts the node with `sandbox_addr` = the runner's address.
5. Checks: the runner's record (`host-os`/`codex-elevated`); the node is attached; a project with a file and a
   flow file (`windows: backends: [codex-elevated]`); a Windows copy is placed with that backend and becomes ready;
   `windows.exec.run_command` (`cmd.exe /d /c type a.txt`) prints the file; `whoami.exe` runs as the
   `CodexSandbox...` account, not the caller; the copies list names the backend; a flow asking for `[vm]` only gets
   `503 no_capacity` (never a fallback).

## Environment variables read

`LOCALAPPDATA`, `USERPROFILE`, `SystemRoot`, `TEMP` (passed to the runner, because the Codex library keeps its setup
there); every other child process gets an environment built from scratch.

## Exit codes and output

`PASS`/`FAIL` lines and a summary on stdout. 0 every check passed; 1 a check failed; 2 a setup error (a build or a
service did not start).

## Examples

```bat
rem Basic
python -I scripts\codex_windows_e2e.py --helper D:\winbox\target\release\p2p-winbox-codex.exe
rem Keep logs for debugging
python -I scripts\codex_windows_e2e.py --helper D:\winbox\target\release\p2p-winbox-codex.exe --keep
```

Archive every run with `scripts/history_test.py` (area `winbox-codex`).

## Security

Loopback only, ephemeral ports; keys and tokens from a CSPRNG, never printed (CWE-532); argument lists, never a
shell (CWE-78); all children stopped in a `finally` block; nothing downloaded. See
[features/codex-windows-sandbox.md](../features/codex-windows-sandbox.md).

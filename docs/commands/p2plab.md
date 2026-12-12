# `p2plab` — native offline-security-lab engine

`p2plab` is the built-in engine of the offline security lab (ADR-063,
[features/offline-security-lab.md](../features/offline-security-lab.md)). It runs as the single step of a `lab`
job inside a sandbox container that has **no network** but its own loopback. It reads a copy of the person's **own**
target code from the workspace, runs local security scanners against it, optionally asks a local model to triage
the findings through the node's chat-only broker, and writes a SARIF + Markdown report.

A person never calls `p2plab` directly in normal use — the lab runner (`p2psandbox` in lab mode) sets its argv and
environment and runs it with no network. It is documented here so a reviewer can audit it and reproduce a scan.

## Synopsis

```
p2plab [scan]
```

Required privileges: **non-root**. The lab runner runs it as UID 10002 inside a container with `network_mode: none`,
`cap_drop: ALL`, no-new-privileges and a read-only root. It must not be run as root.

## Subcommands

| Subcommand | Default | What it does |
|---|---|---|
| `scan` | yes (used when no argument is given) | Static security checks over the target source in the workspace: the built-in RE2 pattern scanner plus any external scanner found on `PATH`. Writes the report, then (if a broker socket is set) a model-triage summary. |

There are no flags; everything is configured by the environment the lab runner sets.

## Environment (set by the lab runner, never by the job)

| Variable | Type / allowed values | Default | Description | Security |
|---|---|---|---|---|
| `P2P_LAB_ENGINE` | `native` \| `artex` | `native` | Which engine to run. `artex` is handled by a separate arm's-length image, not by this binary. | Fixed word, not attacker-controlled |
| `P2P_LAB_INFER_SOCKET` | absolute path, ≤ 100 bytes | empty | The node's chat-only model-broker Unix socket. Empty = no model-triage step. | The runner reaches the model only here; chat text only (CWE-918) |
| `P2P_LAB_OUT` | absolute path | `/work/out` | Folder the report is written to (`findings.json`, `findings.sarif`, `report.md`). | Written as data, never rendered |
| `P2P_LAB_TARGET` | workspace subfolder | workspace root | The subfolder holding the target code. | Read as data; the target is never executed |
| `P2P_LAB_MAX_FINDINGS` | integer 1–10000 | 2000 | Cap on findings kept. | Bounds memory/output (CWE-400, CWE-770) |

## Scanners

- **Built-in (always):** RE2 pattern rules for `eval`/`exec`, `shell=True`, `yaml.load`, `pickle`, `innerHTML`,
  string-built SQL, weak hashes (MD5/SHA-1), `InsecureSkipVerify`, AWS keys, private keys and generic secrets
  (CWE-78/79/89/94/327/295/798). No catastrophic backtracking (CWE-1333).
- **External (only if on `PATH`):** `gosec` (baked into the lab image), and `semgrep`, `bandit`, `trivy` when a
  derived image adds them. Each runs with a fixed argument list and a timeout; absence is not an error.

## Output

- `findings.json` — all findings as structured JSON.
- `findings.sarif` — SARIF 2.1.0 for CI / code-scanning tools.
- `report.md` — a human report. Secret-like strings are redacted (CWE-532) and all finding text is escaped
  (CWE-79) because the target (and any model answer) is untrusted.

Exit codes: `0` the scan completed and the report was written; `1` a runtime failure (message on stderr, no
secrets or source in it, CWE-532).

## Examples

```bash
# How the lab runner invokes it (no network, as UID 10002):
P2P_LAB_OUT=/work/out P2P_LAB_TARGET=. p2plab scan

# With model triage through the node's broker:
P2P_LAB_INFER_SOCKET=/run/p2p-lab-infer/infer.sock P2P_LAB_OUT=/work/out p2plab scan

# Reproduce a scan locally against a checkout (development only; still makes no network calls):
P2P_LAB_OUT=./lab-out P2P_LAB_TARGET=. p2plab scan && cat lab-out/report.md
```

## Dependencies

Go standard library only. See [features/offline-security-lab.md](../features/offline-security-lab.md) for the
engine's place in the lab and its threat model.

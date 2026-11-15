# deploy/volunteer/setup.ps1: start the volunteer setup from PowerShell

**Added 2026-11-15** (restructure step 2, [docker-consolidation.md](../restructure/docker-consolidation.md#4-steps)).

## Purpose

Lets a Windows volunteer run the all-in-one volunteer setup from PowerShell. It is a launcher, not a second setup:
it finds Git for Windows' `bash.exe` and runs [`setup.sh`](volunteer-setup.md) in it with exactly the options it was
given. Every check, default, message and exit code therefore comes from `setup.sh`, and there is one list of options
to keep up to date ([options.json](../files/volunteer-options.md)), in line with "less is more" (ADR-025). The desktop
app calls `setup.sh` the same way.

Why a launcher rather than a full PowerShell copy (as `deploy/peer-node/setup.ps1` is): `setup.sh` is about 850 lines
with Ollama detection, roles, certificates and isolation probes. A second implementation would drift, and Docker
Desktop users already need Git Bash for nothing else, which Git for Windows installs in one step.

## Synopsis

```powershell
.\setup.ps1 [setup.sh options]
```

Privileges: the current user with Docker Desktop access. Never Administrator.

## Options

Every option of [`setup.sh`](volunteer-setup.md#options), passed through unchanged. The launcher itself reads none,
except that it refuses these before starting bash:

| Option | Why it is refused | Use instead |
|---|---|---|
| `--token VALUE`, `--token=VALUE`, `--enroll-token VALUE` | The token would show in the process list and in PowerShell history (CWE-214). The message names only the option, never the value | `--token-file FILE` |
| `--token-stdin` | PowerShell re-encodes text piped to a native program (encoding, line ends), which would corrupt the token | `--token-file FILE` |

## Environment variables

| Name | Default | Meaning |
|---|---|---|
| `P2P_BASH` | not set | Full path of the `bash.exe` to use. It must be an existing `bash.exe` outside the Windows folder; anything else stops with exit 3 |

Without `P2P_BASH` it looks, in order, in `%ProgramFiles%\Git\bin`, `%ProgramFiles(x86)%\Git\bin` and
`%LOCALAPPDATA%\Programs\Git\bin`. It never searches `PATH` and never runs `C:\Windows\System32\bash.exe`, the WSL
launcher, which would run setup inside a Linux distribution with other paths and another Docker context (CWE-427).

## Exit codes

Those of `setup.sh` ([list](volunteer-setup.md#exit-codes)), plus:

| Code | Meaning |
|---|---|
| 2 | A token option refused by the launcher |
| 3 | Git Bash not found, `P2P_BASH` not acceptable, or `setup.sh` missing next to the script |

## Examples

```powershell
# Basic: own gateway and node; the host's Ollama is used when it answers on this PC
.\setup.ps1 --models llama3.2:1b
# Common: a gateway only, for other machines' nodes
.\setup.ps1 --role gateway --public-host gw.example.org
# Advanced: lend the node to a gateway on your LAN
.\setup.ps1 --gateway-url https://192.168.1.20:8090 --gateway-id home-gw --pubkey-file .\gw.pub `
    --ca-file .\gw-ca.pem --token-file .\enroll_token --gateway-on-lan
# Execution policy blocks unsigned scripts: run this one file without changing the policy
powershell -ExecutionPolicy Bypass -File .\setup.ps1 --models llama3.2:1b
```

## How it is secure

- Options are passed as an argument array with the call operator, never joined into a command string (CWE-78,
  CWE-88). `setup.sh` validates every value with allow-lists (CWE-20).
- Token options refused as above, without echoing the value (CWE-214, CWE-532).
- Bash only from fixed install folders, never the WSL launcher (CWE-427).
- Nothing is downloaded or installed; no Administrator rights.
- Fails closed on its own checks (`Stop`), then switches to `Continue` only for the bash call: Windows PowerShell 5.1
  turns a redirected native program's stderr into error records, which would otherwise stop the launcher while bash
  keeps running (found in the first real start, 2026-11-15). `setup.sh`'s exit code is always the result.

## Limitations

- Windows PowerShell 5.1 drops empty-string arguments and mishandles values containing double quotes when calling
  native programs. No `setup.sh` option needs either (the allowed values contain no quotes); PowerShell 7.3+ has no
  such issue.
- `--token-stdin` is not available from PowerShell; use `--token-file`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `Git Bash was not found` | `winget install --id Git.Git -e`, then open a new PowerShell |
| `running scripts is disabled on this system` | `powershell -ExecutionPolicy Bypass -File .\setup.ps1 ...` (this run only) |
| Anything from `setup.sh` | See [volunteer-setup.md](volunteer-setup.md#troubleshooting-on-windows-git-bash) |

## Test evidence

- `scripts/test_volunteer_setup_ps1.py` (Windows only; skips elsewhere), in CI on `windows-latest`.
- PC, 2026-11-15: [2026-11-15_075800Z_volunteer_79cd927](../../HistoryTest/runs/2026-11-15_075800Z_volunteer_79cd927/RUN.md)
  (**fail**: found that `--token=VALUE` was echoed; fixed) and
  [2026-11-15_075900Z_volunteer_79cd927](../../HistoryTest/runs/2026-11-15_075900Z_volunteer_79cd927/RUN.md)
  (5 of 5 in Windows PowerShell 5.1 and PowerShell 7.7).
- PC real start, 2026-11-15: [2026-11-15_142205Z_volunteer_12eb676](../../HistoryTest/runs/2026-11-15_142205Z_volunteer_12eb676/RUN.md)
  (**fail**: with output redirected, PowerShell 5.1 stopped the launcher on setup's first stderr line; fixed) and
  [2026-11-15_142320Z_volunteer_2a90958](../../HistoryTest/runs/2026-11-15_142320Z_volunteer_2a90958/RUN.md)
  (tests 6 of 6; real start, the `--ssl-no-revoke` hint, chat 4 of 4).

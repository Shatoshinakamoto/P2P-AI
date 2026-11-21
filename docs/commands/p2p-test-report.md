# Test reports and saved logs (`--report`, `--logs`) for the Docker tests

## Purpose

The Docker tests run by hand on a maintainer's PC while GitHub Actions minutes are unavailable
([manual-test-procedure.md](../manual-test-procedure.md)). A console transcript does not show which commit was
tested, on which Docker, with which model file, or which step failed. `--report` writes one JSON file with all
of that. `--logs` keeps every container log of the run, which the cleanup would otherwise delete.

Both options work on the three Docker commands of `scripts/p2p.py`:

| Command | Page |
|---|---|
| `docker-node` | the fast `deploy/compose.yml` stack with the mock Ollama ([p2p-docker-smoke.md](p2p-docker-smoke.md), "Related tests") |
| `docker-p2p` | gateway, P2P node and real Ollama ([p2p-docker-smoke.md](p2p-docker-smoke.md)) |
| `docker-sharded` | two-container sharded inference with the real model ([p2p-docker-sharded.md](p2p-docker-sharded.md)) |

`python scripts/p2p.py doctor` also checks the Docker daemon and shows its backend (see "doctor" below).

## Synopsis

```text
python scripts/p2p.py docker-node    [--keep] [--report FILE] [--logs DIR]
python scripts/p2p.py docker-p2p     [--model TAG] [--node-lang LANG] [--latency-baseline N] [--keep] [--report FILE] [--logs DIR]
python scripts/p2p.py docker-sharded [--keep] [--net-prefix A.B.C] [--report FILE] [--logs DIR]
python scripts/p2p.py doctor
```

`bash scripts/p2p.sh ...` passes the same arguments on Linux and macOS.

## Privileges

Those of the Docker command itself: a user who can talk to the Docker daemon. On Linux that is a member of the
`docker` group, or rootless Docker or Podman. That group is root-equivalent on the host, so prefer rootless
mode. The report and log files need write access to their directory only. Never run the tests as root just to
write a report.

## Options

| Option | Argument | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--report` | file path | none (no report) | a file in an existing directory; not a directory, not a symbolic link | Writes the JSON report described below after the test **and its cleanup** have finished. It is written even when the test fails or raises an error. An existing file is replaced. |
| `--logs` | directory path | none (logs not kept) | a directory, created if missing (with its parents); not a symbolic link, not a file | Before cleanup, writes `docker compose logs --no-color --timestamps` for every service of the run to `DIR/<project>.log`. `docker-node` uses `docker-node-<UTC time>.log`. |

The other options are on each command's own page.

Both paths are checked **before** the test starts, so a typo fails in a second, not after an hour of testing.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | The test passed and the report (if asked for) was written. |
| 2 | Bad option or output path; or the test passed but the report could not be written. A caller that asked for a report never gets 0 without one. |
| other | The exit code of the first failing step, as without `--report`. A report or log that cannot be written does not hide a failure. |

A log that cannot be saved only prints a warning. The test result does not change.

## Report format (schema `p2p-ai-test-report/1`)

One JSON object, ASCII only, indented. Every string copied from a tool, a path or a command is one printable
line: control characters become `?`, and long values are cut.

| Field | Type | Meaning |
|---|---|---|
| `schema` | string | `p2p-ai-test-report/1`. A new number means a field changed meaning or was removed. Fields may be added without a new number. |
| `command` | string | `docker-node`, `docker-p2p` or `docker-sharded`. |
| `options` | object | The options that shape the test: `keep`, plus `model`, `node_lang` and `latency_baseline` (docker-p2p) or `net_prefix` (docker-sharded). |
| `result` | string | `pass` or `fail`. |
| `exit_code` | integer | The command's own result (before the report-write check). |
| `started_utc`, `finished_utc` | string | `YYYY-MM-DDTHH:MM:SSZ`. |
| `duration_seconds` | number | Wall-clock time of the whole command. |
| `source` | object | `commit` (40 or 64 hex, or null), `branch`, and `dirty` (true when tracked files differ from the commit). |
| `host` | object | `os`, `os_release`, `os_version`, `machine`, `python` of the machine that ran the test. |
| `tools` | object | `docker_client`, `docker_compose` and `docker_engine`: `server_version`, `operating_system`, `kernel`, `os_type`, `architecture`, `cpus`, `memory_bytes` and `backend` (`docker-desktop-wsl2`, `docker-desktop-hyperv`, `docker-desktop` or `docker-engine`). null when the daemon cannot be reached. |
| `project` | string | The run's random Compose project name (docker-p2p, docker-sharded). |
| `backend` | string | Where inference ran. `cpu` today: the Compose files reserve no GPU and the sharded runtime has CPU stages only. |
| `model` | object | docker-p2p: `name`, `weights_sha256` (the GGUF blob Ollama loaded, from `ollama show --modelfile`) and `ollama_id` (short manifest id from `ollama list`). docker-sharded: `file`, `weights_sha256` and `revision` of the pinned model; `model-init` refuses any other file. Missing when the test failed before the model was in place. |
| `latency_baseline` | object | docker-p2p with `--latency-baseline N` only: the baseline's client-side and gateway-side latency numbers, in the `--out` format of [latency-baseline.md](latency-baseline.md) (numbers, the model name and cluster names only). Missing when the option was off or the baseline wrote nothing. |
| `first_failed_step` | object or null | The first command of the test phase with a non-zero exit code. |
| `cleanup_ok` | boolean or null | true when every cleanup command succeeded; null with `--keep` or when no cleanup ran. |
| `checks` | array | Named checks that are not commands: `{"name", "ok"}`. docker-sharded adds its four log checks and "tail worker started listening" when the tail never listened. |
| `steps` | array | Every command the test ran, in order: `phase` (`test` or `cleanup`), `command`, `exit_code`, `seconds`. At most 500. |
| `steps_not_recorded` | integer | Steps left out after the first 500. |

Example (shortened):

```json
{
  "schema": "p2p-ai-test-report/1",
  "command": "docker-p2p",
  "options": { "keep": false, "model": "llama3.2:1b", "node_lang": "go" },
  "result": "pass",
  "exit_code": 0,
  "source": { "commit": "<40 hex>", "branch": "main", "dirty": false },
  "tools": { "docker_compose": "<version>", "docker_engine": { "backend": "docker-desktop-wsl2", "cpus": 16 } },
  "project": "p2p-ai-p2p-1a2b3c4d5e6f",
  "backend": "cpu",
  "model": { "name": "llama3.2:1b", "weights_sha256": "<64 hex>", "ollama_id": "<12 hex>" },
  "first_failed_step": null,
  "cleanup_ok": true,
  "steps": [ { "phase": "test", "command": "docker compose -p p2p-ai-p2p-1a2b3c4d5e6f -f <repo>/docker-compose.yml --env-file <env-file> --profile p2p-node config --quiet", "exit_code": 0, "seconds": 0.41 } ]
}
```

## doctor

`python scripts/p2p.py doctor` lists the development tools. For Docker it now also asks the daemon for its
version, operating system, kernel, CPU count and memory, and prints the backend:

```text
OK       Docker Engine <version>: Docker Desktop, backend docker-desktop-wsl2, 16 CPUs, 31.2 GiB memory
```

- `OPTIONAL  Docker daemon not reachable`: the client is installed, but Docker Desktop or the Docker service is
  not running. The `docker-*` commands need it.
- `NOTE     Docker Desktop is using the Hyper-V backend`: detection only. The runner changes nothing because
  of it. The Docker tests have been run on Docker Desktop for Windows; which backend that PC uses is recorded
  in each report from now on.

The doctor reads only named fields from `docker info`, never its full output.

## Examples

Basic, a report next to the checkout:

```sh
python scripts/p2p.py docker-p2p --node-lang go --report pr52-go.json
```

Common, for a PR on the maintainer's PC (one folder per run; see [manual-test-procedure.md](../manual-test-procedure.md)):

```powershell
python scripts\p2p.py docker-sharded --report D:\p2p-ai-ci\logs\pr52-sharded.json --logs D:\p2p-ai-ci\logs\pr52
```

Advanced, all five node languages with one report each, and a summary:

```sh
for lang in python go rust typescript cpp; do
  python scripts/p2p.py docker-p2p --node-lang "$lang" --report "reports/$lang.json" --logs reports/logs || true
done
python3 -c 'import json,sys; [print(f, json.load(open(f))["result"]) for f in sys.argv[1:]]' reports/*.json
```

## Security notes

| Threat | Control | Reference |
|---|---|---|
| A report or log pasted into a PR leaks the run's credentials | the admin key, enrollment token, signing key and web password of the run are registered with the redactor and replaced by `[redacted]` in every step, fact and saved log line; env files are never read into a report | CWE-532, NIST AU-9 |
| Private paths (user name in home or temp paths) | the checkout, home and temp directories, and the env file, are shown as `<repo>`, `~`, `<tmp>` and `<env-file>` | CWE-200 |
| `docker info` exposing proxy or registry credentials | only named fields are read (`--format` with an allow-list) | CWE-200, least data |
| Forged lines in a viewer from crafted tool output | every copied string is one printable line of bounded length | CWE-117, CWE-150 |
| A planted symbolic link redirecting the write | symbolic links are refused at the path (`O_NOFOLLOW` plus a check, for Windows) | CWE-59 |
| Another local user reading logs | files are created 0600 (an existing file is set to 0600 before writing); `--logs` directories 0700; on Windows a private ACL for the user | CWE-276, NIST AC-3 |
| A runaway log or step list filling the disk | at most 500 steps per report and 64 MiB per saved log (the newest part is kept) | CWE-400 |
| A missing report read as a pass | a passing test whose report cannot be written exits 2 | fail closed |

What redaction cannot catch: a secret that the run did not create, such as a token in your own shell
environment that a container prints. The Docker tests never pass such values in, but review saved logs before
sharing them. They hold model output and internal container addresses.

## Limitations

- JSON only, no JUnit XML. Nothing consumes JUnit while CI is off. A converter can be added when CI returns.
- `--backend gpu` is not implemented yet (`--no-pull` was added 2026-11-21, [p2p-docker-smoke.md](p2p-docker-smoke.md)) ([MASTER-TODO.md](../MASTER-TODO.md) section 2).
- `model.weights_sha256` for docker-p2p is what Ollama reports for the blob it loaded. The runner does not hash
  the file itself. Ollama checks blob digests when it downloads them.
- `matrix`, `test` and `stack-up` do not take `--report`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `ERROR: the directory for --report does not exist` | Create the directory first. Only `--logs` creates directories. |
| `ERROR: refusing an output path that is a symbolic link` | Point the option at the real file or directory. |
| Exit code 2 after `... PASS` | The report could not be written (disk full, permissions). The message above names the cause. |
| `"model": {"weights_sha256": null}` | Ollama's `show --modelfile` output did not have a `FROM .../sha256-<hex>` line. The test result is unaffected. |
| `"docker_engine": null` | The daemon did not answer `docker info` within 20 seconds when the run started. |

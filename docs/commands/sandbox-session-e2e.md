# `scripts/sandbox-session-e2e.sh`

End-to-end check of process sessions ([../features/sandbox-sessions.md](../features/sandbox-sessions.md)) in a real
sandbox runner container. Added 2026-11-12.

## Synopsis

```
scripts/sandbox-session-e2e.sh [--no-build] [--keep] [--image REF]
```

Needs Docker (Linux Docker Engine or Docker Desktop with Linux containers), Go (the version in
`P2P-AI-Nodes/Go/go.mod` or newer) and openssl. Runs as a normal user that may use Docker; no root, no `sudo`.

**Windows** (added 2026-11-12): run it with Git Bash by its full path, for example
`"C:\Program Files\Git\bin\bash.exe" scripts/sandbox-session-e2e.sh`, with Docker Desktop in Linux-container mode.
`bash` on the Windows `PATH` is often the WSL launcher (`C:\Windows\System32\bash.exe`), which fails without a WSL
distribution. Under Git Bash the script turns off MSYS path rewriting (`MSYS_NO_PATHCONV=1`), converts host paths with
`cygpath -m` for `docker.exe`, `go.exe` and `openssl` (added 2026-11-12: a Windows `openssl` on `PATH` cannot open
`/tmp/...` paths, which broke key generation on the PC in round rd9), and builds the client with `GOOS=linux` (it runs
in a Linux container).

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--no-build` | none | off (build) | Use the image as it is instead of building `deploy/Dockerfile.sandbox` first |
| `--keep` | none | off | Leave the runner container (`p2p-session-e2e-<pid>`) and its socket volume for inspection; remove them with `docker rm -f` and `docker volume rm` |
| `--image` | image reference | `p2p-ai/sandbox:dev` | The runner image, for example a toolkit image `p2p-ai/sandbox:dev-core-ubuntu2604` (with `--no-build`) |
| `-h`, `--help` | none | | Print the header |

No environment variables are read (under Git Bash it sets `MSYS_NO_PATHCONV` and `MSYS2_ARG_CONV_EXCL` for its own
commands). The script sets `P2P_SANDBOX_E2E_SOCKET`, `P2P_SANDBOX_E2E_KEY` and
`P2P_SANDBOX_E2E_GATEWAY_ID` for the client container only.

## What it does

1. Generates a **throw-away** Ed25519 key pair with `openssl genpkey -algorithm ed25519` in a private `mktemp`
   folder. The runner trusts its public half; the private seed goes to the client container as an environment
   variable (visible in `docker inspect` while the client runs, acceptable for a key that exists for one run only;
   never use a real gateway key here).
2. Builds the image (unless `--no-build`) and the client: `go test -c -tags e2e` of
   `P2P-AI-Nodes/Go/internal/sandbox/session_e2e_test.go` (a static binary).
3. Starts the runner like `deploy/peer-node/compose.yml` does: `--network none`, `--read-only`, `--cap-drop ALL`,
   `no-new-privileges`, user `10002:10001`, PID 1 (no init), `pids-limit 256`, 1 GiB memory, 1 CPU, no core dumps,
   tmpfs `/work` and `/tmp`, the socket on a dedicated tmpfs volume owned by the runner's user.
4. Runs the client in a second container with the same restrictions, sharing only the socket volume.
5. Prints the runner's log, `RESULT: pass` or `RESULT: fail (exit N)`, and removes the container, the volume and the
   key folder (unless `--keep`).

Checks (each prints `PASS ...`):

| # | Check |
|---|---|
| 1 | info: runner version, `network: none`, `sessions_v1` listed |
| 2 | a Python HTTP server and a client in the same session talk over loopback |
| 3 | a session process cannot reach the network (`1.1.1.1:80` refused) |
| 4 | an interactive interpreter (`python3 -i`) answers through stdin |
| 5 | after close only PID 1 and the next job's process remain (a `setsid` process was killed too), and the workspace is gone |
| 6 | an idle session (`idle_s` 10) closes by itself and frees the runner for the next job |
| 7 | (`TestConfineE2E`) info reports `confinement: landlock`; a job cannot delete the runner's socket, write `/tmp` or the work root, while work in its own workspace runs; the runner keeps serving; what a job leaves in `/dev/shm` is gone before the next job. Fails on a host whose kernel has no Landlock |

## Security

- The key is throw-away and lives only in the private temporary folder and the client's environment (CWE-321 does not
  apply: it is never a deployed key). Both containers are removed unless `--keep`.
- Nothing from the host is mounted except the public key (read-only) and the client binary (read-only). Nothing is
  published; both containers have no network.
- No flag weakens the runner; it runs with the production hardening.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | every check passed |
| 1 | a check failed (the client's `go test` exit code) |
| 2 | bad option or a required tool missing |
| other | Docker, the build or the client failed to start |

## Container engine

Runs on Docker or Podman, chosen by `P2P_CONTAINER_ENGINE` (`auto`, the default, takes Docker if it answers, else
Podman; `docker`; `podman`). Any other value stops the script with exit 2. The choice goes through
[`scripts/container-engine.sh`](container-engine-sh.md); see [container engines](../features/container-engines.md).

On Podman the tmpfs mounts use Podman's `U` option (owned by the `--user` of the runner) instead of `uid=`/`gid=`, which Podman refuses.


## Examples

```bash
# Build the default runner image and check it
scripts/sandbox-session-e2e.sh

# Check a toolkit image that is already built, keep the container afterwards
scripts/sandbox-session-e2e.sh --no-build --keep --image p2p-ai/sandbox:dev-core-debian12

# Record the run in HistoryTest (Section 9 of CLAUDE.md)
python3 scripts/history_test.py run --area sandbox-sessions --kind e2e --machine cloud \
  --title "Process sessions in a real runner container" --what "..." --how "..." \
  --by "<thread>" --branch-or-pr "<branch>" --cwd . --timeout 900 -- scripts/sandbox-session-e2e.sh
```

## Test evidence

See [../features/sandbox-sessions.md](../features/sandbox-sessions.md) section 8.

# `scripts/volunteer_stack_e2e.sh`

End-to-end test of the all-in-one volunteer stack ([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md))
with its own gateway and the test-only mock Ollama. Added 2026-11-12. For test machines only.

## Synopsis

```
scripts/volunteer_stack_e2e.sh --replace [--no-build] [--keep] [--no-canary] [--docker-tests]
```

Needs bash, Docker with Compose 2.24+, and python3. A normal user that may use Docker; no root.

## Options

| Option | Default | What it does | Security note |
|---|---|---|---|
| `--replace` | required | allows the test to replace `deploy/volunteer/.env`, `secrets/`, `gateway/`, `tls/` and remove any `p2p-volunteer` containers, networks and volumes | **destroys a real setup**: never on a volunteer's machine |
| `--no-build` | build | passes `--no-build` to setup (use images that exist) | |
| `--keep` | remove | leaves the stack and its files for inspection | the generated secrets stay on disk |
| `--no-canary` | canary on | skips the host canary | |
| `--docker-tests` | off | adds `--docker-tests` to setup and `--compose` to the API checks, and checks at teardown that no container, network or volume with the broker's test label `io.p2p-ai.compose-test` is left (added 2026-11-12) | needs Docker Engine 26.0+; the broker holds the engine socket while the test runs |
| `-h`, `--help` | | prints the header | |

No environment variables are read.

## What it does

1. Removes anything an earlier run left (by the Compose project label), then runs `setup.sh --force --mock-ollama
   --models mock-model:1b --linux base --web docs --dev-tools`. Checks setup's own results (host-address check, three
   probes), that the secrets, certificates and `.env` exist, that `secrets/` is 0700 (skipped under Git Bash on
   Windows, where NTFS has no POSIX modes; the output says `SKIP`), that no CA key is in a mounted folder, that a
   container running as the gateway's user (UID 10001) can read `tls/server/tls.key` and `tls.crt` but not
   `tls/ca/ca.key` (the modes as Docker sees them, so this check also runs on Windows), and that `.env` holds no
   secret value. On a Windows podman machine (Hyper-V or WSL) shared files show as mode 0666 inside the VM, so
   only the read half is checked and the CA-key half prints `SKIP` (added 2026-11-23); there the CA key is protected
   by never being mounted and by the user folder's NTFS permissions.
2. Runs [`volunteer_stack_check.py`](volunteer-stack-check.md) `--sandbox`: models, key, chat, code jobs; with
   `--docker-tests` also `--compose` (compose tests through the gateway).
3. **Host canary** (Linux engines): creates a plain internal network, binds a listener to that bridge's host address
   only (never all addresses), and shows a container there reaching it (the gap). Then runs the three probes with that
   address and the default bridge's address as must-fail targets: the stack's networks must not reach them. Skipped
   when this machine does not hold the bridge addresses (Docker Desktop).
4. Tears down (`docker compose down -v` without `--profile`, which would replace `COMPOSE_PROFILES`) and checks that
   no container or network of the project is left; deletes the generated secrets and certificates.

## Output and exit codes

`PASS`, `FAIL`, `INFO` and `SKIP` lines, the setup log indented with `  | `, and `RESULT: pass` or `RESULT: fail (N
failed)`. Exit 0 pass, 1 a check failed, 2 usage or a missing tool. Run it under `scripts/history_test.py run`, which
redacts private addresses in the archived log.

## Container engine

Runs on Docker or Podman, chosen by `P2P_CONTAINER_ENGINE` (`auto`, the default, takes Docker if it answers, else
Podman; `docker`; `podman`). Any other value stops the script with exit 2. The choice goes through
[`scripts/container-engine.sh`](container-engine-sh.md); see [container engines](../features/container-engines.md).

`setup.sh` follows the same setting. On rootless Podman the host canary usually prints SKIP: the bridge addresses live in Podman's own network namespace, not on this machine.


## Examples

```bash
scripts/volunteer_stack_e2e.sh --replace                       # build and test
scripts/volunteer_stack_e2e.sh --replace --no-build            # prebuilt images
scripts/volunteer_stack_e2e.sh --replace --no-build --keep     # leave it running to inspect
scripts/volunteer_stack_e2e.sh --replace --docker-tests        # also the compose broker and compose_up_test
python3 scripts/history_test.py run --area volunteer-stack --kind e2e --machine cloud --title "..." \
    --what "..." --how "..." --by "..." --branch-or-pr my-branch --cwd . --timeout 2400 \
    -- bash scripts/volunteer_stack_e2e.sh --replace
```

In the cloud test container, image builds need the proxy CA; the archived runs use a prebuild script kept in the
run's `projects/input/` that adds a BuildKit secret on one `RUN` line of two Dockerfiles and checks that this is the
only difference.

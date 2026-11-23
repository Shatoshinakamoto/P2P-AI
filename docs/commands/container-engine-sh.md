# scripts/container-engine.sh

A shell helper the test scripts source, so they run on **Docker or Podman** chosen by one setting. It is the shell
version of `scripts/container_engine.py` (container engines plan item W5, added 2026-11-23). It is a development
and test tool and is not shipped.

## Synopsis

```bash
set -euo pipefail
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
docker run ...                     # runs podman when Podman was chosen
echo "engine: $P2P_CTR"
```

It is not run on its own. No root needed; the caller needs the rights to use the engine it picks (the
`docker` group, or rootless Podman as the user).

## Environment variables

| Name | Read or set | Values | What it does |
|---|---|---|---|
| `P2P_CONTAINER_ENGINE` | read, then set | `auto` (default, also empty), `docker`, `podman`; any case | `auto` tries `docker info`, then `podman info` (20 s each), then the first engine installed, else `docker`. Any other value stops the caller with exit 2. Set afterwards to the engine chosen, so child scripts (`setup.sh`, the Python helpers) agree |
| `P2P_CTR` | set, exported | `docker` or `podman` | the engine chosen |
| `PODMAN_COMPOSE_WARNING_LOGS` | set on Podman | `false` | hides the provider banner `podman compose` prints on every call |

## What it defines

| Name | What it does |
|---|---|
| `docker` (function, Podman only, exported) | runs `command podman "$@"`, so existing `docker run`, `docker exec`, `docker compose` lines run on Podman. `command -v docker` still succeeds |
| `p2p_default_net` | prints the default network: `bridge` (Docker) or `podman` (Podman) |
| `p2p_net_gateway NET` | prints the gateway address of network `NET`; the two engines' `network inspect` layouts differ |
| `p2p_net_isolated NET` | true when `NET` is internal and the host has no address on it: Docker needs `internal` plus `inhibit_ipv4`; Podman needs `internal` and rootless Podman. Anything unclear is false |

## Security

* Allow-list of three values. Paths, extra words and shell text are refused with exit 2 and are not echoed
  (CWE-78, CWE-88, CWE-117).
* The `docker` function runs the fixed name `podman` through `command`, with `"$@"` (no `eval`, no re-splitting).
* `p2p_net_isolated` fails closed: rootful Podman, a missing network or unclear output count as not isolated
  (NIST SC-7). This matches `setup.sh`, which refuses rootful Podman.
* Nothing is downloaded or installed; only programs already on `PATH` run.

## Exit codes

The helper returns to the caller on success. It exits the caller with **2** when `P2P_CONTAINER_ENGINE` holds
any other value.

## Scripts that use it

`check_embed_wiring.sh`, `dev-stack.sh`, `directory-image-smoke.sh`, `load-soak.sh`, `peer-node-tls-test.sh`,
`sandbox-session-e2e.sh`, `setup-ps1-pc-check.sh`, `site-image-smoke.sh`, `volunteer_compare.sh`,
`volunteer_stack_e2e.sh`. The Python e2e scripts use `container_engine.choose()` and
`container_engine.tmpfs_owner()` instead.

## Examples

```bash
# Default: Docker when it answers, else Podman
scripts/site-image-smoke.sh

# Podman
P2P_CONTAINER_ENGINE=podman scripts/sandbox-session-e2e.sh --no-build

# Docker, even when Podman is also installed
P2P_CONTAINER_ENGINE=docker scripts/volunteer_stack_e2e.sh --replace
```

## Test evidence

* [Unit tests](../../HistoryTest/runs/2026-11-23_031605Z_container-engine_82ee42d/RUN.md) (`ShellHelper` in
  `scripts/test_container_engine.py`: auto order, explicit choice, children follow, bad values refused).
* [Scripts on both engines](../../HistoryTest/runs/2026-11-23_031636Z_container-engine_82ee42d/RUN.md).

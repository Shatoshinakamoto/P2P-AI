# container-engine.sh -- sourced helper: run the project's shell test scripts on Docker or Podman.
#
# Purpose: the shell e2e and smoke scripts were written against the `docker` command. This helper picks the
# engine the same way as scripts/container_engine.py, deploy/volunteer/setup.sh and the desktop app
# (docs/features/container-engines.md, plan item W5):
#
#     P2P_CONTAINER_ENGINE = auto | docker | podman      (default auto)
#
# auto takes the first engine whose `info` answers, Docker before Podman (owner's choice E1, 2026-11-21); when
# neither answers it takes the first one installed, else docker, so the caller's own "missing tool" message
# still shows. On Podman it defines a shell function `docker` that runs `podman` with the same arguments, so
# the scripts' existing `docker run|exec|compose ...` lines run on Podman unchanged (`podman compose` uses the
# Docker Compose v2 provider, owner's choice E2).
#
# Usage (after `set -euo pipefail`):
#     . "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
#     echo "engine: $P2P_CTR"
#
# Inputs and trust boundaries: P2P_CONTAINER_ENGINE from the caller's environment (untrusted text).
# Outputs: P2P_CTR=docker|podman (exported, so child processes such as setup.sh and Python helpers follow the
# same choice through P2P_CONTAINER_ENGINE); on Podman the `docker` function and PODMAN_COMPOSE_WARNING_LOGS;
# the functions p2p_default_net, p2p_net_gateway NET and p2p_net_isolated NET for the parts where the two
# engines' inspect output differs.
#
# Security controls:
#   * Allow-list of three values; anything else (paths, extra words, shell text) stops the caller with exit 2
#     and is never echoed (CWE-78, CWE-88, CWE-117).
#   * The function runs the fixed name `podman` through `command`, so it can never recurse or pick up another
#     program; arguments are passed as "$@" with no re-splitting or eval (CWE-78).
#   * Only command names already in PATH are used; nothing is downloaded or installed.
# Dependencies: bash 4+, awk.

# p2p_engine_answers NAME -- true when `NAME info` exits 0 within 20 seconds (the engine or its VM is up).
p2p_engine_answers() {
    command -v "$1" >/dev/null 2>&1 || return 1
    if command -v timeout >/dev/null 2>&1; then
        timeout 20 "$1" info >/dev/null 2>&1
    else
        "$1" info >/dev/null 2>&1
    fi
}

# p2p_engine_choose -- sets P2P_CTR from P2P_CONTAINER_ENGINE; returns 2 for a value outside the allow-list.
p2p_engine_choose() {
    local want
    want="$(printf '%s' "${P2P_CONTAINER_ENGINE:-auto}" | tr '[:upper:]' '[:lower:]')"
    case "$want" in
        ""|auto)
            # SECURITY: only the two fixed names below can be chosen (CWE-78).
            if p2p_engine_answers docker; then P2P_CTR=docker
            elif p2p_engine_answers podman; then P2P_CTR=podman
            elif command -v docker >/dev/null 2>&1; then P2P_CTR=docker
            elif command -v podman >/dev/null 2>&1; then P2P_CTR=podman
            else P2P_CTR=docker
            fi ;;
        docker|podman) P2P_CTR="$want" ;;
        *)
            # SECURITY: the rejected value is not printed (CWE-117).
            echo "P2P_CONTAINER_ENGINE must be one of: auto, docker, podman" >&2
            return 2 ;;
    esac
    return 0
}

# p2p_default_net -- prints the engine's default network name: `bridge` on Docker, `podman` on Podman.
p2p_default_net() { if [ "$P2P_CTR" = podman ]; then echo podman; else echo bridge; fi; }

# p2p_net_gateway NET -- prints the gateway address of network NET (the host's address on that bridge).
# The inspect layouts differ: Docker lists .IPAM.Config, Podman lists .Subnets.
p2p_net_gateway() {
    if [ "$P2P_CTR" = podman ]; then
        command podman network inspect "$1" --format '{{range .Subnets}}{{.Gateway}} {{end}}' | awk '{print $1}'
    else
        command docker network inspect "$1" --format '{{range .IPAM.Config}}{{.Gateway}} {{end}}' | awk '{print $1}'
    fi
}

# p2p_net_isolated NET -- true when NET is an internal network the host has no address on: Docker needs
# internal + inhibit_ipv4; Podman has no such option, so internal + rootless Podman (where the bridge lives in
# Podman's own network namespace, tested 2026-11-21). SECURITY: anything unclear counts as not isolated
# (fail closed, NIST SC-7).
p2p_net_isolated() {
    local v
    if [ "$P2P_CTR" = podman ]; then
        v="$(command podman network inspect -f '{{.Internal}}' "$1" 2>/dev/null || true)"
        [ "$v" = true ] && [ "$(command podman info --format '{{.Host.Security.Rootless}}' 2>/dev/null)" = true ]
    else
        v="$(command docker network inspect -f '{{.Internal}} {{index .Options "com.docker.network.bridge.inhibit_ipv4"}}' "$1" 2>/dev/null || true)"
        [ "$v" = "true true" ]
    fi
}

p2p_engine_choose || exit 2
export P2P_CTR
# Children (setup.sh, scripts/*.py) read the same setting; pin it to the engine chosen here so they agree.
export P2P_CONTAINER_ENGINE="$P2P_CTR"

if [ "$P2P_CTR" = podman ]; then
    # `podman compose` prints a banner naming the provider on every call; keep test logs clean.
    export PODMAN_COMPOSE_WARNING_LOGS=false
    # SECURITY: `command podman` runs the fixed program name; "$@" keeps each argument as one word (CWE-78).
    docker() { command podman "$@"; }
    export -f docker
fi

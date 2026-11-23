#!/usr/bin/env python3
"""container_engine.py: pick the container engine (Docker or Podman) for the project's Python tools.

Purpose
    One place that decides which container command the Python scripts run (scripts/p2p.py, release.py,
    release_app.py and, over time, the e2e harnesses), so every tool follows the same setting as
    deploy/volunteer/setup.sh and the desktop app (docs/features/container-engines.md):

        P2P_CONTAINER_ENGINE = auto | docker | podman      (default auto)

    auto takes the first engine whose `info` answers, Docker before Podman (owner's choice E1, 2026-11-21),
    so existing Docker setups see no change. When neither answers it takes the first one installed, so its own
    error message reaches the user. Podman runs compose files through `podman compose` with the Docker
    Compose v2 provider (owner's choice E2).

Inputs and trust boundaries
    * P2P_CONTAINER_ENGINE (operator environment): allow-listed; anything else raises EngineError.
    * The engines' own `--version` / `info` output: only compared, never executed.

Outputs
    The command name ("docker" or "podman"), its flavor and the compose command prefix.

Security controls
    * The command is one of two fixed names, never a path or text from the environment (CWE-78, CWE-88).
    * Argument lists only, no shell (CWE-78).
    * rootless Podman: `userns_args()` maps the caller's own uid into the container (--userns=keep-id), so files
      a build writes stay owned by the caller instead of a sub-uid (NIST AC-6, least privilege).

Dependencies
    Python 3.9+ standard library only.
"""
from __future__ import annotations

import os
import shutil
import subprocess

# SECURITY: the only commands this module ever returns (allow-list, CWE-78).
ENGINES = ("docker", "podman")
CHOICES = ("auto",) + ENGINES
ENV_NAME = "P2P_CONTAINER_ENGINE"

_cache: dict[str, str] = {}


class EngineError(Exception):
    """No usable engine, or an engine name outside the allow-list."""


def _answers(cmd: str, timeout: float = 20) -> bool:
    """True when `cmd info` exits 0 (the engine or its VM is up)."""
    try:
        return subprocess.run([cmd, "info"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                              timeout=timeout, check=False).returncode == 0
    except (OSError, subprocess.TimeoutExpired):
        return False


def choose(choice: str | None = None, *, fallback: str | None = None) -> str:
    """Return the engine command to run: "docker" or "podman".

    Args:
        choice: "auto", "docker" or "podman"; None reads P2P_CONTAINER_ENGINE (default "auto").
        fallback: returned instead of raising when no engine is installed (callers that report a
            missing tool themselves). An unknown value always raises.
    Raises:
        EngineError: an unknown value, or (without fallback) the engine or any engine is not installed.
    Security: the returned value is always one of ENGINES, whatever the environment holds (CWE-88).
    """
    value = (choice if choice is not None else os.environ.get(ENV_NAME, "auto")).strip().lower() or "auto"
    if value not in CHOICES:
        # SECURITY: do not echo the rejected value (CWE-117).
        raise EngineError(f"{ENV_NAME} must be one of: {', '.join(CHOICES)}")
    if value in _cache:
        return _cache[value]
    if value != "auto":
        if not shutil.which(value):
            if fallback in ENGINES:
                return fallback
            raise EngineError(f"{value} is not installed")
        _cache[value] = value
        return value
    installed = [e for e in ENGINES if shutil.which(e)]
    if not installed:
        if fallback in ENGINES:
            return fallback
        raise EngineError("neither docker nor podman is installed (docs/features/container-engines.md)")
    picked = next((e for e in installed if _answers(e)), installed[0])
    _cache[value] = picked
    return picked


def flavor(cmd: str) -> str:
    """Return "podman" when `cmd` is Podman (also a `docker` that is Podman's shim), else "docker"."""
    if cmd == "podman":
        return "podman"
    try:
        out = subprocess.run([cmd, "--version"], capture_output=True, text=True, timeout=10, check=False).stdout
    except (OSError, subprocess.TimeoutExpired):
        return "docker"
    return "podman" if "podman" in out.lower() else "docker"


def compose(cmd: str | None = None) -> list[str]:
    """The compose command prefix for the engine: ["docker", "compose"] or ["podman", "compose"]."""
    return [cmd or choose(), "compose"]


def child_env(env: dict[str, str] | None = None) -> dict[str, str]:
    """A copy of `env` (default os.environ) with Podman's per-call compose-provider banner turned off."""
    out = dict(os.environ if env is None else env)
    out.setdefault("PODMAN_COMPOSE_WARNING_LOGS", "false")
    return out


def userns_args(cmd: str) -> list[str]:
    """Extra `run` arguments so files a container writes into a bind mount stay the caller's.

    Rootless Podman maps container uids to sub-uids; --userns=keep-id maps the caller's uid to the same uid
    inside. Docker (and rootful Podman) need nothing extra. Windows has no getuid: nothing extra there.
    """
    if flavor(cmd) == "podman" and hasattr(os, "getuid") and os.getuid() != 0:
        return ["--userns=keep-id"]
    return []


def tmpfs_owner(uid: int, gid: int, cmd: str | None = None) -> str:
    """The tmpfs mount option that makes a tmpfs belong to the container's user.

    Docker takes ``uid=<uid>,gid=<gid>``; Podman refuses those and uses ``U`` (chown to the ``--user`` of the
    container), as deploy/volunteer/compose.podman.yml does. Callers must also pass ``--user uid:gid`` so both
    engines give the mount to the same non-root user.

    Args:
        uid, gid: non-negative integers (the container user). Anything else raises ValueError.
        cmd: the engine command; None runs choose().
    Security: integers only, so no option text can be injected into the mount string (CWE-88); the mount never
        belongs to root (NIST AC-6).
    """
    if not (isinstance(uid, int) and isinstance(gid, int)) or isinstance(uid, bool) or uid < 0 or gid < 0:
        raise ValueError("uid and gid must be non-negative integers")
    if flavor(cmd or choose()) == "podman":
        return "U"
    return f"uid={uid},gid={gid}"

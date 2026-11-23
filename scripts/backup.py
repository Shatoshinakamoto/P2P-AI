#!/usr/bin/env python3
"""backup.py: back up and restore the Docker volumes of a P2P-AI Compose stack.

Purpose
    The state worth keeping lives in named Docker volumes: the gateway's API key digests, usage,
    node approvals and node-signing key (gateway_data), the web app's SQLite database (web_data),
    each node's identity key (p2p_node_data / node_data), and optionally Redis and the Ollama model
    caches. This script turns those volumes into checksummed archives and back, so backups can be
    scripted (cron, Task Scheduler) and restores tested.

      list     the project's volumes, whether a running container uses each, and which ones a
               backup includes by default
      backup   one .tar.gz per volume plus manifest.json and SHA256SUMS in a new, owner-only
               directory <out>/<project>-<UTC time>/
      verify   checks a backup directory: SHA256SUMS, manifest, and every archive member (no
               absolute paths, no "..", no links leaving the volume, no device files)
      restore  verifies the backup, then extracts each archive into the project's volume,
               keeping numeric owners and modes (the services run as fixed non-root UIDs)
    Docs: docs/commands/backup.md.

How it works
    Docker Desktop keeps volumes inside its VM, so the host cannot read them. Each volume is
    mounted (read-only for backup) into a short-lived helper container that runs this same file
    (`_pack` / `_unpack`, internal subcommands) with Python's tarfile. The archive streams through
    the container's stdout/stdin, so the host writes and owns the files and hashes them as they
    stream. The helper image is the digest-pinned Python base the node image already uses.

Inputs and trust boundaries
    * Arguments (operator, trusted). Project and volume names are allow-list checked (CWE-88).
    * Volume contents (trusted at backup time) and backup directories (UNTRUSTED at restore time:
      they may have been stored on shared media). Restore refuses anything whose checksum, manifest
      or archive members do not pass `verify`, and the helper extracts with tarfile's "tar" filter,
      which blocks absolute paths, ".." and links leaving the target (CWE-22, CWE-59).

Outputs and secrets
    A backup holds secrets: the gateway's Ed25519 node-signing seed, every node's identity key, API
    key digests and the web app's password hashes and sessions. The backup directory is created
    owner-only (0700 / 0600 on POSIX, an owner-only ACL on Windows), nothing is printed from it,
    and the docs require encrypted storage (NIST SC-28, CP-9). The script never decrypts or prints
    archive contents.

Security controls
    * Helper containers: --network none, --read-only root, --cap-drop ALL plus only the capability
      the step needs (DAC_READ_SEARCH to read owner-only files for backup; CHOWN, FOWNER and
      DAC_OVERRIDE to recreate owners and modes for restore), no-new-privileges, memory and pids
      limits (CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28). Volumes are mounted read-only for backup.
    * Consistency: refuses to back up or restore a volume that a running container uses, unless
      --live (backup only); restore never overwrites a non-empty volume without --force.
    * Integrity: SHA-256 of every archive in SHA256SUMS and manifest.json, checked before restore
      (NIST CP-9(1) testing, SI-7).
    * subprocess argument lists only, no shell (CWE-78).

Dependencies
    Python 3.9+ standard library on the host and docker. Helper image: HELPER_IMAGE (pinned).
"""
from __future__ import annotations

import argparse
import datetime as dt
import getpass
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tarfile
from pathlib import Path

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


SCRIPT = Path(__file__).resolve()

# SECURITY: the same digest-pinned Python base as deploy/Dockerfile.node (CWE-494); update both
# together when Dependabot proposes a new digest.
HELPER_IMAGE = "docker.io/library/python:3.13-slim@sha256:2d44738ebf4ce5f63b9d9ea871e9c7cfdc0426f7b0c97cac915fd88ded1d86bb"

# SECURITY: allow-lists for values that reach docker arguments (CWE-88).
PROJECT_RE = re.compile(r"^[a-z0-9][a-z0-9_-]{0,62}$")
VOLUME_RE = re.compile(r"^[a-z0-9][a-z0-9_.-]{0,62}$")
BACKUP_DIR_RE = re.compile(r"^[a-z0-9][a-z0-9_-]{0,62}-\d{8}T\d{6}Z$")
SUMS_LINE_RE = re.compile(r"^([0-9a-f]{64})  ([a-z0-9][a-z0-9_.-]{0,62}\.tar\.gz)$")

# Volumes left out by default: model caches are large and can be downloaded again.
MODEL_HINT = "ollama"
MAX_ARCHIVE = 64 * 1024**3        # 64 GiB per volume archive (CWE-400 bound on a stream)
MAX_MEMBERS = 1_000_000           # archive members checked per volume
CHUNK = 1 << 20


class BackupError(Exception):
    """A step failed; the message is safe to print (no secrets, no file contents)."""


def docker(args: list[str], *, timeout: int = 600) -> str:
    """Run `docker <args>` (argument list, no shell) and return stdout, or raise BackupError."""
    try:
        proc = subprocess.run([ctr()] + args, capture_output=True, timeout=timeout, check=False)
    except FileNotFoundError:
        raise BackupError("docker not found on PATH") from None
    except subprocess.TimeoutExpired:
        raise BackupError(f"docker {args[0]} timed out") from None
    if proc.returncode:
        tail = proc.stderr.decode("utf-8", "replace").strip().splitlines()[-3:]
        raise BackupError(f"docker {' '.join(args[:2])} exited {proc.returncode}: {' | '.join(tail)}")
    return proc.stdout.decode("utf-8", "replace")


def helper_cmd(volume: str, target: str, read_only: bool, caps: list[str], interactive: bool,
               inner: list[str]) -> list[str]:
    """Build the `docker run` line for one helper container.

    Args:
        volume: full Docker volume name (validated by the caller).
        target: mount point inside the helper (/src or /dst).
        read_only: mount the volume read-only (backup).
        caps: the only capabilities added back after dropping ALL.
        interactive: keep stdin open (restore streams the archive in).
        inner: arguments for this script's internal subcommand.
    Security: see the module docstring (no network, read-only root, minimal capabilities).
    """
    cmd = [ctr(), "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp",
           "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--memory", "512m",
           "--pids-limit", "64", "--user", "0:0", "--entrypoint", "python"]
    for cap in caps:
        cmd += ["--cap-add", cap]
    if interactive:
        cmd.append("-i")
    cmd += ["--mount", f"type=volume,source={volume},target={target}" + (",readonly" if read_only else ""),
            "--mount", f"type=bind,source={SCRIPT.parent},target=/tool,readonly",
            HELPER_IMAGE, "-I", f"/tool/{SCRIPT.name}"] + inner
    return cmd


def project_volumes(project: str) -> dict[str, str]:
    """Map short volume name (as in the Compose file) -> full Docker volume name for a project."""
    out = docker(["volume", "ls", "--filter", f"label=com.docker.compose.project={project}",
                  "--format", '{{.Name}} {{.Label "com.docker.compose.volume"}}'])
    vols = {}
    for line in out.splitlines():
        parts = line.split()
        if len(parts) == 2 and VOLUME_RE.fullmatch(parts[1]) and parts[0] == f"{project}_{parts[1]}":
            vols[parts[1]] = parts[0]
    return vols


def in_use(full_name: str) -> bool:
    """True when a running container mounts this volume."""
    return bool(docker(["ps", "-q", "--filter", f"volume={full_name}"]).strip())


def select(project: str, names: str | None, include_models: bool) -> dict[str, str]:
    """Choose the volumes to act on: --volumes, else every non-model volume of the project."""
    vols = project_volumes(project)
    if not vols:
        raise BackupError(f"project {project} has no volumes (check `docker volume ls`)")
    if names:
        chosen = [n.strip() for n in names.split(",") if n.strip()]
        bad = [n for n in chosen if n not in vols]
        if bad:
            raise BackupError(f"not a volume of {project}: {', '.join(bad)}; it has: {', '.join(sorted(vols))}")
        return {n: vols[n] for n in chosen}
    return {n: v for n, v in sorted(vols.items()) if include_models or MODEL_HINT not in n}


def restrict(path: Path, directory: bool) -> None:
    """Make a backup file or directory owner-only.

    Security: backups hold private keys and password hashes (CWE-732, NIST AC-3). POSIX: 0700/0600.
    Windows: remove inherited ACEs and grant only the current user, as scripts/p2p.py does.
    """
    if os.name == "nt":
        icacls = shutil.which("icacls")
        if not icacls:
            raise BackupError("icacls not found; cannot make the backup owner-only")
        grant = f"{getpass.getuser()}:(OI)(CI)F" if directory else f"{getpass.getuser()}:F"
        res = subprocess.run([icacls, str(path), "/inheritance:r", "/grant:r", grant],
                             capture_output=True, check=False)
        if res.returncode:
            raise BackupError("could not set an owner-only ACL on the backup")
    else:
        os.chmod(path, 0o700 if directory else 0o600)


def check_members(archive: Path) -> int:
    """Check every member of a volume archive and return how many there are.

    Rejects absolute paths, '..' components, links that leave the archive root, and anything
    other than regular files, directories and links (no devices or FIFOs) (CWE-22, CWE-59).
    """
    count = 0
    with tarfile.open(archive, "r:gz") as tar:
        for m in tar:
            count += 1
            if count > MAX_MEMBERS:
                raise BackupError(f"{archive.name}: too many members")
            name = m.name
            parts = Path(name).parts
            if name.startswith(("/", "\\")) or re.match(r"^[A-Za-z]:", name) or ".." in parts:
                raise BackupError(f"{archive.name}: unsafe member path")
            if not (m.isfile() or m.isdir() or m.issym() or m.islnk()):
                raise BackupError(f"{archive.name}: unsupported member type")
            if m.issym() or m.islnk():
                # A symlink target is relative to its own directory; a hard link names another
                # archive member. Neither may point outside the volume.
                link = m.linkname
                base = os.path.dirname(name) if m.issym() else ""
                resolved = os.path.normpath(os.path.join(base, link))
                if link.startswith(("/", "\\")) or resolved.startswith("..") or os.path.isabs(resolved):
                    raise BackupError(f"{archive.name}: link leaves the volume")
    return count


def sha256(path: Path) -> str:
    """Hex SHA-256 of a file."""
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(CHUNK), b""):
            h.update(chunk)
    return h.hexdigest()


# ---------------------------------------------------------------- host subcommands

def cmd_list(a: argparse.Namespace) -> None:
    """Print the project's volumes with use and default-selection status."""
    default = select(a.project, None, False)
    for short, full in sorted(project_volumes(a.project).items()):
        print(f"{short:24} {full:48} {'IN USE' if in_use(full) else 'idle':7} "
              f"{'backed up by default' if short in default else 'skipped by default (model cache)'}")


def cmd_backup(a: argparse.Namespace) -> None:
    """Archive the selected volumes into a new owner-only backup directory."""
    vols = select(a.project, a.volumes, a.include_models)
    busy = [s for s, f in vols.items() if in_use(f)]
    if busy and not a.live:
        raise BackupError(f"stop the stack first (in use: {', '.join(busy)}), e.g. `docker compose -p "
                          f"{a.project} stop`, or pass --live for a crash-consistent copy")
    stamp = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    root = Path(a.out).expanduser().resolve()
    root.mkdir(parents=True, exist_ok=True)
    dest = root / f"{a.project}-{stamp}"
    dest.mkdir()                           # fails if it exists: never mix two backups
    restrict(dest, directory=True)
    manifest = {"format": "p2p-ai-volume-backup/1", "project": a.project, "created": stamp,
                "live": bool(busy), "helper_image": HELPER_IMAGE, "volumes": {}}
    sums = []
    for short, full in vols.items():
        target = dest / f"{short}.tar.gz"
        print(f"==> backup {full} -> {target.name}")
        h, size = hashlib.sha256(), 0
        cmd = helper_cmd(full, "/src", True, ["DAC_READ_SEARCH"], False, ["_pack", "/src"])
        fd = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        with os.fdopen(fd, "wb") as fh:
            proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            assert proc.stdout is not None
            for chunk in iter(lambda: proc.stdout.read(CHUNK), b""):
                size += len(chunk)
                if size > MAX_ARCHIVE:
                    proc.kill()
                    raise BackupError(f"{short}: archive larger than {MAX_ARCHIVE} bytes")
                h.update(chunk)
                fh.write(chunk)
            err = proc.stderr.read().decode("utf-8", "replace") if proc.stderr else ""
            if proc.wait():
                raise BackupError(f"{short}: helper failed: {err.strip().splitlines()[-1:] or ''}")
        restrict(target, directory=False)
        members = check_members(target)
        manifest["volumes"][short] = {"docker_volume": full, "file": target.name, "bytes": size,
                                      "sha256": h.hexdigest(), "members": members}
        sums.append(f"{h.hexdigest()}  {target.name}\n")
    for name, body in (("manifest.json", json.dumps(manifest, indent=2) + "\n"), ("SHA256SUMS", "".join(sums))):
        p = dest / name
        p.write_text(body, encoding="utf-8", newline="\n")
        restrict(p, directory=False)
    print(f"backup written to {dest} ({len(vols)} volume(s))")
    print("It contains private keys: store it encrypted (docs/commands/backup.md).")


def load_backup(path: str) -> tuple[Path, dict]:
    """Verify a backup directory and return (path, manifest). Raises BackupError on any mismatch."""
    src = Path(path).expanduser().resolve()
    if not BACKUP_DIR_RE.fullmatch(src.name):
        raise BackupError("not a backup directory (expected <project>-<YYYYmmddTHHMMSSZ>)")
    try:
        manifest = json.loads((src / "manifest.json").read_text(encoding="utf-8"))
        sums_text = (src / "SHA256SUMS").read_text(encoding="utf-8")
    except (OSError, ValueError):
        raise BackupError("manifest.json or SHA256SUMS missing or unreadable") from None
    if manifest.get("format") != "p2p-ai-volume-backup/1" or not isinstance(manifest.get("volumes"), dict):
        raise BackupError("unknown manifest format")
    sums = {}
    for line in sums_text.splitlines():
        m = SUMS_LINE_RE.fullmatch(line)
        if not m:
            raise BackupError("SHA256SUMS has a malformed line")
        sums[m.group(2)] = m.group(1)
    for short, info in manifest["volumes"].items():
        if not VOLUME_RE.fullmatch(short) or info.get("file") != f"{short}.tar.gz":
            raise BackupError("manifest names an invalid volume")
        f = src / info["file"]
        if sums.get(info["file"]) != info.get("sha256") or not f.is_file() or sha256(f) != info["sha256"]:
            raise BackupError(f"{info['file']}: checksum mismatch")
        if check_members(f) != info.get("members"):
            raise BackupError(f"{info['file']}: member count differs from the manifest")
        print(f"PASS {info['file']}")
    if set(sums) != {i["file"] for i in manifest["volumes"].values()}:
        raise BackupError("SHA256SUMS and manifest list different files")
    return src, manifest


def cmd_verify(a: argparse.Namespace) -> None:
    """Verify a backup directory without touching Docker."""
    _, manifest = load_backup(a.from_dir)
    print(f"backup of {manifest['project']} from {manifest['created']} verified "
          f"({len(manifest['volumes'])} volume(s){', taken live' if manifest.get('live') else ''})")


def cmd_restore(a: argparse.Namespace) -> None:
    """Verify a backup, then extract its archives into the project's volumes."""
    src, manifest = load_backup(a.from_dir)
    wanted = manifest["volumes"]
    if a.volumes:
        names = [n.strip() for n in a.volumes.split(",") if n.strip()]
        bad = [n for n in names if n not in wanted]
        if bad:
            raise BackupError(f"not in this backup: {', '.join(bad)}")
        wanted = {n: wanted[n] for n in names}
    existing = project_volumes(a.project)
    for short, info in wanted.items():
        full = f"{a.project}_{short}"
        if short in existing:
            if in_use(full):
                raise BackupError(f"{full} is used by a running container; stop the stack first")
            # DAC_READ_SEARCH: the volume root may be 0700 and owned by the service's UID.
            empty = docker(["run", "--rm", "--network", "none", "--read-only", "--cap-drop", "ALL",
                            "--cap-add", "DAC_READ_SEARCH", "--user", "0:0",
                            "--security-opt", "no-new-privileges", "--mount",
                            f"type=volume,source={full},target=/dst,readonly", "--entrypoint", "python",
                            HELPER_IMAGE, "-I", "-c", "import os;print(len(os.listdir('/dst')))"]).strip() == "0"
            if not empty and not a.force:
                raise BackupError(f"{full} is not empty; pass --force to replace its contents")
        else:
            # Labels let `docker compose` adopt the volume as its own instead of warning about it.
            docker(["volume", "create", "--label", f"com.docker.compose.project={a.project}",
                    "--label", f"com.docker.compose.volume={short}", full])
        print(f"==> restore {info['file']} -> {full}")
        cmd = helper_cmd(full, "/dst", False, ["CHOWN", "FOWNER", "DAC_OVERRIDE"], True,
                         ["_unpack", "/dst"] + (["--clear"] if a.force else []))
        with open(src / info["file"], "rb") as fh:
            proc = subprocess.run(cmd, stdin=fh, capture_output=True, check=False, timeout=7200)
        if proc.returncode:
            tail = proc.stderr.decode("utf-8", "replace").strip().splitlines()[-1:]
            raise BackupError(f"{short}: restore failed: {tail[0] if tail else proc.returncode}")
    print(f"restored {len(wanted)} volume(s) into project {a.project}; start the stack and check it")


# ---------------------------------------------------------------- helper-container subcommands

def inner_pack(root: str) -> None:
    """(In the helper) write a gzip tar of `root` to stdout, numeric owners, no names.

    The volume root itself is the first member ("."), so restore also brings back its owner and
    mode: a restored volume is not empty, so Docker no longer copies the image's /data owner
    into it, and the service (a fixed non-root UID) must still be able to write there.
    """
    with tarfile.open(fileobj=sys.stdout.buffer, mode="w|gz") as tar:
        tar.add(root, arcname=".", recursive=True, filter=_numeric)


def _numeric(ti: tarfile.TarInfo) -> tarfile.TarInfo:
    """Drop user/group names so restore uses only the numeric ids the images run as."""
    ti.uname = ti.gname = ""
    return ti


def inner_unpack(root: str, clear: bool) -> None:
    """(In the helper) extract a gzip tar from stdin into `root`, keeping numeric owners and modes.

    Security: tarfile's "tar" filter refuses absolute paths, '..', links outside `root` and
    device files (CWE-22, CWE-59); the host already checked the members too.
    """
    if clear:
        for entry in os.listdir(root):
            p = os.path.join(root, entry)
            if os.path.isdir(p) and not os.path.islink(p):
                shutil.rmtree(p)
            else:
                os.unlink(p)
    with tarfile.open(fileobj=sys.stdin.buffer, mode="r|gz") as tar:
        for member in tar:
            tar.extract(member, path=root, numeric_owner=True, filter="tar")


def main(argv: list[str] | None = None) -> int:
    """Parse arguments and run one subcommand: 0 success, 1 failure, 2 usage error."""
    ap = argparse.ArgumentParser(description="Back up and restore the Docker volumes of a P2P-AI stack.")
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("list", "backup", "restore"):
        p = sub.add_parser(name)
        p.add_argument("--project", "-p", required=True, help="Compose project name (docker compose ls)")
        if name != "list":
            p.add_argument("--volumes", help="comma-separated short volume names (default: all but model caches)")
        if name == "backup":
            p.add_argument("--out", required=True, help="directory that receives <project>-<time>/")
            p.add_argument("--include-models", action="store_true", help="also back up Ollama model caches")
            p.add_argument("--live", action="store_true",
                           help="allow volumes in use (crash-consistent only; prefer stopping the stack)")
        if name == "restore":
            p.add_argument("--from", dest="from_dir", required=True, help="backup directory")
            p.add_argument("--force", action="store_true", help="replace the contents of non-empty volumes")
    v = sub.add_parser("verify")
    v.add_argument("--from", dest="from_dir", required=True, help="backup directory")
    pk = sub.add_parser("_pack")       # internal: runs inside the helper container
    pk.add_argument("root")
    up = sub.add_parser("_unpack")     # internal: runs inside the helper container
    up.add_argument("root")
    up.add_argument("--clear", action="store_true")
    a = ap.parse_args(argv)
    if a.cmd == "_pack":
        inner_pack(a.root)
        return 0
    if a.cmd == "_unpack":
        inner_unpack(a.root, a.clear)
        return 0
    if hasattr(a, "project") and not PROJECT_RE.fullmatch(a.project):
        print("error: invalid project name", file=sys.stderr)
        return 2
    if getattr(a, "volumes", None) and not all(VOLUME_RE.fullmatch(n.strip()) for n in a.volumes.split(",") if n.strip()):
        print("error: invalid volume name", file=sys.stderr)
        return 2
    try:
        {"list": cmd_list, "backup": cmd_backup, "verify": cmd_verify, "restore": cmd_restore}[a.cmd](a)
    except BackupError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

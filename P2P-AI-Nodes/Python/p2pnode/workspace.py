"""Project copies on this node: workspace sync and snapshots (NODE-SPEC section 3.4; Python port, 2026-11-17).

Purpose: the Python counterpart of the Go node's ``workspace_sync.go`` and ``workspace_prune.go``
(docs/features/node-workspace-sync.md) plus the snapshot half of ``sandbox_workspace.go``
(docs/features/sandbox-workspace-tools.md). With ``workspace_root`` set, a gateway can keep an exact copy of a
project's files here (``workspace_materialize``), remove it (``workspace_drop``, ``workspace_prune``) and run sandbox
jobs and process sessions on a snapshot of it (``run_job`` / ``session_open`` with ``workspace``; feature
``workspace_v1``). TandemForge embeds this node and turns it on only when its user opts in (ADR-0006 phase 5b).
``workspace_delta`` (``delta_v1``, ported 2026-11-17) sends the files that changed in a copy back to the gateway, as
the Go node's ``workspace_delta.go`` does. The workspace toolkit (``tools_v1``) is in ``toolhost.py`` (2026-11-17); it
uses this module's lock and path rules.

How a copy is built: the signed file list is validated, then a fresh hidden folder is filled. A file the current
copy already holds with the same size and SHA-256 is copied locally; any other file is downloaded from the
gateway's ``GET /v1/node/files/{file_id}`` with the session token and the command's grant. Every byte is hashed and
compared with the signed list. Only a complete, verified tree is swapped in; on any error the old copy stays as it
was and the hidden folder is removed. ``.meta-<id>.json`` records the version, manifest and size.

Inputs / trust boundaries: commands are Ed25519-signed by the trusted gateway and verified before they reach this
module, but every path, size and digest is still checked here (defense in depth). Downloaded bytes are untrusted
until their digest matches the signed one. The copy's files are read back only for a snapshot, whose content goes
to the sandbox runner, never executed here.

Security controls:
  - Off unless ``workspace_root`` is set (NIST CM-7); policy op WORKSPACE (mode and origin rule as for
    run_inference) is applied by the node before any of these run (NIST AC-3).
  - Paths: canonical, relative, portable form required: no control characters, no ``<>"|?*``, no Windows device
    names, no trailing dot or space, no duplicate ignoring case, no file used as a folder (CWE-22, CWE-41, CWE-67,
    CWE-178).
  - Limits on file count, file size, copy size and the total of all copies (the operator's disk cap); downloads read
    at most the signed size plus one byte (CWE-400, CWE-770).
  - Integrity: SHA-256 and size of every file against the signed list, and the manifest digest the gateway checks
    (NIST SI-7, CWE-345, CWE-354).
  - The new tree is built in a folder no command can name (it starts with ``.``), files are created exclusively with
    mode 0600, folders 0700 (CWE-59, CWE-732). Snapshots walk the copy without following links and refuse anything
    that is not a regular file or a folder (CWE-59, CWE-61).
  - One materialize, drop, prune or snapshot per copy at a time (CWE-362); errors are fixed codes and texts, never
    paths or OS errors (CWE-209). Logs carry ids and counts only (CWE-532).

Dependencies: Python standard library only (``hashlib``, ``json``, ``os``, ``re``, ``secrets``, ``shutil``,
``stat``, ``threading``, ``base64``).
"""
import base64
import hashlib
import json
import logging
import os
import re
import secrets
import shutil
import stat
import threading
import time

from . import file_history

log = logging.getLogger("p2pnode.workspace")

# Advertised under capabilities.workspace.features; the gateway sends a command only to a node that lists it.
SYNC_FEATURE = "sync_v1"
PRUNE_FEATURE = "prune_v1"
# Listed under sandbox.node_features: run_job / session_open may carry a workspace snapshot.
SNAPSHOT_FEATURE = "workspace_v1"
# Advertised under capabilities.workspace.features: workspace_delta brings a copy's changes back (Go: delta_v1).
DELTA_FEATURE = "delta_v1"
# The manifest file a delta reads is capped (10000 entries fit easily), as in the Go node.
MAX_META_BYTES = 32 << 20

# The Go node's WorkspaceLimits defaults (workspace.go): per copy, per file, entries, name length.
MAX_COPY_BYTES = 512 << 20
MAX_FILE_BYTES = 32 << 20
MAX_FILES = 5000
MAX_NAME_BYTES = 255
MAX_PATH_BYTES = 4096
# The gateway's highest keep-list (node_workspace_prune.go).
MAX_KEEP = 10000
# Snapshot bounds a signed run_job.workspace may ask for (NODE-SPEC 3.2).
SNAPSHOT_MAX_FILES = 65536
SNAPSHOT_MAX_BYTES = 268435456
# Download pacing, as in the Go node: at least 64 KiB/s plus 60 s; five attempts on 429/503; waits of at most 30 s.
MIN_FETCH_RATE = 64 << 10
MAX_FETCH_ATTEMPTS = 5
MAX_RETRY_WAIT_S = 30.0

ID_RE = re.compile(r"prj-[0-9a-f]{32}")
_HEX64 = re.compile(r"[0-9a-f]{64}")
_HEX32 = re.compile(r"[0-9a-f]{32}")
# Names under workspace_root that belong to a copy: its folder, its manifest (and a temporary one), the hidden build
# and swap folders, a snapshot store and a file history (the Go node's syncEntryRe).
_ENTRY_RE = re.compile(r"(?:(prj-[0-9a-f]{32})|\.meta-(prj-[0-9a-f]{32})\.json(?:\.tmp-[0-9a-f]{16})?|"
                       r"\.(?:sync|old)-(prj-[0-9a-f]{32})-[0-9a-f]{16}|\.snap-(prj-[0-9a-f]{32})|"
                       r"\.hist-(prj-[0-9a-f]{32})\.jsonl(?:\.tmp)?)")
_WIN_DEVICES = frozenset({"con", "prn", "aux", "nul"} |
                         {p + d for p in ("com", "lpt") for d in "0123456789¹²³"})
_BAD_CHARS = frozenset('<>"|?*')


class WorkspaceError(Exception):
    """A refused or failed workspace command: ``code`` is a NODE-SPEC error code, ``message`` a fixed text."""

    def __init__(self, code, message):
        super().__init__(message)
        self.code, self.message = code, message


def _whole(v, lo, hi):
    """``v`` as an int when it is a whole JSON number in [lo, hi], else None (bool is refused: it is an int here)."""
    if isinstance(v, bool) or not isinstance(v, (int, float)) or v != int(v):
        return None
    v = int(v)
    return v if lo <= v <= hi else None


def valid_path(p, max_name=MAX_NAME_BYTES):
    """True when ``p`` is a canonical, portable, workspace-relative file path (the Go node's validSyncPath).

    Security: refuses drive letters and streams (``:``), backslashes, absolute paths, ``.``/``..`` and empty parts,
    control characters, characters Windows refuses, trailing dots or spaces and device names, so the same list is
    safe on every operating system the node runs on (CWE-22, CWE-41, CWE-67).
    """
    if not isinstance(p, str) or not p or len(p.encode("utf-8", "surrogatepass")) > MAX_PATH_BYTES:
        return False
    if ":" in p or "\\" in p or "\x00" in p or p.startswith("/"):
        return False
    for seg in p.split("/"):
        if seg in ("", ".", "..") or len(seg.encode("utf-8", "surrogatepass")) > max_name:
            return False
        if seg.endswith((".", " ")):
            return False
        if any(ord(c) < 0x20 or ord(c) == 0x7F or c in _BAD_CHARS for c in seg):
            return False
        if seg.split(".", 1)[0].rstrip(" ").lower() in _WIN_DEVICES:
            return False
    return True


def manifest_digest(files):
    """SHA-256 over ``path \\n sha256 \\n decimal(bytes) \\n`` of every file in byte order of path (NODE-SPEC 3.4)."""
    h = hashlib.sha256()
    for f in sorted(files, key=lambda f: f["path"].encode("utf-8")):
        h.update(("%s\n%s\n%d\n" % (f["path"], f["sha256"], f["bytes"])).encode("utf-8"))
    return h.hexdigest()


def parse_files(raw, max_files, max_copy, max_file):
    """Validate a materialize file list; return ``(files sorted by path, total bytes)``.

    Raises:
        WorkspaceError: ``invalid_argument`` for a malformed entry, path, digest, id or size, a duplicate (also
        ignoring case) or a file used as a folder; ``resource_exhausted`` past this node's limits.
    Security: every check the gateway made is repeated, so the node never depends on it alone (CWE-20, CWE-22).
    """
    if not isinstance(raw, list):
        raise WorkspaceError("invalid_argument", "files must be a list")
    if len(raw) > max_files:
        raise WorkspaceError("resource_exhausted", "too many files for this node")
    files, exact, folded, total = [], set(), set(), 0
    for item in raw:
        if not isinstance(item, dict):
            raise WorkspaceError("invalid_argument", "bad file entry")
        size = _whole(item.get("bytes"), 0, 1 << 53)
        if size is None:
            raise WorkspaceError("invalid_argument", "bad file size")
        sha, fid, path = item.get("sha256"), item.get("file_id"), item.get("path")
        if not (isinstance(sha, str) and _HEX64.fullmatch(sha) and isinstance(fid, str) and _HEX32.fullmatch(fid)):
            raise WorkspaceError("invalid_argument", "bad file digest or id")
        if not valid_path(path):
            raise WorkspaceError("invalid_argument", "bad file path")
        if size > max_file:
            raise WorkspaceError("resource_exhausted", "file too large for this node")
        total += size
        if total > max_copy:
            raise WorkspaceError("resource_exhausted", "workspace too large for this node")
        key = path.lower()
        if path in exact or key in folded:
            raise WorkspaceError("invalid_argument", "duplicate file path")
        exact.add(path)
        folded.add(key)
        files.append({"path": path, "sha256": sha, "bytes": size, "file_id": fid})
    # SECURITY: a file must not also be a folder of another one ("a" and "a/b") (CWE-41).
    for f in files:
        segs = f["path"].lower().split("/")
        for i in range(1, len(segs)):
            if "/".join(segs[:i]) in folded:
                raise WorkspaceError("invalid_argument", "a file is used as a directory")
    files.sort(key=lambda f: f["path"].encode("utf-8"))
    return files, total


def parse_snapshot_ref(raw):
    """Validate a signed ``workspace`` field of run_job / session_open; return ``{workspace_id, max_files, max_bytes}``.

    Raises:
        WorkspaceError("invalid_argument", ...): not an object, an id that is not ``prj-`` and 32 hex, or bounds
        outside 1-65536 files and 1-268435456 bytes (NODE-SPEC 3.2).
    """
    if not isinstance(raw, dict):
        raise WorkspaceError("invalid_argument", "workspace must be an object")
    wid = raw.get("workspace_id")
    if not isinstance(wid, str) or not ID_RE.fullmatch(wid):
        raise WorkspaceError("invalid_argument", "workspace.workspace_id is invalid")
    mf = _whole(raw.get("max_files"), 1, SNAPSHOT_MAX_FILES)
    mb = _whole(raw.get("max_bytes"), 1, SNAPSHOT_MAX_BYTES)
    if mf is None or mb is None:
        raise WorkspaceError("invalid_argument", "workspace limits are invalid")
    return {"workspace_id": wid, "max_files": mf, "max_bytes": mb}


def _retry_after(value):
    try:
        s = int(str(value).strip())
    except ValueError:
        return 1.0
    return float(min(max(s, 1), MAX_RETRY_WAIT_S))


class Manager:
    """The project copies under one ``workspace_root``.

    Args:
        root (str): absolute folder for the copies (created 0700 when missing).
        max_total_bytes (int): the operator's cap on all copies together (TandemForge: 2 GiB by default).
        max_copy_bytes, max_file_bytes, max_files (int): per-copy limits, advertised to the gateway.
    Security: the root is the only folder this class writes to; names inside it are generated or validated here.
    """

    def __init__(self, root, max_total_bytes, max_copy_bytes=MAX_COPY_BYTES, max_file_bytes=MAX_FILE_BYTES,
                 max_files=MAX_FILES):
        if not isinstance(root, str) or not os.path.isabs(root):
            raise ValueError("workspace_root must be an absolute path")
        self.root = os.path.realpath(root)
        os.makedirs(self.root, mode=0o700, exist_ok=True)
        self.max_total = int(max_total_bytes)
        self.max_copy = min(int(max_copy_bytes), self.max_total)
        self.max_file = min(int(max_file_bytes), self.max_copy)
        self.max_files = int(max_files)
        self._locks = set()
        self._mu = threading.Lock()

    # ---- capabilities ----
    def caps(self):
        """The ``workspace`` entry of the node's capabilities."""
        return {"features": [SYNC_FEATURE, PRUNE_FEATURE, DELTA_FEATURE], "max_files": self.max_files,
                "max_bytes": self.max_copy, "max_file_bytes": self.max_file}

    # ---- locking ----
    def _lock(self, wid):
        """Take the copy's lock without waiting; False when another command holds it (CWE-362)."""
        with self._mu:
            if wid in self._locks:
                return False
            self._locks.add(wid)
            return True

    def _unlock(self, wid):
        with self._mu:
            self._locks.discard(wid)

    # ---- helpers ----
    def _meta_path(self, wid):
        return os.path.join(self.root, ".meta-" + wid + ".json")

    def _read_meta(self, wid):
        try:
            with open(self._meta_path(wid), "rb") as f:
                raw = f.read(MAX_META_BYTES + 1)
            if len(raw) > MAX_META_BYTES:  # SECURITY: bounded read (CWE-400)
                return None
            m = json.loads(raw)
            return m if isinstance(m, dict) else None
        except (OSError, ValueError):
            return None

    def _clean_leftovers(self, wid):
        """Remove hidden folders and files an interrupted command on ``wid`` left. Caller holds the lock."""
        try:
            names = os.listdir(self.root)
        except OSError:
            return
        for name in names:
            if (name.startswith((".sync-" + wid + "-", ".old-" + wid + "-", ".meta-" + wid + ".json.tmp-")) or
                    name == ".snap-" + wid):
                _remove(os.path.join(self.root, name))

    def used_bytes(self, exclude=""):
        """Bytes held by every copy except ``exclude``, from their manifests (the disk cap's measure)."""
        total = 0
        try:
            names = os.listdir(self.root)
        except OSError:
            return 0
        for name in names:
            m = re.fullmatch(r"\.meta-(prj-[0-9a-f]{32})\.json", name)
            if not m or m.group(1) == exclude:
                continue
            meta = self._read_meta(m.group(1))
            b = _whole((meta or {}).get("bytes"), 0, 1 << 53)
            total += b or 0
        return total

    # ---- commands ----
    def materialize(self, body, fetch, stop):
        """Run ``workspace_materialize``; return the result fields.

        Args:
            body (dict): the verified command body.
            fetch (callable): ``fetch(file_id, grant, size, timeout) -> (status, data, retry_after)``.
            stop (threading.Event): set when the node shuts down.
        Raises:
            WorkspaceError: see NODE-SPEC 3.4 for the codes.
        """
        wid = body.get("workspace_id")
        if not isinstance(wid, str) or not ID_RE.fullmatch(wid):
            raise WorkspaceError("invalid_argument", "invalid workspace id")
        grant = body.get("grant")
        if not isinstance(grant, str) or not _HEX64.fullmatch(grant):
            raise WorkspaceError("invalid_argument", "invalid grant")
        version = _whole(body.get("version"), 0, 1 << 53)
        if version is None:
            raise WorkspaceError("invalid_argument", "invalid version")
        files, total = parse_files(body.get("files"), self.max_files, self.max_copy, self.max_file)
        digest = manifest_digest(files)
        # SECURITY: the signed totals must agree with the list itself (CWE-345).
        if _whole(body.get("total_bytes"), 0, 1 << 53) != total or body.get("manifest_sha256") != digest:
            raise WorkspaceError("invalid_argument", "file list does not match its totals")
        if not self._lock(wid):
            raise WorkspaceError("aborted", "workspace is busy")
        try:
            # SECURITY: the operator's cap on all copies together (CWE-400, CWE-770); the copy being replaced does not
            # count, its new size does.
            if self.used_bytes(exclude=wid) + total > self.max_total:
                raise WorkspaceError("resource_exhausted", "this node's space for project copies is full")
            self._clean_leftovers(wid)
            suffix = secrets.token_hex(8)
            staging = os.path.join(self.root, ".sync-" + wid + "-" + suffix)
            os.mkdir(staging, 0o700)
            live = os.path.join(self.root, wid)
            done = False
            try:
                fetched = reused = 0
                for f in files:
                    if stop.is_set():
                        raise WorkspaceError("aborted", "node is stopping")
                    dst = os.path.join(staging, *f["path"].split("/"))
                    os.makedirs(os.path.dirname(dst), mode=0o700, exist_ok=True)
                    if _copy_if_same(os.path.join(live, *f["path"].split("/")), dst, f):
                        reused += 1
                        continue
                    self._fetch_one(dst, f, grant, fetch, stop)
                    fetched += 1
                # "entries" is the manifest itself (path, sha256, bytes): a later workspace_delta compares the folder
                # with it. A copy made before 2026-11-17 has no entries; a delta on it is refused until it is copied again.
                meta = {"workspace_id": wid, "project_id": str(body.get("project_id", ""))[:128], "version": version,
                        "manifest_sha256": digest, "bytes": total, "files": len(files), "synced_at": int(time.time()),
                        "entries": [{"path": f["path"], "sha256": f["sha256"], "bytes": f["bytes"]} for f in files]}
                tmp = self._meta_path(wid) + ".tmp-" + suffix
                _write_new(tmp, json.dumps(meta).encode("utf-8"))
                old = os.path.join(self.root, ".old-" + wid + "-" + suffix)
                had_old = os.path.lexists(live)
                if had_old:
                    os.rename(live, old)
                try:
                    os.rename(staging, live)
                except OSError:
                    if had_old:
                        os.rename(old, live)
                    raise
                done = True
                os.replace(tmp, self._meta_path(wid))
                if had_old:
                    _remove(old)
                # NODE-SPEC 9.2: the history goes on across versions; one entry for the refresh (never fails it).
                file_history.record(self.root, wid, [file_history.synced(len(files), version)])
            except OSError:
                raise WorkspaceError("internal", "workspace copy failed")
            finally:
                if not done:
                    _remove(staging)
                self._clean_leftovers(wid)
        finally:
            self._unlock(wid)
        log.info("workspace %s version %d ready (%d file(s), %d fetched, %d reused)", wid, version, len(files),
                 fetched, reused)
        return {"workspace_id": wid, "version": version, "files": len(files), "bytes": total, "fetched": fetched,
                "reused": reused, "manifest_sha256": digest}

    def _fetch_one(self, dst, f, grant, fetch, stop):
        """Download one granted file into ``dst`` and verify it (NODE-SPEC 3.4 status mapping)."""
        attempt = 0
        while True:
            attempt += 1
            try:
                status, data, wait = fetch(f["file_id"], grant, f["bytes"], 60.0 + f["bytes"] / MIN_FETCH_RATE)
            except OSError:
                raise WorkspaceError("unavailable", "gateway unreachable")
            if status == 200:
                # SECURITY: exact size and SHA-256 of the signed entry, before anything is written (CWE-345).
                if len(data) != f["bytes"] or hashlib.sha256(data).hexdigest() != f["sha256"]:
                    raise WorkspaceError("data_loss", "file does not match its signed digest")
                _write_new(dst, data)
                return
            if status in (429, 503) and attempt < MAX_FETCH_ATTEMPTS:
                if stop.wait(_retry_after(wait)):
                    raise WorkspaceError("aborted", "node is stopping")
                continue
            if status == 401:
                raise WorkspaceError("unavailable", "gateway session expired")
            if status == 403:
                raise WorkspaceError("permission_denied", "gateway refused the file")
            if status in (404, 409):
                raise WorkspaceError("aborted", "the workspace changed on the gateway")
            raise WorkspaceError("unavailable", "gateway could not send the file")

    def drop(self, body):
        """Run ``workspace_drop``: delete the copy and its manifest."""
        wid = body.get("workspace_id")
        if not isinstance(wid, str) or not ID_RE.fullmatch(wid):
            raise WorkspaceError("invalid_argument", "invalid workspace id")
        if not self._lock(wid):
            raise WorkspaceError("aborted", "workspace is busy")
        try:
            self._clean_leftovers(wid)
            if not _remove(os.path.join(self.root, wid)):
                raise WorkspaceError("internal", "workspace drop failed")
            _remove(self._meta_path(wid))
            file_history.drop(self.root, wid)  # SECURITY: no history outlives its copy (NIST SI-12)
        finally:
            self._unlock(wid)
        log.info("workspace %s dropped", wid)
        return {}

    def prune(self, body):
        """Run ``workspace_prune``: delete every copy whose id is not in ``keep``; return ``{removed, kept, busy}``.

        Security: a malformed keep-list deletes nothing (the gateway and node disagree; fail safe).
        """
        keep_raw = body.get("keep")
        if not isinstance(keep_raw, list) or len(keep_raw) > MAX_KEEP:
            raise WorkspaceError("invalid_argument", "keep must be a list of at most 10000")
        keep = set()
        for v in keep_raw:
            if not isinstance(v, str) or not ID_RE.fullmatch(v):
                raise WorkspaceError("invalid_argument", "invalid workspace id in keep list")
            keep.add(v)
        try:
            names = os.listdir(self.root)
        except OSError:
            raise WorkspaceError("internal", "workspace prune failed")
        present = set()
        for name in names:
            m = _ENTRY_RE.fullmatch(name)
            if m:
                present.update(g for g in m.groups() if g)
        removed = kept = busy = 0
        for wid in sorted(present):
            if wid in keep:
                kept += 1
                continue
            if not self._lock(wid):
                busy += 1
                continue
            try:
                self._clean_leftovers(wid)
                ok = _remove(os.path.join(self.root, wid))
                ok = _remove(self._meta_path(wid)) and ok
                file_history.drop(self.root, wid)  # SECURITY: no history outlives its copy (NIST SI-12)
            finally:
                self._unlock(wid)
            if ok:
                removed += 1
            else:
                log.warning("workspace %s could not be fully removed", wid)
        log.info("workspace prune removed %d, kept %d, skipped %d busy", removed, kept, busy)
        return {"removed": removed, "kept": kept, "busy": busy}

    def delta(self, body, upload, stop):
        """Run ``workspace_delta``: send the files that changed in a copy since it was made; return the result fields.

        Args:
            body (dict): the verified command: ``workspace_id``, ``version``, ``manifest_sha256``, ``grant``,
                ``max_changes``, ``max_bytes``, ``max_file_bytes`` (NODE-SPEC 3.4, Go node extension).
            upload (callable): ``upload(path, data, sha256, grant, timeout) -> (status, body, retry_after)``, a POST to
                the gateway's ``/v1/node/files``.
            stop (threading.Event): set when the node shuts down.
        Returns:
            ``{workspace_id, version, base_manifest_sha256, manifest_sha256, files, bytes, changes: [{path, file_id}],
            deleted: [path]}``; the gateway recomputes the digest of the new tree.
        Raises:
            WorkspaceError: ``invalid_argument`` (malformed command), ``aborted`` (busy, another version, a file changed
            while read), ``not_found`` (no copy or no manifest), ``failed_precondition`` (a link, special file or name
            that cannot be sent), ``resource_exhausted`` (past the limits), upload errors as in the Go node.
        Security: only a copy whose saved manifest names exactly the signed version and digest (CWE-345); the walk
        never follows links and refuses special files and names that are not portable or differ only in case
        (CWE-59, CWE-22, CWE-178); each file is hashed and later re-read as the same regular file of the same size,
        and the bytes sent must still have the walked digest (CWE-367); the node's limits bound the walk and the
        command's limits, capped by the node's, bound what is sent (CWE-400, CWE-770); holds the copy's lock, so no
        materialize, drop, prune or snapshot changes it meanwhile (CWE-362).
        """
        wid = body.get("workspace_id")
        if not isinstance(wid, str) or not ID_RE.fullmatch(wid):
            raise WorkspaceError("invalid_argument", "invalid workspace id")
        grant, manifest = body.get("grant"), body.get("manifest_sha256")
        if not isinstance(grant, str) or not _HEX64.fullmatch(grant):
            raise WorkspaceError("invalid_argument", "invalid grant")
        version = _whole(body.get("version"), 0, 1 << 53)
        if version is None or not isinstance(manifest, str) or not _HEX64.fullmatch(manifest):
            raise WorkspaceError("invalid_argument", "invalid version or manifest digest")
        max_changes = _command_limit(body.get("max_changes"), self.max_files)
        max_bytes = _command_limit(body.get("max_bytes"), self.max_copy)
        max_file = _command_limit(body.get("max_file_bytes"), self.max_file)
        if not (max_changes and max_bytes and max_file):
            raise WorkspaceError("invalid_argument", "invalid limits")
        if not self._lock(wid):
            raise WorkspaceError("aborted", "workspace is busy")
        try:
            meta = self._read_meta(wid)
            entries = (meta or {}).get("entries")
            if not isinstance(entries, list):
                raise WorkspaceError("not_found", "no copy of this workspace")
            base = {}
            for e in entries:
                if not (isinstance(e, dict) and valid_path(e.get("path")) and isinstance(e.get("sha256"), str)
                        and _whole(e.get("bytes"), 0, 1 << 53) is not None):
                    raise WorkspaceError("not_found", "no copy of this workspace")
                base[e["path"]] = e
            # SECURITY: compare with exactly the version the gateway names, whose digest the manifest still has.
            if (meta.get("workspace_id") != wid or meta.get("version") != version or
                    meta.get("manifest_sha256") != manifest or manifest_digest(list(base.values())) != manifest):
                raise WorkspaceError("aborted", "workspace copy is not the expected version")
            tree, total = self._walk(wid)
            changes, upload_bytes, present = [], 0, set()
            for f in tree:
                present.add(f["path"])
                b = base.get(f["path"])
                if b is not None and b["sha256"] == f["sha256"] and b["bytes"] == f["bytes"]:
                    continue
                if f["bytes"] > max_file:
                    raise WorkspaceError("resource_exhausted", "a changed file is too large to send")
                upload_bytes += f["bytes"]
                changes.append(f)
            deleted = [e["path"] for e in sorted(base.values(), key=lambda e: e["path"].encode("utf-8"))
                       if e["path"] not in present]
            if len(changes) + len(deleted) > max_changes:
                raise WorkspaceError("resource_exhausted", "too many changes to send")
            if upload_bytes > max_bytes:
                raise WorkspaceError("resource_exhausted", "changes too large to send")
            out = []
            for f in changes:
                if stop.is_set():
                    raise WorkspaceError("aborted", "node is stopping")
                out.append({"path": f["path"], "file_id": self._upload_one(f, grant, upload, stop)})
        finally:
            self._unlock(wid)
        files = [{"path": f["path"], "sha256": f["sha256"], "bytes": f["bytes"]} for f in tree]
        log.info("workspace %s version %d: sent %d changed file(s), %d deleted", wid, version, len(out), len(deleted))
        return {"workspace_id": wid, "version": version, "base_manifest_sha256": manifest,
                "manifest_sha256": manifest_digest(files), "files": len(files), "bytes": total,
                "changes": out, "deleted": deleted}

    def _walk(self, wid):
        """Every regular file of copy ``wid`` as ``{path, sha256, bytes, abs, st}`` in path order, and the total size.

        Security: links, special files, names that are not portable, case-only duplicates and a file that is also a
        folder ignoring case stop the walk (CWE-59, CWE-22, CWE-178); the node's own limits bound it (CWE-400).
        Caller holds the copy's lock.
        """
        live = os.path.join(self.root, wid)
        try:
            st = os.lstat(live)
        except OSError:
            raise WorkspaceError("not_found", "no copy of this workspace")
        if not stat.S_ISDIR(st.st_mode):
            raise WorkspaceError("not_found", "no copy of this workspace")
        files, folded, total = [], set(), 0
        stack = [("", live)]
        while stack:
            rel, path = stack.pop()
            try:
                entries = list(os.scandir(path))
            except OSError:
                raise WorkspaceError("internal", "workspace delta failed")
            for e in entries:
                r = e.name if not rel else rel + "/" + e.name
                if e.is_symlink():
                    raise WorkspaceError("failed_precondition", "workspace holds a link or special file")
                if e.is_dir(follow_symlinks=False):
                    stack.append((r, e.path))
                    continue
                if not e.is_file(follow_symlinks=False):
                    raise WorkspaceError("failed_precondition", "workspace holds a link or special file")
                if not valid_path(r):
                    raise WorkspaceError("failed_precondition", "workspace holds a name that cannot be sent")
                key = r.lower()
                if key in folded:
                    raise WorkspaceError("failed_precondition", "workspace holds two names that differ only in case")
                folded.add(key)
                if len(files) >= self.max_files:
                    raise WorkspaceError("resource_exhausted", "too many files in the workspace")
                s = e.stat(follow_symlinks=False)
                if s.st_size > self.max_file:
                    raise WorkspaceError("resource_exhausted", "a file is too large")
                total += s.st_size
                if total > self.max_copy:
                    raise WorkspaceError("resource_exhausted", "workspace too large")
                files.append({"path": r, "abs": e.path, "st": s, "bytes": s.st_size,
                              "sha256": hashlib.sha256(_read_same(e.path, s)).hexdigest()})
        # SECURITY: a file must not also be a folder ignoring case ("A" and "a/b") (CWE-178).
        for f in files:
            segs = f["path"].lower().split("/")
            for i in range(1, len(segs)):
                if "/".join(segs[:i]) in folded:
                    raise WorkspaceError("failed_precondition", "workspace holds a file and a folder of the same name")
        files.sort(key=lambda f: f["path"].encode("utf-8"))
        return files, total

    def _upload_one(self, f, grant, upload, stop):
        """Send one changed file and return the gateway's file id (the Go node's status mapping)."""
        attempt = 0
        while True:
            attempt += 1
            data = _read_same(f["abs"], f["st"])
            # SECURITY: the bytes sent must still be the ones walked; the gateway checks the digest again (CWE-367).
            if hashlib.sha256(data).hexdigest() != f["sha256"]:
                raise WorkspaceError("aborted", "workspace changed while it was read")
            try:
                status, answer, wait = upload(f["path"], data, f["sha256"], grant, 60.0 + f["bytes"] / MIN_FETCH_RATE)
            except OSError:
                raise WorkspaceError("unavailable", "gateway unreachable")
            if status == 200:
                try:
                    fid = json.loads(answer).get("file_id")
                except (ValueError, AttributeError):
                    fid = None
                if not isinstance(fid, str) or not _HEX32.fullmatch(fid):
                    raise WorkspaceError("unavailable", "gateway sent an invalid answer")
                return fid
            if status in (429, 503) and attempt < MAX_FETCH_ATTEMPTS:
                if stop.wait(_retry_after(wait)):
                    raise WorkspaceError("aborted", "node is stopping")
                continue
            raise WorkspaceError(*_UPLOAD_ERRORS.get(status, ("unavailable", "gateway could not store the file")))

    def snapshot(self, ref):
        """The files of copy ``ref["workspace_id"]`` as ``[{path, data}]`` (base64, in path order) for the runner.

        Raises:
            WorkspaceError: ``aborted`` (busy, or a file changed while read), ``not_found`` (no copy),
            ``failed_precondition`` (a link, special file or a name the runner would refuse), ``resource_exhausted``
            (more files or bytes than the signed bounds).
        Security: the walk never follows links and refuses anything but folders and regular files (CWE-59, CWE-61);
        each file is opened without following a link where the OS allows it and must still be the file that was
        listed, with the listed size (CWE-367); the bounds are checked before any content is read (CWE-770). The
        copy itself is never written: changes the steps make stay in the sandbox.
        """
        wid = ref["workspace_id"]
        if not self._lock(wid):
            raise WorkspaceError("aborted", "workspace is busy")
        try:
            live = os.path.join(self.root, wid)
            try:
                st = os.lstat(live)
            except OSError:
                raise WorkspaceError("not_found", "no copy of this workspace on this node")
            if not stat.S_ISDIR(st.st_mode):
                raise WorkspaceError("failed_precondition", "the workspace copy is not a folder")
            listed, total = [], 0
            stack = [("", live)]
            while stack:
                rel, path = stack.pop()
                try:
                    entries = list(os.scandir(path))
                except OSError:
                    raise WorkspaceError("internal", "the workspace copy could not be read")
                for e in entries:
                    r = e.name if not rel else rel + "/" + e.name
                    if e.is_symlink():
                        raise WorkspaceError("failed_precondition", "the workspace copy holds a link")
                    if e.is_dir(follow_symlinks=False):
                        stack.append((r, e.path))
                        continue
                    if not e.is_file(follow_symlinks=False) or not valid_path(r):
                        raise WorkspaceError("failed_precondition", "the workspace copy holds a file the runner refuses")
                    s = e.stat(follow_symlinks=False)
                    listed.append((r, e.path, s))
                    total += s.st_size
                    if len(listed) > ref["max_files"] or total > ref["max_bytes"]:
                        raise WorkspaceError("resource_exhausted", "the workspace is larger than the signed limit")
            listed.sort(key=lambda x: x[0].encode("utf-8"))
            out = []
            for r, path, s in listed:
                data = _read_same(path, s)
                out.append({"path": r, "data": base64.b64encode(data).decode("ascii")})
            return out
        finally:
            self._unlock(wid)


# The gateway's answers to a delta upload, as the Go node maps them (workspace_delta.go uploadDeltaFile).
_UPLOAD_ERRORS = {
    401: ("unavailable", "gateway session expired"),
    403: ("permission_denied", "gateway refused the upload"),
    409: ("aborted", "a file changed while it was sent"),
    413: ("resource_exhausted", "gateway refused the size"),
    507: ("resource_exhausted", "gateway refused the size"),
    415: ("failed_precondition", "gateway refused a file type"),
    400: ("invalid_argument", "gateway refused a file name"),
}


def _command_limit(v, node_max):
    """A positive whole-number limit from a command, capped by this node's own limit; 0 when missing or invalid."""
    n = _whole(v, 1, 1 << 53)
    return 0 if n is None else min(n, node_max)


# ---- file helpers ----

def _remove(path):
    """Delete a file or folder tree without following links; True when nothing is left."""
    try:
        if os.path.islink(path) or not os.path.isdir(path):
            os.remove(path)
        else:
            shutil.rmtree(path)
    except FileNotFoundError:
        return True
    except OSError:
        return not os.path.lexists(path)
    return True


def _write_new(dst, data):
    """Create ``dst`` exclusively with mode 0600 and write ``data`` (CWE-59, CWE-732)."""
    flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(dst, flags, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(data)


def _read_same(path, listed):
    """Read a listed file, checking it is still that regular file with that size (CWE-367)."""
    flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags)
    except OSError:
        raise WorkspaceError("aborted", "the workspace copy changed while it was read")
    with os.fdopen(fd, "rb") as f:
        s = os.fstat(f.fileno())
        same = stat.S_ISREG(s.st_mode) and s.st_size == listed.st_size and (
            os.name == "nt" or (s.st_ino, s.st_dev) == (listed.st_ino, listed.st_dev))
        if not same:
            raise WorkspaceError("aborted", "the workspace copy changed while it was read")
        data = f.read(listed.st_size + 1)
    if len(data) != listed.st_size:
        raise WorkspaceError("aborted", "the workspace copy changed while it was read")
    return data


def _copy_if_same(src, dst, f):
    """Copy ``src`` to ``dst`` when it is a regular file with ``f``'s size and SHA-256; True when copied.

    Security: old content is reused only when its digest equals the signed one (NIST SI-7).
    """
    try:
        s = os.lstat(src)
    except OSError:
        return False
    if not stat.S_ISREG(s.st_mode) or s.st_size != f["bytes"]:
        return False
    try:
        data = _read_same(src, s)
    except WorkspaceError:
        return False
    if hashlib.sha256(data).hexdigest() != f["sha256"]:
        return False
    try:
        _write_new(dst, data)
    except OSError:
        return False
    return True

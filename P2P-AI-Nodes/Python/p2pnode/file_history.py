"""File history of the project copies on this node (NODE-SPEC section 9.2).

Purpose: the Python counterpart of the Go node's ``file_history.go``. For each project copy (``prj-<32 hex>``) the node
keeps what changed in it: every file a workspace tool created, changed, moved or deleted, every folder it made, every
snapshot restore and every copy refresh from the gateway, with the time and, for text files of at most 1 MiB, how
many lines were added and removed. The volunteer's desktop app shows it as a "Files and history" timeline. It is
served read-only by the loopback status server:

    GET /changes                         the copies that have a history: [{workspace, last_time, bytes}]
    GET /changes?workspace=<id>&limit=N  that copy's changes, newest first (N 1 to 1000, default 200)

Where it is kept: one owner-only JSON-lines file per copy, ``.hist-<id>.jsonl`` directly under ``workspace_root``,
beside the copy's manifest, so it survives a restart and is removed with the copy (``workspace_drop``, ``prune``).

Inputs / trust boundaries: paths come from tool arguments a model wrote; they passed ``toolhost.valid_tool_path``
before the call and are cleaned and cut again here (CWE-117). File contents are read only to count lines and are
never stored or returned (CWE-200). The ``workspace`` query value is checked against the copy id pattern before any
file is opened (CWE-22).

Security controls:
  - Metadata only: kind, path, sizes, line counts, time and the tool's name; never contents, arguments or results
    (CWE-200, CWE-532; NIST SI-12).
  - No link is followed: files are lstat'ed, opened with O_NOFOLLOW where the OS has it, and checked to be the same
    file (CWE-59, CWE-367); the history file is created 0600 and only appended to or replaced by rename.
  - Bounded: files over 1 MiB or with NUL bytes are not counted; a history over 1 MiB is cut to its newest half; a
    read returns at most 1000 entries from at most 2 MiB (CWE-400).
  - Written under the copy's lock (the caller holds it) plus a module lock (CWE-362).
  - Fail open for the history only: an error writing it is logged and never fails the work it describes.

Dependencies: Python standard library only; ``activity.clean_text`` for the shared cleaning rule.
"""

import json
import logging
import os
import re
import stat
import threading
import time

from . import activity

# The project copy id (workspace.ID_RE; kept here so workspace.py can import this module).
ID_RE = re.compile(r"prj-[0-9a-f]{32}")

log = logging.getLogger("p2pnode.history")

PREFIX = ".hist-"
SUFFIX = ".jsonl"
TEXT_MAX = 1 << 20  # largest file whose lines are counted
FILE_MAX = 1 << 20  # a history larger than this is cut to its newest half
READ_MAX = 2 << 20  # most bytes read back for one answer
LIST_MAX = 1000
LIST_DEFAULT = 200
PATH_CHARS = 512
WRITE_TOOLS = ("write_file", "make_directory", "delete_path", "move_path", "workspace_restore")

# Serializes history file writes across copies (each copy is also under its own lock).
_mu = threading.Lock()
_NOFOLLOW = getattr(os, "O_NOFOLLOW", 0)


def enabled(wid):
    """Whether a workspace keeps a history: project copies only (their whole life cycle is this node's)."""
    return isinstance(wid, str) and ID_RE.fullmatch(wid) is not None


def hist_file(root, wid):
    return os.path.join(root, PREFIX + wid + SUFFIX)


class State:
    """What a path held before or after a change. ``text`` is kept only in memory, only to count lines."""

    __slots__ = ("exists", "dir", "regular", "size", "text")

    def __init__(self, exists=False, is_dir=False, regular=False, size=0, text=None):
        self.exists, self.dir, self.regular, self.size, self.text = exists, is_dir, regular, size, text


def state_of(root, wid, rel):
    """Read what ``rel`` (checked by valid_tool_path) holds in copy ``wid``, without following links."""
    if rel == "":
        return State(True, True)
    p = os.path.join(root, wid, *rel.split("/"))
    try:
        st = os.lstat(p)
    except OSError:
        return State()
    s = State(True, stat.S_ISDIR(st.st_mode), stat.S_ISREG(st.st_mode), st.st_size)
    if not s.regular or st.st_size > TEXT_MAX:
        return s
    try:
        # SECURITY: O_NOFOLLOW plus a same-file check, so a link swapped in after lstat is not read (CWE-59, CWE-367).
        fd = os.open(p, os.O_RDONLY | _NOFOLLOW | getattr(os, "O_BINARY", 0))
    except OSError:
        return s
    try:
        fst = os.fstat(fd)
        if (fst.st_dev, fst.st_ino) != (st.st_dev, st.st_ino):
            return s
        chunks, left = [], TEXT_MAX + 1
        while left > 0:
            b = os.read(fd, min(left, 1 << 16))
            if not b:
                break
            chunks.append(b)
            left -= len(b)
        data = b"".join(chunks)
    except OSError:
        return s
    finally:
        os.close(fd)
    if len(data) > TEXT_MAX or b"\0" in data:
        return s
    s.text = data
    return s


def split_lines(b):
    if not b:
        return []
    s = b.replace(b"\r\n", b"\n")
    if s.endswith(b"\n"):
        s = s[:-1]
    return s.split(b"\n")


def line_counts(a, b):
    """Lines added and removed between ``a`` and ``b``, counted as multisets of lines (a line diff when none moved)."""
    count = {}
    for line in split_lines(a):
        count[line] = count.get(line, 0) + 1
    added = 0
    for line in split_lines(b):
        if count.get(line, 0) > 0:
            count[line] -= 1
        else:
            added += 1
    return added, sum(count.values())


def paths_of(tool, args):
    """The path arguments whose states ``tool_changes`` needs."""
    keys = {"write_file": ("path",), "make_directory": ("path",), "delete_path": ("path",),
            "move_path": ("from", "to")}.get(tool, ())
    return [args[k] for k in keys if isinstance(args.get(k), str) and args[k] != ""]


def _entry(kind, tool, path="", before=0, after=0):
    return {"kind": kind, "path": path, "bytes_before": before, "bytes_after": after, "added": 0, "removed": 0,
            "lines": False, "source": "tool", "tool": tool}


def tool_changes(tool, args, before, after, structured):
    """Work out what a write tool did from its paths' states before and after the call; return a list of entries."""
    path = args.get("path") if isinstance(args.get("path"), str) else ""
    empty = State()
    if tool == "write_file":
        b, a = before.get(path, empty), after.get(path, empty)
        if not a.exists:
            return []
        if b.text is not None and a.text is not None and b.text == a.text:
            return []  # nothing changed
        c = _entry("changed" if b.exists else "created", tool, path, b.size, a.size)
        if a.text is not None and (b.text is not None or not b.exists):
            c["added"], c["removed"] = line_counts(b.text, a.text)
            c["lines"] = True
        return [c]
    if tool == "make_directory":
        if before.get(path, empty).exists or not after.get(path, empty).exists:
            return []
        c = _entry("mkdir", tool, path)
        c["dir"] = True
        return [c]
    if tool == "delete_path":
        b = before.get(path, empty)
        if not b.exists or after.get(path, empty).exists:
            return []
        c = _entry("deleted", tool, path, b.size, 0)
        if b.dir:
            c["dir"] = True
        if b.text is not None:
            c["removed"], c["lines"] = len(split_lines(b.text)), True
        return [c]
    if tool == "move_path":
        src = args.get("from") if isinstance(args.get("from"), str) else ""
        dst = args.get("to") if isinstance(args.get("to"), str) else ""
        fb, fa, ta = before.get(src, empty), after.get(src, empty), after.get(dst, empty)
        if not fb.exists or fa.exists or not ta.exists:
            return []
        c = _entry("moved", tool, dst, fb.size, ta.size)
        c["from"] = src
        if fb.dir:
            c["dir"] = True
        return [c]
    if tool == "workspace_restore":
        c = _entry("restored", tool)
        if isinstance(structured, dict):
            r, d = structured.get("restored"), structured.get("removed")
            if all(isinstance(v, (int, float)) and not isinstance(v, bool) and v >= 0 for v in (r, d)) and r + d < 1e9:
                c["files"] = int(r + d)
        return [c]
    return []


def synced(files, version):
    """The entry for a copy refresh from the gateway (workspace_materialize)."""
    return {"kind": "synced", "bytes_before": 0, "bytes_after": 0, "added": 0, "removed": 0, "lines": False,
            "files": files, "version": version, "source": "sync"}


def _clean(c, now):
    """Fix an entry for writing: the time, cleaned and cut strings, empty optional fields left out (Go omitempty)."""
    c = dict(c)
    c["time"] = int(now)
    # SECURITY: cleaned and cut like the activity list (CWE-117, CWE-400).
    for k, n in (("path", PATH_CHARS), ("from", PATH_CHARS), ("tool", 64)):
        v = activity.clean_text(c.get(k, ""), n)
        if v:
            c[k] = v
        else:
            c.pop(k, None)
    for k in ("dir", "files", "version"):
        if not c.get(k):
            c.pop(k, None)
    return c


def record(root, wid, changes, now=None):
    """Append ``changes`` to the history of ``wid``. The caller holds the copy's lock. Never raises."""
    if not changes or not enabled(wid):
        return
    now = time.time() if now is None else now
    try:
        buf = b"".join(json.dumps(_clean(c, now), separators=(",", ":")).encode("utf-8") + b"\n" for c in changes)
    except (TypeError, ValueError):
        return
    p = hist_file(root, wid)
    with _mu:
        try:
            try:
                st = os.lstat(p)
            except FileNotFoundError:
                st = None
            # SECURITY: a link or other non-file standing in for the history is refused, never followed (CWE-59).
            if st is not None and not stat.S_ISREG(st.st_mode):
                log.warning("file history: %s is not a regular file; not written", PREFIX + wid + SUFFIX)
                return
            if st is not None and st.st_size + len(buf) > FILE_MAX:
                _compact(p)
            fd = os.open(p, os.O_WRONLY | os.O_APPEND | os.O_CREAT | _NOFOLLOW | getattr(os, "O_BINARY", 0), 0o600)
            try:
                os.write(fd, buf)
            finally:
                os.close(fd)
        except OSError:
            log.warning("file history: cannot write the history of %s", wid)


def _compact(p):
    """Keep the newest half of a history file, replaced by one rename. ``_mu`` is held."""
    try:
        b = read_capped(p, FILE_MAX * 2)
    except OSError:
        return
    lines = b.rstrip(b"\n").split(b"\n")
    keep = b"\n".join(lines[len(lines) // 2:]) + b"\n"
    tmp = p + ".tmp"
    try:
        try:
            os.unlink(tmp)
        except FileNotFoundError:
            pass
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | _NOFOLLOW | getattr(os, "O_BINARY", 0), 0o600)
        try:
            os.write(fd, keep)
        finally:
            os.close(fd)
        os.replace(tmp, p)
    except OSError:
        try:
            os.unlink(tmp)
        except OSError:
            pass


def read_capped(p, cap):
    """At most ``cap`` bytes of a regular file (its end when longer), without following links. Raises OSError."""
    st = os.lstat(p)
    if not stat.S_ISREG(st.st_mode):
        raise OSError("not a regular file")
    fd = os.open(p, os.O_RDONLY | _NOFOLLOW | getattr(os, "O_BINARY", 0))
    try:
        fst = os.fstat(fd)
        if (fst.st_dev, fst.st_ino) != (st.st_dev, st.st_ino):
            raise OSError("file changed while opening")
        if fst.st_size > cap:
            os.lseek(fd, fst.st_size - cap, os.SEEK_SET)
        chunks, left = [], cap
        while left > 0:
            b = os.read(fd, min(left, 1 << 16))
            if not b:
                break
            chunks.append(b)
            left -= len(b)
        return b"".join(chunks)
    finally:
        os.close(fd)


def drop(root, wid):
    """Remove the history of a copy (with the copy). The caller holds the copy's lock."""
    with _mu:
        for p in (hist_file(root, wid), hist_file(root, wid) + ".tmp"):
            try:
                os.unlink(p)
            except OSError:
                pass


def workspaces(root):
    """The copies with a history, most recently changed first: ``[{workspace, last_time, bytes}]``."""
    try:
        names = os.listdir(root)
    except OSError:
        return []
    out = []
    for name in names:
        if not (name.startswith(PREFIX) and name.endswith(SUFFIX)):
            continue
        wid = name[len(PREFIX):-len(SUFFIX)]
        if not enabled(wid):
            continue
        try:
            st = os.lstat(os.path.join(root, name))
        except OSError:
            continue
        if stat.S_ISREG(st.st_mode):
            out.append({"workspace": wid, "last_time": int(st.st_mtime), "bytes": st.st_size})
    out.sort(key=lambda e: e["last_time"], reverse=True)
    return out[:LIST_MAX]


def changes(root, wid, limit):
    """At most ``limit`` changes of one copy, newest first. Raises ValueError for a bad id, OSError for a bad file."""
    if not enabled(wid):
        raise ValueError("invalid workspace id")
    if limit < 1 or limit > LIST_MAX:
        limit = LIST_DEFAULT
    try:
        b = read_capped(hist_file(root, wid), READ_MAX)
    except FileNotFoundError:
        return []
    out = []
    for line in reversed(b.split(b"\n")):
        if len(out) >= limit:
            break
        if not line or len(line) > 64 << 10:
            continue
        try:
            c = json.loads(line)
        except ValueError:
            continue  # a malformed (or cut) line is skipped
        if isinstance(c, dict) and isinstance(c.get("kind"), str) and c["kind"]:
            out.append(c)
    return out

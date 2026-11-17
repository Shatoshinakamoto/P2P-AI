"""Project copies on the Python node (p2pnode/workspace.py): materialize, drop, prune and snapshots.

Security coverage: paths must be canonical and portable (no traversal, drive or stream, device name, trailing dot or
space, control or Windows-reserved character, case-only duplicate, file used as a folder); the signed totals must match
the list; every downloaded byte must match its signed size and SHA-256, and a bad file leaves the old copy untouched;
unchanged files are reused only when their digest matches; the per-copy limits and the operator's cap on all copies
together are enforced; the gateway's status codes map to the NODE-SPEC errors; one command per copy at a time; a
malformed keep-list deletes nothing; prune removes only copy-shaped names; snapshots refuse links and special files,
bounds are checked before content is read, and the result is in path order; config refuses a relative root and a bad
cap.
"""
import base64
import hashlib
import json
import os
import pathlib
import sys
import threading

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import config, workspace as wsp  # noqa: E402

WID = "prj-" + "a" * 32
GRANT = "f" * 64


def ref_of(path, data, fid):
    return {"path": path, "sha256": hashlib.sha256(data).hexdigest(), "bytes": len(data), "file_id": fid}


def body_of(files, version=1, wid=WID, **over):
    b = {"workspace_id": wid, "project_id": "p1", "version": version, "files": files,
         "total_bytes": sum(f["bytes"] for f in files), "manifest_sha256": wsp.manifest_digest(files), "grant": GRANT}
    b.update(over)
    return b


class Store:
    """A stand-in for the gateway's file listener: answers (status, data, retry_after) and records requests."""

    def __init__(self, files):
        self.files, self.calls, self.status = dict(files), [], []

    def __call__(self, fid, grant, size, timeout):
        self.calls.append((fid, grant))
        if self.status:
            return self.status.pop(0), b"", "0"
        return 200, self.files[fid][: size + 1], ""


@pytest.fixture
def mgr(tmp_path):
    return wsp.Manager(str(tmp_path / "ws"), 1 << 20)


def test_paths():
    ok = ["a", "src/main.go", "a b/c.txt", "été/x"]
    bad = ["", "/abs", "a//b", "./a", "a/../b", "..", "C:x", "a:stream", "a\\b", "a\x00b", "a\nb", "con", "CON.txt",
           "x/lpt1.log", "com¹", "trail.", "trail ", "q?", "a|b", 'q"', "a*b", "a" * 256]
    assert all(wsp.valid_path(p) for p in ok)
    assert not any(wsp.valid_path(p) for p in bad)


def test_manifest_matches_the_gateway_formula():
    files = [ref_of("b", b"2", "2" * 32), ref_of("a", b"1", "1" * 32)]
    h = hashlib.sha256()
    for f in sorted(files, key=lambda f: f["path"]):
        h.update(f"{f['path']}\n{f['sha256']}\n{f['bytes']}\n".encode())
    assert wsp.manifest_digest(files) == h.hexdigest()


@pytest.mark.parametrize("files,code", [
    ([{"path": "a", "sha256": "0" * 64, "bytes": 1, "file_id": "1" * 32}] * 2, "invalid_argument"),
    ([ref_of("A", b"1", "1" * 32), ref_of("a", b"2", "2" * 32)], "invalid_argument"),
    ([ref_of("a", b"1", "1" * 32), ref_of("a/b", b"2", "2" * 32)], "invalid_argument"),
    ([ref_of("../x", b"1", "1" * 32)], "invalid_argument"),
    ([{"path": "a", "sha256": "XYZ", "bytes": 1, "file_id": "1" * 32}], "invalid_argument"),
    ([{"path": "a", "sha256": "0" * 64, "bytes": True, "file_id": "1" * 32}], "invalid_argument"),
    ([{"path": "a", "sha256": "0" * 64, "bytes": 1.5, "file_id": "1" * 32}], "invalid_argument"),
    ([{"path": "a", "sha256": "0" * 64, "bytes": 2 << 20, "file_id": "1" * 32}], "resource_exhausted"),
    ("nope", "invalid_argument"),
])
def test_bad_lists_are_refused_before_any_download(mgr, files, code):
    st = Store({})
    b = body_of(files if isinstance(files, list) and code != "invalid_argument" else [], manifest_sha256="0" * 64)
    b["files"] = files
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.materialize(b, st, threading.Event())
    assert e.value.code == code
    assert st.calls == []


def test_totals_must_match_the_list(mgr):
    files = [ref_of("a", b"1", "1" * 32)]
    for over in ({"total_bytes": 5}, {"manifest_sha256": "0" * 64}, {"grant": "short"}, {"workspace_id": "prj-x"},
                 {"version": -1}):
        with pytest.raises(wsp.WorkspaceError) as e:
            mgr.materialize(body_of(files, **over), Store({}), threading.Event())
        assert e.value.code == "invalid_argument"


def test_materialize_builds_verifies_and_reuses(mgr):
    a, b = b"alpha\n", bytes(range(256))
    files = [ref_of("src/a.txt", a, "1" * 32), ref_of("b.bin", b, "2" * 32)]
    st = Store({"1" * 32: a, "2" * 32: b})
    res = mgr.materialize(body_of(files), st, threading.Event())
    assert res == {"workspace_id": WID, "version": 1, "files": 2, "bytes": len(a) + len(b), "fetched": 2, "reused": 0,
                   "manifest_sha256": wsp.manifest_digest(files)}
    live = pathlib.Path(mgr.root) / WID
    assert (live / "src" / "a.txt").read_bytes() == a
    if os.name != "nt":
        assert (live / "b.bin").stat().st_mode & 0o777 == 0o600
    meta = json.loads((pathlib.Path(mgr.root) / (".meta-" + WID + ".json")).read_text())
    assert meta["version"] == 1 and meta["bytes"] == len(a) + len(b)
    assert st.calls == [("2" * 32, GRANT), ("1" * 32, GRANT)]  # path order: b.bin, src/a.txt
    # Version 2 changes one file: the other is reused, not downloaded.
    a2 = b"alpha 2\n"
    files2 = [ref_of("src/a.txt", a2, "3" * 32), files[1]]
    st2 = Store({"3" * 32: a2})
    res2 = mgr.materialize(body_of(files2, version=2), st2, threading.Event())
    assert (res2["fetched"], res2["reused"]) == (1, 1)
    assert (live / "src" / "a.txt").read_bytes() == a2
    # No hidden build or swap folder is left.
    assert sorted(os.listdir(mgr.root)) == sorted([WID, ".meta-" + WID + ".json"])


def test_a_bad_download_leaves_the_old_copy(mgr):
    a = b"good"
    files = [ref_of("a", a, "1" * 32)]
    mgr.materialize(body_of(files), Store({"1" * 32: a}), threading.Event())
    evil = [ref_of("a", b"new", "2" * 32)]
    # SECURITY: the gateway's listener sends other bytes than the signed digest.
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.materialize(body_of(evil, version=2), Store({"2" * 32: b"bad"}), threading.Event())
    assert e.value.code == "data_loss"
    assert (pathlib.Path(mgr.root) / WID / "a").read_bytes() == a
    assert sorted(os.listdir(mgr.root)) == sorted([WID, ".meta-" + WID + ".json"])


@pytest.mark.parametrize("status,code", [(403, "permission_denied"), (404, "aborted"), (409, "aborted"),
                                         (401, "unavailable"), (500, "unavailable")])
def test_gateway_statuses(mgr, status, code):
    st = Store({"1" * 32: b"x"})
    st.status = [status]
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)]), st, threading.Event())
    assert e.value.code == code


def test_busy_gateway_is_retried(mgr, monkeypatch):
    monkeypatch.setattr(wsp, "_retry_after", lambda v: 0.0)
    st = Store({"1" * 32: b"x"})
    st.status = [503, 429]
    assert mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)]), st, threading.Event())["fetched"] == 1
    st2 = Store({"1" * 32: b"x"})
    st2.status = [503] * 5
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)], wid="prj-" + "b" * 32), st2, threading.Event())
    assert e.value.code == "unavailable" and len(st2.calls) == 5


def test_the_cap_on_all_copies_together(tmp_path):
    m = wsp.Manager(str(tmp_path / "ws"), 1 << 20)
    half = b"x" * (600 << 10)
    m.materialize(body_of([ref_of("a", half, "1" * 32)]), Store({"1" * 32: half}), threading.Event())
    # SECURITY: a second copy would pass the per-copy limit but not the operator's cap (CWE-400).
    with pytest.raises(wsp.WorkspaceError) as e:
        m.materialize(body_of([ref_of("a", half, "1" * 32)], wid="prj-" + "b" * 32), Store({"1" * 32: half}),
                      threading.Event())
    assert e.value.code == "resource_exhausted"
    # Replacing the same copy counts only its new size.
    m.materialize(body_of([ref_of("a", half + b"y", "2" * 32)], version=2), Store({"2" * 32: half + b"y"}),
                  threading.Event())
    assert m.caps() == {"features": ["sync_v1", "prune_v1"], "max_files": 5000, "max_bytes": 1 << 20,
                        "max_file_bytes": 1 << 20}


def test_one_command_per_copy(mgr):
    assert mgr._lock(WID)
    try:
        for call in (lambda: mgr.materialize(body_of([]), Store({}), threading.Event()),
                     lambda: mgr.drop({"workspace_id": WID}),
                     lambda: mgr.snapshot({"workspace_id": WID, "max_files": 1, "max_bytes": 1})):
            with pytest.raises(wsp.WorkspaceError) as e:
                call()
            assert e.value.code == "aborted"
        assert mgr.prune({"keep": []})["busy"] == 0  # nothing on disk yet
    finally:
        mgr._unlock(WID)


def test_stop_ends_a_copy(mgr):
    ev = threading.Event()
    ev.set()
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)]), Store({"1" * 32: b"x"}), ev)
    assert e.value.code == "aborted"


def test_drop_and_prune(mgr):
    other = "prj-" + "b" * 32
    for wid in (WID, other):
        mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)], wid=wid), Store({"1" * 32: b"x"}), threading.Event())
    root = pathlib.Path(mgr.root)
    (root / ("prj-" + "c" * 32)).mkdir()                       # a copy whose manifest was lost
    (root / (".sync-prj-" + "d" * 32 + "-" + "0" * 16)).mkdir()  # an interrupted build
    (root / "not-a-copy").mkdir()                             # never a candidate
    with pytest.raises(wsp.WorkspaceError):
        mgr.prune({"keep": [WID, "../etc"]})
    assert (root / other).exists()  # SECURITY: a bad keep-list deletes nothing
    assert mgr.prune({"keep": [WID]}) == {"removed": 3, "kept": 1, "busy": 0}
    assert sorted(os.listdir(root)) == sorted([WID, ".meta-" + WID + ".json", "not-a-copy"])
    assert mgr.drop({"workspace_id": WID}) == {}
    assert sorted(os.listdir(root)) == ["not-a-copy"]
    assert mgr.drop({"workspace_id": WID}) == {}  # dropping a missing copy is fine
    with pytest.raises(wsp.WorkspaceError):
        mgr.drop({"workspace_id": "../x"})


def test_snapshot(mgr):
    a, b = b"alpha", b"\x00\xffbin"
    files = [ref_of("z/a.txt", a, "1" * 32), ref_of("b.bin", b, "2" * 32)]
    mgr.materialize(body_of(files), Store({"1" * 32: a, "2" * 32: b}), threading.Event())
    got = mgr.snapshot({"workspace_id": WID, "max_files": 2, "max_bytes": 100})
    assert got == [{"path": "b.bin", "data": base64.b64encode(b).decode()},
                   {"path": "z/a.txt", "data": base64.b64encode(a).decode()}]
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.snapshot({"workspace_id": WID, "max_files": 1, "max_bytes": 100})
    assert e.value.code == "resource_exhausted"
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.snapshot({"workspace_id": WID, "max_files": 2, "max_bytes": 5})
    assert e.value.code == "resource_exhausted"
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.snapshot({"workspace_id": "prj-" + "e" * 32, "max_files": 2, "max_bytes": 100})
    assert e.value.code == "not_found"


@pytest.mark.skipif(os.name == "nt", reason="symlinks need a privilege on Windows")
def test_snapshot_refuses_links(mgr, tmp_path):
    mgr.materialize(body_of([ref_of("a", b"x", "1" * 32)]), Store({"1" * 32: b"x"}), threading.Event())
    secret = tmp_path / "secret"
    secret.write_text("not the job's")
    os.symlink(secret, pathlib.Path(mgr.root) / WID / "link")
    with pytest.raises(wsp.WorkspaceError) as e:
        mgr.snapshot({"workspace_id": WID, "max_files": 10, "max_bytes": 100})
    assert e.value.code == "failed_precondition"


def test_snapshot_ref():
    assert wsp.parse_snapshot_ref({"workspace_id": WID, "max_files": 3, "max_bytes": 10.0}) == {
        "workspace_id": WID, "max_files": 3, "max_bytes": 10}
    for bad in ("x", {"workspace_id": "prj-1", "max_files": 1, "max_bytes": 1},
                {"workspace_id": WID, "max_files": 0, "max_bytes": 1},
                {"workspace_id": WID, "max_files": 1, "max_bytes": 268435457},
                {"workspace_id": WID, "max_files": True, "max_bytes": 1}):
        with pytest.raises(wsp.WorkspaceError):
            wsp.parse_snapshot_ref(bad)


@pytest.mark.parametrize("over,ok", [({"workspace_root": "rel/dir"}, False), ({"workspace_max_bytes": "2"}, False),
                                     ({"workspace_max_bytes": 100}, False), ({"workspace_max_bytes": True}, False),
                                     ({"workspace_root": "/srv/ws", "workspace_max_bytes": 2147483648.0}, True)])
def test_config(over, ok):
    base = {"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "g", "gateway_public_key_hex": "0" * 64}
    base.update(over)
    if ok:
        cfg = config.parse(json.dumps(base))
        assert cfg["workspace_max_bytes"] == 2147483648 and isinstance(cfg["workspace_max_bytes"], int)
    else:
        with pytest.raises(config.ConfigError):
            config.parse(json.dumps(base))

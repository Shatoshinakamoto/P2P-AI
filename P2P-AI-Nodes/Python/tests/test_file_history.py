"""File history of project copies on the Python node (p2pnode/file_history.py, NODE-SPEC 9.2).

What is covered, and why:
  - The shared vectors (spec/vectors.json "file_history"), which the Go node checks too: multiset line counts and what
    each write tool records, with paths cleaned of control and format characters (CWE-117) and metadata only
    (CWE-200).
  - The history file: owner-only (CWE-732), a link standing in for it is refused and never followed (CWE-59), it is
    cut to its newest half past 1 MiB and a read is bounded (CWE-400), a bad workspace id is refused before any file
    is opened (CWE-22), a malformed line is skipped, and it goes with its copy on drop and prune (NIST SI-12).
  - Copy refreshes record "synced" entries with the version and file count.
  - With Node.js 22.13+: write tools through the real toolkit record created, changed, mkdir, moved, deleted and
    restored entries, and the loopback /changes route serves them; writes to it answer 405.
"""
import json
import os
import pathlib
import sys
import threading
import urllib.error
import urllib.parse
import urllib.request

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
sys.path.insert(0, os.path.dirname(__file__))
from p2pnode import config, file_history as fh, toolhost, workspace as wsp  # noqa: E402
from test_workspace import Store, body_of, ref_of  # noqa: E402

HERE = pathlib.Path(__file__).resolve().parent
V = json.loads((HERE.parents[1] / "spec" / "vectors.json").read_text())["file_history"]
WID = "prj-" + "a" * 32
NODE = toolhost.find_node()


def _state(d):
    return fh.State(d.get("exists", False), d.get("dir", False), d.get("regular", False), d.get("size", 0),
                    d["text"].encode("utf-8") if "text" in d else None)


@pytest.mark.parametrize("c", V["line_counts"])
def test_line_count_vectors(c):
    a, b, added, removed = c
    assert fh.line_counts(a.encode(), b.encode()) == (added, removed)


@pytest.mark.parametrize("i", range(len(V["tool_changes"])))
def test_tool_change_vectors(i):
    c = V["tool_changes"][i]
    before = {k: _state(v) for k, v in c["before"].items()}
    after = {k: _state(v) for k, v in c["after"].items()}
    got = []
    for e in fh.tool_changes(c["tool"], c["arguments"], before, after, c["structured"]):
        e = fh._clean(e, 0)
        e.pop("time")
        got.append(e)
    assert got == c["changes"]


def test_record_and_read_back(tmp_path):
    root = str(tmp_path)
    fh.record(root, WID, [fh.synced(2, 7)], now=100)
    fh.record(root, WID, [{"kind": "created", "path": "a\x1b.py", "bytes_before": 0, "bytes_after": 3, "added": 1,
                           "removed": 0, "lines": True, "source": "tool", "tool": "write_file"}], now=200)
    p = fh.hist_file(root, WID)
    if os.name != "nt":
        assert os.stat(p).st_mode & 0o777 == 0o600  # SECURITY: owner-only (CWE-732)
    got = fh.changes(root, WID, 10)
    assert [e["kind"] for e in got] == ["created", "synced"]  # newest first
    assert got[0]["path"] == "a.py" and got[0]["time"] == 200  # cleaned (CWE-117)
    assert got[1] == {"time": 100, "kind": "synced", "bytes_before": 0, "bytes_after": 0, "added": 0, "removed": 0,
                      "lines": False, "files": 2, "version": 7, "source": "sync"}
    assert fh.changes(root, WID, 1) == got[:1]
    assert len(fh.changes(root, WID, 0)) == 2  # out of range means the default
    assert fh.workspaces(root) == [{"workspace": WID, "last_time": fh.workspaces(root)[0]["last_time"],
                                    "bytes": os.path.getsize(p)}]
    # A malformed line is skipped.
    with open(p, "ab") as f:
        f.write(b"{not json\n")
    assert len(fh.changes(root, WID, 10)) == 2
    # Ids that are not copy ids: refused before any file is opened (CWE-22); no history for them.
    for bad in ("../x", "prj-" + "A" * 32, "ws1", ""):
        with pytest.raises(ValueError):
            fh.changes(root, bad, 10)
    fh.record(root, "ws1", [fh.synced(1, 1)])
    assert [e["workspace"] for e in fh.workspaces(root)] == [WID]
    assert fh.changes(root, "prj-" + "b" * 32, 10) == []
    fh.drop(root, WID)
    assert not os.path.exists(p) and fh.workspaces(root) == []


def test_history_is_bounded(tmp_path):
    root = str(tmp_path)
    entry = {"kind": "changed", "path": "x" * 400, "bytes_before": 1, "bytes_after": 1, "added": 0, "removed": 0,
             "lines": False, "source": "tool", "tool": "write_file"}
    for _ in range(40):
        fh.record(root, WID, [entry] * 100)
    # SECURITY: cut to its newest half past 1 MiB (CWE-400).
    assert os.path.getsize(fh.hist_file(root, WID)) <= fh.FILE_MAX
    assert len(fh.changes(root, WID, 5000)) == fh.LIST_DEFAULT
    assert len(fh.changes(root, WID, 1000)) == 1000
    assert len(fh.changes(root, WID, 1)[0]["path"]) == 400
    long = dict(entry, path="y" * 900)
    fh.record(root, WID, [long])
    assert len(fh.changes(root, WID, 1)[0]["path"]) == fh.PATH_CHARS


@pytest.mark.skipif(os.name == "nt", reason="symlinks need privileges on Windows")
def test_links_are_refused(tmp_path):
    root = tmp_path / "ws"
    root.mkdir()
    target = tmp_path / "elsewhere"
    target.write_text("keep")
    os.symlink(target, root / (fh.PREFIX + WID + fh.SUFFIX))
    fh.record(str(root), WID, [fh.synced(1, 1)])
    assert target.read_text() == "keep"  # SECURITY: never written through a link (CWE-59)
    with pytest.raises(OSError):
        fh.changes(str(root), WID, 10)
    assert fh.workspaces(str(root)) == []
    # A linked file is not read to count its lines (CWE-59).
    (root / WID).mkdir()
    os.symlink(target, root / WID / "l")
    s = fh.state_of(str(root), WID, "l")
    assert s.exists and not s.regular and s.text is None


def test_refresh_drop_and_prune_keep_the_history_with_its_copy(tmp_path):
    m = wsp.Manager(str(tmp_path / "ws"), 1 << 20)
    other = "prj-" + "b" * 32
    for wid in (WID, other):
        m.materialize(body_of([ref_of("a", b"x", "1" * 32)], wid=wid), Store({"1" * 32: b"x"}), threading.Event())
    m.materialize(body_of([ref_of("a", b"x", "1" * 32), ref_of("b", b"y", "2" * 32)], version=2),
                  Store({"1" * 32: b"x", "2" * 32: b"y"}), threading.Event())
    got = fh.changes(m.root, WID, 10)
    assert [(e["kind"], e["version"], e["files"]) for e in got] == [("synced", 2, 2), ("synced", 1, 1)]
    assert m.prune({"keep": [WID]})["removed"] == 1
    assert not os.path.exists(fh.hist_file(m.root, other))  # SECURITY: no history outlives its copy (NIST SI-12)
    # A history left alone (its copy gone some other way) is pruned too.
    fh.record(m.root, other, [fh.synced(1, 1)])
    assert m.prune({"keep": [WID]})["removed"] == 1
    assert not os.path.exists(fh.hist_file(m.root, other))
    m.drop({"workspace_id": WID})
    assert os.listdir(m.root) == []


def _get(url):
    try:
        with urllib.request.urlopen(url, timeout=10) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, None


@pytest.mark.skipif(NODE is None, reason="Node.js 22.13+ is not installed")
def test_tools_record_and_status_route_serves(tmp_path):
    from mocks import MockGateway, MockOllama
    from p2pnode.node import Node
    import socket
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    gw, ol, n = MockGateway(), MockOllama({"llama3.2:1b": "1" * 64}), None
    try:
        base = {"node_name": "t", "gateway_url": gw.url, "gateway_id": "gw-1", "gateway_public_key_hex": gw.pub.hex(),
                "identity_key_file": str(tmp_path / "k"), "ollama_url": ol.url,
                "status_listen": "127.0.0.1:%d" % port, "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []},
                "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "workspace_root": str(tmp_path / "ws"),
                "mcp_host": {"enabled": True, "node_path": NODE}}
        n = Node(config.parse(json.dumps(base)))
        n.start_status_server()
        m = n.workspaces
        m.materialize(body_of([ref_of("a.txt", b"one\n", "1" * 32)]), Store({"1" * 32: b"one\n"}), threading.Event())

        def run(tool, **args):
            out = toolhost.run_workspace_tool(n.tools, m, {"workspace_id": WID, "tool": tool, "arguments": args})
            assert out["is_error"] is False, out
            return out

        snap = run("workspace_snapshot", label="s")["structured"]["snapshot_id"]
        run("write_file", path="a.txt", text="one\ntwo\n")
        run("write_file", path="a.txt", text="one\ntwo\n")  # the same bytes: nothing recorded
        run("make_directory", path="src")
        run("write_file", path="src/b.py", text="x = 1\n")
        run("move_path", **{"from": "src/b.py", "to": "src/c.py"})
        run("delete_path", path="src/c.py")
        run("read_file", path="a.txt")  # a read tool records nothing
        run("workspace_restore", snapshot_id=snap)
        url = "http://127.0.0.1:%d/changes" % port
        code, b = _get(url + "?" + urllib.parse.urlencode({"workspace": WID, "limit": "50"}))
        assert code == 200 and b["object"] == "list" and b["workspace"] == WID
        kinds = [(e["kind"], e.get("path", "")) for e in b["data"]]
        assert kinds == [("restored", ""), ("deleted", "src/c.py"), ("moved", "src/c.py"), ("created", "src/b.py"),
                         ("mkdir", "src"), ("changed", "a.txt"), ("synced", "")]
        changed = b["data"][5]
        assert changed["added"] == 1 and changed["removed"] == 0 and changed["lines"] is True
        assert b["data"][2]["from"] == "src/b.py"
        # SECURITY: metadata only, never contents (CWE-200).
        assert "two" not in json.dumps(b) and "x = 1" not in json.dumps(b)
        code, b = _get(url)
        assert code == 200 and [e["workspace"] for e in b["data"]] == [WID]
        assert _get(url + "?workspace=..%2Fetc")[0] == 400
        assert _get(url + "?workspace=" + WID + "&limit=%2B2")[1]["data"][0]["kind"] == "restored"
        assert len(_get(url + "?workspace=" + WID + "&limit=2")[1]["data"]) == 2
        req = urllib.request.Request(url, data=b"{}", method="POST")
        with pytest.raises(urllib.error.HTTPError) as e:
            urllib.request.urlopen(req, timeout=10)
        assert e.value.code == 405
    finally:
        if n is not None:
            n.shutdown()
            if n.tools is not None:
                n.tools.close()
        gw.close()
        ol.close()

"""TandemForge project copies (ADR-028 phase 5b), end to end through the embedded P2P-AI node.

Wires the real pieces together in one process: P2P-AI's MockGateway (signs envelopes, serves granted files, records
results), TandemForge's vendored p2pnode Node with workspace_root set (keeps the copy, sends its snapshot) and
TandemForge's host runner server (verifies every envelope and the snapshot, runs in the OS sandbox, host-os).
Must run as an ordinary user (the runner refuses root). Prints one PASS/FAIL line per check; exit 1 on any failure.

argv: path of the P2P-AI checkout (for the MockGateway test helper).
"""
import hashlib
import json
import os
import shutil
import sys
import tempfile
import time

sys.path.insert(0, os.path.join(sys.argv[1], "P2P-AI-Nodes", "Python", "tests"))
sys.path.insert(0, os.path.join(sys.argv[1], "P2P-AI-Nodes", "Python"))
from mocks import MockGateway, MockOllama  # noqa: E402

from tandemforge._vendor.p2pnode import config, crypto, workspace  # noqa: E402
from tandemforge._vendor.p2pnode.node import Node  # noqa: E402
from tandemforge.hostrun import policy as hp  # noqa: E402
from tandemforge.hostrun.runner import HostRunner, self_test  # noqa: E402
from tandemforge.hostrun.server import RunnerServer  # noqa: E402

fails = 0
WID = "prj-" + "d" * 32
GRANT = "a" * 64


def check(name, ok, detail=""):
    global fails
    fails += 0 if ok else 1
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail else ""), flush=True)


def body_for(files, version=1, **over):
    refs = [{"path": p, "sha256": hashlib.sha256(d).hexdigest(), "bytes": len(d), "file_id": f}
            for p, (f, d) in sorted(files.items())]
    b = {"workspace_id": WID, "project_id": "p1", "version": version, "files": refs,
         "total_bytes": sum(r["bytes"] for r in refs), "manifest_sha256": workspace.manifest_digest(refs),
         "grant": GRANT, "origin": "public"}
    b.update(over)
    return b


work = tempfile.mkdtemp(prefix="tfc", dir=os.environ.get("TMPDIR", "/tmp"))
os.chmod(work, 0o700)
gw, ol = MockGateway(), MockOllama({"llama3.2:1b": "1" * 64})
runner_dir = os.path.join(work, "runner")
os.mkdir(runner_dir, 0o700)
copies = os.path.join(work, "copies")
py = shutil.which("python3")
rep = self_test(runner_dir)
check("OS sandbox self-test passes (host-os)", rep.ok, rep.reason or "")
policy = hp.validate(hp.ExecPolicy.from_json({"enabled": True, "isolation": "host-os", "allow": [{"path": py}]}))
runner = HostRunner(runner_dir, policy, "host-os", rep)
sock_dir = tempfile.mkdtemp(prefix="tfr", dir="/tmp")
os.chmod(sock_dir, 0o700)
sock = os.path.join(sock_dir, "s")
srv = RunnerServer(runner, sock, crypto.EnvelopeVerifier(gw.gateway_id, gw.pub))
srv.start()
cfg = {"node_name": "tf-copies-e2e", "gateway_url": gw.url, "gateway_id": gw.gateway_id,
       "gateway_public_key_hex": gw.pub.hex(), "identity_key_file": [REDACTED:secret], "k"), "ollama_url": ol.url,
       "status_listen": "", "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100,
       "max_ram_util_pct": 100, "sandbox_socket": sock, "workspace_root": copies, "workspace_max_bytes": 1 << 20}
node = Node(config.parse(json.dumps(cfg)))


def until(cid, secs=20):
    end = time.time() + secs
    while time.time() < end:
        node.cycle()
        if cid in gw.results:
            return gw.results[cid]
        time.sleep(0.2)
    return {}


def send(cid, typ, **body):
    gw.send({"command_id": cid, "type": typ, typ: body})
    return until(cid)


MAIN = b"print(open('data/in.txt').read().strip().upper())\nopen('data/in.txt', 'w').write('changed')\n"
DATA = b"from the project copy\n"
SNAP = {"workspace_id": WID, "max_files": 16, "max_bytes": 65536}
try:
    node.cycle()
    sb = (gw.capabilities or {}).get("sandbox") or {}
    check("both sides list workspace_v1",
          "workspace_v1" in sb.get("features", []) and "workspace_v1" in sb.get("node_features", []),
          f"features={sb.get('features')} node_features={sb.get('node_features')}")
    check("runner limits allow snapshots", (sb.get("limits") or {}).get("max_workspace_files", 0) >= 1)
    check("node lists sync_v1 and prune_v1",
          ((gw.capabilities or {}).get("workspace") or {}).get("features") == ["sync_v1", "prune_v1"])
    gw.files, gw.file_grant = {"1" * 32: MAIN, "2" * 32: DATA}, GRANT
    files = {"main.py": ("1" * 32, MAIN), "data/in.txt": ("2" * 32, DATA)}
    r = send("m1", "workspace_materialize", **body_for(files))
    check("copy made from the gateway's files", r.get("ok") is True and r["result"]["fetched"] == 2,
          json.dumps(r.get("error")))
    check("copy files are owner-only",
          oct(os.stat(os.path.join(copies, WID, "main.py")).st_mode & 0o777) == "0o600")
    r = send("j1", "run_job", job_id="job-1", workspace=SNAP, steps=[{"argv": ["python3", "main.py"]}])
    ev = (r.get("result") or {}).get("evidence") or {}
    st = (ev.get("steps") or [{}])[0]
    check("job ran on the snapshot", st.get("stdout") == "FROM THE PROJECT COPY\n", json.dumps(r.get("error")) + str(st.get("stderr", ""))[:120])
    want = workspace.manifest_digest([{"path": p, "sha256": hashlib.sha256(d).hexdigest(), "bytes": len(d)}
                                      for p, (_, d) in files.items()])
    check("evidence records the snapshot manifest",
          ev.get("workspace") == {"workspace_id": WID, "files": 2, "bytes": len(MAIN) + len(DATA),
                                  "manifest_sha256": want}, json.dumps(ev.get("workspace")))
    check("the job's write stayed in the sandbox (copy unchanged)",
          open(os.path.join(copies, WID, "data", "in.txt"), "rb").read() == DATA)
    r = send("o1", "session_open", session_id="s-1", idle_s=60, workspace=SNAP)
    sess = (r.get("result") or {}).get("session") or {}
    check("session opened on the snapshot", r.get("ok") is True and (sess.get("workspace") or {}).get("files") == 2,
          json.dumps(r.get("error")))
    r = send("c1", "session_op", session_id="s-1", op="close")
    check("session closed", r.get("ok") is True)
    # A new file whose bytes on the gateway's side do not match the signed digest: refused, the old copy stays.
    # (Unchanged files are reused from the copy, so the new file is the one that is downloaded.)
    gw.files["4" * 32] = b"tampered\n"
    r = send("m2", "workspace_materialize", **body_for(dict(files, **{"new.txt": ("4" * 32, b"expected\n")}), version=2))
    check("a file that does not match its signed digest is refused", r.get("error", {}).get("code") == "data_loss",
          json.dumps(r.get("error")))
    check("the old copy is untouched", open(os.path.join(copies, WID, "data", "in.txt"), "rb").read() == DATA
          and not os.path.exists(os.path.join(copies, WID, "new.txt")))
    gw.files["3" * 32] = b"x" * (1 << 20)
    r = send("m3", "workspace_materialize", **body_for({"big.bin": ("3" * 32, b"x" * (1 << 20)),
                                                       "main.py": ("1" * 32, MAIN)}, version=3))
    check("the total cap refuses a copy that does not fit", r.get("error", {}).get("code") == "resource_exhausted",
          json.dumps(r.get("error")))
    r = send("d1", "workspace_drop", workspace_id=WID, origin="public")
    check("copy dropped", r.get("ok") is True and not os.path.exists(os.path.join(copies, WID)))
    n_seen = len(open(os.path.join(runner_dir, "runner-audit.log")).readlines())
    r = send("j2", "run_job", job_id="job-2", workspace=SNAP, steps=[{"argv": ["python3", "main.py"]}])
    check("a job on a missing copy is refused by the node", r.get("error", {}).get("code") == "not_found",
          json.dumps(r.get("error")))
    check("nothing reached the runner for it",
          len(open(os.path.join(runner_dir, "runner-audit.log")).readlines()) == n_seen)
finally:
    node.shutdown()
    srv.stop()
    runner.close()
    gw.close()
    ol.close()
    shutil.rmtree(work, ignore_errors=True)
    shutil.rmtree(sock_dir, ignore_errors=True)
sys.exit(1 if fails else 0)

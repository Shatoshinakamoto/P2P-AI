"""TandemForge process sessions (ADR-0006 phase 5a), end to end through the embedded P2P-AI node.

Wires the real pieces together in one process: P2P-AI's MockGateway (signs envelopes, queues commands, records
results), TandemForge's vendored p2pnode Node (forwards session_open / session_op unchanged over the Unix socket) and
TandemForge's host runner server (verifies every envelope itself and runs the session in the OS sandbox, host-os).
Must run as an ordinary user (the runner refuses root). Prints one PASS/FAIL line per check; exit 1 on any failure.

argv: path of the P2P-AI checkout (for the MockGateway test helper).
"""
import json
import os
import shutil
import sys
import tempfile
import time

sys.path.insert(0, os.path.join(sys.argv[1], "P2P-AI-Nodes", "Python", "tests"))
sys.path.insert(0, os.path.join(sys.argv[1], "P2P-AI-Nodes", "Python"))
from mocks import MockGateway, MockOllama  # noqa: E402

from tandemforge._vendor.p2pnode import config, crypto  # noqa: E402
from tandemforge._vendor.p2pnode.node import Node  # noqa: E402
from tandemforge.hostrun import policy as hp  # noqa: E402
from tandemforge.hostrun.runner import HostRunner, self_test  # noqa: E402
from tandemforge.hostrun.server import RunnerServer  # noqa: E402

fails = 0


def check(name, ok, detail=""):
    global fails
    fails += 0 if ok else 1
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail else ""), flush=True)


work = tempfile.mkdtemp(prefix="tfs", dir=os.environ.get("TMPDIR", "/tmp"))
os.chmod(work, 0o700)
home = os.path.join(work, "home")
os.makedirs(os.path.join(home, ".ssh"), mode=0o700)
key_path = os.path.join(home, ".ssh", "id_ed25519")
open(key_path, "w").write("PRIVATE KEY FOR THE TEST")
os.environ["HOME"] = home
gw, ol = MockGateway(), MockOllama({"llama3.2:1b": "1" * 64})
runner_dir = os.path.join(work, "runner")
os.mkdir(runner_dir, 0o700)
py = shutil.which("python3")  # the bare name python3 maps to this allow entry
rep = self_test(runner_dir)
check("OS sandbox self-test passes (host-os)", rep.ok, rep.reason or f"namespaces={rep.namespaces}")
policy = hp.validate(hp.ExecPolicy.from_json({"enabled": True, "isolation": "host-os", "allow": [{"path": py}]}))
runner = HostRunner(runner_dir, policy, "host-os", rep)
sock_dir = tempfile.mkdtemp(prefix="tfr", dir="/tmp")
os.chmod(sock_dir, 0o700)
sock = os.path.join(sock_dir, "s")
srv = RunnerServer(runner, sock, crypto.EnvelopeVerifier(gw.gateway_id, gw.pub))
srv.start()
cfg = {"node_name": "tf-session-e2e", "gateway_url": gw.url, "gateway_id": gw.gateway_id,
       "gateway_public_key_hex": gw.pub.hex(), "identity_key_file": [REDACTED:secret], "k"), "ollama_url": ol.url,
       "status_listen": "", "hardware": {"cpu_cores": 4, "ram_gb": 16, "gpus": []}, "max_cpu_util_pct": 100,
       "max_ram_util_pct": 100, "sandbox_socket": sock}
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


import base64, gzip, hashlib  # noqa: E401,E402

PROBE = (
    "import socket, sys\n"
    "for line in sys.stdin:\n"
    "    cmd = line.strip()\n"
    "    if cmd == 'key':\n"
    f"        try:\n            open({key_path!r}).read(); print('KEY READ', flush=True)\n"
    "        except OSError:\n            print('key refused', flush=True)\n"
    "    elif cmd == 'net':\n"
    "        try:\n            socket.create_connection(('1.1.1.1', 443), timeout=3); print('NET OPEN', flush=True)\n"
    "        except OSError:\n            print('net refused', flush=True)\n"
    "    else:\n        print('echo ' + cmd.upper(), flush=True)\n"
).encode()
files = [{"name": "probe.py", "gzip_b64": base64.b64encode(gzip.compress(PROBE)).decode(),
          "sha256": hashlib.sha256(PROBE).hexdigest()}]
try:
    node.cycle()
    sb = (gw.capabilities or {}).get("sandbox") or {}
    check("node capabilities list sessions_v1 on both sides",
          "sessions_v1" in sb.get("features", []) and "sessions_v1" in sb.get("node_features", []),
          f"features={sb.get('features')} node_features={sb.get('node_features')}")
    check("runner reports host-os with network none", sb.get("isolation") == "host-os" and sb.get("network") == "none")
    r = send("o1", "session_open", session_id="e2e-1", idle_s=60, files=files)
    check("session_open forwarded and opened", r.get("ok") is True and r["result"]["session"]["session_id"] == "e2e-1",
          json.dumps(r.get("error")))
    r = send("j1", "run_job", job_id="job-1", steps=[{"argv": ["python3", "probe.py"]}])
    check("a run_job beside the session is refused (runner busy)", r.get("error", {}).get("code") == "resource_exhausted")
    r = send("s1", "session_op", session_id="e2e-1", op="start", argv=["python3", "-u", "probe.py"])
    check("process started in the session", r.get("ok") is True and r["result"]["proc"]["state"] == "running",
          json.dumps(r.get("error")))
    r = send("s2", "session_op", session_id="e2e-1", op="start", argv=["sh", "-c", "id"])
    check("a shell start is refused by the policy",
          r.get("error") == {"code": "failed_precondition", "message": "command is blocked on this computer"})
    send("w1", "session_op", session_id="e2e-1", op="write", proc_id="p1", data="hello\nkey\nnet\n")
    out, off = "", 0
    for i in range(12):
        r = send(f"r{i}", "session_op", session_id="e2e-1", op="read", proc_id="p1", offset=off, wait_ms=2000)
        res = r.get("result") or {}
        out += res.get("data", "")
        off = res.get("next_offset", off)
        if "net " in out:
            break
    check("output read back through the node", "echo HELLO" in out, out[:60])
    check("the session process could not read the SSH key", "key refused" in out and "KEY READ" not in out)
    check("the session process could not reach the network", "net refused" in out and "NET OPEN" not in out)
    r = send("l1", "session_op", session_id="e2e-1", op="list")
    check("list shows one process", r.get("ok") is True and len(r["result"]["procs"]) == 1)
    ws = runner._session.ws if runner._session else ""
    r = send("c1", "session_op", session_id="e2e-1", op="close")
    check("close forwarded: every process ended", r.get("ok") is True and r["result"]["closed"] is True
          and r["result"]["procs"][0]["state"] in ("stopped", "exited"))
    check("the session folder is gone", ws and not os.path.exists(ws))
    r = send("l2", "session_op", session_id="e2e-1", op="list")
    check("a later op says why the session ended",
          r.get("error") == {"code": "not_found", "message": "the session ended (closed)"})
    r = send("j2", "run_job", job_id="job-2", steps=[{"argv": ["python3", "-c", "print(1)"]}])
    check("the runner is free again (the job runs; inline code refused by policy)", r.get("ok") is True
          and r["result"]["evidence"]["steps"][0].get("start_error") == "inline_code")
    audit = [json.loads(x)["event"] for x in open(os.path.join(runner_dir, "runner-audit.log"))]
    check("audit log has the session events",
          {"session_open", "session_start", "session_proc_end", "session_close"} <= set(audit))
finally:
    node.shutdown()
    srv.stop()
    runner.close()
    gw.close()
    ol.close()
    shutil.rmtree(work, ignore_errors=True)
    shutil.rmtree(sock_dir, ignore_errors=True)
sys.exit(1 if fails else 0)

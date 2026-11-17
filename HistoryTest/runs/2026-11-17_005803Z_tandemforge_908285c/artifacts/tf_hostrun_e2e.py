"""TandemForge host runner (ADR-0006 phase 4), end to end against a real P2P-AI Go gateway.

Gateway A runs with code execution on (GATEWAY_EXEC=admin) but without GATEWAY_ACCEPT_HOST_RUNNERS: TandemForge's node
attaches with the host runner (isolation host-os) and the gateway must send it no job. Gateway B (same keys and
approvals) adds GATEWAY_ACCEPT_HOST_RUNNERS=true: a POST /v1/runs job runs on TandemForge inside the Linux OS sandbox;
the evidence and the output archive come back through the gateway; a shell step is refused by the policy; the job
cannot read the user's SSH key or reach the network. Must run as an ordinary user (the runner refuses root).
Prints one PASS/FAIL line per check; exit 1 on any failure. No secret is printed.

argv: gateway binary path.
"""
import datetime as dt
import hashlib
import json
import os
import secrets
import socket
import ssl
import subprocess
import sys
import tempfile
import time
import urllib.request

from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID

GW_BIN = sys.argv[1]
os.environ["NO_PROXY"] = os.environ["no_proxy"] = "127.0.0.1,localhost"
for k in ("HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"):
    os.environ.pop(k, None)

fails = 0


def check(name, ok, detail=""):
    global fails
    fails += 0 if ok else 1
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail else ""), flush=True)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


work = tempfile.mkdtemp(prefix="tf-node-e2e-")
now = dt.datetime.now(dt.timezone.utc)
ca_key = [REDACTED:secret]
ca_name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "e2e test CA")])
ca = (x509.CertificateBuilder().subject_name(ca_name).issuer_name(ca_name).public_key(ca_key.public_key())
      .serial_number(x509.random_serial_number()).not_valid_before(now - dt.timedelta(minutes=5))
      .not_valid_after(now + dt.timedelta(days=1))
      .add_extension(x509.BasicConstraints(ca=True, path_length=0), critical=True)
      .add_extension(x509.KeyUsage(digital_signature=True, key_cert_sign=True, crl_sign=True, content_commitment=False,
                                   key_encipherment=False, data_encipherment=False, key_agreement=False,
                                   encipher_only=False, decipher_only=False), critical=True)
      .add_extension(x509.SubjectKeyIdentifier.from_public_key(ca_key.public_key()), critical=False)
      .sign(ca_key, hashes.SHA256()))
srv_key = [REDACTED:secret]
srv = (x509.CertificateBuilder().subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "localhost")]))
       .issuer_name(ca_name).public_key(srv_key.public_key()).serial_number(x509.random_serial_number())
       .not_valid_before(now - dt.timedelta(minutes=5)).not_valid_after(now + dt.timedelta(days=1))
       .add_extension(x509.SubjectAlternativeName([x509.DNSName("localhost")]), critical=False)
       .add_extension(x509.AuthorityKeyIdentifier.from_issuer_public_key(ca_key.public_key()), critical=False)
       .add_extension(x509.ExtendedKeyUsage([x509.oid.ExtendedKeyUsageOID.SERVER_AUTH]), critical=False)
       .sign(ca_key, hashes.SHA256()))
ca_pem = ca.public_bytes(serialization.Encoding.PEM).decode()
for name, data in (("ca.pem", ca_pem.encode()), ("tls.crt", srv.public_bytes(serialization.Encoding.PEM)),
                   ("tls.key", srv_key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,
                                                     serialization.NoEncryption()))):
    with open(os.path.join(work, name), "wb") as f:
        f.write(data)
    os.chmod(os.path.join(work, name), 0o600)
pin = hashlib.sha256(srv.public_bytes(serialization.Encoding.DER)).hexdigest()

admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
api_port, node_port = free_port(), free_port()
home = os.path.join(work, "home")
os.makedirs(os.path.join(home, ".ssh"), mode=0o700)
with open(os.path.join(home, ".ssh", "id_ed25519"), "w") as f:
    f.write("PRIVATE KEY FOR THE TEST")
os.environ["HOME"] = home


def gateway_env(accept):
    env = {"PATH": os.environ["PATH"], "HOME": work, "GATEWAY_LISTEN": f"127.0.0.1:{api_port}", "GATEWAY_ID": "tf-e2e",
           "GATEWAY_ADMIN_KEY": admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
           "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": [REDACTED:secret], "gw-node.key"),
           "GATEWAY_NODE_PUBKEY_FILE": os.path.join(work, "gw_pub_hex"), "GATEWAY_NODE_REQUIRE_APPROVAL": "true",
           "GATEWAY_NODE_APPROVALS_FILE": os.path.join(work, "approvals.json"),
           "GATEWAY_TLS_CERT": os.path.join(work, "tls.crt"), "GATEWAY_TLS_KEY": [REDACTED:secret], "tls.key"),
           "GATEWAY_ATTACHMENT_DIR": os.path.join(work, "att"), "GATEWAY_WORKSPACE_DIR": os.path.join(work, "ws"),
           "GATEWAY_EXEC": "admin", "GATEWAY_RUN_PROBE": "off"}
    if accept:
        env["GATEWAY_ACCEPT_HOST_RUNNERS"] = "true"
    return env


ctx = ssl.create_default_context(cafile=os.path.join(work, "ca.pem"))
API = f"https://localhost:{api_port}"


def http(path, key, method="GET", body=None, timeout=60):
    req = urllib.request.Request(API + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, context=ctx, timeout=timeout) as r:
            return r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read() or b"null")
        except ValueError:
            return e.code, None
    except OSError:
        return 0, None


def wait(fn, secs):
    end = time.time() + secs
    while time.time() < end:
        v = fn()
        if v:
            return v
        time.sleep(0.5)
    return None


def gz(data):
    import base64, gzip
    return base64.b64encode(gzip.compress(data)).decode()


def run_body(script, argv=None, extra_steps=()):
    import base64
    steps = [{"argv": argv or ["python3", "main.py"], "timeout_s": 60}] + list(extra_steps)
    return {"files": [{"name": "main.py", "gzip_b64": gz(script), "sha256": hashlib.sha256(script).hexdigest()}],
            "steps": steps, "collect": ["out"], "wall_s": 120, "stop_on_failure": False}


JOB = b"""import json, os, socket
os.makedirs('out', exist_ok=True)
res = {}
try:
    open(os.path.expanduser('~') and %r).read(); res['ssh_key'] = 'READ'
except OSError as e:
    res['ssh_key'] = 'refused'
try:
    socket.create_connection(('1.1.1.1', 443), timeout=3); res['net'] = 'OPEN'
except OSError:
    res['net'] = 'refused'
open('out/result.json', 'w').write(json.dumps(res))
print('hello from the host runner', json.dumps(res))
"""


def start_node(p2pai_node):
    p2pai_node.service._factory = lambda c: __import__("tandemforge._vendor.p2pnode.node", fromlist=["Node"]).Node(
        dict(c, heartbeat_interval_s=1.0, max_cpu_util_pct=100.0, max_ram_util_pct=100.0))
    return p2pai_node.service.start(p2pai_node.NodeSettings(node_name="tandemforge-e2e"), confirm_share=True,
                                    confirm_execution=True)


gw = None
log = open(os.path.join(work, "gateway.log"), "wb")
try:
    gw = subprocess.Popen([GW_BIN], cwd=work, env=gateway_env(False), stdin=subprocess.DEVNULL, stdout=log,
                          stderr=subprocess.STDOUT)
    pubfile = os.path.join(work, "gw_pub_hex")
    pub = wait(lambda: os.path.exists(pubfile) and open(pubfile).read().strip(), 30)
    check("gateway A started (exec on, host runners not accepted)", bool(pub) and gw.poll() is None)
    join = {"format": "p2p-join/1", "gateway_id": "tf-e2e", "gateway_url": f"https://localhost:{node_port}",
            "gateway_pubkey_hex": pub, "tls_pins": [pin], "ca_pem": ca_pem, "enroll_token": enroll,
            "created": (now - dt.timedelta(minutes=1)).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "expires": (now + dt.timedelta(hours=24)).strftime("%Y-%m-%dT%H:%M:%SZ")}
    os.environ["TANDEMFORGE_P2PAI_NODE_DIR"] = os.path.join(work, "tf-node")
    os.environ["OLLAMA_BASE_URL"] = "http://127.0.0.1:9"
    from tandemforge import p2pai_node

    p2pai_node.import_join(json.dumps(join))
    import shutil
    py = shutil.which("python3")
    pol = p2pai_node.save_exec_policy({"enabled": True, "runner": "host", "isolation": "host-os",
                                        "allow": [{"path": py}]})
    check("execution policy saved (one interpreter allowed)", pol["allow"][0]["path"] == os.path.realpath(py)
          and pol["allow"][0]["name"] == "python3")
    rep = p2pai_node.run_self_test()
    check("OS sandbox self-test passes on this machine", rep["ok"], f"namespaces={rep['namespaces']} abi={rep['landlock_abi']}")
    try:
        p2pai_node.service.start(p2pai_node.NodeSettings(node_name="tandemforge-e2e"), confirm_share=True)
        check("start without the code confirmation is refused", False)
    except p2pai_node.NodeSetupError:
        check("start without the code confirmation is refused", True)
    st = start_node(p2pai_node)
    peer = st.get("peer_id") or ""
    check("node started with the host runner (host-os)", st["running"] and st["code_execution"] == "host-os")

    def attached():
        code, body = http("/v1/admin/nodes/attached", admin)
        rows = (body or {}).get("nodes") or (body or {}).get("attached") or (body if isinstance(body, list) else [])
        return next((n for n in rows if isinstance(n, dict) and n.get("peer_id") == peer), None)

    check("gateway A sees the node attached", bool(wait(attached, 30)))
    code, _ = http("/v1/admin/nodes/approve", admin, "POST", {"peer_id": peer})
    check("operator approved the peer id", code in (200, 201), f"HTTP {code}")
    time.sleep(3)
    code, body = http("/v1/runs", admin, "POST", run_body(b"print(1)\n"))
    check("gateway A sends no job to a host-os runner", code == 503, f"HTTP {code}")
    log.flush()
    check("gateway A logged why", b"which this gateway does not accept" in open(os.path.join(work, "gateway.log"), "rb").read())
    p2pai_node.service.stop()
    gw.terminate()
    gw.wait(10)

    gw = subprocess.Popen([GW_BIN], cwd=work, env=gateway_env(True), stdin=subprocess.DEVNULL, stdout=log,
                          stderr=subprocess.STDOUT)
    check("gateway B started with GATEWAY_ACCEPT_HOST_RUNNERS", wait(lambda: http("/v1/models", admin)[0] == 200, 30) is not None)
    st = start_node(p2pai_node)
    check("node attached again (approved peer id)", bool(wait(attached, 30)))

    def caps():
        c, b = http("/v1/peers/capabilities", admin)
        txt = json.dumps(b or {})
        return b if '"host-os"' in txt else None

    check("gateway lists the peer's isolation as host-os", bool(wait(caps, 20)))
    key_path = os.path.join(home, ".ssh", "id_ed25519")

    def ran():
        c, b = http("/v1/runs", admin, "POST", run_body(JOB % key_path.encode(), extra_steps=[{"argv": ["sh", "-c", "id"]}]), timeout=120)
        return (c, b) if c != 503 else None

    got = wait(ran, 30)
    code, body = got or (0, None)
    check("gateway B runs the job on the TandemForge host runner", code == 200 and (body or {}).get("status") == "failed",
          f"HTTP {code} status={(body or {}).get('status')}")
    steps = ((body or {}).get("evidence") or {}).get("steps") or [{}, {}]
    out = steps[0].get("stdout", "")
    check("step 1 ran and printed", steps[0].get("exit_code") == 0 and "hello from the host runner" in out, out[:80])
    check("the job could not read the SSH key", '"ssh_key": "refused"' in out)
    check("the job could not reach the network", '"net": "refused"' in out)
    check("the shell step was refused by the policy", len(steps) > 1 and steps[1].get("start_error") == "denied")
    art = ((body or {}).get("evidence") or {}).get("artifact") or {}
    files = [f.get("path") for f in art.get("files") or []]
    check("output archive came back through the gateway", files == ["out/result.json"], str(files))
    audit = os.path.join(os.environ["TANDEMFORGE_P2PAI_NODE_DIR"], "runner", "runner-audit.log")
    lines = [json.loads(x) for x in open(audit)]
    check("audit log has the job and both steps", [x["event"] for x in lines][-4:] == ["job_start", "step", "step", "job_end"]
          and oct(os.stat(audit).st_mode & 0o777) == "0o600")
    check("no secret in the node status", enroll not in json.dumps(p2pai_node.service.status()))
    st = p2pai_node.service.stop()
    check("node and runner stopped", st["running"] is False and st["code_execution"] == "off")
finally:
    try:
        p2pai_node.service.stop()
    except Exception:
        pass
    if gw is not None:
        gw.terminate()
        gw.wait(10)
    log.close()
    print("work folder:", "<tmp>/" + os.path.basename(work))
sys.exit(1 if fails else 0)

"""TandemForge as an inference-only P2P-AI node (ADR-0006 phase 2), end to end against a real Go gateway.

Starts: a private CA and server certificate (cryptography), the P2P-AI Go gateway with TLS on both listeners and node
approval on, and uses a mock Ollama already running on 127.0.0.1:11555 (model tiny:1b). Then drives TandemForge's
p2pai_node: imports a p2p-join/1 file, starts the embedded node, checks that the gateway sees it but does not route
to it before approval, approves its peer id, sends a chat through the gateway that the node answers, checks that the
node offers no runner, and stops it. Prints one PASS/FAIL line per check; exit 1 on any failure. No secret is printed.

argv: gateway binary path. Needs PYTHONPATH with TandemForge's packages/python/src.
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
OLLAMA = "http://127.0.0.1:11555"
MODEL = "tiny:1b"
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
env = {"PATH": os.environ["PATH"], "HOME": work, "GATEWAY_LISTEN": f"127.0.0.1:{api_port}", "GATEWAY_ID": "tf-e2e",
       "GATEWAY_ADMIN_KEY": admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
       "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": [REDACTED:secret], "gw-node.key"),
       "GATEWAY_NODE_PUBKEY_FILE": os.path.join(work, "gw_pub_hex"), "GATEWAY_NODE_REQUIRE_APPROVAL": "true",
       "GATEWAY_NODE_APPROVALS_FILE": os.path.join(work, "approvals.json"),
       "GATEWAY_TLS_CERT": os.path.join(work, "tls.crt"), "GATEWAY_TLS_KEY": [REDACTED:secret], "tls.key"),
       "GATEWAY_ATTACHMENT_DIR": os.path.join(work, "att"), "GATEWAY_WORKSPACE_DIR": os.path.join(work, "ws")}
log = open(os.path.join(work, "gateway.log"), "wb")
gw = subprocess.Popen([GW_BIN], cwd=work, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
ctx = ssl.create_default_context(cafile=os.path.join(work, "ca.pem"))
API = f"https://localhost:{api_port}"


def http(path, key, method="GET", body=None, timeout=30):
    req = urllib.request.Request(API + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, context=ctx, timeout=timeout) as r:
            return r.status, json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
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


try:
    pub = wait(lambda: os.path.exists(env["GATEWAY_NODE_PUBKEY_FILE"]) and open(env["GATEWAY_NODE_PUBKEY_FILE"]).read().strip(), 30)
    check("gateway started with TLS and approval on", bool(pub) and gw.poll() is None)
    join = {"format": "p2p-join/1", "gateway_id": "tf-e2e", "gateway_url": f"https://localhost:{node_port}",
            "gateway_pubkey_hex": pub, "tls_pins": [pin], "ca_pem": ca_pem, "enroll_token": enroll,
            "created": (now - dt.timedelta(minutes=1)).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "expires": (now + dt.timedelta(hours=24)).strftime("%Y-%m-%dT%H:%M:%SZ")}

    os.environ["TANDEMFORGE_P2PAI_NODE_DIR"] = os.path.join(work, "tf-node")
    os.environ["OLLAMA_BASE_URL"] = OLLAMA
    from tandemforge import p2pai_node

    info = p2pai_node.import_join(json.dumps(join))
    check("join file imported, token kept out of the answer", enroll not in json.dumps(info) and info["private_ca"])
    try:
        p2pai_node.service.start(p2pai_node.NodeSettings(node_name="tandemforge-e2e"))
        check("start without consent is refused", False)
    except p2pai_node.NodeSetupError:
        check("start without consent is refused", True)
    # Test only: a 1 s heartbeat and no CPU/RAM admission limit on a busy CI box; everything else as shipped.
    p2pai_node.service._factory = lambda c: __import__("tandemforge._vendor.p2pnode.node", fromlist=["Node"]).Node(
        dict(c, heartbeat_interval_s=1.0, max_cpu_util_pct=100.0, max_ram_util_pct=100.0))
    st = p2pai_node.service.start(p2pai_node.NodeSettings(node_name="tandemforge-e2e", allowed_models=[MODEL]),
                                  confirm_share=True)
    peer = st.get("peer_id") or ""
    check("node started, code execution off", st["running"] and st["code_execution"] == "off" and len(peer) == 40)

    def attached():
        code, body = http("/v1/admin/nodes/attached", admin)
        rows = (body or {}).get("nodes") or (body or {}).get("attached") or (body if isinstance(body, list) else [])
        return next((n for n in rows if isinstance(n, dict) and n.get("peer_id") == peer), None)

    row = wait(attached, 30)
    check("gateway sees the node attached (TLS, pin, signed auth)", bool(row), json.dumps(sorted(row))[:120] if row else "")
    check("node reports no runner (no sandbox record)", row is not None and not (row.get("sandbox") or (row.get("capabilities") or {}).get("sandbox")))
    code, k = http("/v1/admin/keys", admin, "POST", {"name": "tf-node-e2e"})
    user = (k or {}).get("key", "")
    chat = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "max_tokens": 8}
    code, _ = http("/v1/chat/completions", user, "POST", chat, timeout=20)
    check("no work before approval", code != 200, f"HTTP {code}")
    code, _ = http("/v1/admin/nodes/approve", admin, "POST", {"peer_id": peer})
    check("operator approved the peer id", code in (200, 201), f"HTTP {code}")

    def answered():
        c, r = http("/v1/chat/completions", user, "POST", chat, timeout=20)
        return (c, r) if c == 200 else None

    got = wait(answered, 30)
    content = ((((got or (0, {}))[1] or {}).get("choices") or [{}])[0].get("message") or {}).get("content", "")
    check("chat through the gateway answered by the TandemForge node", bool(got) and bool(content), repr(content[:40]))
    st = p2pai_node.service.status()
    check("status: registered, no secret in it", st.get("registered") is True and enroll not in json.dumps(st))
    key = os.path.join(os.environ["TANDEMFORGE_P2PAI_NODE_DIR"], "node-identity.key")
    check("own node key, owner-only", oct(os.stat(key).st_mode & 0o777) == "0o600")
    st = p2pai_node.service.stop()
    check("node stopped", st["running"] is False)
finally:
    try:
        p2pai_node.service.stop()
    except Exception:
        pass
    gw.terminate()
    gw.wait(10)
    log.close()
    print("work folder:", "<tmp>/" + os.path.basename(work))
sys.exit(1 if fails else 0)

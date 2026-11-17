"""TandemForge node reaching a P2P-AI gateway behind NAT through a real relay (ADR-0006 phase 3), end to end.

Runs as an ordinary user (p2preach refuses root). Starts, all on loopback:
  - a mock Ollama (P2P-AI deploy/mock_ollama.py, model tiny:1b);
  - `p2preach keygen` for the gateway's reach key; its id gives the relay name <id>.reach.p2p-ai.invalid;
  - the P2P-AI Go gateway with TLS whose certificate names the relay name, node approval on;
  - `p2preach relay --name localhost` with its own private CA;
  - `p2preach serve` holding the gateway's tunnel to the relay, forwarding port 8090 to the gateway node port.
Then TandemForge imports a p2p-join/1 file with reach_relays, starts its node (which starts `p2preach dial`), and the
checks are: the gateway sees the node attached through the relay, no work before approval, approval by peer id, a chat
answered by the TandemForge node, and the relay agent stops with the node. Also a negative check: a join file whose
pin does not match is never registered. Prints PASS/FAIL lines; exit 1 on any failure. No secret is printed.

argv: gateway binary, p2preach binary, P2P-AI checkout (for mock_ollama.py). Needs PYTHONPATH with TandemForge's src.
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
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID

GW_BIN, REACH_BIN, P2PAI = sys.argv[1], sys.argv[2], sys.argv[3]
MODEL = "tiny:1b"
for k in ("HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"):
    os.environ.pop(k, None)
os.environ["NO_PROXY"] = os.environ["no_proxy"] = "127.0.0.1,localhost"

fails = 0


def check(name, ok, detail=""):
    global fails
    fails += 0 if ok else 1
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail else ""), flush=True)


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def wait(fn, secs):
    end = time.time() + secs
    while time.time() < end:
        v = fn()
        if v:
            return v
        time.sleep(0.5)
    return None


def listening(port):
    try:
        with socket.create_connection(("127.0.0.1", port), timeout=0.5):
            return True
    except OSError:
        return False


now = dt.datetime.now(dt.timezone.utc)


def make_ca(cn):
    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, cn)])
    cert = (x509.CertificateBuilder().subject_name(name).issuer_name(name).public_key(key.public_key())
            .serial_number(x509.random_serial_number()).not_valid_before(now - dt.timedelta(minutes=5))
            .not_valid_after(now + dt.timedelta(days=1))
            .add_extension(x509.BasicConstraints(ca=True, path_length=0), critical=True)
            .add_extension(x509.KeyUsage(digital_signature=True, key_cert_sign=True, crl_sign=True, content_commitment=False,
                                         key_encipherment=False, data_encipherment=False, key_agreement=False,
                                         encipher_only=False, decipher_only=False), critical=True)
            .add_extension(x509.SubjectKeyIdentifier.from_public_key(key.public_key()), critical=False)
            .sign(key, hashes.SHA256()))
    return key, cert


def make_leaf(ca_key, ca_cert, dns_names):
    key = ec.generate_private_key(ec.SECP256R1())
    cert = (x509.CertificateBuilder().subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, dns_names[0])]))
            .issuer_name(ca_cert.subject).public_key(key.public_key()).serial_number(x509.random_serial_number())
            .not_valid_before(now - dt.timedelta(minutes=5)).not_valid_after(now + dt.timedelta(days=1))
            .add_extension(x509.SubjectAlternativeName([x509.DNSName(n) for n in dns_names]), critical=False)
            .add_extension(x509.AuthorityKeyIdentifier.from_issuer_public_key(ca_key.public_key()), critical=False)
            .add_extension(x509.ExtendedKeyUsage([ExtendedKeyUsageOID.SERVER_AUTH]), critical=False)
            .sign(ca_key, hashes.SHA256()))
    return key, cert


def write(path, data, mode=0o600):
    with open(path, "wb") as f:
        f.write(data)
    os.chmod(path, mode)


pem = lambda c: c.public_bytes(serialization.Encoding.PEM)  # noqa: E731
keypem = lambda k: k.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,  # noqa: E731
                                   serialization.NoEncryption())

work = tempfile.mkdtemp(prefix="tf-reach-e2e-")
procs, logs = [], []


def start(name, argv, env=None):
    log = open(os.path.join(work, name + ".log"), "wb")
    logs.append(log)
    p = subprocess.Popen(argv, cwd=work, env=env or {"PATH": os.environ["PATH"], "HOME": work},
                         stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
    procs.append(p)
    return p


p2pai_node = None
try:
    # 1. mock Ollama
    ol_port = free_port()
    start("mock-ollama", [sys.executable, os.path.join(P2PAI, "deploy", "mock_ollama.py")],
          {"PATH": os.environ["PATH"], "HOME": work, "PYTHONPATH": os.path.join(P2PAI, "P2P-AI-Nodes", "Python"),
           "MOCK_OLLAMA_MODELS": MODEL, "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"})
    check("mock Ollama up", bool(wait(lambda: listening(ol_port), 20)))

    # 2. the gateway's reach key and relay name
    out = subprocess.run([REACH_BIN, "keygen", "--out", os.path.join(work, "reach.key")], capture_output=True, text=True,
                         timeout=20)
    lines = [ln.strip() for ln in out.stdout.splitlines() if ln.strip()]
    relay_name = next((ln for ln in lines if ln.endswith(".reach.p2p-ai.invalid")), "")
    check("p2preach keygen gave a relay name", out.returncode == 0 and bool(relay_name), relay_name[:12] + "...")

    # 3. certificates: gateway (names the relay name) and relay (localhost), two private CAs
    gw_ca_key, gw_ca = make_ca("gateway test CA")
    gw_key, gw_cert = make_leaf(gw_ca_key, gw_ca, [relay_name, "localhost"])
    rl_ca_key, rl_ca = make_ca("relay test CA")
    rl_key, rl_cert = make_leaf(rl_ca_key, rl_ca, ["localhost"])
    for n, d in (("gw-ca.pem", pem(gw_ca)), ("gw.crt", pem(gw_cert)), ("gw.key", keypem(gw_key)),
                 ("relay-ca.pem", pem(rl_ca)), ("relay.crt", pem(rl_cert)), ("relay.key", keypem(rl_key))):
        write(os.path.join(work, n), d)
    pin = hashlib.sha256(gw_cert.public_bytes(serialization.Encoding.DER)).hexdigest()

    # 4. gateway, TLS, approval on
    admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
    api_port, node_port, relay_port = free_port(), free_port(), free_port()
    gw_env = {"PATH": os.environ["PATH"], "HOME": work, "GATEWAY_LISTEN": f"127.0.0.1:{api_port}", "GATEWAY_ID": "nat-gw",
              "GATEWAY_ADMIN_KEY": admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
              "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": [REDACTED:secret], "gw-node.key"),
              "GATEWAY_NODE_PUBKEY_FILE": os.path.join(work, "gw_pub_hex"), "GATEWAY_NODE_REQUIRE_APPROVAL": "true",
              "GATEWAY_NODE_APPROVALS_FILE": os.path.join(work, "approvals.json"),
              "GATEWAY_TLS_CERT": os.path.join(work, "gw.crt"), "GATEWAY_TLS_KEY": [REDACTED:secret], "gw.key"),
              "GATEWAY_ATTACHMENT_DIR": os.path.join(work, "att"), "GATEWAY_WORKSPACE_DIR": os.path.join(work, "ws")}
    gw = start("gateway", [GW_BIN], gw_env)
    pub = wait(lambda: os.path.exists(gw_env["GATEWAY_NODE_PUBKEY_FILE"]) and open(gw_env["GATEWAY_NODE_PUBKEY_FILE"]).read().strip(), 30)
    check("gateway started (TLS names the relay name, approval on)", bool(pub) and gw.poll() is None)

    # 5. relay and the gateway's tunnel
    start("relay", [REACH_BIN, "relay", "--name", "localhost", "--cert", os.path.join(work, "relay.crt"),
                    "--key", os.path.join(work, "relay.key"), "--listen", f"127.0.0.1:{relay_port}"])
    check("relay listening", bool(wait(lambda: listening(relay_port), 20)))
    start("serve", [REACH_BIN, "serve", "--relay", f"https://localhost:{relay_port}/", "--key-file",
                    os.path.join(work, "reach.key"), "--forward", f"8090=127.0.0.1:{node_port}",
                    "--ca", os.path.join(work, "relay-ca.pem"), "--allow-private-relay"])
    time.sleep(2)  # the tunnel registers within a second on loopback

    # 6. TandemForge
    os.environ.update(TANDEMFORGE_P2PAI_NODE_DIR=os.path.join(work, "tf-node"),
                      OLLAMA_BASE_URL=f"http://127.0.0.1:{ol_port}", TANDEMFORGE_P2PREACH=REACH_BIN,
                      TANDEMFORGE_P2PREACH_RELAY_CA=os.path.join(work, "relay-ca.pem"),
                      TANDEMFORGE_P2PREACH_ALLOW_PRIVATE_RELAY="1")
    from tandemforge import p2pai_node
    from tandemforge._vendor.p2pnode.node import Node

    # Test only: 1 s heartbeat and no CPU/RAM admission limits on a busy cloud box; everything else as shipped.
    p2pai_node.service._factory = lambda c: Node(dict(c, heartbeat_interval_s=1.0, max_cpu_util_pct=100.0,
                                                      max_ram_util_pct=100.0))
    join = {"format": "p2p-join/1", "gateway_id": "nat-gw", "gateway_url": f"https://{relay_name}:8090",
            "gateway_pubkey_hex": pub, "tls_pins": [pin], "ca_pem": pem(gw_ca).decode(), "enroll_token": enroll,
            "reach_relays": [f"https://localhost:{relay_port}"],
            "created": (now - dt.timedelta(minutes=1)).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "expires": (now + dt.timedelta(hours=24)).strftime("%Y-%m-%dT%H:%M:%SZ")}
    info = p2pai_node.import_join(json.dumps(join))
    check("relay join file imported", info["reach_relays"] == join["reach_relays"] and enroll not in json.dumps(info))
    st = p2pai_node.service.start(p2pai_node.NodeSettings(node_name="tf-behind-nat", allowed_models=[MODEL]),
                                  confirm_share=True)
    peer = st.get("peer_id") or ""
    check("node and relay agent started", st["running"] and st["relay_agent"] == "running" and len(peer) == 40)

    ctx = ssl.create_default_context(cafile=os.path.join(work, "gw-ca.pem"))

    def http(path, key, method="GET", body=None, timeout=30):
        req = urllib.request.Request(f"https://localhost:{api_port}" + path, method=method,
                                     data=json.dumps(body).encode() if body is not None else None,
                                     headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, context=ctx, timeout=timeout) as r:
                return r.status, json.loads(r.read() or b"null")
        except urllib.error.HTTPError as e:
            return e.code, None
        except OSError:
            return 0, None

    def attached():
        _, body = http("/v1/admin/nodes/attached", admin)
        rows = (body or {}).get("nodes") or []
        return next((n for n in rows if isinstance(n, dict) and n.get("peer_id") == peer), None)

    row = wait(attached, 40)
    check("gateway sees the node attached through the relay", bool(row))
    _, k = http("/v1/admin/keys", admin, "POST", {"name": "tf-reach-e2e"})
    user = (k or {}).get("key", "")
    chat = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "max_tokens": 8}
    code, _ = http("/v1/chat/completions", user, "POST", chat, timeout=20)
    check("no work before approval", code != 200, f"HTTP {code}")
    code, _ = http("/v1/admin/nodes/approve", admin, "POST", {"peer_id": peer})
    check("operator approved the peer id", code in (200, 201), f"HTTP {code}")
    got = wait(lambda: (lambda c, r: (c, r) if c == 200 else None)(*http("/v1/chat/completions", user, "POST", chat, timeout=20)), 40)
    content = ((((got or (0, {}))[1] or {}).get("choices") or [{}])[0].get("message") or {}).get("content", "")
    check("chat through the gateway answered by the node behind the relay", bool(content), repr(content[:40]))
    relay_log = open(os.path.join(work, "relay.log"), "rb").read()
    check("relay log has no token or prompt", enroll.encode() not in relay_log and b"hi there" not in relay_log)
    st = p2pai_node.service.stop()
    check("node and relay agent stopped", st["running"] is False and st["relay_agent"] != "running")

    # 7. negative: a wrong pin must never register, even though the relay path works
    join_bad = dict(join, tls_pins=["0" * 64])
    p2pai_node.import_join(json.dumps(join_bad))
    st = p2pai_node.service.start(confirm_share=True)
    time.sleep(6)
    st = p2pai_node.service.status()
    check("wrong pin through the relay: never registered", st.get("registered") is False)
    p2pai_node.service.stop()
finally:
    try:
        if p2pai_node is not None:
            p2pai_node.service.stop()
    except Exception:
        pass
    for p in procs:
        p.terminate()
    for p in procs:
        try:
            p.wait(10)
        except subprocess.TimeoutExpired:
            p.kill()
    for log in logs:
        log.close()
    print("work folder: <tmp>/" + os.path.basename(work))
sys.exit(1 if fails else 0)

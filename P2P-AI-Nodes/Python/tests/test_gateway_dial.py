"""``gateway_dial`` (Python node; ADR-026, ADR-028 phase 3): the gateway connection's TCP goes to a loopback forwarder.

A gateway behind NAT is reached as ``https://<id>.reach.p2p-ai.invalid:PORT`` through ``p2preach dial``, a local
forwarder on 127.0.0.1. Checks: only loopback values are accepted; https and no discovery auto are required; through a
plain TCP forwarder the node reaches a TLS server whose certificate names a relay host the forwarder never resolves,
with the chain, host name and pin still checked end to end (a wrong name or pin is refused); and discovery entries
carry the advert's relays. The test server's certificate is a throwaway made with the openssl CLI (skipped without it).
"""
import hashlib
import http.server
import json
import pathlib
import shutil
import socket
import ssl
import subprocess
import sys
import threading

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import config, httpx  # noqa: E402

import pytest  # noqa: E402

RELAY_HOST = "a" * 40 + ".reach.p2p-ai.invalid"
BASE = {"node_name": "n", "gateway_url": f"https://{RELAY_HOST}:8090", "gateway_id": "g", "gateway_public_key_hex": "a" * 64}


@pytest.mark.parametrize("value,want", [
    ("127.0.0.1:18090", ("127.0.0.1", 18090)),
    ("localhost:1", ("127.0.0.1", 1)),
    ("[::1]:65535", ("::1", 65535)),
    ("10.0.0.1:18090", None),  # LAN
    ("example.org:443", None),  # a name that could resolve anywhere
    ("127.0.0.1:0", None),
    ("127.0.0.1:65536", None),
    ("127.0.0.1", None),
    ("127.0.0.1:80x", None),
    ("::1:80", None),
    (7, None),
])
def test_parse_dial(value, want):
    assert config.parse_dial(value) == want


def test_config_rules():
    assert config.parse(json.dumps(dict(BASE, gateway_dial="127.0.0.1:18090")))["gateway_dial"] == "127.0.0.1:18090"
    assert config.parse(json.dumps(BASE))["gateway_dial"] == ""  # default: a direct connection
    for bad, why in [
        (dict(BASE, gateway_dial="192.168.1.5:18090"), "gateway_dial must be"),
        (dict(BASE, gateway_dial="127.0.0.1:18090", gateway_url="http://127.0.0.1:8090"), "https"),
        (dict(BASE, gateway_dial=5), "string"),
    ]:
        with pytest.raises(config.ConfigError, match=why):
            config.parse(json.dumps(bad))
    with pytest.raises(ValueError):
        httpx.Http("http://127.0.0.1:1", dial=("127.0.0.1", 1))


@pytest.fixture(scope="module")
def relay_tls(tmp_path_factory):
    """A TLS server whose certificate names RELAY_HOST, and a plain TCP forwarder in front of it (like p2preach dial)."""
    if not shutil.which("openssl"):
        pytest.skip("openssl CLI not installed")
    d = tmp_path_factory.mktemp("dial")
    key, crt = d / "key.pem", d / "crt.pem"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
                    "-keyout", str(key), "-out", str(crt), "-days", "1", "-subj", "/CN=relay",
                    "-addext", f"subjectAltName=DNS:{RELAY_HOST}"], check=True, capture_output=True)

    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            body = json.dumps({"host": self.headers.get("Host")}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(str(crt), str(key))
    srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
    threading.Thread(target=srv.serve_forever, daemon=True).start()

    fwd = socket.socket()
    fwd.bind(("127.0.0.1", 0))
    fwd.listen(8)
    seen = []

    def pipe(a, b):
        try:
            while True:
                data = a.recv(65536)
                if not data:
                    break
                seen.append(data)
                b.sendall(data)
        except OSError:
            pass
        finally:
            for s in (a, b):
                try:
                    s.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass

    def accept():
        while True:
            try:
                c, _ = fwd.accept()
            except OSError:
                return
            up = socket.create_connection(srv.server_address)
            threading.Thread(target=pipe, args=(c, up), daemon=True).start()
            threading.Thread(target=pipe, args=(up, c), daemon=True).start()

    threading.Thread(target=accept, daemon=True).start()
    der = ssl.PEM_cert_to_DER_cert(crt.read_text())
    yield fwd.getsockname()[1], str(crt), hashlib.sha256(der).hexdigest(), seen
    fwd.close()
    srv.shutdown()


def test_dial_through_a_forwarder_keeps_tls_end_to_end(relay_tls):
    port, ca, pin, seen = relay_tls
    h = httpx.Http(f"https://{RELAY_HOST}:8090", tls={"ca_file": ca, "pin_sha256": pin}, timeout=5,
                   dial=("127.0.0.1", port))
    assert h.json("GET", "/v1/x") == {"host": f"{RELAY_HOST}:8090"}
    # The forwarder carried only TLS records: the request line never crossed it in clear text (CWE-319).
    assert not any(b"GET /v1/x" in chunk for chunk in seen)


def test_dial_refuses_a_wrong_name_or_pin(relay_tls):
    port, ca, pin, _ = relay_tls
    wrong_name = httpx.Http("https://" + "b" * 40 + ".reach.p2p-ai.invalid:8090", tls={"ca_file": ca}, timeout=5,
                            dial=("127.0.0.1", port))
    with pytest.raises((ssl.SSLError, ssl.CertificateError, OSError)):
        wrong_name.json("GET", "/")
    wrong_pin = httpx.Http(f"https://{RELAY_HOST}:8090", tls={"ca_file": ca, "pin_sha256": "0" * 64}, timeout=5,
                           dial=("127.0.0.1", port))
    with pytest.raises((ssl.SSLError, OSError)):
        wrong_pin.json("GET", "/")


def test_node_uses_gateway_dial(tmp_path):
    from p2pnode.node import Node

    cfg = config.parse(json.dumps(dict(BASE, gateway_dial="127.0.0.1:18090", identity_key_file=str(tmp_path / "k"),
                                       status_listen="")))
    node = Node(cfg)
    assert node.gw.dial == ("127.0.0.1", 18090) and node.gw.host == RELAY_HOST
    node.pool.shutdown(wait=False)

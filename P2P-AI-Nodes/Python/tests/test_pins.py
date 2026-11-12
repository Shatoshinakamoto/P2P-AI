"""Gateway certificate pins with backups (p2pnode/httpx.py parse_pins and Http, NODE-SPEC section 10).

``tls.pin_sha256`` holds one pin or up to four separated by commas (the current certificate plus backups). Checks:
the parser's accepted and refused forms; that any listed pin passes against a real TLS server; that a list without
the server's leaf is refused; and that a matching pin never replaces the chain check. Same cases as the Go node's
TestBackupPins. The test server's certificate is a throwaway made with the openssl CLI (skipped without it).
"""
import hashlib
import http.server
import json
import pathlib
import shutil
import ssl
import subprocess
import sys
import threading

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import config, httpx  # noqa: E402

import pytest  # noqa: E402

A, B = "a" * 64, "b" * 64


def test_parse_pins_forms():
    assert httpx.parse_pins("") == [] and httpx.parse_pins(None) == [] and httpx.parse_pins("  ") == []
    assert httpx.parse_pins(A.upper()) == [A]
    assert httpx.parse_pins(":".join(A[i:i + 2] for i in range(0, 64, 2))) == [A]
    assert httpx.parse_pins(f"{A}, {B}") == [A, B]
    assert len(httpx.parse_pins(",".join([A] * 4))) == 4
    for bad in ["bad", f"{A},", f"{A},bad", ",".join([A] * 5), A[:-1], A + "0", 7]:
        with pytest.raises(ValueError):
            httpx.parse_pins(bad)


def test_config_refuses_a_bad_backup_pin():
    base = {"node_name": "n", "gateway_url": "https://gw.example", "gateway_id": "g", "gateway_public_key_hex": "a" * 64}
    assert config.parse(json.dumps(dict(base, tls={"pin_sha256": f"{A},{B}"})))["tls"]["pin_sha256"] == f"{A},{B}"
    with pytest.raises(config.ConfigError, match="pin_sha256"):
        config.parse(json.dumps(dict(base, tls={"pin_sha256": f"{A},nothex"})))


@pytest.fixture(scope="module")
def tls_server(tmp_path_factory):
    if not shutil.which("openssl"):
        pytest.skip("openssl CLI not installed")
    d = tmp_path_factory.mktemp("pins")
    key, crt = d / "key.pem", d / "crt.pem"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
                    "-keyout", str(key), "-out", str(crt), "-days", "1", "-subj", "/CN=localhost",
                    "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1"], check=True, capture_output=True)

    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            body = b'{"ok":true}'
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
    der = ssl.PEM_cert_to_DER_cert(crt.read_text())
    yield f"https://127.0.0.1:{srv.server_address[1]}", str(crt), hashlib.sha256(der).hexdigest()
    srv.shutdown()


@pytest.mark.parametrize("name,pins,trusted,ok", [
    ("single pin", "{leaf}", True, True),
    ("leaf is the backup", "{other}, {leaf_colons}", True, True),
    ("leaf is the current one", "{leaf},{other}", True, True),
    ("leaf not listed", "{other},{other2}", True, False),
    ("pin matches but the chain is not trusted", "{leaf}", False, False),
])
def test_backup_pins_against_a_tls_server(tls_server, name, pins, trusted, ok):
    url, ca, leaf = tls_server
    colons = leaf[:2].upper() + ":" + leaf[2:]
    pin = pins.format(leaf=leaf, other="0" * 64, other2="1" * 64, leaf_colons=colons)
    h = httpx.Http(url, tls={"ca_file": ca if trusted else "", "pin_sha256": pin}, timeout=5)
    if ok:
        assert h.json("GET", "/") == {"ok": True}, name
    else:
        with pytest.raises((ssl.SSLError, OSError)):
            h.json("GET", "/")

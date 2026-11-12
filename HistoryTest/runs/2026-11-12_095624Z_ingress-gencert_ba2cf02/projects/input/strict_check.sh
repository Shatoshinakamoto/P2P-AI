set -euo pipefail
docker build -q -f deploy/Dockerfile.ingress -t p2p-ai/ingress:dev . >/dev/null
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT; mkdir -m 777 "$t/c"
docker run --rm --network none --read-only --cap-drop ALL --user "$(id -u):$(id -g)" \
  --mount "type=bind,source=$t/c,target=/certs" --entrypoint /usr/local/bin/ingress p2p-ai/ingress:dev \
  gencert --dir /certs --names gateway,localhost,127.0.0.1 --days 30 >/dev/null 2>&1
openssl x509 -in "$t/c/server/tls.crt" -noout -ext authorityKeyIdentifier
openssl verify -x509_strict -CAfile "$t/c/ca/ca.pem" "$t/c/server/tls.crt"
python3 - "$t/c" <<'PY'
import ssl, socket, sys, threading
d = sys.argv[1]
srv = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); srv.load_cert_chain(d + "/server/tls.crt", d + "/server/tls.key")
cli = ssl.create_default_context(cafile=d + "/ca/ca.pem")
print("python", sys.version.split()[0], "strict", bool(cli.verify_flags & ssl.VERIFY_X509_STRICT))
ls = socket.socket(); ls.bind(("127.0.0.1", 0)); ls.listen(1)
def serve():
    c, _ = ls.accept()
    try:
        srv.wrap_socket(c, server_side=True).close()
    except OSError:
        pass
threading.Thread(target=serve, daemon=True).start()
with cli.wrap_socket(socket.create_connection(ls.getsockname()), server_hostname="127.0.0.1") as s:
    print("strict TLS handshake OK", s.version())
PY

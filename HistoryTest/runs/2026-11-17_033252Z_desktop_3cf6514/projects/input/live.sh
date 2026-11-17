#!/usr/bin/env bash
# live.sh -- live check of the desktop core's pull_model against a real Go gateway over TLS (throwaway, 127.0.0.1).
# Usage: live.sh REPO FAKE_OLLAMA_PY WORKDIR. WORKDIR must be an existing, empty folder; it keeps the throwaway CA,
# cert and logs (delete it yourself afterwards). Builds the gateway, makes a throwaway CA and server cert, starts a
# fake Ollama whose /api/pull answers after 14 s, runs core/tests/pull_live.rs, then stops both servers.
# Security: binds 127.0.0.1 only; the admin key is random per run and never printed (CWE-532); the work folder must
# be empty so nothing old is reused.
set -euo pipefail
repo="$1"; fake="$2"; w="$3"
[ -d "$w" ] && [ -z "$(ls -A "$w")" ] || { echo "WORKDIR must be an existing empty folder" >&2; exit 2; }
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
mkdir -p "$w/setup/secrets" "$w/setup/tls/ca" "$w/srv"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj /CN=pull-live-ca \
  -keyout "$w/srv/ca.key" -out "$w/setup/tls/ca/ca.pem" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj /CN=127.0.0.1 \
  -keyout "$w/srv/gw.key" -out "$w/srv/gw.csr" 2>/dev/null
printf 'subjectAltName=IP:127.0.0.1\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n' > "$w/srv/ext"
openssl x509 -req -in "$w/srv/gw.csr" -CA "$w/setup/tls/ca/ca.pem" -CAkey "$w/srv/ca.key" -CAcreateserial \
  -days 1 -extfile "$w/srv/ext" -out "$w/srv/gw.pem" 2>/dev/null
python3 -c "import secrets;print(secrets.token_hex(24))" > "$w/setup/secrets/admin_key"
echo GATEWAY_API_PORT=18443 > "$w/setup/.env"
digest="sha256:$(printf 'd%.0s' $(seq 64))"
(cd "$repo/P2P-AI-Gateways/Go" && go build -o "$w/srv/gateway" ./cmd/gateway)
echo "gateway and app commit $(git -C "$repo" rev-parse --short HEAD)"
python3 -I "$fake" 11435 14 "$digest" 2> "$w/srv/ollama.log" &
env -i PATH=/usr/bin:/bin HOME="$w" GATEWAY_LISTEN=127.0.0.1:18443 GATEWAY_TLS_CERT="$w/srv/gw.pem" \
  GATEWAY_TLS_KEY="[REDACTED:secret]" GATEWAY_ADMIN_KEY_FILE="[REDACTED:secret]" \
  GATEWAY_OLLAMA_URL=http://127.0.0.1:11435 "$w/srv/gateway" > "$w/srv/gateway.log" 2>&1 &
for _ in $(seq 40); do
  curl -s --cacert "$w/setup/tls/ca/ca.pem" https://127.0.0.1:18443/health >/dev/null 2>&1 && break
  sleep 0.5
done
cd "$repo/P2P-AI-Desktop/core"
P2P_LIVE_GATEWAY_DIR="$w/setup" P2P_LIVE_MODEL=live-test:1b P2P_LIVE_DIGEST="$digest" \
  cargo test --offline --test pull_live -- --ignored --nocapture --test-threads=1 2>&1 \
  | grep -v "^ *Compiling\|^ *Finished\|^ *Running"
echo "--- gateway log (pull lines)"
grep "pull:" "$w/srv/gateway.log"

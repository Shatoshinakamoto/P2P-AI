#!/usr/bin/env bash
# live.sh -- live check of the desktop core's federation controls against a real Go hub and a real member gateway
# (throwaway, 127.0.0.1 only).
# Usage: live.sh REPO WORKDIR. WORKDIR must be an existing, empty folder; it keeps the throwaway CA, certificates,
# keys and logs (delete it yourself afterwards).
# Steps: build the gateway and federation-hub commands; make a throwaway CA and one server certificate for
# 127.0.0.1; start the hub (API 18443, member listener 18444); run the test's setup phase, which makes a cluster and
# writes the member's join token file through the app's core; start the member gateway (API 18445) with that file;
# run the manage phase (approve, move, refusals, leave, revoke, delete cluster); stop both.
# Security: binds 127.0.0.1 only; admin keys are random per run and never printed (CWE-532); TLS verified with the
# run's CA everywhere (CWE-295).
set -euo pipefail
repo="$1"; w="$2"
[ -d "$w" ] && [ -z "$(ls -A "$w")" ] || { echo "WORKDIR must be an existing empty folder" >&2; exit 2; }
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
mkdir -p "$w/hub/secrets" "$w/hub/tls/ca" "$w/hub/data" "$w/member/secrets" "$w/member/tls/ca" "$w/member/data" "$w/srv"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj /CN=fed-live-ca \
  -keyout "$w/srv/ca.key" -out "$w/srv/ca.pem" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj /CN=127.0.0.1 \
  -keyout "$w/srv/gw.key" -out "$w/srv/gw.csr" 2>/dev/null
printf 'subjectAltName=IP:127.0.0.1\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n' > "$w/srv/ext"
openssl x509 -req -in "$w/srv/gw.csr" -CA "$w/srv/ca.pem" -CAkey "$w/srv/ca.key" -CAcreateserial \
  -days 1 -extfile "$w/srv/ext" -out "$w/srv/gw.pem" 2>/dev/null
cp "$w/srv/ca.pem" "$w/hub/tls/ca/ca.pem"; cp "$w/srv/ca.pem" "$w/member/tls/ca/ca.pem"
for s in hub member; do
  python3 -c "import secrets;print(secrets.token_hex(24))" > "$w/$s/secrets/admin_key"
  python3 -c "import secrets;print(secrets.token_hex(32))" > "$w/$s/secrets/signing_key"
done
echo GATEWAY_API_PORT=18443 > "$w/hub/.env"; echo GATEWAY_API_PORT=18445 > "$w/member/.env"
(cd "$repo/P2P-AI-Gateways/Go" && go build -o "$w/srv/gateway" ./cmd/gateway && go build -o "$w/srv/hub" ./cmd/federation-hub)
echo "commit $(git -C "$repo" rev-parse --short HEAD)"
base=(PATH=/usr/bin:/bin GATEWAY_TLS_CERT="$w/srv/gw.pem" GATEWAY_TLS_KEY="[REDACTED:secret]" GATEWAY_EXEC=off)
env -i "${base[@]}" HOME="$w/hub" GATEWAY_ID=fed-live-hub GATEWAY_LISTEN=127.0.0.1:18443 \
  GATEWAY_ADMIN_KEY_FILE="[REDACTED:secret]" GATEWAY_SIGNING_KEY="$(cat "$w/hub/secrets/signing_key")" \
  GATEWAY_FEDERATION_HUB_LISTEN=127.0.0.1:18444 GATEWAY_FEDERATION_HUB_KEY_FILE="[REDACTED:secret]" \
  GATEWAY_FEDERATION_HUB_PUBKEY_FILE="$w/hub/data/hub.pub" GATEWAY_FEDERATION_HUB_MEMBERS_FILE="$w/hub/data/members.json" \
  GATEWAY_P2P_ONLY=true "$w/srv/hub" > "$w/srv/hub.log" 2>&1 &
ready() { for _ in $(seq 60); do curl -s --cacert "$w/srv/ca.pem" "https://127.0.0.1:$1/health" >/dev/null 2>&1 && return 0; sleep 0.5; done; return 1; }
ready 18443 || { echo "hub did not start"; tail -5 "$w/srv/hub.log"; exit 1; }
cd "$repo/P2P-AI-Desktop/core"
t=(cargo test --offline --test federation_live -- --ignored --nocapture --test-threads=1)
echo "=== setup phase"
P2P_LIVE_HUB_DIR="$w/hub" P2P_LIVE_TOKEN_PATH="[REDACTED:secret]" "${t[@]}" setup 2>&1 | grep -v "^ *Compiling\|^ *Finished\|^ *Running"
# The hub's public command key, which the member pins (public information, checked as 64 hex).
hubkey="$(curl -s --cacert "$w/srv/ca.pem" -H "Authorization: Bearer $(cat "$w/hub/secrets/admin_key")" \
  https://127.0.0.1:18443/v1/admin/federation/hub | python3 -I -c 'import json,re,sys; k=json.load(sys.stdin).get("hub_public_key_hex",""); print(k if re.fullmatch("[0-9a-f]{64}",k) else "")')"
[ -n "$hubkey" ] || { echo "no hub key"; exit 1; }
env -i "${base[@]}" HOME="$w/member" GATEWAY_ID=fed-live-member GATEWAY_LISTEN=127.0.0.1:18445 \
  GATEWAY_ADMIN_KEY_FILE="[REDACTED:secret]" GATEWAY_SIGNING_KEY="$(cat "$w/member/secrets/signing_key")" \
  GATEWAY_FEDERATION=on GATEWAY_FEDERATION_URL=https://127.0.0.1:18444 GATEWAY_FEDERATION_HUB_KEYS="$hubkey" \
  GATEWAY_FEDERATION_TOKEN_FILE="[REDACTED:secret]" GATEWAY_FEDERATION_KEY_FILE="[REDACTED:secret]" \
  GATEWAY_FEDERATION_CA_FILE="$w/srv/ca.pem" "$w/srv/gateway" > "$w/srv/member.log" 2>&1 &
ready 18445 || { echo "member did not start"; tail -5 "$w/srv/member.log"; exit 1; }
echo "=== manage phase"
P2P_LIVE_HUB_DIR="$w/hub" P2P_LIVE_MEMBER_DIR="$w/member" "${t[@]}" manage 2>&1 | grep -v "^ *Compiling\|^ *Finished\|^ *Running"
echo "=== hub audit lines"
grep -E "member_|token_|cluster_" "$w/srv/hub.log" | sed -E 's/[0-9a-f]{40}/<member-id>/g' | tail -20 || true
echo "=== member log (federation lines)"
grep -i "federation" "$w/srv/member.log" | sed -E 's/[0-9a-f]{40}/<member-id>/g' | tail -10 || true

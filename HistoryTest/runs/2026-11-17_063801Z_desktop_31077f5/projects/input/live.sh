#!/usr/bin/env bash
# live.sh -- live check of the desktop core's mission and experimental controls against a real Go gateway over TLS
# (throwaway, 127.0.0.1 only).
# Usage: live.sh REPO WORKDIR. WORKDIR must be an existing, empty folder; it keeps the throwaway CA, certificate,
# keys and logs (delete it yourself afterwards).
# Steps: build the gateway; make a throwaway CA and a server certificate for 127.0.0.1; start the gateway with Auto
# Improve and idle evaluations on; with the admin key make a user key; with that user key make a project, switch its
# Auto Improve on and start an Auto Improve mission (the admin key cannot, by design); run core/tests/experimental_live.rs
# with the mission's id; stop the gateway.
# Security: binds 127.0.0.1 only; the admin and user keys are random or made per run and never printed (CWE-532); TLS
# is verified with the run's CA (CWE-295); JSON is read with python3 -I, values checked against fixed patterns.
set -euo pipefail
repo="$1"; w="$2"
[ -d "$w" ] && [ -z "$(ls -A "$w")" ] || { echo "WORKDIR must be an existing empty folder" >&2; exit 2; }
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
mkdir -p "$w/setup/secrets" "$w/setup/tls/ca" "$w/srv" "$w/data"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj /CN=exp-live-ca \
  -keyout "$w/srv/ca.key" -out "$w/setup/tls/ca/ca.pem" 2>/dev/null
openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj /CN=127.0.0.1 \
  -keyout "$w/srv/gw.key" -out "$w/srv/gw.csr" 2>/dev/null
printf 'subjectAltName=IP:127.0.0.1\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n' > "$w/srv/ext"
openssl x509 -req -in "$w/srv/gw.csr" -CA "$w/setup/tls/ca/ca.pem" -CAkey "$w/srv/ca.key" -CAcreateserial \
  -days 1 -extfile "$w/srv/ext" -out "$w/srv/gw.pem" 2>/dev/null
python3 -c "import secrets;print(secrets.token_hex(24))" > "$w/setup/secrets/admin_key"
echo GATEWAY_API_PORT=18443 > "$w/setup/.env"
(cd "$repo/P2P-AI-Gateways/Go" && go build -o "$w/srv/gateway" ./cmd/gateway)
echo "gateway and app commit $(git -C "$repo" rev-parse --short HEAD)"
env -i PATH=/usr/bin:/bin HOME="$w" GATEWAY_LISTEN=127.0.0.1:18443 GATEWAY_TLS_CERT="$w/srv/gw.pem" \
  GATEWAY_TLS_KEY="[REDACTED:secret]" GATEWAY_ADMIN_KEY_FILE="[REDACTED:secret]" GATEWAY_EXEC=off \
  GATEWAY_WORKSPACE_DIR="$w/data/workspaces" GATEWAY_DATA_DIR="$w/data" \
  GATEWAY_AUTO_IMPROVE=true GATEWAY_SELF_TRAINING=true "$w/srv/gateway" > "$w/srv/gateway.log" 2>&1 &
for _ in $(seq 40); do
  curl -s --cacert "$w/setup/tls/ca/ca.pem" https://127.0.0.1:18443/health >/dev/null 2>&1 && break
  sleep 0.5
done
# call METHOD PATH KEYFILE [BODY]: one TLS-verified request; the key is read from a file, never echoed.
call() { curl -sS --fail-with-body --cacert "$w/setup/tls/ca/ca.pem" -X "$1" -H "Authorization: Bearer $(cat "$3")" \
  -H 'Content-Type: application/json' ${4:+--data "$4"} "https://127.0.0.1:18443$2"; }
# get FIELD PATTERN: one string field of the JSON on stdin, printed only when it matches PATTERN.
get() { python3 -I -c 'import json,re,sys; v=json.load(sys.stdin); 
for k in sys.argv[1].split("."): v=v[k]
print(v if re.fullmatch(sys.argv[2], str(v)) else "")' "$1" "$2"; }
call POST /v1/admin/keys "$w/setup/secrets/admin_key" '{"name":"exp-live-user","role":"user"}' \
  | get key '[A-Za-z0-9_-]{16,200}' > "$w/srv/user_key"
[ -s "$w/srv/user_key" ] || { echo "no user key"; exit 1; }
pid="$(call POST /v1/projects "$w/srv/user_key" '{"name":"exp-live"}' | get id '[0-9a-f]{32}')"
[ -n "$pid" ] || { echo "no project"; exit 1; }
call PUT "/v1/projects/$pid/experimental" "$w/srv/user_key" '{"auto_improve":true}' | get auto_improve 'True'
mid="$(call POST /v1/missions "$w/srv/user_key" "{\"kind\":\"improve\",\"project_id\":\"$pid\",\"goal\":\"Suggest one small improvement\",\"model\":\"live-test:1b\",\"interval_s\":86400}" | get id 'msn_[0-9a-f]{16}')"
[ -n "$mid" ] || { echo "no mission"; exit 1; }
echo "mission started by the user key"
cd "$repo/P2P-AI-Desktop/core"
P2P_LIVE_GATEWAY_DIR="$w/setup" P2P_LIVE_MISSION="$mid" \
  cargo test --offline --test experimental_live -- --ignored --nocapture --test-threads=1 2>&1 \
  | grep -v "^ *Compiling\|^ *Finished\|^ *Running"
echo "--- gateway log (missions and self-training lines)"
grep -E "missions:|self-training|self_training" "$w/srv/gateway.log" | sed -E 's/[0-9a-f]{32}/<project-id>/g' | tail -20 || true

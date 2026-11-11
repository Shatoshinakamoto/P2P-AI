#!/bin/sh
# TEST ONLY. Fail-closed start checks of the web runner image p2p-ai/web:dev (built from deploy/Dockerfile.web).
# Usage: start-checks.sh <folder holding gateway_public_key_hex>. Exit 0 when every check held.
# The key file holds 64 zeros: a public test value, not a secret.
set -u
K="$1"
IMG=p2p-ai/web:dev
fails=0; n=0
BASE="-e P2P_WEB_GATEWAY_ID=p2p-gateway -e P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/gateway_public_key_hex -e P2P_WEB_PROXY=egress:3128"
SAFE="--rm --cap-drop ALL --security-opt no-new-privileges:true --read-only -v $K:/keys:ro"
t() { # name, wanted exit code, wanted text, then docker run arguments
    name="$1"; want_rc="$2"; want="$3"; shift 3
    out="$(docker run $SAFE "$@" 2>&1)"; rc=$?
    n=$((n+1))
    if [ "$rc" = "$want_rc" ] && printf '%s' "$out" | grep -qF -- "$want"; then
        echo "ok   $name (exit $rc)"
    else
        echo "FAIL $name (exit $rc, wanted $want_rc and the text: $want)"; printf '%s\n' "$out" | tail -3; fails=$((fails+1))
    fi
}
# shellcheck disable=SC2086 # BASE is a fixed word list
{
t "no network: the configuration is accepted and the record says internal" 0 '"network": "internal"' --network none $BASE $IMG --check
t "an ordinary bridge network (default route): refuses to start" 2 'default route' $BASE $IMG --check
t "an ordinary bridge network: refuses to serve too" 2 'default route' $BASE $IMG
t "as root: refuses to start" 2 'refusing to run as root' --network none --user 0:0 $BASE $IMG --check
t "no configuration: refuses to start" 2 'P2P_WEB_GATEWAY_ID is missing or invalid' --network none $IMG --check
t "no proxy address: refuses to start (there is no direct mode to fall back to)" 2 'P2P_WEB_PROXY must be host:port' --network none -e P2P_WEB_GATEWAY_ID=p2p-gateway -e P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/gateway_public_key_hex $IMG --check
t "a proxy address with a scheme: refused" 2 'P2P_WEB_PROXY must be host:port' --network none $BASE -e P2P_WEB_PROXY=http://egress:3128 $IMG --check
t "a missing key file: refused" 2 'P2P_WEB_GATEWAY_PUBKEY_FILE is missing or unreadable' --network none $BASE -e P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/none $IMG --check
t "a time limit out of range: refused, not clamped" 2 'P2P_WEB_TIMEOUT_S must be a whole number from 5 to 60' --network none $BASE -e P2P_WEB_TIMEOUT_S=999 $IMG --check
t "a body limit out of range: refused, not clamped" 2 'P2P_WEB_MAX_BODY_BYTES must be a whole number' --network none $BASE -e P2P_WEB_MAX_BODY_BYTES=1 $IMG --check
t "P2P_WEB_ALLOW_DIRECT with another value: refused" 2 'P2P_WEB_ALLOW_DIRECT must be 0 or 1' --network none $BASE -e P2P_WEB_ALLOW_DIRECT=yes $IMG --check
t "P2P_WEB_ALLOW_DIRECT=1 on a bridge (DEV ONLY): starts, and the record says direct, which a node refuses" 0 '"network": "direct"' $BASE -e P2P_WEB_ALLOW_DIRECT=1 $IMG --check
t "a relative socket path: refused" 2 'P2P_WEB_SOCKET must be an absolute path' --network none $BASE -e P2P_WEB_SOCKET=web.sock $IMG --check
t "the version" 0 'p2pweb 0.1.0' --network none $IMG --version
}
# The image holds the binary and the CA bundle and nothing to run besides it: no shell.
out="$(docker run --rm --network none --entrypoint /bin/sh $IMG -c 'echo shell' 2>&1)"; rc=$?
n=$((n+1))
if [ "$rc" != 0 ] && ! printf '%s' "$out" | grep -qx 'shell'; then echo "ok   the image has no shell (exit $rc)"; else echo "FAIL the image has a shell"; fails=$((fails+1)); fi
user="$(docker image inspect --format '{{.Config.User}}' $IMG)"
n=$((n+1))
if [ "$user" = "10005:10001" ]; then echo "ok   the image's user is 10005:10001"; else echo "FAIL the image's user is $user"; fails=$((fails+1)); fi
docker image inspect --format 'image p2p-ai/web:dev: {{.Size}} bytes, {{len .RootFS.Layers}} layers' $IMG
echo "$n checks, $fails failed"
[ "$fails" = 0 ]

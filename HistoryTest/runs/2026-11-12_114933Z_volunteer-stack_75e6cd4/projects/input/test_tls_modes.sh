#!/usr/bin/env bash
# test_tls_modes.sh -- test of deploy/volunteer/setup.sh's TLS mode step (TEST HARNESS ONLY).
# Makes a tls/ folder the way gencert leaves it (server/ 0700, tls.key 0600, ca/ca.key 0600, owned by this user),
# checks that the gateway's user (UID 10001) cannot read the key yet, then runs the chmod command taken from
# setup.sh (the same docker run line) and checks that UID 10001 reads the server key and still cannot read the CA
# key (CWE-732, CWE-522). The probe is the one scripts/volunteer_stack_e2e.sh uses. Usage (repo root): bash test_tls_modes.sh
set -euo pipefail
src="deploy/volunteer/setup.sh"
cmd="$(grep -o "chmod 755 /certs/server && chmod 644 /certs/server/tls.key" "$src" | head -n1)"
[ -n "$cmd" ] || { echo "FAIL the chmod command is not in $src"; exit 1; }
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
mkdir -m 700 "$t/tls" "$t/tls/server" "$t/tls/ca"
printf 'k\n' > "$t/tls/server/tls.key"; printf 'c\n' > "$t/tls/server/tls.crt"; printf 'ca\n' > "$t/tls/ca/ca.key"
chmod 600 "$t/tls/server/tls.key" "$t/tls/ca/ca.key"; chmod 644 "$t/tls/server/tls.crt"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got $2, want $3)"; fails=$((fails + 1)); fi; }
probe() {
    docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user 10001:10001 \
        --mount "type=bind,source=$t/tls/server,target=/s,readonly" --mount "type=bind,source=$t/tls/ca,target=/c,readonly" \
        --entrypoint /bin/sh p2p-ai/ingress:dev -c 'test -r /s/tls.key && test -r /s/tls.crt && ! test -r /c/ca.key' \
        && echo ok || echo refused
}
check "as gencert leaves them, UID 10001 cannot read the server key" "$(probe)" refused
docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
    --user "$(id -u):$(id -g)" --mount "type=bind,source=$t/tls,target=/certs" \
    --entrypoint /bin/sh p2p-ai/ingress:dev -c "$cmd"
check "after setup's container chmod, UID 10001 reads the server key, not the CA key" "$(probe)" ok
check "the CA key is still mode 600" "$(stat -c '%a' "$t/tls/ca/ca.key")" 600
check "tls/ is still mode 700" "$(stat -c '%a' "$t/tls")" 700
echo "$((4 - fails))/4 checks passed"
[ "$fails" = 0 ]

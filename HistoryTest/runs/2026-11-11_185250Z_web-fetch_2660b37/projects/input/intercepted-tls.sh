#!/bin/sh
# TEST ONLY. Runs the web check WITHOUT trusting the certificate authority of a TLS-intercepting
# environment and asserts that the web runner refuses the intercepted certificate: the three page
# checks must fail with `unreachable`, no page may arrive, and the 23 checks that need no page must hold.
# Usage: intercepted-tls.sh   (from the repository root). Exit 0 when the runner refused as expected.
set -u
C="docker compose -f deploy/compose.egress.yml --profile web"
out="$($C up --build --abort-on-container-exit --exit-code-from web-check egress web web-check 2>&1)"
rc=$?
$C down -v >/dev/null 2>&1
printf '%s\n' "$out"
ok=$(printf '%s\n' "$out" | grep -c 'web-check-1  | ok ')
bad=$(printf '%s\n' "$out" | grep -c 'web-check-1  | FAIL')
unreachable=$(printf '%s\n' "$out" | grep -c 'web-1 .*host=docs.python.org outcome=unreachable')
arrived=$(printf '%s\n' "$out" | grep -c 'web-1 .*outcome=ok')
echo "ASSERT compose exit code $rc (wanted 1), ok checks $ok (wanted 23), failed checks $bad (wanted 3), fetches refused as unreachable $unreachable (wanted 2 or more), pages that arrived $arrived (wanted 0)"
[ "$rc" = 1 ] && [ "$ok" = 23 ] && [ "$bad" = 3 ] && [ "$unreachable" -ge 2 ] && [ "$arrived" = 0 ]

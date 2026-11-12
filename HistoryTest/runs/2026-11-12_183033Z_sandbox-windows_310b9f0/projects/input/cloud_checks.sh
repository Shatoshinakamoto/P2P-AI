#!/usr/bin/env bash
# cloud_checks.sh -- cloud checks for the Windows sandbox runner (slice 2a). The cloud has no Windows, so the
# Windows code is built, vetted and its tests compiled here; the Windows tests themselves run on the PC.
# Linux: the sandbox, runner command and node suites must still pass, and go vet ./... must be clean.
set -uo pipefail
cd /home/user/P2P-AI/P2P-AI-Nodes/Go
export GOTOOLCHAIN=go1.27.4
out="$(mktemp -d)"
pass=0 fail=0
step() { # NAME CMD...
  local name="$1"; shift
  if "$@" >"$out/log" 2>&1; then pass=$((pass+1)); echo "PASS $name"; else fail=$((fail+1)); echo "FAIL $name"; cat "$out/log"; fi
  tail -5 "$out/log" | sed 's/^/    /'
}
step "gofmt clean" bash -c '[ -z "$(gofmt -l cmd internal)" ]'
step "windows/amd64 vet" env GOOS=windows GOARCH=amd64 go vet ./cmd/p2psandbox/ ./internal/sandbox/
step "windows/arm64 vet" env GOOS=windows GOARCH=arm64 go vet ./cmd/p2psandbox/ ./internal/sandbox/
step "windows/amd64 build p2psandbox.exe" env GOOS=windows GOARCH=amd64 go build -o "$out/p2psandbox.exe" ./cmd/p2psandbox/
step "windows/amd64 test compile (sandbox)" env GOOS=windows GOARCH=amd64 go test -c -o "$out/sandbox.test.exe" ./internal/sandbox/
step "windows/amd64 test compile (p2psandbox)" env GOOS=windows GOARCH=amd64 go test -c -o "$out/p2psandbox.test.exe" ./cmd/p2psandbox/
step "windows/arm64 test compile (sandbox)" env GOOS=windows GOARCH=arm64 go test -c -o "$out/sandbox-arm64.test.exe" ./internal/sandbox/
step "darwin vet (no sandbox there)" env GOOS=darwin go vet ./internal/sandbox/ ./cmd/...
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
step "firewall parser test on Linux (scratch copy of checkFirewall)" bash -c "python3 -I '$here/fw_extract.py' internal/sandbox '$out/fw' && cd '$out/fw' && go test -count=1 -v ."
step "linux vet ./..." go vet ./...
step "linux tests: sandbox, p2psandbox, node, composebroker, webrunner" go test -count=1 ./internal/sandbox/ ./cmd/p2psandbox/ ./internal/node/... ./internal/composebroker/ ./internal/webrunner/
step "windows/amd64 test compile (composebroker, webrunner)" bash -c 'GOOS=windows GOARCH=amd64 go test -c -o /dev/null ./internal/composebroker/ && GOOS=windows GOARCH=amd64 go test -c -o /dev/null ./internal/webrunner/'
step "go line of the module" bash -c 'grep -x "go 1.27.0" go.mod'
step "no DefaultGODEBUG overrides in p2psandbox.exe" bash -c 'GOOS=windows GOARCH=amd64 go build -o '"$out"'/v.exe ./cmd/p2psandbox/ && ! go version -m '"$out"'/v.exe | grep -q DefaultGODEBUG' 
echo "Windows tests compiled (names):"
grep -ho "^func Test[A-Za-z]*" internal/sandbox/sys_windows_test.go cmd/p2psandbox/main_windows_test.go cmd/p2psandbox/envfile_test.go | sed 's/^func /  /'
sha256sum "$out"/*.exe | sed "s#$out/##"
rm -rf "$out"
echo "cloud checks: $pass passed, $fail failed"
[ "$fail" = 0 ]

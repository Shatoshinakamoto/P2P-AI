#!/usr/bin/env bash
# ps_checks.sh - runs ps_checks.ps1 in a pinned PowerShell 7 container (no network, read-only scripts), then parses
# the runner.env it produced with the runner's own env-file parser (Go 1.27.4). Run from the repository root.
set -euo pipefail
D="$(cd "$(dirname "$0")" && pwd)"
PS_IMAGE=mcr.microsoft.com/powershell:7.4-ubuntu-22.04@sha256:62300a213a9293916333df2b014cd3a8f22fb0b0b65f2bb446aaf436bcf8c868
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
chmod 0777 "$work"
docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges:true \
  -v "$PWD/deploy/volunteer/windows/oem/p2p:/scripts:ro" -v "$D/ps_checks.ps1:/t/ps_checks.ps1:ro" -v "$work:/work" \
  "$PS_IMAGE" pwsh -NoProfile -NonInteractive -File /t/ps_checks.ps1
echo "-- runner.env from the good case, parsed by the runner's envfile.go:"
g="$(mktemp -d)"; trap 'rm -rf "$work" "$g"' EXIT
cp P2P-AI-Nodes/Go/cmd/p2psandbox/envfile.go "$D/envcheck/main_test_driver.go" "$g/"
( cd "$g" && printf 'module envcheck\n\ngo 1.27\n' > go.mod && GOTOOLCHAIN=go1.27.4 GOFLAGS=-mod=mod go run . "$work/sample-runner.env" )

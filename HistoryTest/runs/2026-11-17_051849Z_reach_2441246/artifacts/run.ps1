# TEST ONLY: ADR-026 full node join to a gateway behind NAT through a reach relay (remote_gateway_e2e.py --via-reach).
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\reach2
git fetch -q origin claude/project-thread-vldxj2; git checkout -q FETCH_HEAD; "commit: $(git rev-parse --short HEAD)"
"go: $(go version)"
"docker: $(docker version --format '{{.Server.Version}}')"
$out = "D:\p2p-ai-ci\reachjoin\out"
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
python scripts/remote_gateway_e2e.py --replace --via-reach --out $out 2>&1
"exit $LASTEXITCODE"

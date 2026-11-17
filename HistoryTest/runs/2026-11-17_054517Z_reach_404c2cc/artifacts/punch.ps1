# TEST ONLY: ADR-026 phase 2, hole punching through two NATs in containers (scripts/punch_nat_e2e.py).
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\reach2
git fetch -q origin claude/project-thread-vldxj2; git checkout -q FETCH_HEAD; "commit: $(git rev-parse --short HEAD)"
"docker: $(docker version --format '{{.Server.Version}}')"
$out = "D:\p2p-ai-ci\reachjoin\punch-out"
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
python scripts/punch_nat_e2e.py --out $out 2>&1
"exit $LASTEXITCODE"

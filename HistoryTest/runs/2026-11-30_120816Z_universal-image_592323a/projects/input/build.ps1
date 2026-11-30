$ErrorActionPreference = 'Continue'
$d = 'D:\p2p-ai-ci\universal-image'
$log = Join-Path $d 'build2.log'
"start $(Get-Date -Format o)" | Out-File -Encoding utf8 $log
if (Test-Path "$d\src") { Remove-Item -Recurse -Force "$d\src" }
git -c core.hooksPath=nul clone -q --depth 1 --branch claude/project-thread-d5ie8a https://github.com/Shatoshinakamoto/P2P-AI.git "$d\src" *>> $log
git -C "$d\src" rev-parse HEAD *>> $log
docker build --progress=plain -t p2p-ai/sandbox:universal-lite-debian12 -f "$d\src\deploy\Dockerfile.sandbox.universal-lite-debian12" "$d\src" *>> $log
"build exit $LASTEXITCODE" | Out-File -Append -Encoding utf8 $log
$smoke = Join-Path $d 'smoke2.log'
docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --entrypoint sh p2p-ai/sandbox:universal-lite-debian12 -c 'id; echo P2P_SANDBOX_COPY_KIND=$P2P_SANDBOX_COPY_KIND; gopls version; gitleaks version; osv-scanner --version; pyright --version; typescript-language-server --version; tsc --version; go version; python3 --version; node --version; git config --system --list; sh /app/probe-platform.sh' *> $smoke
"smoke exit $LASTEXITCODE" | Out-File -Append -Encoding utf8 $smoke
docker image inspect p2p-ai/sandbox:universal-lite-debian12 --format '{{.Id}} {{.Size}}' *>> $smoke
"done $(Get-Date -Format o)" | Out-File -Append -Encoding utf8 $log


@echo off
rem TEST HARNESS ONLY. setup.ps1 -Pin validation with docker on PATH (the first pass had none, so it stopped at the Docker check with exit 3). Fake token and key, invalid pins only: setup exits before changing anything.
set "PATH=C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\Git\bin;C:\Windows\System32\WindowsPowerShell\v1.0;C:\Windows\System32;C:\Windows"
set "PIN64=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
set "PINB=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef,bad"
set "TF=D:\p2p-ai-ci\rd38-token.txt"
echo fake-test-token> %TF%
cd /d D:\p2p-ai-ci\rd38
del D:\p2p-ai-ci\logs\rd38-setup-pin-docker.log 2>nul
for %%P in (A B) do (
  echo === case %%P >> D:\p2p-ai-ci\logs\rd38-setup-pin-docker.log
  powershell -NoProfile -ExecutionPolicy Bypass -Command "& .\deploy\peer-node\setup.ps1 -GatewayUrl https://gw.example.test:7000 -GatewayId gw-test -PubKey $env:PIN64 -TokenFile $env:TF -Name pin-test -Pin $(if ('%%P' -eq 'A') { $env:PINB } else { 'bad' }) *>&1 | Out-String | Write-Output; 'EXIT=' + $LASTEXITCODE" >> D:\p2p-ai-ci\logs\rd38-setup-pin-docker.log 2>&1
)
del %TF%
echo done > D:\p2p-ai-ci\logs\rd38-pin-done.txt

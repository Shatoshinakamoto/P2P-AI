#!/bin/bash
# PC run A: volunteer setup with the default Ollama choice (host first) on Docker Desktop.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmprs1 /d/p2p-ai-ci/logs; export TMPDIR=D:/p2p-ai-ci/tmprs1
cd /d/p2p-ai-ci/rs1
{
echo "== date $(date -u +%FT%TZ)"
docker version --format '{{.Server.Version}}'
docker info --format '{{.OperatingSystem}}'
curl -s http://127.0.0.1:11434/api/version; echo
docker ps --format '{{.Names}} {{.Status}}'
echo "== setup"
time bash deploy/volunteer/setup.sh --models llama3.2:1b
echo "== setup exit $?"
docker compose --project-directory deploy/volunteer ps --format '{{.Name}} {{.Status}}'
} > /d/p2p-ai-ci/logs/rs1-a.log 2>&1
echo done >> /d/p2p-ai-ci/logs/rs1-a.log

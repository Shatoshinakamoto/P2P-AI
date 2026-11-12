#!/usr/bin/env bash
# TEST HARNESS ONLY. Round 42: scripts/setup-ps1-pc-check.sh --multi-os for PR 460. Logs in D:/p2p-ai-ci/logs/rd42-*.
export PATH=/usr/bin:/mingw64/bin:/d/p2p-ai-ci/shim:$PATH
unset P2P_SANDBOX_TEST_KILLALL
mkdir -p /d/p2p-ai-ci/tmp42
export TMPDIR=D:/p2p-ai-ci/tmp42
echo "bash start $(date -u +%FT%TZ) user=$(id -un) pwd=$PWD"
cd /d/p2p-ai-ci/rd42 || { echo "cd failed"; exit 9; }
command -v pwsh powershell docker openssl curl git python
exec bash -x scripts/setup-ps1-pc-check.sh --multi-os

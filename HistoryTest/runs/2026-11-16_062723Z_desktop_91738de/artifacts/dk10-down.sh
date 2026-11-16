#!/bin/bash
# PC run dk10 cleanup: stop and remove only the stack this run made (no volumes of other projects).
export PATH=/usr/bin:/mingw64/bin:$PATH
{
(cd /d/p2p-ai-ci/dk10/deploy/volunteer && docker compose down 2>&1 | tail -2)
echo "left: $(docker ps --format '{{.Names}}' | grep -cE 'p2p-volunteer|p2p-volnode')"
} > /d/p2p-ai-ci/logs/dk10-down.log 2>&1
echo done >> /d/p2p-ai-ci/logs/dk10-down.log

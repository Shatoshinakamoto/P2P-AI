#!/bin/bash
# PC run dk9 cleanup: stop and remove only the two stacks this run made (no volumes of other projects).
export PATH=/usr/bin:/mingw64/bin:$PATH
{
(cd /d/p2p-ai-ci/dk9nd/deploy/volunteer && COMPOSE_PROJECT_NAME=p2p-volnode docker compose down 2>&1 | tail -2)
(cd /d/p2p-ai-ci/dk9/deploy/volunteer && docker compose down 2>&1 | tail -2)
echo "left: $(docker ps --format '{{.Names}}' | grep -cE 'p2p-volunteer|p2p-volnode')"
} > /d/p2p-ai-ci/logs/dk9-down.log 2>&1
echo done >> /d/p2p-ai-ci/logs/dk9-down.log

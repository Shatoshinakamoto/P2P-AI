pkill -f 'python server.py'; sleep 1
cd /home/user/TandemForge/packages/python && . [REDACTED:hostname]/tfvenv/bin/activate
TANDEMFORGE_FRONTEND_DIST=$PWD/../../apps/desktop/dist TANDEMFORGE_PORT=8799 TANDEMFORGE_DB=:memory: TANDEMFORGE_P2PAI_NODE_DIR=[REDACTED:hostname]/r3/node TANDEMFORGE_P2PAI_CONNECTIONS_DIR=[REDACTED:hostname]/r3/conn nohup python server.py > [REDACTED:hostname]/r3/backend.log 2>&1 &
for i in $(seq 1 30); do curl -s -o /dev/null http://127.0.0.1:8799/api/health && break; sleep 0.5; done

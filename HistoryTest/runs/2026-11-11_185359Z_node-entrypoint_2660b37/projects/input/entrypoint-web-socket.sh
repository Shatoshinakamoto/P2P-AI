#!/bin/sh
# TEST ONLY. Runs deploy/node-native-entrypoint.sh in the Go node's pinned base image (busybox sh, musl grep) with a
# stub in place of the node binary and checks P2P_NODE_WEB_SOCKET. Usage (from the repository root):
#   entrypoint-web-socket.sh <folder holding run-cases.sh and stub-p2pnode.sh>
# The container has no network, is not root, has a read-only root file system and no capabilities.
set -u
T="$1"
O="$(mktemp -d)"
chmod 777 "$O"
docker run --rm --network none --user 10001:10001 --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  -v "$PWD/deploy/node-native-entrypoint.sh:/app/node-native-entrypoint.sh:ro" \
  -v "$T/stub-p2pnode.sh:/usr/local/bin/p2pnode:ro" -v "$T/run-cases.sh:/run-cases.sh:ro" -v "$O:/out" \
  golang:1.27-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18 /bin/sh /run-cases.sh
rc=$?
# The config the entrypoint wrote must be valid JSON with web_socket as a top-level key.
python3 -c "
import json, sys
d = json.load(open(sys.argv[1]))
assert d.get('web_socket') == '/run/p2p-web/web.sock', d
assert d.get('allow_pull') is False
print('ok   the written config parses as JSON; web_socket =', d['web_socket'], '; top-level keys:', len(d))
" "$O/node.json" || rc=1
rm -rf "$O"
exit $rc

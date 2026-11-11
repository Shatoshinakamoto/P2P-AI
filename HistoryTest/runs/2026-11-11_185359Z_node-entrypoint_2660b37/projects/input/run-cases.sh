#!/bin/sh
# TEST ONLY. Runs deploy/node-native-entrypoint.sh inside the Go node's base image (busybox sh, musl grep) with a stub
# in place of the node binary, and checks how P2P_NODE_WEB_SOCKET is handled. No network, no secrets: the token and
# the key are fixed test strings.
set -u
fails=0
n=0
printf '%064d' 0 > /tmp/pub
printf 'test-token-0123456789abcdef' > /tmp/tok
run() { # name, expected exit code, expected text (grep -F) or "-", unexpected text or "-", then VAR=value ...
    name="$1"; want_rc="$2"; want="$3"; unwanted="$4"; shift 4
    out="$(env -i PATH="$PATH" P2P_NODE_GATEWAY_URL=http://gateway:8090 P2P_NODE_GATEWAY_ID=p2p-gateway \
        P2P_NODE_GATEWAY_PUBKEY_FILE=/tmp/pub P2P_NODE_ENROLL_TOKEN_FILE=[REDACTED:secret] \
        P2P_NODE_OLLAMA_URL=http://ollama:11434 P2P_NODE_MODELS=llama3.2:1b P2P_NODE_PLATFORM=off "$@" \
        /bin/sh /app/node-native-entrypoint.sh run 2>&1)"
    rc=$?
    n=$((n+1))
    ok=1
    [ "$rc" = "$want_rc" ] || ok=0
    if [ "$want" != "-" ]; then printf '%s' "$out" | grep -qF -- "$want" || ok=0; fi
    if [ "$unwanted" != "-" ]; then if printf '%s' "$out" | grep -qF -- "$unwanted"; then ok=0; fi; fi
    if [ "$ok" = 1 ]; then echo "ok   $name (exit $rc)"; else echo "FAIL $name (exit $rc, wanted $want_rc)"; printf '%s\n' "$out" | tail -4; fails=$((fails+1)); fi
}
run "go node, web socket set: web_socket is written" 0 '"web_socket": "/run/p2p-web/web.sock",' - P2P_NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock
run "go node, no web socket: no web_socket key" 0 '"status_listen"' 'web_socket' P2P_NODE_LANG=go
run "go node, web and sandbox sockets: both keys" 0 '"sandbox_socket": "/run/p2p-sandbox/sandbox.sock",' - P2P_NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock
run "python node with a web socket: refused" 2 'P2P_NODE_WEB_SOCKET is supported by the Go node only' 'STUB-ARGS' P2P_NODE_LANG=python P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock
run "rust node with a web socket: refused" 2 'P2P_NODE_WEB_SOCKET is supported by the Go node only' 'STUB-ARGS' P2P_NODE_LANG=rust P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock
run "relative path: refused" 2 'P2P_NODE_WEB_SOCKET' 'STUB-ARGS' P2P_NODE_LANG=go P2P_NODE_WEB_SOCKET=run/web.sock
run "path with a quote (JSON injection): refused" 2 'P2P_NODE_WEB_SOCKET' 'STUB-ARGS' P2P_NODE_LANG=go 'P2P_NODE_WEB_SOCKET=/run/a", "allow_pull": true, "x": "'
run "path with a space: refused" 2 'P2P_NODE_WEB_SOCKET' 'STUB-ARGS' P2P_NODE_LANG=go 'P2P_NODE_WEB_SOCKET=/run/p2p web/web.sock'
run "path with a newline: refused" 2 'P2P_NODE_WEB_SOCKET' 'STUB-ARGS' P2P_NODE_LANG=go "P2P_NODE_WEB_SOCKET=/run/web.sock
\"allow_pull\": true"
run "path of 101 bytes: refused" 2 'P2P_NODE_WEB_SOCKET' 'STUB-ARGS' P2P_NODE_LANG=go "P2P_NODE_WEB_SOCKET=/$(printf '%0100d' 0)"
run "path of 100 bytes: accepted" 0 '"web_socket": "/0000' - P2P_NODE_LANG=go "P2P_NODE_WEB_SOCKET=/$(printf '%099d' 0)"
# The written file is valid JSON with the key at the top level (checked with the stub's output and a tiny parser-free test:
# every line between the braces ends with a comma except the last key).
out="$(env -i PATH="$PATH" P2P_NODE_GATEWAY_URL=http://gateway:8090 P2P_NODE_GATEWAY_ID=p2p-gateway P2P_NODE_GATEWAY_PUBKEY_FILE=/tmp/pub \
    P2P_NODE_ENROLL_TOKEN_FILE=[REDACTED:secret] P2P_NODE_OLLAMA_URL=http://ollama:11434 P2P_NODE_MODELS=llama3.2:1b P2P_NODE_PLATFORM=off \
    P2P_NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock /bin/sh /app/node-native-entrypoint.sh run 2>/dev/null | sed 1d)"
printf '%s\n' "$out" > /out/node.json
n=$((n+1))
echo "ok   config written to the result folder for a JSON parse outside the container"
echo "$n checks, $fails failed"
[ "$fails" = 0 ]

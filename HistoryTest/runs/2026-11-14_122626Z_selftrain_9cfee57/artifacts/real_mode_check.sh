#!/usr/bin/env bash
# Checks selftrain_e2e.py real-model mode against a stand-in "real" Ollama (the repo mock on loopback).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
PY=${PY:-python3}
PORT=$($PY -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
URL="http://127.0.0.1:$PORT"
PYTHONPATH=P2P-AI-Nodes/Python MOCK_OLLAMA_MODELS="mock-model:1b,other-model:1b" MOCK_OLLAMA_PORT=$PORT MOCK_OLLAMA_HOST=127.0.0.1 \
  $PY deploy/mock_ollama.py >/dev/null 2>&1 &
MOCK=$!
trap 'kill $MOCK 2>/dev/null || true' EXIT
for _ in $(seq 40); do curl -sf --noproxy '*' "$URL/api/version" >/dev/null && break; sleep 0.25; done
fail=0
expect() { # expect <code> <label> -- args
  local want=$1 label=$2; shift 3
  set +e; $PY scripts/selftrain_e2e.py "$@" >"$TMPD/out.txt" 2>&1; local got=$?; set -e
  if [ "$got" = "$want" ]; then echo "PASS $label (exit $got)"; else echo "FAIL $label (exit $got, wanted $want)"; cat "$TMPD/out.txt"; fail=1; fi
}
TMPD=$(mktemp -d)
expect 2 "refuses an https URL" -- --ollama-url https://127.0.0.1:$PORT --model mock-model:1b
expect 2 "refuses a non-loopback host" -- --ollama-url http://192.0.2.1:11434 --model mock-model:1b
expect 2 "refuses a URL without a port" -- --ollama-url http://127.0.0.1 --model mock-model:1b
expect 2 "refuses a URL with a path" -- --ollama-url "$URL/api" --model mock-model:1b
expect 2 "refuses a URL with a user" -- --ollama-url "http://u@127.0.0.1:$PORT" --model mock-model:1b
expect 2 "refuses a bad model name" -- --ollama-url "$URL" --model 'x;rm -rf'
expect 2 "refuses --model without --ollama-url" -- --model mock-model:1b
expect 2 "refuses a model that is not installed" -- --ollama-url "$URL" --model absent:1b
expect 2 "refuses when another model is loaded" -- --ollama-url "$URL" --model mock-model:1b
# Unload both, so the script has to load the model itself and unload it at the end.
for m in mock-model:1b other-model:1b; do curl -sf --noproxy '*' -X POST "$URL/api/generate" -d "{\"model\":\"$m\",\"prompt\":\"\",\"keep_alive\":0}" >/dev/null; done
for node in ${NODES:-go python}; do
  expect 0 "real-model mode, $node node, loads and unloads the model" -- --node "$node" --ollama-url "$URL" --model mock-model:1b
  cat "$TMPD/out.txt"
  ps=$(curl -sf --noproxy '*' "$URL/api/ps")
  if [ "$ps" = '{"models": []}' ] || [ "$ps" = '{"models":[]}' ]; then echo "PASS nothing is left loaded after the $node run"; else echo "FAIL left loaded: $ps"; fail=1; fi
done
rm -rf "$TMPD"
exit $fail

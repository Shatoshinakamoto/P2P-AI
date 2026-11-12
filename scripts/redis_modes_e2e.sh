#!/usr/bin/env bash
# scripts/redis_modes_e2e.sh -- the Go gateway's shared replica state on a real Redis in all three
# GATEWAY_REDIS_MODE values: one server, Redis Sentinel and Redis Cluster.
#
# Purpose: miniredis (the unit tests) is neither a Sentinel nor a Cluster. This script starts
# throwaway local servers and runs the gateway's real-Redis tests (go test -run RealRedis in
# P2P-AI-Gateways/Go, file internal/gateway/shared_sched_redis_test.go) against each:
#   single    one redis-server
#   sentinel  a master, one replica and three Sentinels (quorum 2), then a forced failover
#             (SENTINEL FAILOVER) and the same tests again on the new master
#   cluster   three masters (redis-cli --cluster create, no replicas); proves every multi-key Lua
#             script and MULTI pipeline stays in one hash slot (the "{prefix}" hash tag)
#
# Synopsis: scripts/redis_modes_e2e.sh [--mode single|sentinel|cluster|all] [--keep]
#   --mode MODE  run one mode only (default all)
#   --keep       leave the servers running and print the temp dir (stop them with the PIDs file)
# Needs: redis-server and redis-cli 7+ (Sentinel is redis-server --sentinel), Go 1.26+.
# Environment: BASE_PORT (default 17300; the script uses BASE_PORT..BASE_PORT+29).
# Exit: 0 all modes passed, 1 a test failed, 2 usage, 3 missing tool or a server did not start.
#
# Security:
#   - every server binds 127.0.0.1 only with protected mode on, no persistence (--save "",
#     --appendonly no), and data under a mktemp -d folder removed on exit (CWE-377, CWE-459);
#   - plaintext redis:// is allowed by the gateway only because every host is loopback
#     (validateRedis, CWE-319); TLS is not exercised here (the unit tests check the TLS settings);
#   - the tests write only under a random key prefix and delete only those keys;
#   - no secret is used: the throwaway servers have no password, and nothing is sent off the host.
set -euo pipefail

mode=all
keep=0
while [ $# -gt 0 ]; do
  case "$1" in
    --mode) mode="${2:-}"; shift 2 ;;
    --keep) keep=1; shift ;;
    -h|--help) sed -n '2,28p' "$0"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done
case "$mode" in single|sentinel|cluster|all) ;; *) echo "--mode must be single, sentinel, cluster or all" >&2; exit 2 ;; esac
for tool in redis-server redis-cli go; do
  command -v "$tool" >/dev/null 2>&1 || { echo "missing tool: $tool" >&2; exit 3; }
done

root="$(cd "$(dirname "$0")/.." && pwd)"
gw="$root/P2P-AI-Gateways/Go"
base="${BASE_PORT:-17300}"
case "$base" in ''|*[!0-9]*) echo "BASE_PORT must be a number" >&2; exit 2 ;; esac
work="$(mktemp -d)"
pids="$work/pids"
: >"$pids"

cleanup() {
  if [ "$keep" = 1 ]; then
    echo "servers kept; temp dir $work (PIDs in $pids)"
    return
  fi
  while read -r p; do kill "$p" 2>/dev/null || true; done <"$pids"
  sleep 0.5
  rm -rf -- "$work"
}
trap cleanup EXIT

# start_redis PORT [extra redis-server args...]: one loopback server with its own data dir.
start_redis() {
  local port="$1"; shift
  mkdir -p "$work/$port"
  # SECURITY: loopback only, protected mode, no persistence (throwaway test server).
  redis-server --port "$port" --bind 127.0.0.1 --protected-mode yes --save "" --appendonly no \
    --dir "$work/$port" --logfile "$work/$port/log" "$@" &
  echo $! >>"$pids"
}

# wait_ping PORT: until the server answers PING (10 s), else exit 3.
wait_ping() {
  for _ in $(seq 1 100); do
    if [ "$(redis-cli -p "$1" ping 2>/dev/null || true)" = "PONG" ]; then return 0; fi
    sleep 0.1
  done
  echo "redis on port $1 did not start" >&2
  exit 3
}

# check NAME MODE URL: the real-Redis tests of the gateway in that mode; a skip is a failure.
fail=0
check() {
  local name="$1" m="$2" url="$3" out
  echo "== $name: go test -run RealRedis (GATEWAY_REDIS_MODE=$m)"
  if out="$(cd "$gw" && P2P_TEST_REDIS_URL="$url" P2P_TEST_REDIS_MODE="$m" go test -count=1 -run RealRedis -v ./internal/gateway/ 2>&1)"; then
    printf '%s\n' "$out" | grep -E '^(--- |ok)' || true
    if printf '%s\n' "$out" | grep -q -- '--- SKIP'; then
      echo "FAIL $name: tests were skipped" >&2
      fail=1
    else
      echo "PASS $name"
    fi
  else
    printf '%s\n' "$out" | tail -40
    echo "FAIL $name" >&2
    fail=1
  fi
}

if [ "$mode" = single ] || [ "$mode" = all ]; then
  p=$((base + 0))
  start_redis "$p"
  wait_ping "$p"
  check single single "redis://127.0.0.1:$p/0"
fi

if [ "$mode" = sentinel ] || [ "$mode" = all ]; then
  m=$((base + 10)); r=$((base + 11))
  start_redis "$m"
  start_redis "$r" --replicaof 127.0.0.1 "$m"
  wait_ping "$m"; wait_ping "$r"
  s_urls=""
  for i in 0 1 2; do
    sp=$((base + 20 + i))
    mkdir -p "$work/$sp"
    # Sentinel rewrites its own config file, so each one gets a writable copy.
    cat >"$work/$sp/sentinel.conf" <<EOF
port $sp
bind 127.0.0.1
protected-mode yes
dir $work/$sp
sentinel monitor p2ptest 127.0.0.1 $m 2
sentinel down-after-milliseconds p2ptest 2000
sentinel failover-timeout p2ptest 10000
sentinel parallel-syncs p2ptest 1
EOF
    redis-server "$work/$sp/sentinel.conf" --sentinel --logfile "$work/$sp/log" &
    echo $! >>"$pids"
    wait_ping "$sp"
    if [ "$i" -gt 0 ]; then s_urls="$s_urls&addr=127.0.0.1:$sp"; fi
  done
  # Wait until the Sentinels see the replica (needed for the failover below).
  for _ in $(seq 1 100); do
    n="$(redis-cli -p $((base + 20)) sentinel replicas p2ptest 2>/dev/null | grep -c "127.0.0.1:$r" || true)"
    [ "$n" -gt 0 ] && break
    sleep 0.2
  done
  url="redis://127.0.0.1:$((base + 20))?master_name=p2ptest$s_urls"
  check "sentinel (master on $m)" sentinel "$url"
  redis-cli -p $((base + 20)) sentinel failover p2ptest >/dev/null
  for _ in $(seq 1 150); do
    cur="$(redis-cli -p $((base + 20)) sentinel get-master-addr-by-name p2ptest | tail -1)"
    role="$(redis-cli -p "$r" role | head -1)"
    [ "$cur" = "$r" ] && [ "$role" = master ] && break
    sleep 0.2
  done
  if [ "$cur" != "$r" ]; then
    echo "FAIL sentinel: the failover did not happen" >&2
    fail=1
  else
    check "sentinel after failover (master on $r)" sentinel "$url"
  fi
fi

if [ "$mode" = cluster ] || [ "$mode" = all ]; then
  seeds=""
  for i in 0 1 2; do
    cp=$((base + 3 + i))
    start_redis "$cp" --cluster-enabled yes --cluster-config-file "$work/$cp/nodes.conf" --cluster-node-timeout 5000
    wait_ping "$cp"
    seeds="$seeds 127.0.0.1:$cp"
  done
  # shellcheck disable=SC2086 # seeds is a list of host:port words on purpose
  redis-cli --cluster create $seeds --cluster-replicas 0 --cluster-yes >"$work/cluster-create.log" 2>&1
  for _ in $(seq 1 100); do
    [ "$(redis-cli -p $((base + 3)) cluster info | tr -d '\r' | grep cluster_state)" = "cluster_state:ok" ] && break
    sleep 0.2
  done
  check cluster cluster "redis://127.0.0.1:$((base + 3))?addr=127.0.0.1:$((base + 4))&addr=127.0.0.1:$((base + 5))"
fi

if [ "$fail" = 0 ]; then echo "ALL PASS ($mode)"; else echo "SOME FAILED ($mode)" >&2; fi
exit "$fail"

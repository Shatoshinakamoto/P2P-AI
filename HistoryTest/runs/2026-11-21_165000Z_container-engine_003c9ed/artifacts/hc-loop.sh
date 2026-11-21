#!/usr/bin/env bash
# TEST MACHINE ONLY: this cloud sandbox has no systemd, which Podman uses to schedule health checks. Run them by hand.
set -u
while true; do
  for c in $(podman ps --filter health=starting --filter health=healthy --filter health=unhealthy --format '{{.Names}}' 2>/dev/null); do
    podman healthcheck run "$c" >/dev/null 2>&1 || true
  done
  sleep 3
done

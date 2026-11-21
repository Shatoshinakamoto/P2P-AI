#!/usr/bin/env bash
# TEST MACHINE ONLY: runs inside quay.io/podman/stable (nested Podman) to try setup.sh on a current Podman.
set -euo pipefail
# The outer Podman already mounts the proxy CA over the system bundle (mounts.conf).
mkdir -p /usr/libexec/docker/cli-plugins && cp /hostbin/docker-compose /usr/libexec/docker/cli-plugins/docker-compose
printf '\n[[registry]]\nlocation = "docker.io"\n[[registry.mirror]]\nlocation = "mirror.gcr.io"\n' >> /etc/containers/registries.conf
printf '/ccr/ca.crt:/run/ccr-ca.crt\n/ccr/ca.crt:/etc/ssl/certs/ca-certificates.crt\n' > /etc/containers/mounts.conf
printf "[containers]\ndefault_ulimits = [\"nproc=32768:32768\", \"nofile=20000:20000\"]\n" > /etc/containers/containers.conf
mkdir -p /run/podman; (podman system service --time=0 unix:///run/podman/podman.sock >/dev/null 2>&1 &)
(/scratch/hc-loop.sh >/dev/null 2>&1 &)
sleep 2
podman --version; podman compose version 2>&1 | tail -1
cd /repo/deploy/volunteer
bash setup.sh --engine podman --mock-ollama --force "$@" || { echo "setup rc=$?"; [ -n "${KEEP:-}" ] && sleep 7200; exit 9; }

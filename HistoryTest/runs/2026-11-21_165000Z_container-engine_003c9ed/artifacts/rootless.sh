#!/usr/bin/env bash
# TEST MACHINE ONLY: runs setup.sh as the non-root "podman" user inside quay.io/podman/stable (rootless Podman).
set -euo pipefail
export PODMAN_IGNORE_CGROUPSV1_WARNING=1 XDG_RUNTIME_DIR=/tmp/xdg-podman
mkdir -p "$XDG_RUNTIME_DIR/podman"
(podman system service --time=0 "unix://$XDG_RUNTIME_DIR/podman/podman.sock" >/dev/null 2>&1 &)
(bash /scratch/hc-loop.sh >/dev/null 2>&1 &)
sleep 2
podman info --format 'rootless={{.Host.Security.Rootless}} net={{.Host.RootlessNetworkCmd}}'
cd ~/repo/deploy/volunteer
bash setup.sh --engine podman --mock-ollama --force || { echo "setup rc=$?"; exit 9; }
echo "setup rc=0"
podman compose ps

# PC: real Linux installer build of the desktop app with the PR 603 volumes (2026-11-22)

Clone: main 680f3134 (depth 1). Tools: docker 29.9.2 (Docker Desktop, WSL 2 engine), Python 3.14.10, node v24.21.0,
cargo 1.99.1. Command: python -u scripts\release_app.py build --app desktop --version v0.1.0 --platform linux
--allow-dirty (test build, never uploaded), P2P_CONTAINER_ENGINE=docker.

## Try 1 (20:09Z local 15:09)
==> licence gate + notices check
THIRD-PARTY-NOTICES.txt is stale: run scripts/third_party_notices.py --app-dir ...\P2P-AI-Desktop\app
rc=1 (31 s; nothing built)

## Try 2 (15:51:12 -> 15:53:21 local, 2 min 9 s)
third_party_notices.py: 379 packages, all licences allowed; only that file dirty.
==> build the Linux builder image ... cargo: Finished `release` profile [optimized] target(s) in 1m 27s
Bundles: P2P-AI_0.1.0_amd64.deb (6.01 MiB), P2P-AI-0.1.0-1.x86_64.rpm (6.01 MiB); build paths /src/... inside the
container (the per-build Docker volume, not a Windows bind mount).
dist: p2p-ai-desktop-v0.1.0-linux-amd64.deb, p2p-ai-desktop-v0.1.0-linux-x86_64.rpm, p2p-ai-desktop-v0.1.0.cdx.json,
BUILD-INFO-linux.json, LICENSE, NOTICE, THIRD-PARTY-NOTICES.txt
==> SBOM ... rc=0
Volumes before/after: only new one is p2p-ai-tauri-cargo (the crate cache); the per-build volume was removed.

Not observable remotely: whether Windows showed the WSL "cargo on your Windows drives" tip during the build.

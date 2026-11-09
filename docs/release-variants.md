# Release variants: what ships, and which options are opt-in

**Status:** plan with the build status of each part. Added 2026-11-09 at the maintainer's request
(Pheonix). Source of truth for what `scripts/release.py` publishes and which choices a user gets.
Related: [features/release-products.md](features/release-products.md),
[features/release-process.md](features/release-process.md), [features/dev-images.md](features/dev-images.md),
[platform-roadmap.md](platform-roadmap.md).

## 1. Principle

Two products (peer node, peer gateway) plus plain executables. Every choice is a **variant** (a different
image or file the user picks) or an **opt-in** (a feature that is off until the user turns it on). Defaults
are the safest working set: TLS on, new nodes need approval, no code execution, no workspace tools, no
context pool, no federation. Opting in is one setting or one preset file, never an edit of a Dockerfile.
Every variant image is built, scanned, SBOM'd and cosign-signed by the same `release.py` run.

## 2. Peer node product

| Choice | Variants | Status |
|---|---|---|
| Node language | go (default), python, rust, typescript, cpp (`node-<lang>` images) | built |
| Sandbox OS, single | `base`, `dev-core-debian12`, `dev-core-ubi9`, `dev-core-ubuntu2604` (`--sandbox`) | built (Ubuntu in the variants PR; PC build check pending) |
| Sandbox OS, several at once ("multi-OS dev environment") | one node + runner pair per OS, each its own node name and identity, so the gateway routes a job by the OS in the capability record | planned, step B |
| Ollama | bundled in the product Compose (internal network, no internet route); GPU: `--nvidia` | built |
| MCP toolkit bundle | the toolkits the gateway offers (`exec-sandbox`, `git`, `fs-workspace`, `context-pool`) are enabled on the gateway; a node preset turns on the sandbox they need | built (gateway side), preset planned |
| Presets (opt-in bundles) | `minimal` (node + Ollama), `dev` (+ one sandbox OS), `dev-multi-os` (+ every OS), `gpu` (+ NVIDIA) | planned, step B (`setup.sh --preset`, `setup.ps1 -Preset`) |
| Executables | `p2pnode`, `p2psandbox` for linux/windows/darwin, amd64/arm64 | built (`release.py binaries`, PR #122) |

## 3. Peer gateway product

| Choice | Variants | Status |
|---|---|---|
| Gateway language | go (default), python, rust, typescript | built: `gateway` (Go) plus `gateway-python`, `gateway-rust`, `gateway-typescript` release images (no node port: only Go takes remote nodes) |
| Web app | `web` image behind the `ingress` image, opt-in Compose profile `web` | images released; the product Compose has no `web` profile yet, step A |
<<<<<<< HEAD
| Opt-in presets (env files) | `minimal`, `exec`, `workspace`, `context-pool`, `agents`, `all-dev` | built ([features/gateway-presets.md](features/gateway-presets.md)); `federation-member` waits for the Compose pass-through |
=======
| Opt-in presets (env files) | `minimal`, `web`, `exec` (GATEWAY_EXEC), `workspace` (sync + tools), `context-pool`, `federation-member`, `all-dev` | planned, step A (`deploy/gateway/presets/*.env`, copied into `.env` by the operator) |
| Everything bundle | `p2p-ai-everything-<version>.tar.gz`: root stack + local HTTPS | built (PC check in the PR) |
>>>>>>> origin/main
| Executables | `gateway`, `federation-hub` for linux/windows/darwin | built (PR #122) |

## 4. Security rules for every variant

* An opt-in preset only sets documented `GATEWAY_*` / `P2P_*` values; it never contains a secret, a token or a key.
* Presets that execute code (`exec`, `all-dev`) also require the sandbox runner on a node; the gateway refuses
  to route a job to a node without one. They print a warning at setup time.
* Multi-OS means more runners, so more attack surface: each runner keeps the same limits (no network, UID 10002,
  read-only root, cgroup limits). No runner is started unless the user asked for that OS.
* Release gate unchanged: fixable HIGH/CRITICAL findings fail the release; accepted ones are in
  [files/image-vulnerability-review.md](files/image-vulnerability-review.md).

## 5. Order of work

1. **Done:** executables (`release.py binaries`), Ubuntu sandbox image.
2. **Step A (gateway):** release images for all four gateway languages; `web` profile in `deploy/gateway/compose.yml`;
   presets; product archive carries them.
3. **Step B (node):** `--preset`, multi-OS (N node + runner pairs from one setup call); product archive carries them.
4. **Docker pass on the PC** for A and B (batch), then a signed release candidate (`v1.0.0-rc.1`).
5. **Everything bundle** (maintainer decision 2026-11-09): single-host gateway + node + Ollama + web with a locally generated HTTPS certificate; built, see [features/everything-bundle.md](features/everything-bundle.md).

## 6. Limitations

Windows and macOS executables are not Authenticode-signed or notarized (see [commands/release.md](commands/release.md)).
Multi-OS does not share one node identity: each OS appears as its own node in the admin GUI.

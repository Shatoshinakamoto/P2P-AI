# Release products: the peer-node and peer-gateway archives

Status (2026-11-09): built in `scripts/release.py` (`products` subcommand). Platform roadmap phase 6, first part.

## 1. Overview

A P2P-AI release ([release-process.md](release-process.md)) has three parts: signed images, SBOMs and a source
archive. Someone who wants to *run* the network, though, needs only one of two things
([../platform-roadmap.md](../platform-roadmap.md) section 2, "Production packaging: two products"):

| Product | Who runs it | What they need |
|---|---|---|
| **Peer node** | anyone contributing compute | `deploy/peer-node/` (Compose files, `setup.sh`, `setup.ps1`, `.env.example`) and a node image |
| **Peer gateway** | anyone running a network | `deploy/gateway/` (Compose file, `.env.example`), `deploy/generate_env.py` and the gateway image |

Before this change they had to clone the repository at the release tag and either build the images or find the right
digests by hand. `release.py products` now writes one archive per product into the release:

```
dist/<version>/products/p2p-ai-peer-node-<version>.tar.gz
dist/<version>/products/p2p-ai-peer-gateway-<version>.tar.gz
```

Each holds the product's files from the release commit, `RELEASE-IMAGES.env` with every image pinned to its published
registry digest, and `README-RELEASE.txt` with the verification steps and the exact start command. `release.py sign`
then lists both archives in `SHA256SUMS`, so the release signature covers them like every other file.

## 2. How it works

```mermaid
flowchart LR
  pub["publish: push + cosign sign\nwrites published.txt"] --> prod["products"]
  commit["release commit (git archive of the fixed paths)"] --> prod
  prod --> node["products/p2p-ai-peer-node-v.tar.gz"]
  prod --> gw["products/p2p-ai-peer-gateway-v.tar.gz"]
  node --> sign["sign: SHA256SUMS + signature"]
  gw --> sign
```

1. `products` runs after `publish` and before `sign`. It refuses to run without `published.txt`: the archives pin each
   image by its registry digest, and only `publish` knows those digests.
2. For each product it runs `git archive` on the release commit for a fixed list of paths (`PRODUCTS` in
   `release.py`). Paths keep their place in the repository (`deploy/peer-node/...`), so relative references inside
   them, such as `../generate_env.py` in the gateway's Compose comments, still work.
3. It copies only regular files and refuses links, devices and any secret-looking name (section 3).
4. It adds the two generated files:

   | File | Contents |
   |---|---|
   | `RELEASE-IMAGES.env` | `P2P_NODE_IMAGE_GO=<registry>/p2p-ai-node-go@sha256:...`, one line per published node image, and `P2P_SANDBOX_IMAGE_<RUNNER>=...` per published sandbox runner image (`P2P_SANDBOX_IMAGE_BASE`, `P2P_SANDBOX_IMAGE_DEV_CORE_DEBIAN12`, ...; since 2026-11-12), and `P2P_EGRESS_IMAGE=...` for the gateway relay every peer node runs (release image `egress`, `deploy/Dockerfile.egress`; since the evening of 2026-11-12) (peer node), or `P2P_GATEWAY_IMAGE=...` plus, when published, `P2P_WEB_IMAGE=...` and `P2P_INGRESS_IMAGE=...` for the optional web app (peer gateway, since 2026-11-12). The peer node's `setup.sh` / `setup.ps1` read it by themselves ([../commands/peer-node-setup.md](../commands/peer-node-setup.md#release-archive-images)) |
   | `README-RELEASE.txt` | how to verify the release and the images, then the start command (for nodes `setup.sh --lang <language>`, which takes the images from `RELEASE-IMAGES.env`, the `--sandbox` runners this release has, and every image reference; the `.env` line and `docker compose up -d --no-build` for the gateway) |

5. It writes a reproducible `tar.gz`: entries sorted by name, owner `0:0` with no user or group names, mode `0755` for
   files that are executable in git and `0644` for the rest, every date set to the commit time (the same
   `SOURCE_DATE_EPOCH` the image build uses), and a gzip header with that time and no file name. The same commit and
   the same `published.txt` always give the same bytes.

A node language that was not published in this release is left out of the peer-node archive with a note; a product
with none of its images published is an error.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| An operator runs an image other than the released one (re-pushed tag, typosquatted name) | The archives name images only by registry digest, from `published.txt`; each digest is cosign-signed by `publish`. `README-RELEASE.txt` tells users to `cosign verify` it first | SLSA, NIST SI-7, CWE-494 |
| A tampered archive after the release | Both archives are in `SHA256SUMS`, which `sign` signs; `verify` checks the signature, then every hash | NIST SI-7, SSDF PS.2 |
| A secret shipped in a product (an operator's `.env`, `secrets/enroll_token`, `tls/gateway.key`) | Files come from the release commit only (`git archive`, never the working tree), and the archive builder refuses any `.env` other than `.env.example`, any `secrets/` or `tls/` path and any `.key`, `.pem`, `.p12`, `.pfx` or `.token` file: a secret committed by mistake stops the release instead of shipping | CWE-540, CWE-798, NIST SC-28 |
| Path traversal or link tricks when a user unpacks the archive | Member names are allow-listed relative paths (no `/` prefix, no `.` or `..` part); only regular files are written; links and devices stop the build | CWE-22, CWE-59 |
| Injection through generated text | Every value in the two generated files (version, commit, digests) was allow-list checked first; a malformed `published.txt` line stops the build | CWE-20, CWE-93 |
| An unreproducible archive hides a change | Sorted entries, fixed owner, mode and time; a test builds every archive twice and compares the bytes | SLSA, NIST CM-2 |

The archives add nothing that runs: they hold the reviewed Compose files and scripts of the release commit. Every
control of those files stays as documented in [../configuration/peer-node-compose.md](../configuration/peer-node-compose.md)
and [../configuration/gateway-compose.md](../configuration/gateway-compose.md).

## 4. How to use it

Release operator, in the procedure of [release-process.md](release-process.md) section 4.5:

```bash
P=ghcr.io/shatoshinakamoto/p2p-ai
python3 -I scripts/release.py publish  --version v1.0.0 --prefix $P
python3 -I scripts/release.py products --version v1.0.0          # both archives
python3 -I scripts/release.py sign     --version v1.0.0          # SHA256SUMS now lists products/
```

Only one product: `--products peer-gateway`.

Compute supplier (peer node), after downloading the release:

```bash
python3 -I scripts/release.py verify --version v1.0.0 --dir ./p2p-ai-v1.0.0 --public-key release-signing-key.pub --images
tar -xzf p2p-ai-v1.0.0/products/p2p-ai-peer-node-v1.0.0.tar.gz
cd p2p-ai-peer-node-v1.0.0/deploy/peer-node
cat ../../README-RELEASE.txt          # the start command, the runners and every image reference
# setup.sh takes the signed node and runner images from ../../RELEASE-IMAGES.env by itself
./setup.sh --lang go --sandbox dev-core-debian12 \
  --gateway-url https://gateway.example.org:8090 --gateway-id <id> --pubkey <hex> --token-file ./token
```

Without this repository, `cosign verify-blob` and `sha256sum -c SHA256SUMS` check the archive the same way
([../commands/release.md](../commands/release.md), Examples).

Network operator (peer gateway): unpack `p2p-ai-peer-gateway-<version>.tar.gz`, follow the steps at the top of
`deploy/gateway/compose.yml`, add the lines from `RELEASE-IMAGES.env` to `.env`, and start with
`docker compose up -d --no-build`. When the release published the web app and its TLS front (`web` and `ingress`), the
README also gives the step for the HTTPS web app on port 3000: set `GATEWAY_PUBLIC_HOST` and the `WEB_*` settings
([../configuration/gateway-compose.md](../configuration/gateway-compose.md)), then
`docker compose --profile web up -d --no-build`. The web app's source is not in the archive, so `--no-build` matters:
Compose then uses only the signed images.

## 5. Dependencies

Python 3.9+ standard library only (`tarfile`, `gzip`, `io`), and git (already required by `release.py`). No new
third-party package, so there is nothing new to check against CVE databases.

## 6. Limitations and known risks

* **Needs a registry.** A release without `publish` (tarballs only) has no registry digests, so `products` refuses to
  run; those users `docker load` the image tarballs and use the source archive.
* **The web app comes as images only.** Since 2026-11-12 the peer-gateway archive lists the signed `web` and `ingress`
  images for the `web` profile of `deploy/gateway/compose.yml`; the web app's source is not packed, so that profile
  cannot be built from the archive. A release that did not publish both images leaves the web step out of the README.
* **Runner images are listed, not packed.** The peer-node archive names every published sandbox runner image by digest
  (since 2026-11-12) and `setup.sh` / `setup.ps1` use them; the images themselves come from the registry. A runner that
  a release did not publish still needs `--sandbox-image` or a local build.
* **Not bit-for-bit reproducible across Python versions.** Python's `tarfile` and `gzip` writers could change their
  output between versions; the archive is reproducible with the same Python.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `no published.txt: run release.py publish first` | Run `publish` for this version before `products` |
| `published.txt has a malformed, unknown or repeated line` | The file was edited or comes from another release; run `publish` again |
| `peer-node: none of its images ... is in published.txt` | No node image was published; publish at least one (`--images node-go`) |
| `refusing archive member '...'` | A link, device or secret-looking file is committed under a product path; remove it from git (and rotate it if it was a secret) |
| `HEAD is not tagged v1.0.0` | Check out the release tag, or `--allow-dirty` for a test run only |

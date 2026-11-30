# Developer sandbox images (dev-core)

Platform roadmap phase 4 ([platform-roadmap.md](../platform-roadmap.md) sections 5 and 8). Status on 2026-11-08: the
Debian 12 and UBI 9 `dev-core` images are written and in the release image list; the gateway probes each runner's
claimed toolchains before routing runs with requirements to it ([probe-jobs.md](probe-jobs.md)).

## 1. Overview

The sandbox runner ([sandbox-runner.md](sandbox-runner.md)) runs a user's commands on a peer with no network. Its base
image only has `sh`, coreutils and Python 3.13, so a job could not compile C, run Node.js or run a project's tests.
The `dev-core` images are the same runner with the tools a coding job needs already inside, because a job cannot
download anything:

| Tool | `dev-core-debian12` | `dev-core-ubi9` | `dev-core-ubuntu2604` |
|---|---|---|---|
| Base | `python:3.13-slim-bookworm` (Debian 12) | `redhat/ubi9-minimal` 9.8 | `ubuntu:26.04` |
| Python | 3.13 (from the base); pip is removed after the pytest install | 3.12 (`python3.12` RPM, as `python3`) with pip (`python3.12-pip` RPM) | Ubuntu's `python3`; pip is purged after the pytest install |
| pytest | 9.2.0, hash-locked | 9.2.0, hash-locked (same lock) | 9.2.0, hash-locked (same lock) |
| Node.js, npm | Node 22 (official binary from the pinned `node:22-bookworm-slim`), npm 11.21.2 (tarball checked by SHA-256) | the same | the same |
| C, C++, make | `build-essential` (GCC 12) | `gcc`, `gcc-c++`, `make` (GCC 11) | `build-essential` (Ubuntu's GCC) |
| git | `git` | `git-core` | `git` |

`dev-systems-debian12` is `dev-core-debian12` plus the tools for compiled languages (clang 14 and cmake from the dated
Debian snapshot; Go 1.27.4 from `golang:1.27.4-bookworm` and Rust 1.88 from `rust:1.88-bookworm`, both pinned by digest and
copied into `/usr/local`, so job steps find `go`, `gofmt`, `rustc` and `cargo` on their fixed PATH with a clean
environment). Jobs run with no network, so a Go module or a Rust crate from the internet cannot be fetched; the programs
use the standard libraries or vendored code. It is a release image (`sandbox-dev-systems-debian12`) with its own entry in
the signed toolchain manifest, and `setup.sh --sandbox dev-systems-debian12` starts it (alone: only `dev-core-*` images
can be added to a list). Smoke: `SANDBOX_TOOLKIT=dev-systems-debian12 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_SYSTEMS=1`.
Also verified on the PC (2026-11-11): sandbox smoke 55/55 and the release trivy gate clean.

`dev-data-debian12` is `dev-core-debian12` plus the Python data stack: numpy 2.5.4, pandas 3.1.1 and pyarrow 26.0.1
(Parquet and Arrow files), with python-dateutil and tzdata, from a second hash lock
(`deploy/requirements/sandbox-dev-data.txt`, cp313 manylinux x86_64/aarch64 and pure-Python wheels only, installed with
`--require-hashes --only-binary=:all:` in the same pip run as the dev-core lock; pip is removed afterwards as in dev-core).
The probe lists the three modules as python tools (`deploy/probe-platform.sh` checks a fixed list with `python3 -E -P` and
`importlib.util.find_spec`, so nothing is imported), so a run asks for them with
`{"languages": ["python"], "tools": ["pandas", "pyarrow"]}` and is refused (503) where no runner has them. It is a
release image (`sandbox-dev-data-debian12`) with its own entry in the signed toolchain manifest; `setup.sh --sandbox
dev-data-debian12` starts it (alone, like `dev-systems`). Smoke:
`SANDBOX_TOOLKIT=dev-data-debian12 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_DATA=1`.
`dev-web-debian12` is `dev-core-debian12` plus a headless browser for web projects: Debian's `chromium` (and
`fonts-liberation`) from the dated snapshot, and the `playwright-core` 1.64.1 Node.js library (the library only; it never
downloads browsers). The tarball is checked against a SHA-256 in the Dockerfile and unpacked to `/usr/local/lib/node`, one of
Node's global folders, so `require("playwright-core")` works with the runner's clean environment. The probe lists `chromium`
as a javascript tool, so a run asks for it with `{"languages": ["javascript"], "tools": ["chromium"]}`. A job launches
`chromium.launch({ executablePath: "/usr/bin/chromium", args: ["--no-sandbox", "--disable-dev-shm-usage"] })` and tests
pages from its files or from a server it starts on loopback (jobs have no network).

**SECURITY-WARNING:** `--no-sandbox` turns off chromium's own sandbox, which needs user namespaces or a setuid
helper that the runner's container does not provide (and must not: `cap_drop: ALL`, `no-new-privileges`). The job is
still inside the runner's isolation (no network, read-only root, UID 10002, memory and pid limits), so a page that
compromises chromium gains only what the job already has. Only open the project's own pages, not untrusted sites (there
is no network for them anyway).

It is a release image (`sandbox-dev-web-debian12`) with its own entry in the signed toolchain manifest; `setup.sh
--sandbox dev-web-debian12` starts it (alone). Smoke:
`SANDBOX_TOOLKIT=dev-web-debian12 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_WEB=1`.
`desktop-commander-debian12` (opt-in, 2026-11-14) is `dev-core-debian12` plus the upstream Desktop Commander MCP server
0.3.1 from a hash-locked npm tree (install scripts off) and its fixed client `/usr/local/bin/desktop-commander`; the
build fails unless the server's tool list has the reviewed digest. The probe lists `desktop-commander` as a javascript
tool, which the gateway's `dc_*` tools need. Not a release image yet; `setup.sh --sandbox desktop-commander-debian12`
builds and starts it (alone). See [desktop-commander-upstream.md](desktop-commander-upstream.md).
`dev-all-debian12` (opt-in, 2026-11-17, Pheonix: "one combined image behind one checkbox") is every Debian 12 toolkit
in one image: dev-core, dev-data, dev-systems, dev-web and Desktop Commander. Its Dockerfile repeats their steps with
the same digests, hashes and snapshot (every SHA-256 in it appears in the five source files), so it adds no new input;
keep it in step when one of them changes a pin. About 4 to 5 GB. The probe lists every toolchain it finds, so a run may
ask for any of them. Not a release image yet; `setup.sh --linux dev-all-debian12` (the app's "Everything" choice)
builds and starts it. Being the union, it also carries Desktop Commander's accepted risk and chromium's `--no-sandbox`
warning above.
`universal-lite-debian12` (opt-in, 2026-11-30, ADR-035 U2b, decision S4: the default universal image) is
`dev-all-debian12` with every step copied unchanged, plus the language servers pyright 1.1.414 (Python),
typescript-language-server 5.3.0 with typescript 5.9.3 (TypeScript and JavaScript) and gopls v0.24.0 (Go), the scanners
gitleaks v8.30.1 (secrets) and osv-scanner v2.7.1 (dependency advisories; with no network it needs `--offline` and a
database the job brings), and system-wide git settings for copies that came from somewhere else (hooks off through
`core.hooksPath=/dev/null`, no fsmonitor, no remote protocol, `safe.directory` for `/work/*` only). The npm packages
come from `deploy/universal-tools/package-lock.json` ([files/universal-tools-pin.md](../files/universal-tools-pin.md));
the Go programs are built from source with `go install module@version`, which checks every module against
sum.golang.org. The image sets `P2P_SANDBOX_COPY_KIND=universal`. It is not a choice of `--linux`: `setup.sh --universal`
runs it as its own runner next to the Linux environment (`compose.universal.yml`,
[configuration/volunteer-compose.md](../configuration/volunteer-compose.md)). About 6 GB. The probe adds `pyright`,
`pyright-langserver`, `tsc`, `typescript-language-server`, `gopls`, `gitleaks` and `osv-scanner` to the python,
javascript and go toolchains where they exist.
`dev-systems-ubuntu2604` is the same toolkit on Ubuntu 26.04: `dev-core-ubuntu2604` plus Ubuntu's clang and cmake from the
dated snapshot and the same digest-pinned Go and Rust stages (built against an older glibc, which Ubuntu's newer glibc
runs). Release image `sandbox-dev-systems-ubuntu2604`; `setup.sh --sandbox dev-systems-ubuntu2604` starts it (alone). Smoke:
`SANDBOX_TOOLKIT=dev-systems-ubuntu2604 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_SYSTEMS=1`.
`dev-systems-ubi9` is the toolkit on Red Hat UBI 9: `dev-core-ubi9` plus the UBI RPMs `clang-21.1.8-2.el9` and
`cmake-3.31.8-3.el9` (exact name-version-release, GPG-checked by microdnf; clang brings `gcc-toolset-15` as a dependency)
and the same Go and Rust stages. Release image `sandbox-dev-systems-ubi9`; `setup.sh --sandbox dev-systems-ubi9` starts it
(alone). Smoke: `SANDBOX_TOOLKIT=dev-systems-ubi9 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_SYSTEMS=1`.
`dev-data-ubuntu2604` and `dev-data-ubi9` are the data toolkit on the other two OSes: the matching `dev-core` image plus
the same hash lock, which lists the wheels for Python 3.12 (UBI 9), 3.13 (Debian 12) and 3.14 (Ubuntu 26.04), so all three
images carry the same numpy, pandas and pyarrow versions. Release images `sandbox-dev-data-ubuntu2604` and
`sandbox-dev-data-ubi9`; `setup.sh --sandbox dev-data-ubuntu2604` (or `dev-data-ubi9`) starts one (alone). Smoke:
`SANDBOX_TOOLKIT=dev-data-ubi9 SMOKE_SANDBOX_DEV_CORE=1 SMOKE_SANDBOX_DEV_DATA=1`.

`dev-web` exists only for Debian 12. Ubuntu's `chromium` package is a snap wrapper, which cannot run in a container, and
UBI 9 has no chromium package; variants would need a browser from another source (hash-pinned), which is not planned.

The node does not change. A Go node points `sandbox_socket` at whichever runner runs next to it; the node's own
language (how the node is written) and the toolkit (what jobs can use) are separate choices.

## 2. How it works

```mermaid
flowchart LR
  c(("client")) -->|"POST /v1/runs + requirements"| gw["gateway"]
  gw -->|"signed run_job (only to a runner whose record matches)"| n["Go node"]
  n -->|unix socket| r["p2psandbox in dev-core image"]
  r -->|"capability record at start (probe-platform.sh)"| n
  n -->|"sandbox record in capabilities"| gw
```

1. At start-up the runner runs `deploy/probe-platform.sh` (`P2P_SANDBOX_PLATFORM=auto`). It finds the toolchains in
   the image and writes a capability record v1 ([peer-capabilities.md](peer-capabilities.md)) with the image tag
   (`P2P_SANDBOX_IMAGE_TAG`, set in each Dockerfile).
2. The node sends that record to the gateway inside its `sandbox` record.
3. The gateway sends the runner a probe job (`python3 --version`, `node --version`, `gcc --version`, `command -v make`
   and so on) and keeps the part of the record the output confirms ([probe-jobs.md](probe-jobs.md)).
4. A run may carry `requirements`, for example
   `{"languages": ["python>=3.12", "javascript>=22"], "tools": ["pytest", "make"]}`. The gateway sends the run only to
   a runner whose confirmed record meets them; otherwise it answers 503 and names the requirements.
5. The job runs in the workspace (`/work`, a tmpfs mounted `exec,nosuid,nodev`) with the image's tools on its fixed
   `PATH`.

Files:

| File | Purpose |
|---|---|
| `deploy/Dockerfile.sandbox.dev-core-debian12` | Debian 12 image |
| `deploy/Dockerfile.sandbox.dev-core-ubi9` | UBI 9 image |
| `deploy/Dockerfile.sandbox.dev-core-ubuntu2604` | Ubuntu 26.04 image (APT snapshot, same pinning as the Debian one) |
| `deploy/requirements/sandbox-dev-core.in`, `.txt` | pytest and its four dependencies, exact versions and SHA-256 hashes ([files/deploy-requirements.md](../files/deploy-requirements.md)) |
| `deploy/compose.yml` (`SANDBOX_TOOLKIT`) | Picks the image for the `sandbox` service ([configuration/deploy-compose.md](../configuration/deploy-compose.md)) |
| `scripts/release.py` (`IMAGES`) | `sandbox`, `sandbox-dev-core-debian12`, `sandbox-dev-core-ubi9`, `sandbox-dev-core-ubuntu2604` are release images ([commands/release.md](../commands/release.md)) |
| `deploy/smoke.py` (`SMOKE_SANDBOX_DEV_CORE=1`) | Builds C and C++ through make, runs Node.js, pytest and git in one job, and checks routing by requirements |

## 3. How it is secure

The images add tools, not permissions. Every control of the base runner stays: no network, read-only root,
`cap_drop: ALL`, `no-new-privileges`, Docker's default seccomp profile, UID 10002 (not the node's), PID-1 clean-up,
rlimits and cgroup limits ([sandbox-runner.md](sandbox-runner.md) section 3).

| Threat | Control | Reference |
|---|---|---|
| A tampered or substituted package in the image | Every base image is pinned by digest. Debian packages come from a dated snapshot of Debian's archive (`APT_SNAPSHOT`) and are checked by apt against its signed indexes; RPMs are pinned to exact name-version-release and checked by microdnf against Red Hat's GPG keys. `scripts/check-dockerfile-pins.py` fails CI on any unpinned install. pytest and its dependencies install with `--require-hashes --only-binary=:all:` (no source builds, no unlisted packages) | CWE-494, CWE-1357, SLSA, NIST SP 800-218 PW.4.1 |
| A known-vulnerable package ships | `scripts/release.py scan` fails the release on a fixable HIGH or CRITICAL finding (trivy); CI runs `pip-audit` on the lock; Dependabot proposes updates for `deploy/requirements` | NIST SI-2, RA-5 |
| A user cannot tell what is in an image | `scripts/release.py package` writes an SPDX and a CycloneDX SBOM per image; `publish` signs each pushed digest with cosign and attaches the SBOM as a signed attestation | NIST SP 800-161, CISA SBOM, SLSA provenance |
| More tools mean more ways to attack the host | The tools run inside the same container limits. A compiler or interpreter does not give a capability or a network: the controls are in the kernel and Docker settings, not in the absence of tools | CIS Docker 5.x, NIST SC-39 |
| A job writes a setuid program and runs it | The workspace is `nosuid`, and `no-new-privileges` is set | CWE-250, CIS Docker 5.25 |
| A runner's record claims toolchains its jobs cannot use | The gateway's probe job checks the record, and runs with requirements match only what it confirmed ([probe-jobs.md](probe-jobs.md)) | CWE-345, NIST AC-3 |
| A dishonest peer claims the toolkit but runs something else | A dishonest peer can fake the probe too, so the confirmed view is labelled `probed`, not verified; evidence shows what ran. Signed images will raise this | CWE-345 |

These are engineering controls, not a compliance claim; formal compliance needs an assessment.

## 4. How to use it

Integration stack with the Debian image:

```sh
python deploy/generate_env.py
export NODE_LANG=go GATEWAY_EXEC=all P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock
export SANDBOX_TOOLKIT=dev-core-debian12 SMOKE_SANDBOX=1 SMOKE_SANDBOX_DEV_CORE=1
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox up --build --wait
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test run --rm smoke
docker compose -f deploy/compose.yml --env-file deploy/.env --profile sandbox --profile test down -v
```

Use `SANDBOX_TOOLKIT=dev-core-ubi9` for the UBI image, `dev-core-ubuntu2604` for Ubuntu, or leave it empty for the base runner.

A run that needs the toolkit (the user key comes from `POST /v1/admin/keys`):

```sh
curl -sS -H "Authorization: Bearer $USER_KEY" -H 'Content-Type: application/json' \
  http://127.0.0.1:8080/v1/runs -d '{
    "files": [{"name": "test_x.py", "gzip_b64": "<gzip, base64>", "sha256": "<of the uncompressed bytes>"}],
    "steps": [{"argv": ["python3", "-m", "pytest", "-q", "-p", "no:cacheprovider", "test_x.py"]}],
    "requirements": {"languages": ["python>=3.12"], "tools": ["pytest"]},
    "wall_s": 120}'
```

Build a release image on its own:

```sh
python3 -I scripts/release.py build --version v0.0.0-rc.1 --images sandbox-dev-core-debian12,sandbox-dev-core-ubi9 --allow-dirty
```

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `python:3.13-slim-bookworm` | `@sha256:a5a7017efc5969e00ae2b91c8eb0631049a569652aa4ffc4501769049ae45c72` | Debian 12 base with Python 3.13 | trivy not run here (no scanner in the cloud container); `release.py scan` is the gate |
| `redhat/ubi9-minimal` (9.8) | `@sha256:4b79c93106c14ad1c234907f83441ff0e4f8d24e78426a36e159098e9f7e6fa5` | UBI 9 base | as above |
| `node:22-bookworm-slim` | `@sha256:9f0dde62d10e7ff7a310ecaebd66225f6b46c17e6cb778449a77b05d3541bea2` | Node.js 22 binary (same pin as the TypeScript node image); its bundled npm is replaced by npm 11.21.2, see the SECURITY-LOG entry of 2026-11-10 | as above |
| `golang:1.27.4-alpine` | `@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf` | Builds the runner | Go 1.27.4 (checked by running the image on 2026-11-11); `govulncheck` of the node module on Go 1.27.4: no vulnerabilities found |
| Debian `git`, `build-essential` | the bookworm versions at build time | git, GCC 12, make | trivy at release |
| UBI `git-core`, `gcc`, `gcc-c++`, `make`, `python3.12`, `python3.12-pip` | the UBI 9 versions at build time | git, GCC 11, make, Python 3.12 | trivy at release |
| pytest, iniconfig, packaging, pluggy, pygments | 9.2.0, 2.3.1, 26.3, 1.7.0, 2.21.0 | Tests in jobs | `pip-audit --require-hashes` on 2026-11-08: no known vulnerabilities |
| pyright, typescript, typescript-language-server (universal-lite) | 1.1.414, 5.9.3, 5.3.0 (`deploy/universal-tools/package-lock.json`) | Language servers | OSV.dev query 2026-11-30: no advisories; `npm audit` of the lock: 0 vulnerabilities |
| gopls, gitleaks, osv-scanner (universal-lite) | v0.24.0, v8.30.1, v2.7.1, built with Go 1.27.4 | Go language server, secret scan, dependency scan | OSV.dev 2026-11-30: no advisories for the modules; `govulncheck -mode=binary` of the three builds: gopls none, gitleaks 3 and osv-scanner 1 in imported packages that the code does not call (none reachable) |

## 6. Limitations and known risks

- **Where each image was built.** Red Hat's registry and RPM repositories and `deb.debian.org` are blocked in the
  cloud container where this was written, so the cloud stack tests used a stand-in for the apt step
  (`python:3.13-bookworm`) and built UBI without its RPM steps. Both Dockerfiles were built unmodified on the
  maintainer's PC on 2026-11-09 (commit `d46c64e`): the sandbox smoke passed 48/48 with each image, probe included.
  The UBI base is the Docker Hub copy's digest; check that `registry.access.redhat.com/ubi9/ubi-minimal` serves the
  same digest before switching to it.
- **OS package pins work differently on Debian and UBI.** Debian takes every package, dependencies included, from the
  archive snapshot of `APT_SNAPSHOT` (20261109T000000Z), so a rebuild installs the same versions. UBI has no dated
  archive: the six named RPMs are pinned to exact versions (looked up on 2026-11-09 with the pinned UBI 9.8 base), but
  their dependencies come from the repositories at build time, and Red Hat drops old builds after a while, so a
  rebuild of an old commit can fail (it fails closed). The SBOM records what each release contains.
- **Node.js on UBI is the upstream binary, not Red Hat's RPM.** It is the same digest-pinned binary as on Debian. The
  UBI `nodejs` module streams would give Red Hat's build and errata.
- **The probe catches stale records, not lies.** A dishonest peer can fake its probe answer ([probe-jobs.md](probe-jobs.md)
  section 6); signed toolchain manifests are built ([toolchain-manifests.md](toolchain-manifests.md)); a real-cosign check on the
  PC is open.
- **Images are larger** (the toolchains). They are opt-in; the base runner stays the default.
- **Only x86-64 has been built so far.** The bases also exist for arm64.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| Build fails: `failed to read dockerfile: open deploy/Dockerfile.sandbox.<x>` | `SANDBOX_TOOLKIT` names no image; use `dev-core-debian12`, `dev-core-ubi9`, `dev-core-ubuntu2604` or leave it empty |
| A run with `requirements` gets 503 "no peer meets the requirements" | The runner's record lacks them: run `docker compose ... run --rm sandbox --check` and read `platform.toolchains` |
| `Permission denied` running a program the job built | The `/work` tmpfs lost its `exec` option (Docker's default is `noexec`); keep `rw,exec,nosuid,nodev` |
| pip is missing (Debian) or fails to download (UBI) | Jobs have no network by design, and the Debian image removes pip after installing pytest; use what the image has, or add the package to the lock and rebuild |
| The UBI build fails at `microdnf install` | The UBI repositories are not reachable from the build host, or a pinned version is no longer served (Red Hat replaced it). Move the base digest and the versions together: install the packages unpinned in a throw-away container of the new base and read `rpm -q --qf '%{NAME}-%{VERSION}-%{RELEASE}\n' <names>` ([os-package-pinning.md](../files/os-package-pinning.md)) |
| The Debian build fails in `apt-install-pinned.sh` | `snapshot.debian.org` is not reachable from the build host (it is blocked in some cloud containers), or `APT_SNAPSHOT` is malformed; see [os-package-pinning.md](../files/os-package-pinning.md) troubleshooting |

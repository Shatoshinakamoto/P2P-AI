# Toolchain packs for the built-in native sandbox (ADR-057 NB5)

Status: built 2026-12-07 (Linux and Windows runner wiring, desktop button). Decision: ADR-057 N2, "toolchain packs by
default, host tools opt-in" ([native-sandbox.md](native-sandbox.md)).

## 1. Overview

The built-in native sandbox (`linux-native`, `windows-mxc`) runs job steps on the person's own computer with no
container image, so a step can only use programs from its read roots: on Linux the system folders, on Windows the
folders on the job `PATH`. A low-end computer often has no Node.js or Python at all, and the person's own installs
(under their home folder) are deliberately not readable by jobs.

A **toolchain pack** is a prebuilt, pinned toolchain that `p2psandbox` downloads once into a packs folder and puts on
every job's `PATH`, read-only. Jobs get the same `node`/`npm`/`npx` (and `python` on Windows) on every computer,
without exposing anything else the person installed.

| Pack | Version | OS / CPU | Source | Tools |
|---|---|---|---|---|
| `node` | 26.14.0 (LTS, 2026-11-30) | Linux amd64, Linux arm64, Windows amd64 | `nodejs.org/dist` official builds | `node`, `npm`, `npx` |
| `python` | 3.15.2 (embeddable) | Windows amd64 | `www.python.org/ftp` | `python` |

Linux computers almost always have a system Python under `/usr`, which is already a read root. A Linux Python pack
and Git for Windows (MinGit) are follow-ups (section 6).

## 2. How it works

```mermaid
flowchart LR
  M[manifest.json<br/>embedded in p2psandbox] --> I[p2psandbox --install-packs]
  I -- HTTPS, allow-listed hosts --> D[(nodejs.org / python.org)]
  I -- SHA-256 = pin? then unpack --> P[packs folder<br/>node-26.14.0-linux-amd64/ ...<br/>packs.lock.json]
  P -- Load: lock must match pins --> R[p2psandbox serving]
  R -- read root + PATH --> J[job step: node ...]
```

- **Manifest.** `P2P-AI-Nodes/Go/internal/packs/manifest.json` is compiled into `p2psandbox` (`go:embed`). Each entry
  pins name, version, OS, CPU, URL, SHA-256, archive format, how many leading folders to strip, and the folders that
  go on `PATH` ([../files/toolchain-packs-manifest.md](../files/toolchain-packs-manifest.md)).
- **Install** (`p2psandbox --install-packs [--packs node,python]`, or **Install toolchains** in the desktop app's
  Built-in sandbox panel). For each pack: download to a temporary file (at most 256 MiB), compare the SHA-256 with the
  pin, unpack into a fresh temporary folder, check the `bin` folders exist, rename the folder into place
  (`<name>-<version>-<os>-<arch>`), and record it in `packs.lock.json` (written atomically). A pack already recorded
  with the same digest is kept, so a second run downloads nothing.
- **Use.** With `P2P_SANDBOX_PACKS_DIR` set (the desktop app sets it once packs are installed), the runner loads the
  lock at start-up and uses only entries that match this build's pins exactly.
  - Linux (`linux-native`): the packs folder becomes one more read root of `p2p-nativebox` (read and execute, never
    write), and each pack's bin folder goes in front of the job `PATH`.
  - Windows (`codex-elevated`, `windows-mxc`): each pack's folder goes in front of the job `PATH`; both backends make
    every `PATH` folder a read-only root.
- **Routing.** With `P2P_SANDBOX_PLATFORM=auto`, the runner's capability record lists the packs as `toolchains`, for
  example `{"language": "javascript", "runtime": "node", "version": "26.14.0", "tools": ["node","npm","npx"]}`, so
  the gateway can send jobs that require Node.js to this runner ([peer-capabilities.md](peer-capabilities.md)).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A tampered or substituted download | Nothing is unpacked until the archive's SHA-256 equals the pin compiled into the program; the pins are reviewed in the pull request | NIST SI-7, SSDF PW.4, CWE-494 |
| Download redirected elsewhere or sent in clear | HTTPS only; hosts allow-listed (`nodejs.org`, `www.python.org`) for the URL and every redirect; TLS verification stays on | NIST SC-8, CWE-319, CWE-601, CWE-918 |
| Archive entries that escape the folder ("zip slip") | Absolute names, drive letters, backslashes, NUL and any `..` part are refused; every target is checked to be inside the folder | CWE-22 |
| Symlinks used to write or point outside | Only relative symlinks that resolve inside the pack, created after all files so no file is written through one; files created with `O_EXCL`; hard links, devices, FIFOs and zip symlinks refused | CWE-59, CWE-73 |
| Decompression bombs and huge archives | 256 MiB download cap, 1 GiB unpacked cap, 50,000 entries cap | CWE-400, CWE-409 |
| A half-written pack being used | Unpacked into a temporary folder and renamed into place only when complete; the lock is replaced atomically | CWE-367 |
| Someone edits `packs.lock.json` to put another folder on `PATH` | Load accepts only entries equal to the embedded pins (name, version, OS, CPU, digest, folder name); a lock that names an unpinned pack stops the runner (exit 2) | CWE-345, CWE-426 |
| Another local user swaps pack files | The packs folder and every pack and bin folder must be real folders (not links) that group and others cannot write (Unix); files are owner-only (0700/0600) | CWE-732 |
| A job modifies the toolchain for the next job | Packs are read roots only (Landlock on Linux; MXC/Codex read-only roots on Windows). The e2e check proves a step cannot write into the packs folder | NIST AC-6 |
| The installer runs with too many rights | `--install-packs` refuses root (Linux) and an elevated token (Windows), like the runner | CWE-250 |

The toolchain entries in the record are a routing hint, never a permission.

## 4. How to use it

Desktop app: **Setup → Built-in sandbox → Install toolchains** (the engine must be stopped), then **Start**. The
panel shows "Toolchains for jobs: Installed".

By hand on Linux:

```sh
export P2P_SANDBOX_PACKS_DIR="$HOME/.p2p-ai/deploy/volunteer/builtin/packs"
mkdir -p -m 700 "$P2P_SANDBOX_PACKS_DIR"
p2psandbox --install-packs              # all packs pinned for this computer
p2psandbox --install-packs --packs node # only Node.js
# then start the runner with the same P2P_SANDBOX_PACKS_DIR and P2P_SANDBOX_BACKEND=linux-native
```

On Windows (PowerShell): set `$env:P2P_SANDBOX_PACKS_DIR` to a folder under your profile, run
`p2psandbox.exe --install-packs`, then start the runner with the same setting (or put it in the `--env-file`).

After a release that pins new versions, run `--install-packs` again: the new folder is added and the lock entry
replaced. Old version folders can be deleted while the runner is stopped.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library (`archive/tar`, `archive/zip`, `compress/gzip`, `crypto/sha256`, `net/http`) | Go 1.27 toolchain | Download, verify, unpack | No third-party module added; `govulncheck` covers the toolchain |
| Node.js | 26.14.0 | Pack content | Checked 2026-12-07 (live lookup): latest LTS, released after the November 2026 Node.js security releases; digests from the release's `SHASUMS256.txt` |
| Python, embeddable (Windows) | 3.15.2 | Pack content | Checked 2026-12-07 (live lookup): latest 3.15 security release; digest computed from the python.org download (python.org also publishes Sigstore signatures for it) |

## 6. Limitations & known risks

- No Linux Python pack yet (the system Python under `/usr` is used) and no Git for Windows pack: their digests could
  not be fetched from the cloud build machine (release assets of projects outside this repository are blocked
  there). Add them from a machine that can verify the release's own checksums.
- The Windows embeddable Python has no `pip` and ignores `PYTHONPATH` (its `._pth` file fixes `sys.path`); jobs that
  need packages bring them in the project.
- `npm install` needs the network, which jobs do not have; web access for native runners is NB7.
- Pinning protects against substitution, not against a flaw in the pinned release. Update the pins when Node.js or
  Python publish security releases, and record it in SECURITY-LOG.
- macOS (NB6) has no packs yet. The Windows wiring has not run on a Windows PC yet (next full PC run).

## 7. Troubleshooting

| Message | Cause and fix |
|---|---|
| `set P2P_SANDBOX_PACKS_DIR to the folder packs go in` | Set the variable (the desktop app does it for you) |
| `sha256 mismatch: got ...` | The download is not the pinned file (a proxy rewriting it, a broken mirror). Nothing was unpacked; retry and check the proxy |
| `download: HTTP 403`, `redirect refused`, `proxyconnect ... connection refused` | A proxy or firewall blocks `nodejs.org` / `www.python.org`, redirects elsewhere, or the proxy setting is stale. Allow those two hosts over HTTPS |
| `... is writable by group or others` | `chmod 700` the packs folder (and do not share it) |
| `packs lock lists "...", which this build does not pin` | The lock came from another build. Run `--install-packs` again, or delete the lock and the pack folders |
| `P2P_SANDBOX_PATH and the toolchain packs together may hold at most 15 folders` | Shorten `P2P_SANDBOX_PATH` |
| `node: not found` in a job | Packs not installed, or the runner started before the install: Stop, Install toolchains, Start |

## 8. Test evidence

- Unit and wiring checks (packs package as a non-root user, Linux and Windows `go vet`, desktop core, shell, UI):
  `HistoryTest/runs/2026-12-07_070851Z_native-sandbox_c20119e` (pass).
- End to end on Linux, real Node.js pack downloaded and run inside `linux-native`, 14/14:
  `HistoryTest/runs/2026-12-07_072851Z_native-sandbox_ab1732a` (pass). The run before it,
  `2026-12-07_072827Z_native-sandbox_ab1732a`, failed on a stale proxy setting in the test wrapper (noted there).
- Windows (`windows-mxc` with the Node.js and Python packs): not run yet.

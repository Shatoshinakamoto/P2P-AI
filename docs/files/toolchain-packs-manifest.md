# Toolchain packs manifest (`P2P-AI-Nodes/Go/internal/packs/manifest.json`)

## What it is

The list of toolchain packs the built-in native sandbox may install and use (ADR-057 NB5,
[../features/toolchain-packs.md](../features/toolchain-packs.md)). It is compiled into `p2psandbox` with `go:embed`;
nothing reads it at run time from disk, so changing a pin means a new build. `packs.Manifest()` validates it and
`go test ./internal/packs` fails on a broken entry.

## Format

JSON: `{"version": 1, "packs": [ ... ]}`. JSON has no comments, so every field is described here.

| Key | Type | Allowed values | Meaning |
|---|---|---|---|
| `name` | string | `[a-z][a-z0-9-]{0,31}` | Pack name used by `--packs` |
| `version` | string | `N[.N[.N[.N]]]` | Upstream version; the URL must contain it |
| `os` | string | `linux`, `windows`, `darwin` | Go `GOOS` the pack is for |
| `arch` | string | `amd64`, `arm64` | Go `GOARCH` the pack is for |
| `language`, `runtime` | string | `[a-z][a-z0-9-]{0,31}` (`runtime` may be empty) | Reported as a `toolchains` entry in the runner's capability record |
| `tools` | list | 1-16 names `[a-z0-9][a-z0-9+._-]{0,31}` | Programs the pack provides (record only) |
| `url` | string | `https://` on `nodejs.org` or `www.python.org`, no user info, no query | Download location |
| `sha256` | string | 64 lowercase hex | Digest of the archive, from the upstream checksum list or computed from the verified upstream file |
| `format` | string | `tar.gz`, `zip` | Archive type |
| `strip` | number | 0-4 | Leading folders removed from every entry (the upstream top folder) |
| `bin` | list | 1-4 of `.` or one plain folder name | Folders, relative to the pack root, put on the job `PATH` |

## Entries

| Entry | Why | Requested by | Added |
|---|---|---|---|
| `node` 26.14.0 linux/amd64 (`node-v26.14.0-linux-x64.tar.gz`, `a7fa9204...341c`) | Node.js for jobs on Linux computers without it | ADR-057 N2 (maintainer, 2026-12-06) | 2026-12-07 |
| `node` 26.14.0 linux/arm64 (`node-v26.14.0-linux-arm64.tar.gz`, `20612167...87c7`) | Same, ARM computers | ADR-057 N2 | 2026-12-07 |
| `node` 26.14.0 windows/amd64 (`node-v26.14.0-win-x64.zip`, `3a86e25c...920c`) | Node.js for `windows-mxc` / `codex-elevated` jobs | ADR-057 N2 | 2026-12-07 |
| `python` 3.15.2 windows/amd64 (`python-3.15.2-embed-amd64.zip`, `d012f3aa...1f62`) | Python for Windows jobs (Windows has no system Python) | ADR-057 N2 | 2026-12-07 |

Full digests are in the file.

## Changing it

1. Take the version from the upstream release page and the digest from the upstream checksum list (Node.js
   `SHASUMS256.txt`; for python.org verify the Sigstore signature, then compute SHA-256). Never copy a digest from a
   third-party mirror.
2. Check the release against NVD/OSV and the project's security advisories; prefer the latest security release.
3. Run `go test ./internal/packs` and `scripts/native_sandbox_e2e.py --packs-dir ...` (Linux, and Windows on the PC),
   archive both in `HistoryTest/`, and record the change in `docs/SECURITY-LOG.md`.
4. A maintainer reviews the pull request. Adding a download host also means changing `allowedHosts` in `packs.go`.

## Risks of misconfiguring it

- A wrong digest makes every install fail closed (`sha256 mismatch`), never installs the wrong file.
- An outdated pin keeps shipping a toolchain with known flaws to every job; update pins with upstream security
  releases.
- A broad `bin` (for example a folder full of unrelated programs) puts more programs on every job's `PATH`.

# `scripts/check-dockerfile-pins.py`

## Purpose

Fails when a Dockerfile in the repository installs something that is not pinned, so every image
can be rebuilt from its Dockerfile with the same bases and the same package versions (SLSA,
NIST SP 800-218 PS.3, NIST SP 800-53 CM-2). It also moves the OS package snapshot date forward
in every Dockerfile at once (`--bump-snapshot`), which is how OS security fixes get into the
images. The pinning itself is described in [files/os-package-pinning.md](../files/os-package-pinning.md).

## Synopsis

```
python3 -I scripts/check-dockerfile-pins.py [FILE ...]
python3 -I scripts/check-dockerfile-pins.py --bump-snapshot YYYYmmddTHHMMSSZ [FILE ...]
```

Without files it checks every `Dockerfile`, `Dockerfile.*` and `*.Dockerfile` in the repository
(skipping `node_modules`, `.git`, `target`, `build`, `dist`, `.venv` and, since 2026-11-21, `HistoryTest`, whose archived test inputs are a development record and never built). Run it from anywhere; it
finds the repository from its own path. On Windows use `python`.

## Privileges

An ordinary user. It reads Dockerfiles as text and never runs Docker or anything in them.
`--bump-snapshot` writes only the `ARG APT_SNAPSHOT=` lines of Dockerfiles inside the repository.

## Options

| Option | Argument | Default | Allowed values | Description |
|---|---|---|---|---|
| `FILE` | path, repeatable | every Dockerfile in the repository | files inside the repository | Check (or bump) only these files. A path outside the repository is a usage error (exit 2), so the script never reads or writes elsewhere (CWE-22). |
| `--bump-snapshot` | date | none | `20YYmmddTHHMMSSZ` (UTC), for example `20261201T000000Z` | Rewrite the default of every `ARG APT_SNAPSHOT=` line to this date, keeping each file's line endings, then run the check. Anything else, including `live`, is refused (exit 2): the value becomes part of a URL in the build (CWE-88). Stage-level `ARG APT_SNAPSHOT` lines without a value are left alone. |
| `-h`, `--help` | none | | | Usage. |

## Rules

| Rule | Fails on | Fix | Reference |
|---|---|---|---|
| D1 | an image without `@sha256:<digest>` in `FROM`, `COPY --from=` or `RUN --mount=...,from=` (build stages, stage numbers and `scratch` are fine; a stage cannot hide an image by taking its name) | `image:tag@sha256:<index digest>` | CIS Docker 4.2; CWE-1357 |
| D2 | `apt-get` or `apt` with `install`, `update`, `upgrade` or `dist-upgrade` in a `RUN`, including after `RUN --mount=...` flags or `VAR=value` prefixes | `deploy/apt-install-pinned.sh` (see the pinning page) | CWE-494; CIS Docker 4.7 |
| D3 | `apk add` of a package without `=version` | Prefer installing nothing (the Alpine bases already have the CA bundle); otherwise `pkg=1.2.3-r0` | CWE-494 |
| D4 | `pip install` (or `python -m pip install`) without `--require-hashes` | A hash-pinned lock ([files/deploy-requirements.md](../files/deploy-requirements.md)) | CWE-494 |
| D5 | `npm install`, `npm i`, `npm add` | `npm ci` (installs `package-lock.json` with its integrity hashes) | CWE-494 |
| D6 | `curl` or `wget` piped into `sh`, `bash`, `zsh` or `dash` | Download, verify a pinned hash, then run | CWE-494 |
| D7 | a Dockerfile that runs `apt-install-pinned.sh` without a top-level `ARG APT_SNAPSHOT=<date>`, or any `ARG APT_SNAPSHOT=` default that is not a fixed date (for example `live`) | `ARG APT_SNAPSHOT=20261107T000000Z` before the first `FROM`, `ARG APT_SNAPSHOT` in each stage | NIST CM-2 |
| D8 | `dnf`, `dnf5`, `microdnf` or `yum` `install`/`reinstall` of a package without its full name-version-release (`curl-7.76.1-29.el9`; a name ending in a number such as `gcc-toolset-13` is not a version), or any `update`, `upgrade`, `upgrade-minimal` or `distro-sync`; options before the verb do not hide it | Pin each package's name-version-release; take fixes by moving the base image digest (see the pinning page) | CWE-494; NIST CM-2; CIS Docker 4.7 |
| D9 | a digest-pinned image without a registry host in its name (`golang:1.27@sha256:...`); the first path part must contain `.` or `:`, or be `localhost` (added 2026-11-21) | `docker.io/library/golang:1.27@sha256:...`, `docker.io/ollama/ollama:...` | CWE-1357; Podman refuses short names without an alias ([features/container-engines.md](../features/container-engines.md)) |

Comment lines, including comments inside a continued `RUN`, are ignored. The parser is a
line-based check, not a shell: it splits a `RUN` on `&&`, `||`, `;` and `|`. A command hidden in a
script file that the `RUN` calls is not seen, which is why the only allowed apt path is the one
reviewed script.

Exceptions: `EXCEPTIONS` in the script maps a Dockerfile to a reason; its findings are printed as
`SKIP` and do not fail. It is empty: every Dockerfile in the repository passes. An entry needs a
reason, a date and a line in [files/os-package-pinning.md](../files/os-package-pinning.md), and
the same review as a change to the Dockerfile itself.

## Output and exit codes

One line per finding, `path:line: Dn message`, then `PASS path` for each clean file and a summary
with the snapshot dates in use:

```
deploy/Dockerfile.node.rust:9: D2 apt-get outside deploy/apt-install-pinned.sh (unpinned package versions)
PASS deploy/Dockerfile.gateway.go
check-dockerfile-pins: 15 Dockerfile(s), 1 violation(s); APT snapshot(s): 20261107T000000Z
```

| Code | Meaning |
|---|---|
| 0 | No findings |
| 1 | At least one finding |
| 2 | Usage error (file outside the repository, bad `--bump-snapshot` date) |

It reads no environment variables.

## How it is secure

* Read-only by default; it never executes anything from a Dockerfile (no shell, no Docker).
* `--bump-snapshot` accepts only the fixed date format and writes only inside the repository.
* The unit tests (`scripts/test_check_dockerfile_pins.py`) include the evasions a reviewer could
  miss: an `apt-get` behind a `RUN --mount` flag, an image in `COPY --from` or `--mount from=`, and
  `FROM ubuntu AS ubuntu`, and a `dnf -y --setopt ... install` with options before the verb.

## Examples

Check everything (CI runs exactly this, in the `security-scans` job):

```bash
python3 -I scripts/check-dockerfile-pins.py
python3 -I scripts/test_check_dockerfile_pins.py
```

Check one file while editing it:

```bash
python3 -I scripts/check-dockerfile-pins.py deploy/Dockerfile.node.cpp
```

Release step: move every image to yesterday's snapshot, then rebuild and scan
([features/release-process.md](../features/release-process.md)):

```bash
python3 -I scripts/check-dockerfile-pins.py --bump-snapshot 20261201T000000Z
git diff --stat            # one ARG line per Dockerfile
```

Windows (PowerShell):

```powershell
python -I scripts\check-dockerfile-pins.py --bump-snapshot 20261201T000000Z
```

## Troubleshooting

* `D2 apt-get outside deploy/apt-install-pinned.sh`: replace the `RUN apt-get ...` with the
  bind-mounted script call shown in [files/os-package-pinning.md](../files/os-package-pinning.md).
* `D7 ... needs ARG APT_SNAPSHOT=<YYYYmmddTHHMMSSZ>`: add the `ARG` before the first `FROM` and
  `ARG APT_SNAPSHOT` (no value) inside each stage that uses it.
* `D8 microdnf install without name-version-release: curl`: replace `curl` with the exact build
  the base offers, from `microdnf repoquery curl` in that base image (for example
  `curl-7.76.1-29.el9`).
* `D8 microdnf upgrade`: remove it; move the `FROM` digest to a newer base instead.
* `D9 ... has no registry host`: write the registry in front, `docker.io/library/` for official images
  (`docker.io/library/alpine:3.24@sha256:...`) and `docker.io/<owner>/` for the others. The digest stays the same.
* `D1 COPY --from alpine:3.24 has no @sha256: digest`: copy the digest from another Dockerfile that
  already pins the same image, or from `docker buildx imagetools inspect <image:tag>` (the index
  digest, so it works on every architecture).
* `error: files must be inside the repository`: pass paths inside the checkout.

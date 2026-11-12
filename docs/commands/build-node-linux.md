# `packaging/linux/build.sh`: build the Linux node package

## Purpose
This script builds `P2P-AI-Node-linux-<arch>-<version>.tar.gz`, the per-user Linux package of the Python node and
Node Manager ([../features/node-linux-package.md](../features/node-linux-package.md)). In order, it builds the
environment, runs the tests, freezes the programs, runs the frozen smoke test, writes the notices and SBOM, and makes
a reproducible archive. It is the Linux counterpart of
[build-node-windows.md](build-node-windows.md) and uses the same recipe files in `packaging/windows/`.

## Synopsis
```
P2P-AI-Nodes/Python/packaging/linux/build.sh [--version vX.Y.Z[-pre]] [--python PATH] [--skip-tests]
```

## Required privileges
It runs as a normal user, and it refuses to run as root (exit 1), because nothing here needs privileges and a root
build would leave root-owned files in the checkout (NIST AC-6). It needs network access to PyPI (or a mirror set in
pip's configuration) for the hash-pinned build packages.

## Options
| Option | Argument | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--version` | string | `v` + `p2pmanager.VERSION` | `v1.2.3` or `v1.2.3-<1-32 of [0-9A-Za-z.]>` | Release version, used in file names and `dist/<version>/`. Checked against the pattern before use (CWE-22). |
| `--python` | path | `python3` | a Python 3.11+ interpreter with `venv` | Interpreter for the build venv. |
| `--skip-tests` | none | off | | Skips the test suite and the frozen smoke test (`p2pnode --version` still runs). **Not for release builds**: the script warns. |
| `-h`, `--help` | none | | | Prints the header and exits 0. |

## Environment
| Variable | Default | What it does |
|---|---|---|
| `SOURCE_DATE_EPOCH` | the commit time (`git log -1 --format=%ct`) | Date of every archive entry and PyInstaller's timestamps. The build stops if neither this nor git gives a number, because falling back to the current time would make every build different. |
| pip settings (`PIP_INDEX_URL`, `PIP_CERT`, proxy variables) | pip's own | Passed through to pip unchanged. Hash checking still applies with a mirror. |

The script sets `P2P_NODE_GPU_PROBE=0` for the tests and `PYTHONHASHSEED=0` and `P2P_BUILD_VERSION` for PyInstaller.

## Output
* `dist/<version>/linux/P2P-AI-Node-linux-<arch>-<version>.tar.gz`, where `<arch>` is `amd64` or `arm64` (from `uname -m`)
* `dist/<version>/sbom/node-linux-<arch>.cdx.json`
* `build/node-linux/` holds the venv, the PyInstaller work folders, the package folder and `SHA256SUMS.txt` (a
  stand-alone build's sums, outside `dist/` so that the release sums do not list them twice).

Every step prints a `==> <step>` line. Exit codes: 0 means success, 1 means a refused option or environment, and
anything else is the failing tool's exit code (`set -euo pipefail`).

## Third-party commands used
| Command | Flags used here | Security notes |
|---|---|---|
| `pip install` ([docs](https://pip.pypa.io/en/stable/cli/pip_install/)) | `--require-hashes --only-binary :all: --disable-pip-version-check --no-input -r` | `--require-hashes` refuses any file whose hash is not listed; `--only-binary :all:` stops source builds that would run `setup.py` (CWE-494). Never add `--trusted-host` or `--no-verify`-style options. |
| `python -m PyInstaller` ([docs](https://pyinstaller.org/en/stable/usage.html)) | `--noconfirm --clean --distpath --workpath <spec>` | One-folder build and no UPX (set in the spec). |
| `python -m pytest` | `-q -p no:cacheprovider tests` | No cache folder is written into the source tree. |
| `tar` (GNU) ([docs](https://www.gnu.org/software/tar/manual/)) | `--sort=name --owner=0 --group=0 --numeric-owner --mtime=@<epoch> --format=gnu -C -cf -` | Owner and dates are fixed, so the archive holds no build user name and no build time. |
| `gzip` | `-n -9` | `-n` leaves the file name and time out of the header (reproducibility). |
| `sha256sum` | default | Writes `MANIFEST.sha256` and `SHA256SUMS.txt`. |

## Examples
```sh
# Basic: build with tests, version from the source
P2P-AI-Nodes/Python/packaging/linux/build.sh

# Release build for a tag
P2P-AI-Nodes/Python/packaging/linux/build.sh --version v1.0.0

# Check reproducibility: two builds of the same commit must give the same archive bytes
P2P-AI-Nodes/Python/packaging/linux/build.sh --version v1.0.0 --skip-tests
sha256sum dist/v1.0.0/linux/*.tar.gz   # compare with the first build or the published SHA256SUMS
```

For an arm64 package, run the script on an arm64 Linux machine. Cross-building is not supported.

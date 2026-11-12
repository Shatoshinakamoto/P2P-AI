# `packaging/macos/build.sh`: build the macOS node app

> Written 2026-11-12 and not yet run on a Mac ([../features/node-macos-package.md](../features/node-macos-package.md), section 6).

## Purpose
This script builds `P2P-AI-Node-macos-arm64-<version>.zip` with `P2P-AI-Node.app`, the macOS package of the Python node
and Node Manager. In order, it builds the environment, runs the tests, freezes the app, runs the frozen smoke test,
signs and notarises (both optional), writes the notices and SBOM, and makes the package. It is the macOS counterpart of
[build-node-linux.md](build-node-linux.md) and [build-node-windows.md](build-node-windows.md).

## Synopsis
```
P2P-AI-Nodes/Python/packaging/macos/build.sh [--version vX.Y.Z[-pre]] [--python PATH] [--skip-tests]
```

## Required privileges
It runs as a normal user on macOS 11+ on Apple Silicon and refuses root. Signing uses the user's login keychain.
Notarisation needs network access to Apple's notary service, and the build needs network access to PyPI.

## Options
| Option | Argument | Default | Allowed values | What it does |
|---|---|---|---|---|
| `--version` | string | `v` + `p2pmanager.VERSION` | `v1.2.3` or `v1.2.3-<1-32 of [0-9A-Za-z.]>` | Release version in file names and `dist/<version>/` (allow-listed, CWE-22). |
| `--python` | path | `python3` | an arm64 Python 3.11+ with `venv` | Interpreter for the build venv. |
| `--skip-tests` | none | off | | Skips the tests and the frozen smoke test. **Not for release builds.** |
| `-h`, `--help` | none | | | Prints the header and exits 0. |

## Environment
| Variable | Default | Allowed values | What it does |
|---|---|---|---|
| `P2P_MACOS_SIGN_IDENTITY` | empty (ad-hoc signature) | a keychain identity name, `[A-Za-z0-9 .,:()_-]` only, e.g. `Developer ID Application: Name (TEAMID)` | Re-signs every Mach-O file and then the app with the hardened runtime and a secure timestamp. |
| `P2P_MACOS_NOTARY_PROFILE` | empty (no notarisation) | a profile name made with `xcrun notarytool store-credentials`, `[A-Za-z0-9._-]` | Submits the app to Apple's notary service, waits, staples the ticket and checks it with `spctl`. Needs `P2P_MACOS_SIGN_IDENTITY`. |
| `SOURCE_DATE_EPOCH` | the commit time | seconds since 1970 | Timestamps for PyInstaller; the build stops when neither this nor git gives one. |

The script sets `P2P_NODE_GPU_PROBE=0` for the tests, and `PYTHONHASHSEED=0`, `P2P_BUILD_VERSION` and `P2P_BUILD_ICON`
for PyInstaller.

## Output
* `dist/<version>/macos/P2P-AI-Node-macos-arm64-<version>.zip`, which contains `P2P-AI-Node.app`, `install.sh`,
  `LICENSE.txt`, `THIRD-PARTY-NOTICES.txt`, `LINKS.txt` and `MANIFEST.sha256`
* `dist/<version>/sbom/node-macos-arm64.cdx.json`
* `build/node-macos/` holds the venv, the PyInstaller work folders, the package folder and `SHA256SUMS.txt`.

Exit codes: 0 means success, 1 means a refused option or environment, and anything else is the failing tool's code.

## Third-party commands used
| Command | Flags used here | Security notes |
|---|---|---|
| `pip install` | `--require-hashes --only-binary :all: --disable-pip-version-check --no-input -r` | Only listed files, no source builds (CWE-494). |
| `python -m PyInstaller` | `--noconfirm --clean --distpath --workpath <spec>` | Builds the `.app` (BUNDLE in the spec) with an ad-hoc signature. |
| `codesign` ([man page](https://keith.github.io/xcode-man-pages/codesign.1.html)) | `--force --options runtime --timestamp --sign <identity>`; `--verify --deep --strict --verbose=2` | `--options runtime` = hardened runtime. Never add `--entitlements` with `com.apple.security.cs.disable-library-validation` or `allow-unsigned-executable-memory` without a security review. |
| `xcrun notarytool` ([Apple docs](https://developer.apple.com/documentation/security/customizing-the-notarization-workflow)) | `submit <zip> --keychain-profile <name> --wait` | Credentials come from the keychain profile, never from arguments. |
| `xcrun stapler` | `staple`, `validate` | Attaches the ticket so Gatekeeper works offline. |
| `spctl` | `--assess --type execute --verbose=2` | Gatekeeper's own check of the notarised app. |
| `ditto` | `<src> <dst>`; `-c -k --keepParent` | Copies or zips while keeping links, extended attributes and signatures. |
| `shasum` | `-a 256` | Writes `MANIFEST.sha256` and `SHA256SUMS.txt`. |

## Examples
```sh
# Basic: unsigned (ad-hoc) build with tests
P2P-AI-Nodes/Python/packaging/macos/build.sh

# Signed and notarised release build
xcrun notarytool store-credentials p2p-notary --apple-id <id> --team-id <TEAMID>   # once; asks for an app password
P2P_MACOS_SIGN_IDENTITY="Developer ID Application: <Name> (<TEAMID>)" P2P_MACOS_NOTARY_PROFILE=p2p-notary \
  P2P-AI-Nodes/Python/packaging/macos/build.sh --version v1.0.0

# Check the installer after a build (on the Mac)
P2P-AI-Nodes/Python/packaging/macos/test_install.sh dist/v1.0.0/macos/P2P-AI-Node-macos-arm64-v1.0.0.zip
```

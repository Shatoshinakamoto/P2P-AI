# macOS app for the P2P-AI Node

> **Status (2026-11-12): written, not yet built on a Mac.** The scripts below are complete and the parts that can run
> elsewhere are tested (section 6). The first build, signing, notarisation and install still have to happen on an
> Apple Silicon Mac. Until a run is recorded in `HistoryTest/`, treat a macOS package as a preview.

## 1. Overview
People who supply compute on a Mac should not need Python, a terminal or Docker for a node. The macOS package
(`P2P-AI-Node-macos-arm64-<version>.zip`) holds `P2P-AI-Node.app`, which contains the [Node Manager](node-manager.md)
and the Python node. It also holds an `install.sh` that sets the app up for the current user. The app runs as a
menu-bar icon (no Dock icon) and opens the dashboard in the browser. It is the macOS counterpart of the
[Windows installer](node-windows-installer.md) and the [Linux package](node-linux-package.md), and it is built from the
same recipe. It belongs to platform roadmap phase 6 and REQUIREMENTS R-066 and R-001.

Only Apple Silicon (arm64) is supported. The pinned `cryptography` 50.0.2 publishes no Intel macOS wheel, and the
build refuses source builds.

### Why not a "Docker Mac container"?
The Docker images that run macOS (for example Docker-OSX) start a macOS virtual machine with QEMU and KVM. Apple's
macOS licence allows macOS virtual machines only on Apple hardware, so running one on the project's Windows PC or in a
cloud container would break that licence. They also need hardware virtualisation (KVM), which the cloud container does
not have, and on Windows they would need nested virtualisation inside Docker Desktop's WSL 2 machine. A normal Linux
container cannot build Mac programs either: PyInstaller does not cross-compile. That leaves three ways to build: a
real Mac, a macOS virtual machine on a Mac, or a hosted macOS machine (a CI macOS runner or a rented cloud Mac).

## 2. How it works
```mermaid
flowchart TB
  R[requirements-build.txt<br/>+ darwin-only macholib, pyobjc] --> V[fresh venv<br/>pip --require-hashes --only-binary]
  V --> T[pytest: node + manager]
  T --> P[PyInstaller ../windows/p2p-node.spec<br/>COLLECT + BUNDLE -> P2P-AI-Node.app]
  P --> K[p2pnode --version + smoke_frozen.py<br/>on Contents/MacOS]
  K --> S{Developer ID?}
  S -- yes --> SG[codesign --options runtime --timestamp] --> N{notary profile?}
  N -- yes --> NT[notarytool submit --wait + stapler staple]
  S -- no --> AH[ad-hoc signature, warning]
  SG & NT & AH --> C[notices + CycloneDX SBOM]
  C --> Z[package folder + LINKS.txt + MANIFEST.sha256<br/>ditto zip + SHA-256]
```
The build runs on the Mac with `packaging/macos/build.sh` ([../commands/build-node-macos.md](../commands/build-node-macos.md)).
The output is `dist/<version>/macos/P2P-AI-Node-macos-arm64-<version>.zip` and `dist/<version>/sbom/node-macos-arm64.cdx.json`.
`scripts/release.py sign` then covers both in the signed `SHA256SUMS`.

Inside the app, both programs sit in `Contents/MacOS`, so the manager finds `p2pnode` next to itself as it does on
the other systems. When Finder starts the app, it passes no arguments (older macOS versions pass a `-psn_...` serial
number). The entry point then uses `--config ~/Library/Application Support/P2P-AI-Node/node.json --tray` and creates
that folder with mode 0700. The default path is built with `posixpath`, so the shared entry gives the same macOS path when
its tests run on Windows (fixed 2026-11-14; the Windows PC batches rd38 to rd44 saw backslashes there).

What `install.sh` does. Everything stays in the user's home folder, and no administrator password is needed:

| What | Where |
|---|---|
| App (replaced on install and update) | `~/Applications/P2P-AI-Node.app` |
| Node data: `node.json`, identity key, token, logs (mode 0700, kept on uninstall) | `~/Library/Application Support/P2P-AI-Node` |
| Start at sign-in (only with `--autostart`) | `~/Library/LaunchAgents/org.p2p-ai.node.plist` (`--start-node --no-browser`), loaded with `launchctl bootstrap gui/<uid>` |

`install.sh --uninstall` unloads the LaunchAgent, stops this app's manager and the node it started, and removes the
app and the LaunchAgent. It keeps the data folder and says where it is.

## 3. How it is secure
| Threat | Control | Standard |
|---|---|---|
| Tampered or substituted build dependency | The same hash-pinned build set as the other builds; the macOS-only entries also carry the SHA-256 of every published file; `--only-binary :all:` | SLSA, NIST SP 800-161, SSDF PS.2/PW.4, CWE-494 |
| Known-vulnerable dependency | `pip-audit 2.10.1` on `requirements-build.txt`: none (2026-11-12) | SSDF RV.1, NIST RA-5 |
| Substituted download | Release `SHA256SUMS` signed with cosign; with a Developer ID, the app's signature and Apple's notarisation ticket, checked by Gatekeeper | NIST SI-7, CWE-345 |
| Weakened code signing | Hardened runtime, secure timestamp, no entitlements (no JIT and no library-validation exception) | Apple notarisation requirements, NIST CM-7 |
| Signing secrets exposed | The certificate is chosen by keychain name and the notary credentials by keychain profile; no key, password or API key is on the command line or in logs | CWE-798, CWE-214 |
| Broken or altered unpack | `install.sh` checks `MANIFEST.sha256`, refuses unlisted files, accepts only the links in `LINKS.txt`, and refuses any link whose target is absolute or leaves the package | NIST SI-7, CWE-345, CWE-59 |
| Gatekeeper bypassed by the installer | The quarantine flag is kept (ditto keeps extended attributes), and the app is started with `open`, so macOS checks it as for a double-click | Apple platform security |
| Running with too many rights | Both scripts refuse root; per-user install | NIST AC-6 |
| Other local users reading the node's key or token | Data folder mode 0700 (installer and first start from Finder) | NIST SC-28, CWE-732 |
| Injection into the LaunchAgent property list | HOME must be absolute and free of `&`, `<`, `>`, quotes, backslash and control characters; the rest of the list is fixed text | CWE-91, CWE-74 |
| Stopping the wrong process | `launchctl bootout` of this label only; `pkill -u <uid>` on this app's full program path | CWE-283 |

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it
**Install (compute supplier):**
1. Install Ollama from https://ollama.com/download.
2. Download `P2P-AI-Node-macos-arm64-<version>.zip`, `SHA256SUMS` and `SHA256SUMS.sigstore.json` from the same release.
3. Check the download (Terminal):
   ```sh
   cosign verify-blob --key release-signing-key.pub --bundle SHA256SUMS.sigstore.json --insecure-ignore-tlog=true SHA256SUMS
   grep ' macos/P2P-AI-Node-macos-arm64-v0.1.0.zip$' SHA256SUMS | sed 's# macos/# #' | shasum -a 256 -c
   ```
4. Unpack it (double-click in Finder, or `ditto -x -k P2P-AI-Node-macos-arm64-v0.1.0.zip p2p`) and install:
   ```sh
   p2p/P2P-AI-Node-macos-arm64-v0.1.0/install.sh               # add --autostart to start the node at sign-in
   ```
5. The dashboard opens. Fill in **Change settings**, save, paste the enrollment token and press **Start node**.
   Later, open P2P-AI Node from `~/Applications`; it shows an icon in the menu bar.

An unsigned or ad-hoc-signed build is blocked by Gatekeeper the first time. Allow it once in **System Settings >
Privacy & Security** ("Open Anyway"), and only after the SHA-256 check passed. Do not remove the quarantine flag by hand.

**Update:** run the new version's `install.sh`. **Uninstall:** `install.sh --uninstall`. To remove the node's identity
too, delete `~/Library/Application Support/P2P-AI-Node` yourself.

`install.sh` options:

| Option | What it does |
|---|---|
| `--autostart` | Adds and loads the LaunchAgent, which starts the manager and the node at sign-in without opening the browser. Without it, an existing LaunchAgent is removed. |
| `--no-launch` | Do not open the app after installing. |
| `--uninstall` | Remove the app and the LaunchAgent; keep the data folder. |
| `-h`, `--help` | Show the usage text. |

Environment read: `HOME`, `PATH` (to look for `ollama`). Exit code 0 means success and 1 means an error.

**Build (maintainer):** [../commands/build-node-macos.md](../commands/build-node-macos.md).

## 5. Dependencies
These are the shared build set ([../files/windows-installer-files.md](../files/windows-installer-files.md)) plus the
macOS-only entries:

| Name | Version | Shipped? | Purpose | CVE check |
|---|---|---|---|---|
| macholib | 1.16.4 | no | PyInstaller on macOS | pip-audit 2026-11-12: none |
| pyobjc-core, pyobjc-framework-cocoa, pyobjc-framework-quartz | 13.0 | yes | pystray's menu-bar icon | pip-audit 2026-11-12: none |
| Xcode command line tools (codesign, notarytool, stapler) | the build Mac's | no | Signing and notarisation | - |
| Python | 3.11+ for arm64 (python.org or Homebrew) | yes (embedded runtime) | Runs both programs | - |

## 6. Limitations and known risks
* **Not yet built on a Mac.** Checked so far, in a Linux container on 2026-11-12:
  * every pinned file resolves for macOS arm64 with Python 3.12 and 3.13 (`pip download --platform macosx_11_0_arm64`);
  * `install.sh` passed its checks against a stand-in package with the app's layout (25/25), using stand-ins for
    `launchctl`, `open` and `ditto`, under bash 5 rather than macOS's bash 3.2 (no bash 4 features are used);
  * the shared recipe still builds the Linux package;
  * the Finder defaults are unit-tested.

  The build itself, the re-signing of every library inside `Python.framework`, notarisation, Gatekeeper, the
  menu-bar icon and the LaunchAgent are untested.
* **Apple Silicon only** (see section 1).
* **No Developer ID yet.** Builds are ad-hoc signed until the project has an Apple Developer account (a project
  decision), and users must allow the app once.
* **Not reproducible** once it is signed: signatures carry a secure timestamp.
* **No automatic updates**, and no `.dmg` or `.pkg`: a zip with an install script is the simplest per-user form.
* **Python node only.** The Go node and the sandbox runner come with the Docker setup.

## 7. Troubleshooting
| Problem | Fix |
|---|---|
| "P2P-AI Node cannot be opened because Apple cannot check it" | An unsigned build: after the SHA-256 check, use System Settings > Privacy & Security > Open Anyway. |
| `package files do not match MANIFEST.sha256` or `... not in MANIFEST.sha256` / `... not in LINKS.txt` | The download or unpack is broken or was changed: download again and unpack into an empty folder. |
| `HOME contains a character that is not allowed here` | The home folder path contains `&`, `<`, `>`, a quote or a backslash; install from an account whose home path does not. |
| `the macOS package is built on Apple Silicon (arm64) only` | Build on an M-series Mac. Intel Macs are not supported. |
| `codesign` or `notarytool` fails in the build | Check the identity name (`security find-identity -v -p codesigning`) and the profile (`xcrun notarytool history --keychain-profile <name>`). |
| No menu-bar icon | Check `~/Library/Application Support/P2P-AI-Node/logs/manager.log`; the dashboard still opens from the app. |

# Linux package for the P2P-AI Node

## 1. Overview
People who supply compute on Linux should not need Python, a git checkout or Docker to run a node. The Linux package
(`P2P-AI-Node-linux-<arch>-<version>.tar.gz`) holds the [Node Manager](node-manager.md) and the Python node as two
ready-to-run programs and an `install.sh` that sets them up for the current user. It adds a menu entry that opens the
dashboard and tray icon, and it can start the node when the user signs in. It is the Linux counterpart of the
[Windows installer](node-windows-installer.md) and is built from the same recipe.

This is part of platform roadmap phase 6 ("Linux and macOS installers", [../platform-roadmap.md](../platform-roadmap.md)),
`P2P-AI-Nodes/docs/GUI-PLAN.md` phase 3, and REQUIREMENTS R-066 and R-001. It was added on 2026-11-12. A macOS
package is still to do: it needs a Mac to build and test.

Docker users can keep using `deploy/peer-node/setup.sh` ([../commands/peer-node-setup.md](../commands/peer-node-setup.md)).
This package is for desktops without Docker, and it runs the Python node only.

## 2. How it works
```mermaid
flowchart TB
  R[requirements-build.txt<br/>shared with Windows, exact versions + SHA-256] --> V[fresh venv<br/>pip --require-hashes --only-binary]
  V --> T[pytest: node + manager]
  T --> P[PyInstaller ../windows/p2p-node.spec<br/>one folder, SOURCE_DATE_EPOCH]
  P --> K[p2pnode --version + smoke_frozen.py<br/>frozen manager + node vs mock gateway]
  K --> C[collect_notices.py<br/>notices + CycloneDX SBOM]
  C --> M[package folder: program/, install.sh, icon,<br/>LICENSE, LINKS.txt, MANIFEST.sha256]
  M --> Z[reproducible tar.gz + SHA-256]
```
Build (on Linux, by `packaging/linux/build.sh`, see [../commands/build-node-linux.md](../commands/build-node-linux.md)):
1. A fresh virtual environment gets exactly the packages in `packaging/windows/requirements-build.txt`. They are
   hash-checked and installed as wheels only; the markers pick the Linux set (`python-xlib`, no `pefile`).
2. The node and manager test suite runs.
3. PyInstaller freezes `p2p-node-manager` and `p2pnode` into one folder with the shared `p2p-node.spec`. The frozen
   node must print its version. `smoke_frozen.py` then starts the frozen manager, which starts the frozen node,
   and checks that the node registers with a mock gateway on 127.0.0.1. It also checks sign-in, the page, the log
   and Stop.
4. `THIRD-PARTY-NOTICES.txt` and a CycloneDX SBOM (`node-linux-<arch>.cdx.json`, with the SHA-256 of both programs)
   are written.
5. The package folder gets the frozen programs (`program/`), `install.sh`, the icon and `LICENSE.txt`. It also gets
   `LINKS.txt`, which lists the relative library links that PyInstaller creates under `program/_internal/`.
   `MANIFEST.sha256` holds the SHA-256 of every file.
6. A tar.gz is written with sorted names, owner 0:0, fixed modes and every date set to the commit time, using `gzip -n`.
   With `SOURCE_DATE_EPOCH` and `PYTHONHASHSEED=0` for PyInstaller, two builds of the same commit on the same
   machine give the same bytes (checked 2026-11-12).

Output follows the release layout of [release-process.md](release-process.md):
`dist/<version>/linux/P2P-AI-Node-linux-<arch>-<version>.tar.gz` and `dist/<version>/sbom/node-linux-<arch>.cdx.json`.
`scripts/release.py sign` then writes and signs `dist/<version>/SHA256SUMS` over them.

What `install.sh` does on the user's computer. Everything stays in the user's home folder, and nothing runs as root:

| What | Where |
|---|---|
| Program (replaced on install and update) | `${XDG_DATA_HOME:-~/.local/share}/p2p-ai-node/program` |
| Node data: `node.json`, identity key, token, logs (mode 0700, kept on uninstall) | `${XDG_DATA_HOME:-~/.local/share}/p2p-ai-node/data` |
| Command | `~/.local/bin/p2p-node-manager` (link to the program) |
| Menu entry "P2P-AI Node" and icon | `${XDG_DATA_HOME}/applications/p2p-ai-node.desktop`, `${XDG_DATA_HOME}/icons/hicolor/256x256/apps/p2p-ai-node.png` |
| Start at sign-in (only with `--autostart`) | `${XDG_CONFIG_HOME:-~/.config}/autostart/p2p-ai-node.desktop` (`--start-node --no-browser`) |

After installing, it opens the dashboard, where the first-run settings form and the token field are. It prints a
note when Ollama is not installed, because Ollama is not bundled. `install.sh --uninstall` stops this install's manager
(and the node it started). It removes the program, the command, the menu entry and the sign-in entry, and it keeps the
data folder, saying where it is.

## 3. How it is secure
| Threat | Control | Standard |
|---|---|---|
| Tampered or substituted build dependency | The same hash-pinned `requirements-build.txt` as Windows; `--require-hashes --only-binary :all:`; a fresh venv per build; `python -I` for scripts that read build data | SLSA, NIST SP 800-161, SSDF PS.2/PW.4, CWE-494, CWE-427 |
| Known-vulnerable dependency | `pip-audit 2.10.1` on `requirements-build.txt`: none found (2026-11-12) | SSDF RV.1, NIST RA-5 |
| Substituted download | The archive is listed in the release `SHA256SUMS`, which is cosign-signed; the archive is reproducible, so anyone can rebuild and compare | NIST SI-7, SSDF PS.2, CWE-345 |
| Broken or altered unpack (an extra library dropped next to the programs) | `install.sh` checks every file against `MANIFEST.sha256`, refuses files that are not listed, and allows only the links in `LINKS.txt` with exactly the listed relative targets, none of which leaves its folder | NIST SI-7, CWE-345, CWE-59 |
| Running with too many rights | `build.sh` and `install.sh` refuse root; per-user install only; the node runs as the signed-in user | NIST AC-6, CIS |
| Other local users reading the node's key or token | Data folder mode 0700 in the user's home; the manager writes files owner-only | NIST SC-28, CWE-732 |
| Injection through a home or XDG path written into a desktop entry | Paths must be absolute and must not hold quotes, backslash, `$`, backtick, `%` or control characters; other arguments are constants | CWE-78, CWE-74 |
| Half-installed update | The new program is copied to `program.new` and renamed into place; the old one is removed after the switch | CWE-367 (renames inside a folder only the user can write) |
| Stopping the wrong process | `pkill -u <uid>` matched on this install's full program path | CWE-283 |
| Hidden or unknown components | CycloneDX SBOM with versions, purls, licences and the programs' SHA-256 | SSDF PS.3.2, CISA SBOM minimum elements |
| Licence non-compliance (LGPL) | pystray and python-xlib shipped as replaceable `.py` files; licence texts in `THIRD-PARTY-NOTICES.txt` | LGPL-3.0 section 4 |

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it
**Install (compute supplier):**
1. Install Ollama from https://ollama.com/download.
2. Download `P2P-AI-Node-linux-amd64-<version>.tar.gz` (or `arm64`) and `SHA256SUMS` with `SHA256SUMS.sigstore.json`
   from the same release.
3. Check the download:
   ```sh
   cosign verify-blob --key release-signing-key.pub --bundle SHA256SUMS.sigstore.json --insecure-ignore-tlog=true SHA256SUMS
   grep ' linux/P2P-AI-Node-linux-amd64-v0.1.0.tar.gz$' SHA256SUMS | sed 's# linux/# #' | sha256sum -c
   ```
   Get `release-signing-key.pub` from the project, not from the download. With a checkout of the project,
   `python3 -I scripts/release.py verify --version v0.1.0 --dir <download folder> --public-key release-signing-key.pub`
   does the same.
4. Unpack it into an empty folder and install:
   ```sh
   mkdir p2p && tar -C p2p -xzf P2P-AI-Node-linux-amd64-v0.1.0.tar.gz
   p2p/P2P-AI-Node-linux-amd64-v0.1.0/install.sh               # add --autostart to start the node at sign-in
   ```
5. The dashboard opens. Fill in **Change settings** with what the gateway operator gave you, save, paste the
   enrollment token, then press **Start node**. Later, open it from the menu entry "P2P-AI Node".

**Update:** unpack the new version and run its `install.sh`. Settings and the node's identity stay. Pass
`--autostart` again if you want to keep the sign-in entry.

**Uninstall:** `install.sh --uninstall` from any version of the package. Delete
`~/.local/share/p2p-ai-node/data` yourself only if you want to remove the node's identity too.

`install.sh` options:

| Option | What it does |
|---|---|
| `--autostart` | Also adds a sign-in entry that starts the manager and the node without opening the browser. Without it, an existing sign-in entry is removed. |
| `--no-launch` | Do not start the dashboard after installing (for scripted installs). |
| `--uninstall` | Remove the program, command, menu and sign-in entries; keep the data folder. |
| `-h`, `--help` | Show the usage text. |

Environment read: `HOME`, `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `PATH` (only to print a note). Exit code 0 means
success and 1 means an error (the message says which).

**Build (maintainer):** see [../commands/build-node-linux.md](../commands/build-node-linux.md).

## 5. Dependencies
The same pinned build set as Windows ([../files/windows-installer-files.md](../files/windows-installer-files.md)).
On Linux the markers select `python-xlib` and leave out `pefile`, `pywin32-ctypes` and `colorama`. It was checked
with `pip-audit 2.10.1` on 2026-11-12 and no known vulnerabilities were found.

| Name | Version | Shipped? | Purpose |
|---|---|---|---|
| Python | 3.11+ (the build machine's; built and tested with 3.13) | yes (embedded runtime) | Runs both programs |
| cryptography (+ cffi, pycparser) | 50.0.2 (2.1.1, 3.12) | yes | Node's Ed25519 signatures |
| pystray, Pillow, six, python-xlib | 0.19.5, 13.0.0, 1.17.0, 0.33 | yes | Tray icon |
| PyInstaller (+ hooks-contrib, altgraph, packaging, setuptools) | 6.22.3 | bootloader only | Freezing |
| pytest (+ iniconfig, pluggy, pygments) | 9.2.0 | no | Tests before packaging |
| GNU tar, gzip, coreutils | the build machine's | no | Archive and checksums |

## 6. Limitations and known risks
* **No macOS package yet.** It needs a Mac to build and test (an app bundle, notarisation for Gatekeeper).
* **The frozen programs use the build machine's glibc.** Build on the oldest distribution you want to support. A
  build on a newer glibc fails to start on older systems with a `GLIBC_2.xx not found` error.
* **No .deb, .rpm, Flatpak or AppImage.** A per-user tarball works on every distribution without root. Packages for
  system package managers would need repositories and signing keys, which is a project decision.
* **No automatic updates.** Run the new version's `install.sh`.
* **The tray icon needs a desktop with a tray** (an X11 or AppIndicator tray). Without one, the manager runs without
  the icon and the dashboard still works in the browser. The icon has not yet been looked at on a real Linux desktop.
* **Python node only.** The Go node and the sandbox runner come with the Docker setup.
* **Checked in a cloud container only so far** (Debian-based, amd64, no desktop). The build, the frozen smoke test
  (9/9), install, update, the tamper checks and uninstall passed, but arm64 has not been built yet.

## 7. Troubleshooting
| Problem | Fix |
|---|---|
| `package files do not match MANIFEST.sha256` | The download or unpack is broken or was changed: download again, check `SHA256SUMS`, unpack into an empty folder. |
| `the package folder holds files that are not in MANIFEST.sha256` or `... symbolic links that are not in LINKS.txt` | Something was added to the unpacked folder. Unpack into a new, empty folder. |
| `run this as the user who supplies compute, not as root` | Run `install.sh` without `sudo`. |
| `XDG_DATA_HOME contains a character that is not allowed here` | Use a data folder path without quotes, `$`, backslash, backtick or `%`, or unset the variable. |
| `GLIBC_2.xx not found` when the manager starts | The package was built on a newer distribution than yours; use a build made on an older one. |
| No tray icon | The desktop has no system tray; use the menu entry, which opens the dashboard in the browser. |
| `~/.local/bin is not on your PATH` | Use the menu entry or the full path, or add `~/.local/bin` to `PATH`. |

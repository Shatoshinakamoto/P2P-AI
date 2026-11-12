# Windows installer build files (`P2P-AI-Nodes/Python/packaging/windows/`)

What they are: the recipe that turns the Node Manager and the Python node into the Windows installer. Read by
`build.ps1` ([commands/build-node-windows.md](../commands/build-node-windows.md)) on a Windows build PC. Feature:
[features/node-windows-installer.md](../features/node-windows-installer.md). Since 2026-11-12 the Linux package build
(`packaging/linux/build.sh`, [features/node-linux-package.md](../features/node-linux-package.md)) uses the same
`requirements-build.txt`, `p2p-node.spec`, `entry_*.py`, `smoke_frozen.py` and `collect_notices.py`, so a change here
changes all three builds (the macOS build, `packaging/macos/build.sh`, uses them too since 2026-11-12;
[features/node-macos-package.md](../features/node-macos-package.md)). `entry_manager.py` gives the app started from
Finder (no arguments) the per-user defaults `--config ~/Library/Application Support/P2P-AI-Node/node.json --tray`. Added 2026-11-08, requested in the
project thread "Build the node tray app and installers" (GUI-PLAN phase 3, R-066).

| File | Format | Read by | Purpose |
|---|---|---|---|
| `requirements-build.txt` | pip requirements, hash-checking mode | pip in build.ps1 | Every build-time and bundled Python package, exact version + SHA-256 of every published file |
| `p2p-node.spec` | Python (PyInstaller spec) | PyInstaller | Builds `p2p-node-manager.exe` (windowed) and `p2pnode.exe` (console) into one folder |
| `entry_manager.py`, `entry_node.py` | Python | PyInstaller | Entry points calling `p2pmanager` and `p2pnode` |
| `collect_notices.py` | Python | build.ps1 | `THIRD-PARTY-NOTICES.txt` and the CycloneDX SBOM |
| `smoke_frozen.py` | Python | build.ps1 (skipped with `-SkipTests`) | Runs the frozen manager, which starts the frozen node; checks sign-in, page, registration with a mock gateway on 127.0.0.1, node log and Stop |
| `installer.iss` | Inno Setup script | ISCC.exe | Per-user installer, shortcuts, optional sign-in entry, Ollama check, uninstall |
| `build.ps1` | PowerShell | the maintainer | Runs everything above in order |

## `requirements-build.txt` entries
All added 2026-11-08 for this build. Checked with `pip-audit 2.10.1` (PyPI advisory data) the same day: no known
vulnerabilities. Python 3.11+ is required (older versions would need backports that are not listed).

| Package | Version | Why | Shipped in the installer | Licence |
|---|---|---|---|---|
| pyinstaller | 6.22.3 | Freezes the programs | bootloader only | GPL-2.0-or-later with bootloader exception |
| pyinstaller-hooks-contrib | 2026.9 | Needed by PyInstaller | no | GPL-2.0 / Apache-2.0 |
| altgraph | 0.17.5 | Needed by PyInstaller | no | MIT |
| pefile | 2024.8.26 (Windows) | Needed by PyInstaller | no | MIT |
| pywin32-ctypes | 0.2.3 (Windows) | Needed by PyInstaller | no | BSD-3-Clause |
| packaging | 26.3 | Needed by PyInstaller and pytest | no | Apache-2.0 / BSD |
| setuptools | 84.2.1 | Needed by PyInstaller | no | MIT |
| cryptography | 50.0.2 | Node's Ed25519 signatures | yes | Apache-2.0 OR BSD-3-Clause |
| cffi | 2.1.1 | Needed by cryptography | yes | MIT-0 |
| pycparser | 3.12 | Needed by cffi | yes | BSD-3-Clause |
| pystray | 0.19.5 | Tray icon | yes, as replaceable `.py` files | LGPL-3.0 |
| pillow | 13.0.0 | Tray icon image | yes (unused codecs excluded) | MIT-CMU |
| six | 1.17.0 | Needed by pystray | yes | MIT |
| python-xlib | 0.33 (Linux only) | pystray on Linux; not used on Windows | yes in the Linux package, as replaceable `.py` files | LGPL-2.1+ |
| macholib | 1.16.4 (macOS only, added 2026-11-12) | Needed by PyInstaller on macOS | no | MIT |
| pyobjc-core, pyobjc-framework-cocoa, pyobjc-framework-quartz | 13.0 (macOS only, added 2026-11-12) | pystray's menu-bar icon on macOS | yes in the macOS package | MIT |
| pytest | 9.2.0 | Tests before packaging (8.4.2 had CVE-2025-71176, fixed in 9.0.3) | no | MIT |
| iniconfig, pluggy, pygments, colorama | 2.3.1, 1.7.0, 2.21.0, 0.4.6 (colorama Windows only) | Needed by pytest | no | MIT, MIT, BSD-2-Clause, BSD-3-Clause |

## `p2p-node.spec` settings
| Setting | Value | Why / security effect |
|---|---|---|
| Build mode | one folder (`COLLECT`) | A one-file build unpacks to `%TEMP%` at every start, where files could be swapped (CWE-377) |
| `console` | `False` manager, `True` node | Manager is a tray app; the node runs with a hidden console so its child tools do not flash windows |
| `upx` | `False` | Packing adds nothing and causes antivirus false positives |
| `uac_admin` | `False` | Never request elevation (AC-6) |
| `datas` | `index.html`, `app.js`, `app.css` only | Exactly the files the server's allow-list serves |
| `excludes` | tkinter, unittest, pydoc, pytest, pip, setuptools, distutils, lib2to3, test, xmlrpc; Pillow codecs (AVIF, WebP), CMS, FreeType, math/morph, Qt/Tk, show/grab | Smaller bundle and attack surface; the tray only draws shapes and saves ICO/PNG |
| `module_collection_mode` | `pystray` and `Xlib` as `py` | LGPL libraries stay replaceable source files |
| `hiddenimports` | `pystray._win32` (Windows), `pystray._darwin` (macOS), `pystray._xorg` + `pystray._appindicator` (Linux) | pystray picks its backend at run time |
| `BUNDLE` (macOS only, added 2026-11-12) | `P2P-AI-Node.app`, id `org.p2p-ai.node`, `LSUIElement` true, minimum macOS 11.0 | Menu-bar app without a Dock icon; both programs in `Contents/MacOS`, so the manager finds the node next to itself |
| `version` | VSVersionInfo from `P2P_BUILD_VERSION` | "Details" tab shows the exact build |
| `icon` | `P2P_BUILD_ICON` (drawn by build.ps1 from the tray icon code) | No binary image file in the repository |

## `installer.iss` settings
| Setting | Value | Why / security effect |
|---|---|---|
| `AppId` | `{D9088300-5722-445E-B965-8971A6E8847C}` | Fixed so upgrades replace the old version. Never change it |
| `PrivilegesRequired` | `lowest` | Per-user, no administrator prompt (AC-6) |
| `DefaultDirName` | `{localappdata}\Programs\P2P-AI Node` | User-owned install folder |
| `ArchitecturesAllowed` / `MinVersion` | `x64compatible` / `10.0` | Windows 10/11 x64 only |
| `CloseApplications` | `yes` | Running copies are closed before files are replaced |
| `[Dirs]` | `{localappdata}\P2P-AI-Node`, `uninsneveruninstall` | Data folder under the user profile (user-only ACL); kept on uninstall (node identity) |
| `[Tasks] autostart` | unchecked | Sign-in start is opt-in |
| `[Registry]` | HKCU `...\Run` value "P2P-AI Node" | Per-user autostart only; removed on uninstall |
| `[UninstallRun]` | `{sys}\taskkill.exe /F /T /IM p2p-node-manager.exe` | Stops the manager and its node; full System32 path |
| `[Code]` | Ollama check, data-folder notice | Ollama is not bundled; users are told where their data stays |
Passed by build.ps1: `AppVersion`, `DistDir`, `Notices`, `LicenseFile`, `OutputName`.

## How to change these files
1. Dependencies: change the version in `requirements-build.txt`, regenerate all of its hashes from
   `https://pypi.org/pypi/<name>/<version>/json`, run `pip-audit -r requirements-build.txt`, install it in a fresh
   venv with `--require-hashes --only-binary :all:`, and run the tests. Keep `requirements-gui.txt` in step for
   pystray, Pillow and six.
2. Spec or installer: rebuild with `build.ps1` (its frozen-build smoke test must pass), install on a clean Windows user account, check the shortcut, tray,
   first-run form, start/stop, uninstall, and that `%LOCALAPPDATA%\P2P-AI-Node` is kept.
3. Record the change in `docs/CHANGELOG.md` and, for anything affecting security, `docs/SECURITY-LOG.md`.
4. A maintainer reviews changes to these files like code; dependency and installer changes need a second look.

## Risks of misconfiguring them
* Removing hashes or `--only-binary` lets a substituted or source package run code at build time.
* `PrivilegesRequired=admin`, `uac_admin=True` or a machine-wide Run key would run the node with more rights than
  it needs.
* A one-file build or UPX brings back the `%TEMP%` unpack risk and antivirus trouble.
* Changing `AppId` makes upgrades install side by side.
* Deleting the data folder on uninstall would destroy the node's identity without asking.

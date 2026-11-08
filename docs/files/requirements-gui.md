# `P2P-AI-Nodes/Python/requirements-gui.txt`

## What it is
The optional Python packages for the Node Manager's tray icon (`p2pmanager/tray.py`). The dashboard, start/stop,
settings and token features need none of them. Read by `pip` when someone installs the tray dependencies, and by the
installer build (next step) to bundle them.

## Format
A pip requirements file in hash-checking mode: one `name==version` per package with an optional environment marker,
followed by one `--hash=sha256:...` line per file PyPI publishes for that version (wheels for every platform and the
source archive). Install with:
```
python -m pip install --require-hashes -r requirements-gui.txt
```
pip then refuses any download whose hash is not listed (supply-chain tampering, CWE-494; SLSA; NIST SP 800-161).

## Entries
| Package | Version | Why it is here | Requested by | Added | Licence |
|---|---|---|---|---|---|
| pystray | 0.19.5 | Tray icon on Windows (Win32), macOS (AppKit) and Linux (AppIndicator/GTK/Xorg) | GUI-PLAN phase 3, gui-roadmap phase 3 (project thread "Build the node tray app and installers") | 2026-11-08 | LGPL-3.0 |
| pillow | 13.0.0 | pystray needs a PIL image; the icon is drawn in memory (no image files are parsed) | same | 2026-11-08 | MIT-CMU |
| six | 1.17.0 | Required by pystray and python-xlib | same | 2026-11-08 | MIT |
| python-xlib | 0.33, Linux only | pystray's Xorg backend | same | 2026-11-08 | LGPL-2.1+ |

Vulnerability check, 2026-11-08: `pip-audit 2.10.1` against PyPI's advisory data found no known vulnerabilities for
these exact versions. The OSV.dev API was not reachable from the build environment, so OSV was not queried directly;
run `osv-scanner` or `pip-audit -r requirements-gui.txt --vulnerability-service osv` where it is reachable.

pystray's last release was 2023-09 (low maintenance activity). It is isolated in `tray.py` and optional, so it can be
replaced (for example by a small Win32 `Shell_NotifyIcon` wrapper) without touching the rest of the manager.

## Licence notes for the installer
pystray (LGPL-3.0) and python-xlib (LGPL-2.1+) are used unmodified as libraries. When they are bundled in an
installer, ship their licence texts, say where their source is (PyPI), and keep them replaceable by the user: the
installer build should collect them as plain `.py` files rather than inside the compressed archive (PyInstaller
`module_collection_mode={"pystray": "py"}`). The project itself stays Apache-2.0. This is a practical reading, not
legal advice.

## How to change entries
1. Change the version, then regenerate every hash from `https://pypi.org/pypi/<name>/<version>/json` (or with
   `pip-compile --generate-hashes`).
2. Run `pip-audit -r requirements-gui.txt` and `python -m pip install --require-hashes -r requirements-gui.txt` in a
   fresh virtual environment, then the manager tests.
3. Record the change and the audit result in `docs/CHANGELOG.md` and `docs/SECURITY-LOG.md`.
4. A maintainer reviews the change like code. Do not add packages here that the tray does not need.

## Risks of misconfiguring it
* Removing the hashes (or installing without `--require-hashes`) lets a substituted package install silently.
* Unpinned versions can pull a newer release with a vulnerability or a breaking change.
* Adding unrelated packages grows the attack surface of every installed node computer.

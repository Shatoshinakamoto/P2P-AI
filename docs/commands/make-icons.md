# `branding/make_icons.py`

Builds every P2P-AI app icon from the official logo. Design and security: [features/branding.md](../features/branding.md).

* **Synopsis:** `python3 -I branding/make_icons.py [--ide-root DIR] [--check]`
* **Privileges:** none; an ordinary user who can write the checkout. Never run it as root.
* **Requires:** Python 3.10+ with Pillow (the version pinned in `P2P-AI-Nodes/Python/requirements-gui.txt`).

| Option | Type, default | What it does | Security note |
|---|---|---|---|
| `--ide-root DIR` | path, none | Also writes the IDE's Tauri icons into `DIR/app/src-tauri/icons` (a P2P-AI-IDE checkout) | Outputs are checked to stay inside `DIR` or this repository |
| `--tandemforge-root DIR` | path, none | Also writes TandemForge's icons into `DIR/apps/desktop/src-tauri/icons` (Tauri set, `64x64.png`, `Square*Logo.png`, `StoreLogo.png`) and its tab icon `DIR/apps/desktop/src/assets/logo.png` | Outputs are checked to stay inside `DIR` or this repository |
| `--check` | flag, off | Builds in memory and compares with the committed files; writes nothing | Use in review/CI to catch hand-edited or stale icons |
| `-h`, `--help` | flag | Prints usage | |

* **Environment variables read:** none.
* **Exit codes:** `0` written (or up to date with `--check`); `1` `--check` found a stale or missing icon; `2` bad
  option (argparse). A source logo of the wrong size stops with a message.
* **Output:** one `wrote <path>` line per file, or the list of out-of-date files.

Examples:
```bash
python3 -I branding/make_icons.py                                # P2P-AI icons only
python3 -I branding/make_icons.py --ide-root ../P2P-AI-IDE       # also the IDE
python3 -I branding/make_icons.py --ide-root ../P2P-AI-IDE --check && echo "icons up to date"
```
`-I` (isolated mode) keeps Python from importing anything from the current folder or user site (CWE-427).

## `branding/verify_icons.py`
`python3 -I branding/verify_icons.py P2P_AI_DIR [IDE_DIR|-] [TANDEMFORGE_DIR]` checks the built icons: PNG sizes and transparency, the
ICO and ICNS entries, each app's badge colour and the tray layout. No options; read only; exit `0` all pass, `1` any
failure. Prints one `PASS`/`FAIL` line per check and `passed N failed M`.

# Branding: one logo, one badge per app

## 1. Overview
On 2026-11-17 Pheonix chose the official P2P-AI logo for every app: a blue-to-purple brain with network nodes
(`branding/p2p-ai-logo.png`). Pheonix also asked that each app add "something to make it different". Every app now
shows the same brain, cut out onto a transparent background, with its own round badge:

| App | Badge | Colour | Where it shows |
|---|---|---|---|
| Desktop app (Tauri, `P2P-AI-Desktop/app`) | monitor | sky blue `#0EA5E9` | window, taskbar, installer, `.exe`/`.app` |
| IDE (`P2P-AI-IDE`, separate repository) | `</>` | purple `#7C3AED` | window, taskbar, installer |
| TandemForge (separate repository and product) | anvil | orange `#EA580C` | window, taskbar, installers, Store tiles, webview tab |
| Website / gateway web (`P2P-AI-Web/TypeScript`) | globe | blue `#2563EB` | browser tab, bookmarks, phone home screen |
| Node Manager and node installers (`P2P-AI-Nodes/Python`) | server stack | magenta `#C026D3` | `.exe`, macOS app, Linux menu entry, dashboard tab and header |
| Node tray icon | Node badge in the **upper-left**, status light in the **lower-right** | green / amber / red / grey light | system tray / menu bar |

The tray keeps its job of showing node health: the light is in the lower-right corner, where the badge is on the
other icons, and the Node badge moved to the upper-left (Pheonix's ask, 2026-11-17). At 16 px the symbols are too
small to read, so the badge colours are chosen to stay distinct on their own.

TandemForge is a separate product; Pheonix said on 2026-11-17 that it gets the logo too, with its own badge.

## 2. How it works
```mermaid
flowchart LR
  L[branding/p2p-ai-logo.png<br/>1024 px, white background] --> M[make_icons.py<br/>cut-out + crop]
  M --> T[branding/p2p-ai-logo-transparent.png]
  M --> B[badge per app]
  B --> D[Desktop: src-tauri/icons<br/>png, ico, icns]
  B --> I[IDE: app/src-tauri/icons<br/>--ide-root]
  B --> TF[TandemForge: apps/desktop icons<br/>and src/assets/logo.png<br/>--tandemforge-root]
  B --> W[Web: src/app favicon.ico,<br/>icon.png, apple-icon.png]
  B --> N[Node: p2pmanager/static<br/>logo-node.png, logo-tray.png]
  N --> TR[tray.py draws the status light<br/>at run time]
  N --> PK[build.ps1 / build.sh<br/>make_app_icon for exe/app icons]
```
* **Cut-out.** The background is estimated by shrinking the logo and taking a max filter; each pixel's opacity is how
  much darker it is than that background, and its colour is un-blended from the background so edges carry no white
  halo on dark taskbars.
* **Badges** are drawn at 4x size and shrunk for smooth edges.
* **Desktop and IDE** use Tauri's icon file names (`32x32.png`, `128x128.png`, `128x128@2x.png`, `icon.png`,
  `icon.icns`, `icon.ico`), listed in `bundle.icon` of `tauri.conf.json`.
* **Website** uses the Next.js app-router file conventions: `src/app/favicon.ico`, `icon.png` and `apple-icon.png`
  become `<link rel="icon">` and `apple-touch-icon` tags with no code change. `proxy.ts` already lets files with an
  extension through without a session, like `favicon.ico`.
* **Node.** `tray.make_icon_image(state)` loads `static/logo-tray.png` and draws the status light;
  `tray.make_app_icon(size)` loads `static/logo-node.png`. The Windows, macOS and Linux build scripts call
  `make_app_icon` for the program icons, and the PyInstaller spec bundles both PNGs. The dashboard serves
  `logo-node.png` as its tab icon and header mark.

## 3. How it is secure
Threat model: the icons are static images built from a file in this repository. The risks are opaque binaries that
nobody can review or rebuild, a new file served by the Node Manager, and image parsing.
* **Reproducible from source** (NIST SSDF PS.3, PW.6; SLSA provenance): every icon is built by
  `branding/make_icons.py` from the one committed logo; `--check` fails when a committed icon differs from a fresh
  build. The old placeholder generator `P2P-AI-Desktop/app/tools/make_icon.py` is removed.
* **No untrusted image parsing** (CWE-20): Pillow only opens the repository's own logo (build time) and the PNGs
  shipped inside the `p2pmanager` package (run time), by fixed paths in module constants, never a user-supplied path.
  A missing or unreadable logo falls back to the earlier drawn icon (fail safe, no crash).
* **Path traversal** (CWE-22): the generator writes only fixed relative paths and refuses any output that resolves
  outside the repository roots it was given. The Node Manager serves `logo-node.png` through its existing
  allow-list (`STATIC_FILES`), behind the same session check as the other static files; `logo-tray.png` is not
  served. Tests cover both.
* **CSP unchanged**: the dashboard's `img-src 'self'`, the desktop app's `img-src 'self'` and the website's
  `img-src 'self' data: blob:` all allow same-origin icons; nothing remote is loaded (ASVS V14.4).
* **Packaging**: the PyInstaller spec lists the two PNGs by name next to the other static files, so nothing else
  from the source tree is bundled.

## 4. How to use it
Rebuild every icon after changing the logo or a badge:
```bash
python3 -I branding/make_icons.py --ide-root ../P2P-AI-IDE --tandemforge-root ../TandemForge   # all three repos
python3 -I branding/make_icons.py --check                    # exit 1 if a committed icon is out of date
python3 -I branding/verify_icons.py . ../P2P-AI-IDE ../TandemForge   # sizes, formats, transparency, badge colours
```
Options and outputs: [commands/make-icons.md](../commands/make-icons.md). Every file it writes:
[files/branding-assets.md](../files/branding-assets.md).

To change a badge colour or symbol, edit `BADGE` or `_glyph` in `branding/make_icons.py`, rebuild, and commit the
outputs of both repositories together.

## 5. Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Pillow | 13.0.0 pinned for the node tray (`requirements-gui.txt`); the icons in this change were built with 12.3.0 | Cut-out, drawing, PNG/ICO/ICNS encoding; tray light at run time | pip-audit 2026-11-08 for 13.0.0: none. No new dependency added |

## 6. Limitations and known risks
* **Small sizes.** At 16 px the brain is a blur and only the badge colour tells the apps apart.
* **Byte-exact `--check` needs the same Pillow version**: resampling or PNG compression can change between Pillow
  releases. Rebuild with the version recorded in the test run if `--check` reports differences that do not show.
* **Tray look on a real desktop** is still to be checked (see [node-manager.md](node-manager.md), section 6).
* **Desktop app header** still draws its own inline mark (`App.tsx`), which another change is editing; switching it
  to the logo is a follow-up.

## 7. Troubleshooting
| Problem | Fix |
|---|---|
| `expected a 1024x1024 logo` | The source logo was replaced with another size; export it at 1024 x 1024. |
| `out of date (run ...)` from `--check` | Run the generator without `--check` and commit the outputs. |
| Tray shows the plain dark dot instead of the logo | `p2pmanager/static/logo-tray.png` is missing from the install; rebuild the package (the spec bundles it). |
| Browser still shows the old tab icon | Browsers cache favicons; hard-reload or open the icon URL once. |

## 8. Test evidence
* [Icons up to date and verified, P2P-AI and IDE, 29 of 29](../../HistoryTest/runs/2026-11-17_061910Z_branding_2901128/RUN.md)
* [Icons for P2P-AI, IDE and TandemForge, 52 of 52](../../HistoryTest/runs/2026-11-17_063109Z_branding_ca04a40/RUN.md)
* [TandemForge webview build emits the new tab icon](../../HistoryTest/runs/2026-11-17_063055Z_tandemforge_bfb41ca/RUN.md)
* [Website build emits favicon.ico, icon.png, apple-icon.png](../../HistoryTest/runs/2026-11-17_062013Z_web_2901128/RUN.md)
* Node Python suite (tray light over the logo, fallback, app icon, served logo): [912 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_061922Z_node-manager_2901128/RUN.md)

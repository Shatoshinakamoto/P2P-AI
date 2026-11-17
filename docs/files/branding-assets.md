# Branding assets

The logo and every icon built from it. Reader of the source: `branding/make_icons.py`
([command](../commands/make-icons.md), [feature](../features/branding.md)). All entries were added on 2026-11-17 at
Pheonix's request ("For our logo across all applications is this" and "add something to it to make it different for
each one"). Change them only by editing the source logo or the generator and rebuilding; the project owner approves
logo changes.

| File | Format | Built from | Read by | Why it is there |
|---|---|---|---|---|
| `branding/p2p-ai-logo.png` | PNG 1024x1024 RGB, SHA-256 `99eb1b4426dda69a5a3571ff945cbd21f68a1475624d81037c638e3eb24876d4` | uploaded by Pheonix | `make_icons.py` | The official logo; the only hand-made image |
| `branding/p2p-ai-logo-transparent.png` | PNG 1024 RGBA | cut-out | people (docs, site, slides) | Logo without the white background |
| `branding/variants/p2p-ai-{desktop,ide,web,node}.png` | PNG 512 RGBA | badge per app | people | Reference images of each app's icon |
| `branding/variants/p2p-ai-tray-base.png` | PNG 512 RGBA | Node badge upper-left | people | Reference for the tray (light added at run time) |
| `P2P-AI-Desktop/app/src-tauri/icons/{32x32,128x128,128x128@2x,icon}.png`, `icon.ico`, `icon.icns` | PNG 32/128/256/512; ICO 16-256; ICNS 16-1024 | desktop badge | `tauri-build`, Tauri bundler (`bundle.icon`) | Window, taskbar, installers |
| `P2P-AI-Desktop/app/public/logo.png` | PNG 64 RGBA | desktop badge | the desktop view's sidebar header (`App.tsx` `Logo`) and `index.html` tab icon | Header mark inside the app window; in `public/` so it is served same-origin (CSP `img-src 'self'`) rather than inlined as `data:` |
| `P2P-AI-Web/TypeScript/src/app/favicon.ico`, `icon.png` (512), `apple-icon.png` (180) | ICO, PNG | website badge | Next.js app router | Browser tab, bookmarks, home screen |
| `P2P-AI-Nodes/Python/p2pmanager/static/logo-node.png` | PNG 256 RGBA | node badge | `tray.make_app_icon`, Node Manager `GET /static/logo-node.png` (allow-listed, session needed), packaging scripts | Program/installer icon, dashboard tab icon and header |
| `P2P-AI-Nodes/Python/p2pmanager/static/logo-tray.png` | PNG 256 RGBA | Node badge upper-left | `tray.make_icon_image` | Tray background; not served over HTTP |
| P2P-AI-IDE `app/src-tauri/icons/*` | as the desktop set | IDE badge | the IDE's Tauri build | Window, taskbar, installers (separate repository) |
| `branding/variants/p2p-ai-tandemforge.png` | PNG 512 RGBA | TandemForge badge | people | Reference image (added 2026-11-17 when Pheonix said TandemForge gets the logo) |
| TandemForge `apps/desktop/src-tauri/icons/*`, `apps/desktop/src/assets/logo.png` | Tauri set, 64x64, Store tiles 30-310, StoreLogo 50; tab icon 128 | TandemForge badge | TandemForge's Tauri build and Vite | Window, taskbar, installers, Store tiles, webview tab (separate repository) |

Risks of getting it wrong: a hand-edited icon drifts from the source (caught by `--check`); adding a file to the Node
Manager's `STATIC_FILES` exposes it to the signed-in browser, so add only files meant to be served; a much larger
image costs installer size and memory in the tray.

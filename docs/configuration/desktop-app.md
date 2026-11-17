# Desktop app configuration (`P2P-AI-Desktop/app/src-tauri`)

**Added 2026-11-15.** JSON allows no comments, so the settings are explained here. Both files are read at build time
by `tauri-build`; change them and rebuild (`npm run tauri dev` or `build`).

## tauri.conf.json

| Key | Value | Why / security effect |
|---|---|---|
| `productName`, `version`, `identifier` | `P2P-AI`, `0.1.0`, `org.p2p-ai.desktop` | Names and the app data folder (`identifier`) where join tokens are kept |
| `build.frontendDist` | `../dist` | The built view; the app loads only these files |
| `build.devUrl` | `http://127.0.0.1:5173` | Dev only; loopback, never the LAN (NIST SC-7) |
| `build.beforeDevCommand` / `beforeBuildCommand` | `npm run dev` / `npm run build` | |
| `app.withGlobalTauri` | `false` | No `window.__TAURI__` global for injected script to use; the view imports the API |
| `app.windows` | one window, label `main`, 1200 x 820, at least 900 x 600 (since the React redesign, 2026-11-16; before: 1000 x 760) | The capability below applies to `main` only; the minimum keeps the sidebar and a page side by side |
| `app.security.csp` | `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src ipc: http://ipc.localhost; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'` | No remote scripts, styles, images or connections; only Tauri's IPC (ASVS V14.4, CWE-79) |
| `app.security.freezePrototype` | `true` | Freezes `Object.prototype` against prototype pollution (CWE-1321) |
| `bundle.active`, `bundle.targets` | `true`, `all` | Installers for the build platform |
| `bundle.icon` | `icons/32x32.png`, `icons/128x128.png`, `icons/128x128@2x.png`, `icons/icon.png`, `icons/icon.icns`, `icons/icon.ico` | The P2P-AI logo with the desktop badge, built by `branding/make_icons.py` from `branding/p2p-ai-logo.png` (reproducible, no hand-edited binary; since 2026-11-17, before: placeholder from `tools/make_icon.py`); `tauri-build` needs `icon.ico` on Windows, macOS bundles use `icon.icns`. See [features/branding.md](../features/branding.md) |

Secure values: keep `withGlobalTauri` false, never add `unsafe-inline`, `unsafe-eval` or a remote host to the CSP.

## capabilities/default.json

| Key | Value | Why |
|---|---|---|
| `identifier` | `default` | |
| `windows` | `["main"]` | Only the app's window |
| `permissions` | `["core:default"]` | Tauri's core defaults only. No `shell`, `fs`, `http`, `dialog` or other plugin permission is granted, so the page can call nothing but the app's thirty-nine commands (NIST AC-6, CWE-78) |

Adding a permission (for example the dialog plugin for a file picker) is a security change: record it in
`docs/SECURITY-LOG.md` and have Pheonix approve it.

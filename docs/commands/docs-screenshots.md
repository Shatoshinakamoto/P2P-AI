# Documentation screenshots: `tests/docs-shots.mjs` and `scripts/docs-shots.mjs`

**Added 2026-11-17.** Two small scripts retake the pictures used by [README.md](../../README.md) and the
[user guide](../user-guide.md), so the screenshots can always be rebuilt from the current code instead of being
pasted in by hand.

| Script | Pictures | What it drives |
|---|---|---|
| `P2P-AI-Desktop/app/tests/docs-shots.mjs` | `docs/images/desktop/*.png` (27) | The built desktop view (`dist/`) under the app's real CSP, with the mocked Rust core of `tests/ui-smoke.mjs` |
| `P2P-AI-Web/TypeScript/scripts/docs-shots.mjs` | `docs/images/web/*.png` (13) | The website's production build in simulation mode (`ENGINE_MODE=simulated`) with a throwaway SQLite database |

## Synopsis

```bash
# Desktop app (no Docker, no Rust build needed)
cd P2P-AI-Desktop/app
npm ci --ignore-scripts && npm run build
node tests/docs-shots.mjs [output-folder]          # default: ../../docs/images/desktop

# Website
cd P2P-AI-Web/TypeScript
npm ci --ignore-scripts && npx next build
node scripts/docs-shots.mjs [output-folder]        # default: ../../docs/images/web
```

**Privileges:** a normal user. Nothing needs root, and nothing is installed.

## Arguments and environment

| Name | Script | Type | Default | Effect |
|---|---|---|---|---|
| `output-folder` (1st argument) | both | path | see above | Where the PNG files are written; created if missing. Existing files with the same names are overwritten |
| `CHROMIUM_PATH` | website | path | unset | A Chromium binary to launch instead of the browser of the locally installed Playwright (useful when `npx playwright install` was not run) |

Neither script has flags. Exit code 0 means every picture was written; any failure (a page did not load, a button
was not found) stops the script with a non-zero exit code and a Playwright error.

## What each one does

**Desktop.** Serves `dist/` on `127.0.0.1` with the Content-Security-Policy from `src-tauri/tauri.conf.json`, loads
the `mock` function of `tests/ui-smoke.mjs` as source text (so the two cannot drift apart), opens the Setup folder,
then visits every sidebar page of the Node and Gateway views in light mode and four pages in dark mode, at 1280 x 860.

**Website.** Refuses to start if port 3123 is already in use, starts `next start` on `127.0.0.1:3123` with a random
admin password and data key, signs in, asks one chat question (answered by the simulation engine), creates one sample
project, visits the user and admin pages, then stops the server and deletes the database. Pages that need gateway mode
(Results, Experimental, Gateway, Decentralized network) are skipped because they only say "no gateway configured".

## Security

- **Sample data only.** The desktop mock and the website's simulation data are made up; no real account, key, path or
  address appears in the pictures. ui-smoke's sample data contains hostile strings on purpose (it proves they render
  as text, CWE-79); the desktop script's `tidy` step swaps them for plain names before rendering, for the pictures only.
- **No fixed credentials (CWE-798).** The website's admin password and `WEB_DATA_KEY` are random for each run and live
  only in the script's process.
- **Loopback only.** Both servers bind `127.0.0.1`. `COOKIE_SECURE=false` is set because the site runs on plain http on
  loopback; this is **INSECURE — DEV ONLY** and must never be used for a deployment.
- **Not shipped.** Both scripts are development tools; neither is part of the app, the website image or an installer.

## Examples

```bash
# Retake every desktop picture into a scratch folder to compare before committing
node tests/docs-shots.mjs /tmp/shots-desktop

# Website, using the Chromium preinstalled in the build image
CHROMIUM_PATH=/opt/pw-browsers/chromium node scripts/docs-shots.mjs
```

## Troubleshooting

| Problem | Fix |
|---|---|
| `Executable doesn't exist ... chromium` | Run `npx playwright install chromium`, or set `CHROMIUM_PATH` (website) |
| `ui-smoke.mjs changed shape` | The `mock` function in `tests/ui-smoke.mjs` was renamed or moved; update the markers in `docs-shots.mjs` |
| `port 3123 is already in use` | Stop the server left from an earlier run (`pkill -f "next start -p 3123"`) |
| A button is not found | The page's wording changed; update the label in the script to match |

Test evidence: [desktop run](../../HistoryTest/runs/2026-11-17_224837Z_docs-shots_858ff7d/RUN.md) and
[website run](../../HistoryTest/runs/2026-11-17_224909Z_docs-shots_858ff7d/RUN.md) of 2026-11-17.

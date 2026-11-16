# Desktop app: the Node view (phase 1) and the Gateway view (phase 2, started)

**Added 2026-11-15** (restructure step 6; [plan](../restructure/desktop-app.md), [ADR-025](../DECISIONS.md)).
Code: [`P2P-AI-Desktop/app`](../../P2P-AI-Desktop/app). Its rules live in the [core](desktop-app-core.md).

## 1. Overview

One window instead of setup commands. A volunteer picks the `deploy/volunteer` folder of a release, chooses Node,
Node and gateway, or Gateway in the header switch, fills in the settings (every setting has a hover hint), optionally
imports a join file, and presses **Set up**, then **Start**, **Stop** or **Status**. A gateway operator then writes one
**join file** per volunteer (Gateway view, added 2026-11-16). Every setting comes from
`deploy/volunteer/options.json`, so a new setup option shows up in the app with no app change.

**React redesign, phase R1 (2026-11-16):** the window is now a React + TypeScript app with a sidebar, light and dark
themes and the look Pheonix approved in the mockup ([plan](../restructure/desktop-visibility-and-redesign.md),
[ADR-027](../DECISIONS.md)). R1 moved every existing control without changing what it does: the role switch (Node,
Both, Gateway) sits at the top of the sidebar; **Setup** holds the folder, the Docker and Ollama line, the join file
import, the choices, Replace, Show command, Set up, Start, Stop, Status and the live log; **Nodes and join files** and
**API keys for people** are the Gateway pages. Start and Stop are also in the header. Home shows the Docker and
Ollama check and the container status; the other sidebar pages are marked "soon" and say what they will show.

## 2. How it works

```mermaid
sequenceDiagram
  participant V as Webview (TypeScript)
  participant R as Rust shell (Tauri commands)
  participant C as p2p-desktop-core
  participant S as setup.sh / setup.ps1
  participant D as docker compose -p p2p-volunteer
  participant G as Gateway admin API
  V->>R: load_options(dir)
  R->>C: Catalog::from_json
  R-->>V: the checked list
  V->>R: import_join(path)
  R->>C: JoinFile::parse, write token 0600
  R-->>V: node choices (token as a file path)
  V->>R: run_setup(dir, request)
  R->>C: build_args (allow-lists, requires, confirmations)
  R->>S: spawn with the argument list (no shell)
  V->>R: compose(start|stop), status
  V->>R: issue_join(dir, hours, path)
  R->>C: issue (read the setup folder, parse back), write_new 0600
  R-->>V: gateway id, URL, expiry (never the token)
  V->>R: nodes(dir), set_approval(dir, peer id, approve, trust)
  R->>G: HTTPS 127.0.0.1:8080, stack CA only, admin key from secrets/
  R->>D: fixed arguments, our project only
```

| Part | File | Job |
|---|---|---|
| View logic | `src/model.ts` | Which controls a role shows, `requires` switches, the request, the `opens` list; no DOM, tested with `node --test` |
| View (React, since R1) | `src/main.tsx`, `src/App.tsx`, `src/pages/*.tsx`, `index.html` | Sidebar, pages and header; renders every value as React text; asks twice for each `opens` choice |
| View state and IPC | `src/state.tsx`, `src/ipc.ts`, `src/view.ts`, `src/theme.tsx` | Shared setup state; one typed wrapper per Rust command; pages per role, theme choice and result text (no DOM, tested with `node --test`) |
| Components and look | `src/components/ui/index.tsx`, `src/components/ui/confirm.tsx`, `src/styles.css` | Our own Button, Panel, Field, Select, Checkbox, Badge, Hint (Radix Tooltip) and a native `<dialog>` confirmation; Tailwind CSS 4 with light and dark colour tokens |
| Shell | `src-tauri/src/main.rs` | Fourteen commands: `load_options`, `current_setup`, `check_host`, `preview_command`, `import_join`, `issue_join`, `nodes`, `set_approval`, `keys`, `create_key`, `delete_key`, `run_setup`, `status`, `compose` |
| Settings | `src-tauri/tauri.conf.json`, `src-tauri/capabilities/default.json` | Window, CSP, no plugins ([configuration page](../configuration/desktop-app.md)) |

On Windows `run_setup` starts `setup.ps1` (which runs `setup.sh` in Git Bash); elsewhere `bash setup.sh`. Its output
reaches the window line by line while it runs (live setup log, added 2026-11-16): Rust reads both output streams,
masks each line and sends it over a Tauri channel that belongs to that one call; the view keeps the newest 400 lines.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| The webview runs programs or reads files | No Tauri plugin is enabled; the capability grants only `core:default`; only fourteen typed commands exist | CWE-78, NIST AC-6 |
| Injected script in the page | CSP `default-src 'self'`, no remote content, `freezePrototype`; React renders every value as text, and the app never uses `dangerouslySetInnerHTML` (checked by the UI smoke test with a node named `<img src=x onerror=...>`) | CWE-79, ASVS V14.4, V5.3.3 |
| A UI library breaks the CSP or loads remote content | Styles are one built file (Tailwind), fonts are the system's, icons are inline SVG (lucide); confirmations use the native `<dialog>` because Radix's dialog scroll lock injects a `<style>` element that `style-src 'self'` refuses; the UI smoke test fails on any CSP violation or request outside the app | ASVS V14.4, NIST SC-18 |
| A click approves or deletes by accident | The confirmation dialog's default is Cancel: Escape, closing or a second question answer no | NIST AC-3, AC-2 |
| A damaged stored theme value | The theme preference in `localStorage` is read through an allow-list (`system`, `light`, `dark`) | CWE-20 |
| A choice becomes a command or an option | `build_args` in Rust checks every value; programs get an argument list, never a shell string | CWE-20, CWE-78, CWE-88 |
| Something opens by accident | Every `opens` choice asks twice in the view, and Rust refuses it unconfirmed | NIST CM-7 |
| The token leaks | The join file is read in Rust; the token is written to a 0700 folder as a 0600 file and only its path reaches the page or setup | CWE-214, CWE-522, CWE-532 |
| A written join file leaks the token | Built in Rust from the setup folder; written new and owner-only, never over an existing file; the page gets the id, URL and expiry only; the view tells the operator to send it privately | CWE-522, CWE-532, CWE-59 |
| A node gets users' prompts by mistake | Approve asks first, naming the node and its claimed hardware, which become its limits; Revoke stops it at once. The admin key stays in Rust and goes only to 127.0.0.1 over TLS to the stack's CA | NIST AC-3, CWE-522 |
| An API key leaks | A new key goes from the gateway's answer into a new owner-only file in Rust; the page gets its id and name only; only user keys are made, the root key cannot be deleted | CWE-522, CWE-532, NIST AC-6 |
| An edited `.env` steers the form | Only seven fixed keys are read; each value must pass the options list's allow-list for that option and role or it is dropped; no secret is read | CWE-20, NIST SI-10 |
| The computer check reaches another machine or hangs | Ollama is asked only on a loopback address with a 2 s limit and a 4 KB answer cap; `docker version` has fixed arguments and is stopped after 15 s; only a short plain version string is kept | CWE-918, CWE-400, CWE-20 |
| Hostile node names | Node names and models are other people's claims: bounded in Rust, shown with `textContent` | CWE-79 |
| Secrets in shown output | Output is cut to 64 KB and long key-like runs are replaced by `[hidden]`; the live log masks every line in Rust before it is sent, cuts lines at 4 KB and keeps 400 lines in the view | CWE-532, CWE-400 |
| Other containers are touched | Docker calls are fixed to `docker compose -p p2p-volunteer`; actions are `up -d --wait` and `stop` only, never `down -v` | NIST AC-6 |
| A wrong folder runs a different script | The folder must be absolute and hold `setup.sh` and `options.json`; it is resolved once | CWE-73 |
| The dev server is reachable from the LAN | Vite listens on 127.0.0.1 only | NIST SC-7 |

This follows the project's standards; it is not a compliance claim. Signed installers and updates come with step 8.

## 4. How to use it

```bash
cd P2P-AI-Desktop/app
npm ci                 # from the lockfile
npm test               # view logic tests
npm run tauri dev      # opens the window (needs Rust; on Linux also webkit2gtk 4.1)
npm run tauri build    # an installer for this platform
```

In the window: type the full path of `deploy/volunteer` and press **Open**; pick the role; for **Node**, type the join
file's path and press **Import**; change settings (hover for hints); **Show command** previews the exact setup
command; **Set up** runs it and shows its log as it goes; then **Start**, **Status**, **Stop**. See [commands/desktop-app.md](../commands/desktop-app.md).

**Check this computer.** When the window opens, and again on every Open, a line above the settings says whether
Docker is running (and its version) and whether an Ollama answers on this computer. Docker is required; a node uses
a local Ollama first and otherwise gets the bundled one. The check runs `docker version` (stopped after 15 s) and asks
`http://127.0.0.1:11434/api/version` (2 s); it changes nothing.

**Open an existing setup.** When the folder already has a setup (its `.env`), Open fills the form with that setup's
role, node name, gateway id, public host, models, hardware profile and (for a node) gateway address and pin, read
back from `.env`. Change what you need, tick **Replace the existing setup files** and press **Set up**. A node must
import its join file again (the token is never read back). Other settings show their defaults.

**Gateway view: join files.** With the Gateway or Node and gateway role, after Set up and Start, the **Join files for
volunteers** box writes one file per volunteer: type where to save it (a new name, for example
`C:\Users\you\Documents\alice.p2pjoin`), how many hours it stays valid (1 to 720, default 24), and press **Write
join file**. Send it over a private channel; the volunteer imports it in the Node view. New nodes still wait for your
approval ([node approval](node-approval.md)).

**Gateway view: API keys.** Each person who sends prompts needs a key. In **API keys for people** type a name,
optionally a monthly token cap and the least trusted nodes their prompts may reach, and where to save the key file
(a new name, for example `C:\Users\you\Documents\alice.key`), then press **Make key**. Send the file privately; the
window never shows the key. **Refresh** lists every key with this month's tokens and requests; **Delete** asks once
and cuts that person off at once (their projects and files stay on the gateway).

**Gateway view: nodes.** Press **Refresh** in the **Nodes** box to list the nodes attached to your gateway: name
(hover for the peer id), claimed hardware, loaded models and state. **Approve** asks once, then lets the node receive
work with its current claims as limits and the trust level picked above the list; **Revoke** stops it at once.

## 5. Dependencies

| Name | Version | Purpose | CVE check (2026-11-15) |
|---|---|---|---|
| tauri / tauri-build (Rust) | 2.12.5 / 2.7.4 | window and IPC | OSV.dev: none for tauri; 420 locked crates checked, see below |
| @tauri-apps/api, @tauri-apps/cli (npm) | 2.12.4 | IPC from the view; build tool | `npm audit`: 0 vulnerabilities |
| typescript | 7.0.2 | type check (dev) | `npm audit`: 0 |
| vite | 8.3.8 | builds the view (dev) | `npm audit`: 0 |
| @types/node | 22.20.5 | types for the tests (dev) | `npm audit`: 0 |
| react, react-dom | 19.3.1 | the view (R1, 2026-11-16) | `npm audit` 2026-11-16: 0 vulnerabilities; released 2026-10-14 |
| @radix-ui/react-tooltip | 1.4.1 | hover hints (positioning, focus, Escape) | `npm audit` 2026-11-16: 0; released 2026-10-12 |
| lucide-react | 1.66.0 | icons as inline SVG | `npm audit` 2026-11-16: 0; 1.66.0 (2026-10-31) chosen over the newest 1.73.0 (2 days old) |
| tailwindcss, @tailwindcss/vite | 4.3.4 | styles, built into one CSS file (dev) | `npm audit` 2026-11-16: 0; 4.3.4 (2026-11-02) chosen over 4.3.5 (10 days old) |
| @types/react, @types/react-dom | 19.3.0 | types (dev) | `npm audit` 2026-11-16: 0 |

JSX is compiled by Vite's own Oxc transform, so `@vitejs/plugin-react` is not used (one dependency fewer; no Fast Refresh in dev).

**Known advisories (accepted risk, Linux builds only):** Tauri's Linux GTK 3 stack locks `glib` 0.18.5
(RUSTSEC-2024-0429, an unsound `VariantStrIter` iterator, fixed in glib 0.20, which the GTK 3 bindings cannot use) and
`proc-macro-error` 1.0.4 (RUSTSEC-2024-0370, unmaintained, used at build time). The app never calls
`VariantStrIter`. CI's `cargo audit` ignores exactly these two, and [SECURITY-LOG](../SECURITY-LOG.md) records it.

## 6. Limitations and known risks

* React redesign R1: Home, Activity, Files and history, Models, Network, Security and Containers and logs are placeholders until R2 and later; the mockup's numbers are not shown because the node and gateway do not report them yet (plan section 4). The Tauri window of the React view has not yet been opened on the PC.
* Every result now appears in the message bar at the top of the page, and setup and Docker output in the live log on Setup (the first view used one output box for both).
* Gateway view, phase 2: join files, node approval and API keys (with this month's use) are in the window; changing an existing key's limits, admin keys, usage history and the audit log are not yet. Approval uses the node's current claims as limits; custom limits need the admin API directly.
* Every join file carries the gateway's one shared enrollment token until the gateway has per-node tokens; node approval stays on, so a leaked file cannot add a working node by itself.
* Folder and join file are typed as paths; a file picker needs the dialog plugin, left out for now to keep no plugins.
* The live setup log shows the newest 400 lines while setup runs; Start (`up -d --wait`) still shows its output only at the end. The masking also hides long Compose container names (for example a setup probe's), which are shaped like keys.
* The pin and key in a join file are not yet checked against the live gateway before saving (plan section 7).
* The Tauri shell is not compiled in the cloud (no webkit2gtk); it builds on Windows (below). The window has not yet been opened and tried by a person.
* No installer yet: `npm run tauri build` makes one, unsigned until step 8.

## 7. Troubleshooting

| Message | Fix |
|---|---|
| `choose the deploy/volunteer folder of a P2P-AI release` | Type the full path of the folder that has `setup.sh` and `options.json` |
| `Docker was not found` | Install and start Docker Desktop |
| `<id>: confirm this choice first` | Press the button again and answer both questions |
| `setup.ps1: Git Bash was not found` (Windows) | `winget install --id Git.Git -e` |
| `Join-Path : Cannot process argument because the value of argument "drive" is null` after Set up (Windows) | An app from before 2026-11-16 passed setup.ps1 a `\\?\D:\...` path; update the app |
| The window shows "Hmmm... can't reach this page, 127.0.0.1 refused to connect" | The binary was built with plain `cargo build --release`, so it looks for the dev server. Build it with `npm run release` instead ([commands](../commands/desktop-app.md)); newer shells refuse to compile that way |

## 8. Test evidence

* React redesign R1 (cloud, 2026-11-16): type check, 10 view tests, build, `npm audit` ([run](../../HistoryTest/runs/2026-11-16_162202Z_desktop_80a7335/RUN.md)), and the UI smoke test, 20 of 20 in light and dark under the app's CSP with a mocked IPC layer, with screenshots ([run](../../HistoryTest/runs/2026-11-16_162218Z_desktop_80a7335/RUN.md)). On the PC (2026-11-16): full build with every check and the release exe ([run](../../HistoryTest/runs/2026-11-16_162414Z_desktop_93ba9bd/RUN.md)), and the real window checked path by path, 7 of 7 ([run](../../HistoryTest/runs/2026-11-16_164000Z_desktop_93ba9bd/RUN.md)).
* Open an existing setup: [2026-11-16_075154Z_desktop_29da40f](../../HistoryTest/runs/2026-11-16_075154Z_desktop_29da40f/RUN.md), **pass**: the form switched to the setup's role (Gateway) and showed its public host; Show command matched. Cloud: [2026-11-16_075155Z_desktop_29da40f](../../HistoryTest/runs/2026-11-16_075155Z_desktop_29da40f/RUN.md).
* Check this computer: [2026-11-16_144948Z_desktop_e7d43f8](../../HistoryTest/runs/2026-11-16_144948Z_desktop_e7d43f8/RUN.md), **pass**: the line read Docker 29.9.2 and Ollama 0.40.16, as `docker version` and `/api/version` said. Cloud: [2026-11-16_144953Z_desktop_e7d43f8](../../HistoryTest/runs/2026-11-16_144953Z_desktop_e7d43f8/RUN.md).
* Live setup log: [2026-11-16_070951Z_desktop_fdc4338](../../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338/RUN.md), **pass**. Set up was pressed in the window on Windows for the first time: it failed at once (a `\\?\` path for setup.ps1), was fixed, then ran with its log streaming in and following the newest line, without a console window, exit 0. Cloud: [2026-11-16_070951Z_desktop_fdc4338-2](../../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338-2/RUN.md).
* Gateway view, API keys: [2026-11-16_062723Z_desktop_91738de](../../HistoryTest/runs/2026-11-16_062723Z_desktop_91738de/RUN.md), **pass**. On the PC, against a real gateway: a key made in the window worked (HTTP 200), was listed with its cap and trust level, and after Delete was refused (401); an existing file name was refused without making a key. Core and view: [2026-11-16_062728Z_desktop_a6fbd52](../../HistoryTest/runs/2026-11-16_062728Z_desktop_a6fbd52/RUN.md).
* Gateway view, node approval: [2026-11-16_025900Z_desktop_805747e](../../HistoryTest/runs/2026-11-16_025900Z_desktop_805747e/RUN.md), **pass**. On the PC, a node with a mock Ollama joined a real gateway over the LAN. In the window it was listed as waiting, approved after the confirmation (then routed), and revoked. Core tests: [2026-11-16_030212Z_desktop_805747e](../../HistoryTest/runs/2026-11-16_030212Z_desktop_805747e/RUN.md).
* Gateway view, join files: [2026-11-16_024900Z_desktop_5a1cb4b](../../HistoryTest/runs/2026-11-16_024900Z_desktop_5a1cb4b/RUN.md) partial. A real gateway on the PC; the file written in the window matched the gateway's own pin, key, token and CA, and importing it in the Node view filled every join setting. One view bug: hidden sections still showed. Fixed and checked in [2026-11-16_025700Z_desktop_a5008be](../../HistoryTest/runs/2026-11-16_025700Z_desktop_a5008be/RUN.md), **pass**.
* [2026-11-15_213500Z_desktop_5f06881](../../HistoryTest/runs/2026-11-15_213500Z_desktop_5f06881/RUN.md): **pass**. First use of the window on the PC after two fixes ([212700Z](../../HistoryTest/runs/2026-11-15_212700Z_desktop_200686a/RUN.md) fail: dev-server window; [212900Z](../../HistoryTest/runs/2026-11-15_212900Z_desktop_1180e96/RUN.md) partial).
* [2026-11-15_174208Z_desktop_852d893](../../HistoryTest/runs/2026-11-15_174208Z_desktop_852d893/RUN.md): **partial**. Type check, 6 view tests, build, `npm audit`, and the core's 13 tests
  all passed. The Tauri shell was not compiled.
* Windows PC builds (Rust 1.99.1 MSVC, Visual Studio 2026, WebView2 157):
  [2026-11-15_174441Z_desktop_210c71f](../../HistoryTest/runs/2026-11-15_174441Z_desktop_210c71f/RUN.md) **fail** (no
  `icon.ico`), [2026-11-15_175419Z_desktop_cd8828d](../../HistoryTest/runs/2026-11-15_175419Z_desktop_cd8828d/RUN.md)
  partial (one clippy finding), [2026-11-15_175837Z_desktop_200686a](../../HistoryTest/runs/2026-11-15_175837Z_desktop_200686a/RUN.md) **pass**: view checks, clippy with
  warnings as errors, shell tests 2 of 2, release build `p2p-desktop.exe` (10.7 MB), core 13 of 13.

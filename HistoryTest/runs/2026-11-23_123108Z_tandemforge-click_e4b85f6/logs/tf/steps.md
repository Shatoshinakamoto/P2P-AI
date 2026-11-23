# TandemForge desktop click-through

* Repo: Shatoshinakamoto/TandemForge, `origin/main` fetched into `tf-ws` and detached at
  `e4b85f6602320d47f2e754972e2d9c394cab5a49` ("Create CLAUDE.MD"); its parent `ad791d8` is PR #172
  ("P2P-AI account sign-in (A3); Windows sandbox for mission checks; model-speed benchmark").
* Driven through WebView2 CDP (port 9302, set for the app process only) with Playwright `connectOverCDP`.
* Backend: `packages/python/server.py` from `tf-ws`, run with the existing venv `tf-ws-venv` (Python 3.14.10) on
  `127.0.0.1:8766` with a **scratch database** (`click-data/tf/orchestrator.db`), demo seeding off and a per-run API
  token; the app attached to it with `TANDEMFORGE_BACKEND_URL` / `TANDEMFORGE_API_TOKEN` so the person's own
  TandemForge data was not touched. Logs: `backend.log` (user path redacted), `tandemforge.log`.
* Console (`console.log`, release app): **no** console errors, warnings, page errors or failed requests.
* Times: `../times.txt` (UTC).

| # | Step | Expected | Result | Evidence |
|---|---|---|---|---|
| 1 | Build `main` as is (`npm ci`, `npx tauri build --debug --no-bundle`) | Builds | **FAIL (bug 1)**: `tsc` stops in `beforeBuildCommand`, 21 errors, e.g. `src/components/AccountsPanel.tsx(21,3): error TS2305: Module '"@/api"' has no exported member 'cancelAccountSignIn'.` and `src/pages/Gateways.tsx(95,9): error TS2339: Property 'account_home' does not exist on type 'GatewayConnection'.` | build.log |
| 1a | Local fix only (not pushed, reverted afterwards): add PR #172's missing `api.ts` part (account types and calls, `account_*` fields) | Builds | pass, debug and release | local-fix-api-ts.diff, pr172-api-ts-missing.patch, build-localfix.log, build-release-localfix.log |
| 1b | Debug exe against the backend | UI talks to backend | **fail (by design, bug 4)**: debug builds expect the Vite dev server; the bundled page calls `/api` on `tauri.localhost`: "Unable to load projects — Unexpected token '<', "<!DOCTYPE "... is not valid JSON", "Backend unreachable" | 00-debug-exe-backend-unreachable.png, console-debug-exe.log |
| 2 | Release exe (`npx tauri build --no-bundle`) launch | Window, backend online | **pass**: "Backend online", Getting started 1 of 4 (Ollama reachable) | 01-launch.png |
| 3 | Every sidebar page: Overview, Projects, Task Center, Workspaces, AI Chat, Model Registry, Agent Clusters, Auto Pilot, Cluster Rooms, P2P-AI node, P2P-AI gateways, Auto Improve, Auto Train, MCP Toolkits, Approvals, Diagnostics, Settings | Opens without errors | **pass**: all 17 open, no error text, no console errors | 02-… to 18-page-settings.png |
| 4 | P2P-AI gateways: P2P-AI accounts panel | Shown | **pass**: "P2P-AI accounts", "Account service address", **Sign in** | 20-gateways-accounts.png |
| 5 | Auto Pilot: "Mission checks run in the OS sandbox" | Shown | **pass**: "Mission checks run in the OS sandbox: only the project folder is writable, no network." on the Missions list, with the "Sandbox for mission checks" switch; API `/api/autopilot/check-sandbox` = `{"enabled":true,"available":true,"active":true,"mode":"os-sandbox","platform":"win32"}`. It appears 3+ s after the list (first screenshot taken before it loaded) | 21a-…, 21b-autopilot-missions-sandbox.png |
| 6 | P2P-AI node: single "Serve work from the P2P-AI master gateway" switch | One switch | **pass**: one switch, on by default, next to "Serve prompts from the public network" (off) | 22-node-master-switch.png |
| 7 | Add test project `tf-click-proj` (calc.py + test_calc.py) by typed path | Registered | **pass**: "1 of 1 projects, click-proj" | 25-project-added.png |
| 8 | AI Chat, project click-proj, `qwen2.5-coder:7b` | Answer | **pass**: "5" to "what is 2 + 3?", "Answered by qwen2.5-coder:7b · 222 tokens/s" (15 s incl. load). 24a is **invalid**: my driver first sent the Windows `PROMPT` variable (`$P$G`) by mistake; the model still answered (with a get_git_status tool call) | 24-chat-answer.png, 24a-chat-test-input-mistake.png |
| 9 | Auto Pilot > New mission > Skip scoping > "Find checks in the project" | Finds pytest | **fail (bug 3)**: "No test, lint, type-check or build commands were found. Add one by hand." for a folder with `test_calc.py` (no pyproject/pytest.ini) | 27-mission-checks.png, 28-checks-found.png, 28-find-checks-none-found.png |
| 10 | Add check `unit-tests` (Test framework, pytest), **Try these checks**, approve | Runs once in the OS sandbox, passes | **pass**: approval dialog "Run these commands on this computer? … `python.exe -m pytest -q` · Approve and run 1"; result "Passed in 8.3 s", "1 passed, 1 warning", "1 of 1 checks passed". Sandbox: `tandemforge.log` "mission checks: OS sandbox", "Trying 1 check(s) for click-proj", "check sandbox: a tool folder could not be shared and is left out: bin", "Check trial 373395b1: unit-tests passed in 8330 ms (exit 0)" | 29-check-added.png, 30-check-trial-approval.png, 31-…, 32-check-trial-result.png |
| 11 | Close app, stop backend | Nothing left | **pass** | — |

## Bugs

1. **main does not build (PR #172 squash lost `apps/desktop/src/api.ts`).** The squash commit `ad791d8` has
   `AccountsPanel.tsx`, `Gateways.tsx` and locale changes but not the `api.ts` part of the PR branch
   (`origin/claude/project-thread-w0i40c`, commit `2afa99f`): `AccountHome`, `AccountSignIn`, `Accounts`,
   `getAccounts`, `startAccountSignIn`, `cancelAccountSignIn`, `changeAccountPassword`, `signOutAccount`,
   `setConnectionAccount`, and `GatewayConnection.account_home/account_audience/account_signed_in`. `npm run build`
   (tsc) fails with 21 errors, so no installer or app can be built from main. Fix: add that 61-line block
   (`local-fix-api-ts.diff`). The backend routes (`/api/p2pai/accounts…`) are already on main.
2. **The OS sandbox does not let pytest write in the project folder.** The trial passed, but pytest warned:
   `PytestCacheWarning: could not create cache path D:\p2p-ai-ci\tf-click-proj\.pytest_cache\v\cache\nodeids: [WinError 5] Access is denied: 'D:\\p2p-ai-ci\\tf-click-proj\\pytest-cache-files-eqpqgplq'`
   and an empty `pytest-cache-files-eqpqgplq` folder was left in the project. That contradicts "only the project
   folder is writable" (a folder created inside the sandbox could not then be used or renamed). (`__pycache__` was
   written.) Also logged: "a tool folder could not be shared and is left out: bin".
3. **"Find checks in the project" misses a plain pytest project** (test_*.py files without pyproject.toml /
   pytest.ini / CI workflow), and the step's empty default row disappears, leaving "Add at least one check".
4. **A `tauri build --debug` exe cannot reach the backend** (it loads the bundled page; `/api` calls go to
   `tauri.localhost` and return HTML). Debug builds are made for `tauri dev`; worth a clear message instead of
   "Backend unreachable", or a note in docs/desktop-build.md.
5. **docs/desktop-build.md is out of date**: it shows `.\scripts\build-desktop.ps1 -Configuration debug`, but the
   script's switch is `-DebugBuild` (params: `-OutputDir -Bundles -NoSidecar -SkipNpmInstall -DebugBuild`).
6. Backend log has one asyncio `ConnectionResetError: [WinError 10054]` traceback in
   `_ProactorBasePipeTransport._call_connection_lost` (Windows proactor noise when a client drops; harmless but noisy).
7. With the gateways page and node page open the app worked, but the IDE (run 2) did not see this TandemForge
   ("not running … or no app is connected"); expected here because no app was paired and the backend was on a test port.

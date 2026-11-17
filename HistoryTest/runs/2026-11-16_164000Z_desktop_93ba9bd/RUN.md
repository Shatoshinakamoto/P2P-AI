# 2026-11-16_164000Z_desktop_93ba9bd — Desktop app R1: real window checked on the PC

- **Date (UTC) / duration:** 2026-11-16T16:40:00Z / not recorded
- **Requested by / task or thread:** desktop redesign R1 thread
- **Commit / branch / PR:** 93ba9bd0 / 512
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

The release exe from the dk7 build, opened on the Windows PC, to see the React view in the real WebView2 window under the real CSP and try the main paths.

## How it was run

Launched D:\p2p-ai-ci\dk7\target\release\p2p-desktop.exe and drove it with screen control: Docker and Ollama line; Open with a folder that lacks setup.sh; Open with D:\p2p-ai-ci\dk7\deploy\volunteer (an existing gateway test setup); Show command; Nodes page; API keys page; theme switch to light; role switch to Node. Nothing was set up, started, approved or deleted.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `screenshots of the app window taken by screen control, 2026-11-16 ~16:40Z` on 2026-11-16T21:42:26Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

7 of 7 checks as expected: (1) window opens in dark theme with the host line 'Docker 29.9.2 is running, Ollama 0.40.16 ...'; (2) a folder without setup.sh is refused with the plain error and the chip stays 'No setup folder open'; (3) the setup folder opens, the role follows the saved setup (Gateway), the choices and the 'already has a setup' notice show, the chip turns green; (4) Show command prints setup.sh --role gateway --public-host gw7.example.test; (5) Nodes page shows join file and nodes panels; (6) API keys page renders, light theme applies; (7) Node role hides the gateway pages and lands on Home.

passed 7, failed 0, skipped not counted.

## Failures and analysis

None. Small finding for R2: Home's 'Running now' box shows the shared log, so after Show command it shows the command instead of container status until Status is pressed.

## Verdict: pass

every path behaved as before, in the new look

## How to reproduce

Build as in the dk7 run, start the exe, repeat the steps in How.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots/01-setup-dark-start.jpg`: other evidence
- `artifacts/shots/02-open-wrong-folder-refused.jpg`: other evidence
- `artifacts/shots/03-open-setup-folder.jpg`: other evidence
- `artifacts/shots/04-show-command.jpg`: other evidence
- `artifacts/shots/05-nodes.jpg`: other evidence
- `artifacts/shots/06-keys-light.jpg`: other evidence
- `artifacts/shots/07-node-role-home.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_164000Z_desktop_93ba9bd`

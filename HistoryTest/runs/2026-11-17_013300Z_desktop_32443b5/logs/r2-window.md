# R2 real window check, Windows PC, 2026-11-17 ~01:33Z

Build: D:\p2p-ai-ci\dk10\target\release\p2p-desktop.exe (commit 32443b5b, run 2026-11-17_004554Z_desktop_32443b5).
Setup folder: the dk7 test copy of deploy/volunteer, role Gateway (gateway id volunteer-gw). Pheonix was on a break; the
window was opened on the main desktop and closed at the end.

| # | Step | Result |
|---|---|---|
| 1 | Window opens; Docker 29.x and Ollama 0.40.x line; sidebar with all pages scrolls on its own | pass |
| 2 | Open the setup folder: role switches to Gateway, choices read back from .env | pass |
| 3 | Home before Start: 0 of 0 containers | pass |
| 4 | Header Start: "Started", gateway container up and healthy | pass |
| 5 | Home after Start still said 0 of 0 until Refresh | FINDING 1 (fixed in 02be839e: Home reloads after Start/Stop) |
| 6 | Gateway overview: version 1.0.0, routing climb, 0 of 0 nodes, empty chart, no keys | pass |
| 7 | Live jobs, Toolkit calls, Model catalog: empty states from the real gateway | pass |
| 8 | Missions: "Missions are off" (gateway answers 503) | pass |
| 9 | Federation: "Not linked" (all parts 404) | pass |
| 10 | Experimental: three features shown off | pass |
| 11 | Gateway settings: 172 settings from the real schema | pass |
| 12 | Check a change ip_rate_rps=-1: the gateway's rule refuses it (must be at least 0.1) | pass |
| 13 | Check a change admin_key=x: refused in Rust ("secrets are set in Setup"), nothing sent | pass |
| 14 | Why this node? for qwen3: needs about 4 GB, no candidates | pass |
| 15 | With no node at all it said "see the reasons below" above an empty list | FINDING 3 (fixed: says no node is registered) |
| 16 | Page header: the Dark button wrapped to a second line under long page descriptions | FINDING 2 (fixed: title block takes the free width) |
| 17 | Audit log: the explain and validate calls listed as admin changes with key admin-root | pass (note: the gateway records every admin POST, dry runs included) |
| 18 | Containers and logs: gateway row, newest 46 log lines, masked keys | pass |
| 19 | Dark theme on a gateway page | pass |
| 20 | Header Stop: "Stopped" (clicked when aiming at the wrapped theme button, see finding 2) | pass |
| 21 | Window closed | pass |

Incident: typing text into the folder box first went through the clipboard, which this session may not write, so the
person's own clipboard text was pasted into the box instead. It was cleared at once; the app's Open refused it as not a
setup folder; it was not saved, logged or sent anywhere. All later text was typed key by key. Its content is not
recorded here (CWE-200).

Two command windows from timed-out read-only commands (findstr) were left open and were ended with taskkill.

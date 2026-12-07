# Desktop: task boards panel (NR-11)

## 1. Overview

A gateway with `GATEWAY_FABRIC_BOARDS=local|shared` keeps CRDT task boards ([sync fabric](sync-fabric.md)). Foreman
grants claim tasks from them ([foreman run grants](foreman-run-grants.md)), and on a shared board other
Dev-Orchestrators see the same tasks through the hub. Until now the boards were only reachable with `curl`. The desktop
app's Gateway view now has a read-only **Task boards** panel: the list of boards with their sharing, task count and
last change or sync, and one chosen board's tasks with their fields.

## 2. How it works

```mermaid
flowchart LR
  View[Boards.tsx panel] -- ipc fabricBoards(dir, name) --> Cmd[Tauri command fabric_boards]
  Cmd -- admin key from the setup's secrets --> Core[core boards.rs]
  Core -- GET /v1/admin/fabric/boards and /{name}, TLS to the stack's own CA --> GW[Go gateway fabric_boards.go]
```

* `P2P-AI-Desktop/core/src/boards.rs`: `Admin::fabric_boards()` and `Admin::fabric_board(name)` read the two admin
  routes and parse them into fixed types (`BoardList`, `Board`), dropping and cleaning anything malformed.
* `P2P-AI-Desktop/app/src-tauri/src/main.rs`: command `fabric_boards {dir, name}` returns the list and, when `name` is
  not empty, that board. A 404 (boards off) becomes the message "task boards are off on this gateway".
* `P2P-AI-Desktop/app/src/components/Boards.tsx`: Refresh boards loads the list; clicking a board loads its tasks. Columns:
  task id, title, status, assignee, and every other field under "Other".
* The panel sits on the Gateway page under the join files and the Dev-Orchestrator slot board.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Board text from other gateways or from models runs as markup | Rust strips control characters and cuts every string (values 2000 characters); React renders text only, never HTML or links | CWE-79, CWE-117, OWASP LLM01 |
| A hostile name reaches the request path | The name must match the gateway's own allow-list `^[a-z0-9][a-z0-9._-]{0,63}$` before any request; the panel only offers names the gateway listed | CWE-22, CWE-20 |
| A damaged or huge answer | At most 64 boards, 4,096 tasks, 32 fields per task; field names must be short lowercase words; counters clamped; the admin client caps the body size | CWE-400, CWE-770 |
| The admin key reaches the webview | The key is read and used in Rust only; the webview gets typed data | CWE-522 |
| Interception | Loopback TLS to the stack's own CA, no proxy (crate `admin`) | NIST SC-8, CWE-295 |
| Unintended edits | Read-only: the panel has no edit, share or delete action | NIST AC-6 |

Not a formal compliance assessment.

## 4. How to use it

1. Set `GATEWAY_FABRIC_BOARDS=local` (or `shared` on a federation) in the gateway settings and restart the stack.
2. Create a board with the admin API, for example
   `curl -H "Authorization: Bearer $ADMIN" -d '{"op":"add","task":"readme","field":"title","value":"Write the README"}' https://127.0.0.1:8080/v1/admin/fabric/boards/roadmap`.
3. In the desktop app open the Gateway page, find **Task boards** and press **Refresh boards**, then click a board.

## 5. Dependencies

No new dependency: serde / serde_json in the core crate, React 19.3.1 and the app's own UI components.

## 6. Limitations and known risks

* Read-only by design; edits stay on the admin API (or a later step).
* The Tauri shell cannot be compiled in the cloud (no WebKitGTK there); the core, the view build, `tsc` and `rustfmt`
  pass in the cloud, and the Tauri build plus a click-through wait for the next full PC run.

## 7. Troubleshooting

| Message | Meaning |
|---|---|
| task boards are off on this gateway (GATEWAY_FABRIC_BOARDS) | Set the switch to `local` or `shared` and restart |
| the gateway's answer could not be read | The gateway answered something that is not the boards shape (an older gateway?) |
| 503 boards_unavailable (in the gateway log) | The boards file could not be read; the gateway fails closed until it is fixed |

## 8. Test evidence

UI smoke (`app/tests/ui-smoke.mjs`, 2026-12-07): "Gateway: Task boards list and one board, read-only; board text stays text" in both colour schemes.

`P2P-AI-Desktop/core/tests/fabric_boards.rs` (5 tests: list parsed into fixed types with hostile names dropped and
control characters removed; unknown mode shown as unknown; tasks without id, bad field names and long values handled;
bad name or shape refused; name allow-list). Cloud runs: `HistoryTest/runs/2026-12-07_081319Z_gateway_f2dc16b` (desktop core 184/184, gateway suite pass) and `HistoryTest/runs/2026-12-07_081319Z_desktop_f2dc16b` (tsc and build pass; ui-smoke partial, its failures are the same ones main has).

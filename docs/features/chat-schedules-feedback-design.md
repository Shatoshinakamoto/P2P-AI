# Scheduled prompts and shared ratings for the chat app (design, ADR-059)

Status: **proposed** (2026-12-07). Docs only; nothing here is built. It is the gateway part of the P2P-AI-Private chat
frontend phase PRV-23l (plan items H1 "scheduled prompts and recurring tasks with results in a chat" and C8 "share
thumbs ratings, opt-in"). Building starts after the maintainer approves this page and [ADR-059](../DECISIONS.md) and
answers the choices in section 9. Until then the recommended answer is shown as the planned behaviour.

## 1. Overview

Two things the chat app cannot do without the gateway:

* **Scheduled prompts (H1).** "Every weekday at 08:00, summarize the open issues", "every Monday, draft a status
  note". The browser is not running when the time comes, so the gateway must hold the prompt, run it at the time and
  keep the answer until the person opens the app. Chats themselves stay in the browser's encrypted vault (PRV-23a);
  the gateway never gets chat history.
* **Shared ratings (C8).** Thumbs up or down under an answer stay on the device today. An operator who wants to know
  which models answer well needs the ratings, but only from people who opted in, and without their text.

What it solves: recurring work without keeping a tab open, and model-quality signals for operators, with the same
privacy rules as the rest of the chat (text stays out of logs, nothing reaches volunteers unasked).

## 2. How it works

```mermaid
sequenceDiagram
  participant App as Chat app (browser)
  participant GW as Go gateway
  participant N as Node (trusted by default)
  App->>GW: POST /v1/schedules {prompt, model, repeat, tz}
  GW->>GW: seal prompt (AES-256-GCM, key file), store owner-only
  loop every minute
    GW->>GW: due schedules? re-check key, caps, switch
    GW->>N: one chat completion (key's rights, trust floor)
    N-->>GW: answer
    GW->>GW: seal answer into the schedule's inbox (max 50)
  end
  App->>GW: GET /v1/schedules/{id}/results
  App->>App: copy into a local chat (encrypted vault)
  App->>GW: DELETE /v1/schedules/{id}/results/{rid}
```

### 2.1 Schedules (H1)

* **Off by default:** `GATEWAY_SCHEDULES=on` plus `GATEWAY_SCHEDULE_KEY_FILE` (32-byte AES-256-GCM key, its own file:
  not the connector or node key, NIST SP 800-57 key separation). Without the key file the gateway refuses to start
  with schedules on (fail closed).
* **What runs (S1):** one Ask prompt: the stored prompt, optional instructions, model and the chat's run settings
  (the same checked fields as `/v1/chat/completions`). No tools, no files, no agent run. Plan runs on a project are a
  later option; Auto never runs unattended.
* **Repeat (S3):** `hourly` (minute), `daily` (HH:MM), `weekdays` (HH:MM), `weekly` (days + HH:MM), in an IANA time
  zone the browser reports (Go `time/tzdata` embedded so every zone resolves the same way). Minimum gap 1 hour.
  `once_at` for a single future run. No cron strings.
* **Caps (fail closed, CWE-770):** 20 schedules per key, 1,000 per gateway, prompt + instructions 16 KiB, answer
  `num_predict` at most 4,096, inbox 50 answers or 2 MiB per schedule (oldest dropped first), answers kept 30 days,
  the key's monthly token cap applies, and a daily token cap per key for scheduled runs
  (`GATEWAY_SCHEDULE_TOKENS_PER_DAY`, default 200,000).
* **Every run re-checks** the key (revoked or expired key pauses the schedule), its model list and the switch
  (NIST AC-2, CWE-613). An admin kill switch pauses every schedule.
* **Missed runs:** after downtime a schedule runs at most once for all the times it missed, marked `late`; it never
  bursts. A run that fails is retried once after 5 minutes, then recorded as `failed` in the inbox.
* **Where it runs (S4):** unattended prompts go to trusted or private nodes by default (`trust: "trusted"`); the
  person can choose `own` (private nodes only) or, after a warning in the app, `any`.
* **Storage (S2):** one owner-only file per key under `GATEWAY_WORKSPACE_DIR/schedules/` (0600, atomic writes).
  Prompt, instructions and answers are sealed with AES-256-GCM, a random 96-bit nonce per seal and additional data =
  key id + schedule id + field name, so a sealed field cannot be moved to another key or schedule (CWE-311, CWE-354).
  Times, model name, repeat rule and counters are clear text for the scheduler.

### 2.2 Routes

| Route | Who | What |
|---|---|---|
| `POST /v1/schedules` | key holder | create; answers the schedule with `next_run` |
| `GET /v1/schedules` | key holder | own schedules (prompt included, unsealed for the owner) |
| `GET/PATCH/DELETE /v1/schedules/{id}` | owner | read, pause/resume/change, delete (also deletes the inbox) |
| `POST /v1/schedules/{id}/run` | owner | run now (counts toward the caps) |
| `GET /v1/schedules/{id}/results` | owner | the inbox, newest first, `?after=` for paging |
| `DELETE /v1/schedules/{id}/results/{rid}` | owner | remove one answer after the app saved it |
| `GET /v1/admin/schedules/stats` | admin | counts and states only, never prompt or answer text |
| `POST /v1/admin/schedules/pause-all` | admin | kill switch |

Another key's schedule answers 404 (not 403), so ids cannot be probed (CWE-639).

### 2.3 Ratings (C8)

* **Off by default:** `GATEWAY_FEEDBACK=on`; the app sends nothing until the person turns on "Share my ratings" in
  Environment (opt-in per browser, plan rule C8).
* `POST /v1/feedback {job, rating: "up"|"down", reason?}`: `job` must be a job of this key that finished in the last
  7 days (the gateway's job record, so ratings cannot be made up for other people's answers). `reason` is one of a
  closed list: `wrong`, `unhelpful`, `unsafe`, `slow`, `formatting`, `other` (S5: no free text). One rating per job;
  a second one replaces the first.
* Stored: job id, model, engine, node trust level, rating, reason, UTC day. Not stored: prompt, answer, key id (a
  salted hash per key is kept only to de-duplicate), node id. Kept 90 days.
* `GET /v1/admin/feedback/stats?model=&days=`: per model and engine: up, down, reasons, over days. Ratings never
  change node reputation or routing (S5); they are an operator signal only.

### 2.4 Chat app (P2P-AI-Private, after the gateway)

* **Schedules** view: "Schedule this prompt" from the composer (copies the draft, model, instructions and run
  settings), a repeat picker, the list with next run, Pause/Resume, Run now, Delete (second click).
* **Inbox:** new answers show a count on the rail chip; **Open in a chat** copies the answer into a new local chat in
  the encrypted vault, then deletes it on the gateway.
* The app says plainly that a scheduled prompt is stored on this gateway (sealed) and runs without the person.
* **Share my ratings** switch in Environment (off by default); a thumbs click then also sends `POST /v1/feedback`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Prompts or answers read from the gateway's disk | Sealed with AES-256-GCM, own key file, per-field additional data; files 0600, atomic writes | CWE-311, CWE-354, NIST SC-28, SP 800-38D |
| A schedule running after its key is revoked | Every run re-checks the key, model list, switch and caps; paused otherwise | NIST AC-2, CWE-613 |
| Runaway cost or load | Per key and per gateway counts, 1 hour minimum gap, daily token cap, answer length cap, no burst after downtime | CWE-770, CWE-400 |
| Unattended prompts on strangers' computers | Trusted or private nodes by default; `any` only after a warning | NIST AC-4, CWE-359 |
| Unattended changes | Ask prompts only: no tools, no files; Auto never unattended | OWASP LLM06, NIST AC-6 |
| Reading or probing another key's schedules | Owner check on every route; unknown or foreign ids answer 404 | CWE-639, OWASP API1 |
| Prompt text in logs | Logs and admin stats carry ids, counts and states only | CWE-532, NIST AU-9 |
| Fake or flooding ratings | Only the key's own finished jobs, one rating per job, 7-day window, rate limit per key | CWE-20, CWE-799 |
| Ratings revealing people | Opt-in; no text, no key id (salted hash only for de-duplication), no node id; 90-day retention | CWE-359, NIST PT-2 (privacy) |
| Ratings steering traffic | Ratings never change reputation or routing | NIST SI-10 hygiene |
| Time-zone tricks | Zone names from the embedded IANA database only; unknown names refused | CWE-20 |

Formal compliance needs an assessment; following these controls does not by itself make the gateway compliant.

## 4. How to use it (when built)

```sh
# Operator
head -c 32 /dev/urandom > /etc/p2p-ai/schedule.key && chmod 600 /etc/p2p-ai/schedule.key
export GATEWAY_SCHEDULES=on GATEWAY_SCHEDULE_KEY_FILE=/etc/p2p-ai/schedule.key
export GATEWAY_FEEDBACK=on            # optional
# Person (any HTTP client; the chat app does the same)
curl -sS -H "Authorization: Bearer $P2P_API_KEY" -H 'content-type: application/json' \
  -d '{"prompt":"Summarize what changed in Go this week.","model":"qwen2.5:7b","repeat":{"kind":"weekly","days":["mon"],"at":"08:00","tz":"America/New_York"}}' \
  https://gateway.example/v1/schedules
```

## 5. Dependencies

Go standard library only (`crypto/aes`, `crypto/cipher`, `time`, `time/tzdata`). No new third-party code; nothing
to check for CVEs beyond the Go toolchain (`govulncheck` runs with each build phase).

## 6. Limitations and known risks

* The gateway holds scheduled prompts and their answers (sealed). A gateway that is fully compromised while running
  can read them; the key file and the data must be on separate backups.
* Times are best effort to the minute; a busy network can delay a run.
* Answers wait on the gateway until the app saves them; a person who never opens the app loses them after 30 days.
* Ratings are a weak signal: a few people can sway a small model's numbers. They are shown with their counts.

## 7. Phases

| Phase | What | Repo |
|---|---|---|
| SF1 | Schedule store (sealed), routes, scheduler loop, caps, kill switch, audit lines | P2P-AI |
| SF2 | Feedback route, admin stats, retention | P2P-AI |
| SF3 | Chat app Schedules view, inbox, "Schedule this prompt", "Share my ratings" (PRV-23l part 2) | P2P-AI-Private |

## 8. Troubleshooting (planned messages)

* `schedules are off on this gateway`: the operator has not set `GATEWAY_SCHEDULES`.
* `too many schedules for this key`: delete one or ask the operator for a higher cap.
* `schedule paused: key no longer valid`: sign in with a valid key and resume.
* `ratings are off on this gateway`: the operator has not set `GATEWAY_FEEDBACK`; ratings stay on the device.

## 9. Choices (open; recommended answer applied meanwhile)

* **S1 what a schedule may run:** A) Ask prompts only (recommended); B) also read-only Plan runs on a project;
  C) also Auto (not recommended: unattended changes).
* **S2 how prompts and answers are stored:** A) sealed with their own key file (recommended); B) owner-only
  plain files.
* **S3 how times are written:** A) simple repeat rules with a time zone, minimum 1 hour (recommended); B) cron
  expressions.
* **S4 where unattended prompts run:** A) trusted or private nodes by default, `own` and `any` (after a warning) as
  options (recommended, same as connectors C2); B) the key's normal trust level.
* **S5 what a rating holds:** A) thumbs plus a reason from a closed list, operator signal only (recommended);
  B) also a short free-text comment; C) also feed public node reputation.

## 10. Sources

* P2P-AI-Private chat plan, items H1 and C8 (`docs/features/chat-frontend-plan.md`).
* Missions engine (ADR-022 slice X3): re-authorization each cycle and caps, reused here.
* Connector token store (ADR-058 CN1): sealing pattern reused with its own key.
* NIST SP 800-38D (GCM), SP 800-57 (key separation).

## 11. Test evidence

None yet (docs only). Each build phase archives its runs under `HistoryTest/runs/` and links them here.

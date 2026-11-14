# Experience store files (`GATEWAY_WORKSPACE_DIR/experience/`)

What the experimental experience store ([features/network-self-training.md](../features/network-self-training.md)
sections 2.1a and 2.1b) writes to disk. Nothing here is configuration. The files exist only while
`GATEWAY_EXPERIENCE=true`; they are development-stage data of an opt-in feature and no other part of the gateway reads
them, except the opt-in hint line of `GATEWAY_EXPERIENCE_HINTS` (feature section 2.1c, added 2026-11-14), which reads
this gateway's own records (never the foreign file) and raises a used record's `evidence.used` by one.

## Layout

| Path | Written by | Read by | Content |
|---|---|---|---|
| `experience/` | gateway start-up (0700) | gateway | the two files below |
| `experience/experience.json` | every change to this gateway's **own** records (0600, atomic: temp file, then rename) | the experience API; the sender side of sharing (`GATEWAY_EXPERIENCE_SHARE`) | `{version: 1, records: [record, ...]}` |
| `experience/foreign.json` | every `fed_experience` command that stored a record, and the admin delete of one origin (0600, atomic) | the experience API with `?origin=foreign` | the same shape; every record carries `gateway_id` |

## Record fields

| Field | Own records | Foreign records |
|---|---|---|
| `v` | `1` | `1` |
| `id` | SHA-256 (hex) of the canonical JSON of `v`, `kind`, `task_type`, `environment`, `model`, `body` | the same rule, computed by this gateway over what arrived |
| `gateway_id` | absent | the origin the hub stamped: `m-` and the first 12 hex characters of the sending member's id |
| `issued_at`, `expires_at` | first seen; last seen plus 90 days (Unix seconds) | first received; last received plus 90 days |
| `kind` | `route`, `recipe`, `antipattern`, `fact` | `route`, `recipe`, `antipattern` (a `fact` never travels) |
| `task_type` | `code`, `test`, `docs`, `research`, `tool_call` | the same menu |
| `environment` | the gateway's label of the node's platform record, at most 120 bytes, for example `linux debian 12 amd64 (image sandbox-debian12:dev)` | `family [distro] [version] arch` only, no image part, or absent |
| `model` | the run's model name | a model name, at most 120 characters, or absent |
| `body` | `{}` for a route, `{"tools": [...]}` for a recipe or antipattern (1 to 16 tool names), `{"text": "..."}` for a fact (at most 400 bytes) | `{}` or `{"tools": [...]}` with names from this gateway's tool registry |
| `evidence` | `seen`, `passed`, `failed`, `used`: counts this gateway measured | the last counts that origin claimed (replaced on every refresh, never added) |
| `origin_trust` | the lowest trust level of the work that produced the record | the claimed level, lowered to the level the hub approved the sender at |
| `sig` | absent | absent |

## Load checks (both files)

* A file that is not JSON, is larger than 64 MiB or has another `version` **stops start-up** (fail closed, CWE-636):
  the operator removes or repairs it on purpose.
* Every record is checked again on load. Own records: known kind and task type, a body, an `id` that matches the
  content, no duplicate. Foreign records: a hub-stamped `gateway_id`, the full wire check of section 2.1b (closed
  shape, label grammar, tool names from the registry), an `id` that matches, no duplicate per origin. A record that
  fails is dropped, so a hand-edited file cannot bring in a record of another shape.

## Caps

| File | Cap | What goes first |
|---|---|---|
| `experience.json` | `GATEWAY_EXPERIENCE_MAX_RECORDS` (default 5000) | expired records, then the lowest-evidence, oldest ones |
| `foreign.json` | the same number in total; a quarter of it, never less than 100, per origin | expired records, then the ones refreshed longest ago, whatever counts they claim |

Foreign records never count against, merge into or evict this gateway's own records.

## Who may change what

| Action | How | Who |
|---|---|---|
| add a fact | `POST /v1/experimental/experience` | admin key |
| delete one own record | `DELETE /v1/experimental/experience/{id}` | admin key |
| delete everything one origin sent | `DELETE /v1/experimental/experience/origin/{m-<12 hex>}` | admin key |
| stop receiving | `GATEWAY_EXPERIENCE_ACCEPT_TRUST=none` and a restart | operator |
| delete all foreign records | stop the gateway, remove `foreign.json`, start it | operator (the file is recreated empty) |
| delete all own records | stop the gateway, remove `experience.json`, start it | operator |

Do not edit the files while the gateway runs: it holds the records in memory and rewrites the file on the next change.

## Risks of misconfiguration

* **Readable by others.** The files hold no secrets and no project text, but they show which models and tools a
  gateway uses and how often tasks pass. Keep the directory owner-only (the gateway creates it 0700 and writes the
  files 0600).
* **Treating foreign records as measurements.** `foreign.json` holds other operators' claims. Nothing in the gateway
  acts on them in this version; a script or a later feature that reads the file must keep that distinction and must
  never copy `model` or `environment` text from it into a prompt (OWASP LLM01).
* **A shared workspace directory between gateways** would make two gateways rewrite each other's files. Each gateway
  needs its own `GATEWAY_WORKSPACE_DIR`.

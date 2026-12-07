# Gateway routing setup file (`GATEWAY_ROUTING_SETUP_FILE`)

Feature page: [features/gateway-routing-setup.md](../features/gateway-routing-setup.md) (ADR-039 M9/M10, 2026-12-07).

## Location, format, load order and reload

* **Environment variable** `GATEWAY_ROUTING_SETUP_FILE` (Go gateway). Empty (default) = feature off: `combo:` models
  are unknown models and the admin routes answer 404.
* **Format:** one JSON object, at most 64 KiB, UTF-8. Unknown fields are refused. JSON has no comments, so every key is
  documented here.
* **Load:** read once at start. A missing file means an empty setup (no combos) so the owner can `PUT` one later; a
  present but invalid file **stops the gateway at start** (fail closed).
* **Reload:** `PUT /v1/admin/routing/setup` (admin key) checks the body, writes the file atomically with mode 0600, and
  swaps the live setup without a restart. `POST /v1/admin/routing/setup/check` only checks. `GET` returns the live
  setup and its SHA-256 digest. Editing the file by hand takes effect at the next start.

| Env | Type | Default | Allowed | Required | Description | Security |
|---|---|---|---|---|---|---|
| `GATEWAY_ROUTING_SETUP_FILE` | path | (empty) | a writable file path | no | Turns on combos, `combo:auto`, the routing admin routes and the inject relay route | Holds routing policy; keep it 0600 and owned by the gateway user (CWE-732, NIST CM-6) |

## Keys

### Top level

| Key | Type | Default | Allowed | Required | Description |
|---|---|---|---|---|---|
| `version` | int | — | `1` | yes | File format version |
| `picker` | object | — | see below | yes | How `combo:auto` picks a combo |
| `ollama` | object | empty | pool, see below | no | Combos served by the Ollama pool |
| `nexus` | object | empty | pool, see below | no | Combos served by NEXUS nodes, plus Nexus-only options |
| `decider` | object | absent | see below | no | Local decision model for `picker.mode: decision` |

### Pool (`ollama`, `nexus`)

| Key | Type | Default | Allowed | Description | Security impact |
|---|---|---|---|---|---|
| `combos` | array | `[]` | at most 32 combos per pool; names unique across both pools | The combos | — |
| `pass_fields` | array of strings | `[]` | nexus only: `["nexus_inject"]` | Nexus-only request fields allowed through | Allow-list; anything else is stripped as before (CWE-20) |
| `inject_relay` | bool | `false` | nexus only; needs `nexus_inject` in `pass_fields` | Turns on the mid-prompt injection relay | Off by default; on lets clients add messages to their own running answer only |
| `allow_restart` | bool | `false` | nexus only | Lets injects reach restart-mode streams (Ollama model behind the NEXUS proxy, cancel and re-prompt) | Secure default `false`: restart changes the answer in a visible way |

### Combo

| Key | Type | Default | Allowed | Description | Security impact |
|---|---|---|---|---|---|
| `name` | string | — | `^[a-z0-9][a-z0-9-]{0,31}$`, not `auto` | Clients call it as `combo:<name>` | Allow-listed: safe in headers and logs (CWE-117) |
| `description` | string | `""` | ≤ 200 characters | Shown in dry runs and admin views | — |
| `models` | array | — | 1..8 names, `^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`, never a `combo:` name | Tried in order; fallback only before the first byte | Each model still checked against the key's scope (CWE-639) |
| `tiers` | array | all | `own`, `slot`, `standby` | Which nodes may serve: the owner's own nodes, enrolled slot nodes, standby/overflow nodes | Narrows only (NIST AC-4) |
| `max_requests_per_minute` | int | 0 (none) | 0..100000 | Combo-wide request budget | Rate limit (CWE-770) |
| `max_tokens_per_hour` | int | 0 (none) | 0..2^40 | Combo-wide token budget (prompt + answer) | Cost bound (NIST SC-5) |
| `rtk` | bool | `false` | — | Compress tool and system messages before sending | Changes model input; per combo |
| `rtk_max_tool_chars` | int | 8000 when `rtk` | 1000..200000 | Longest tool output kept before the middle is cut | — |

### Picker

| Key | Type | Default | Allowed | Description |
|---|---|---|---|---|
| `mode` | string | `rules` | `rules`, `nexus-first`, `decision` | `nexus-first` tries `nexus_combo` first, then the rules' answer; `decision` asks the decision model, then rules |
| `default` | string | — | a combo name | Used when no rule matches (required when any combo exists) |
| `nexus_combo` | string | `""` | a combo of the `nexus` pool | Required for `nexus-first` |
| `rules` | array | `[]` | at most 16 | First match wins |
| `rules[].has_tools` | bool | absent (any) | — | Match on whether the request carries tools |
| `rules[].min_prompt_tokens` / `max_prompt_tokens` | int | 0 (no bound) | ≥ 0 | Match on estimated prompt size |
| `rules[].combo` | string | — | a combo name | Combo chosen by the rule |

### Decider

| Key | Type | Default | Allowed | Description | Security impact |
|---|---|---|---|---|---|
| `url` | string | `http://127.0.0.1:11434` | http(s) on `127.0.0.1`, `::1` or `localhost`, no path | Ollama-compatible endpoint | Loopback only, no proxy, no redirects (CWE-918) |
| `models` | array | — | 1..4 model names | First installed one answers (O8: `pjev-2b` first) | Owner-installed models only |
| `confidence` | float | 0.9 | 0.5..1 | Under this the rules decide | Guards against weak answers |
| `timeout_ms` | int | 3000 | 100..30000 | One decision's time limit | Bounds added latency (CWE-400) |

No key holds a secret; the file needs no secrets manager.

## Annotated example (placeholders)

```json
{
  "version": 1,
  "picker": {
    "mode": "decision",
    "default": "chat",
    "rules": [
      {"has_tools": true, "combo": "coding"},
      {"min_prompt_tokens": 20000, "combo": "long"}
    ]
  },
  "ollama": {
    "combos": [
      {"name": "chat", "models": ["qwen3:8b", "llama3.2:3b"], "tiers": ["own", "slot"]},
      {"name": "coding", "models": ["qwen3-coder:30b", "qwen3:8b"], "rtk": true, "rtk_max_tool_chars": 12000,
       "max_requests_per_minute": 60}
    ]
  },
  "nexus": {
    "pass_fields": ["nexus_inject"],
    "inject_relay": true,
    "allow_restart": false,
    "combos": [
      {"name": "long", "models": ["nexus-ternary-7b"], "max_tokens_per_hour": 2000000}
    ]
  },
  "decider": {"models": ["pjev-2b"], "confidence": 0.9, "timeout_ms": 3000}
}
```

* `chat` only uses the owner's own and slot nodes, never standby ones.
* `coding` compresses tool output and is limited to 60 requests a minute.
* `long` runs on NEXUS nodes and allows mid-prompt injection (native mode only, since `allow_restart` is false).
* `combo:auto` asks `pjev-2b` on the local Ollama; with no answer it uses the rules, then `chat`.

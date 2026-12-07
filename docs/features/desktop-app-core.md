# Desktop app core: options list to setup command

**Added 2026-11-15** (restructure step 6, desktop app phase 1; [plan](../restructure/desktop-app.md),
[ADR-025](../DECISIONS.md)). Code: [`P2P-AI-Desktop/core`](../../P2P-AI-Desktop/core).

## 1. Overview

The desktop app is the front door to `deploy/volunteer` ([restructure section 7](../restructure/README.md#7-the-app-is-the-front-door-options-live-in-one-list)).
Every choice a person can make lives in one list, [`deploy/volunteer/options.json`](../files/volunteer-options.md).
This Rust crate is the part of the app that reads that list and turns the person's choices into the argument list
for [`setup.sh`](../commands/volunteer-setup.md). It has no window of its own. The Tauri shell, which comes next, draws
one control per entry and calls this crate, so every rule is in one tested place and not in the UI.

## 2. How it works

```mermaid
flowchart LR
  JSON[options.json] -->|Catalog::from_json: size cap, schema, anchored patterns| Cat[Catalog]
  UI[Webview choices] -->|Request: role, values, confirmed, force| B[build_args]
  Cat --> B
  B -->|Vec of separate arguments| Spawn[spawn setup.sh, no shell]
```

* `Catalog::from_json(text)` parses the list and checks it: schema `p2p-volunteer-options/1`, ids and flags of a fixed
  shape and unique, every pattern anchored (`^...$`) and compiling, choices, ranges and `requires` references present,
  every default valid under its own rules, and no default for a secret. Any problem refuses the whole list.
* `build_args(&catalog, &request)` returns `--role ROLE` followed by one flag (and value) for each option that differs
  from its default, in the list's order, plus `--force` when the app asked the person first.
  * Options the role does not offer are refused (`NotForRole`), as are unknown ids, including internal flags such as
    `force` or `no-probe` given as options (`UnknownOption`).
  * `choice` values must be one of the list's values, `number` values integers in `range`, `text` and `list` values must
    match their pattern and must not start with `-`, `file` and `secret` values must be absolute paths.
  * `requires` rules must hold (for example `apply-ollama-settings` is refused with `ollama: bundled`).
  * Every option with `opens` needs the person's second confirmation (`Request.confirmed`), or the result is
    `NeedsConfirmation`.
  * The enrollment token (`secret`) is passed only through its file flag, `--token-file PATH`.

### Join files (`p2p-join/1`)

`JoinFile::parse(text, now)` reads the file a gateway operator sends a volunteer
([plan section 6](../restructure/desktop-app.md#6-keys-and-the-join-file-decided-2026-11-15-with-tls-certificates)).
It is JSON with exactly these fields; any other field is refused:

| Field | Type | Rule |
|---|---|---|
| `format` | string | `p2p-join/1` |
| `gateway_id` | string | 1 to 64 of `A-Z a-z 0-9 . _ -`, not starting with `-` (setup's `name` pattern) |
| `gateway_url` | string | `https://host[:port][/]`, port 1 to 65535 (setup's `https` pattern) |
| `gateway_pubkey_hex` | string | the gateway's Ed25519 public key, 64 lowercase hex |
| `tls_pins` | list | 1 to 4 SHA-256 pins, 64 lowercase hex each |
| `ca_pem` | string, optional | exactly one PEM `CERTIFICATE` block, at most 16 KB; a key or a second block is refused |
| `reach_relays` | list, optional (added 2026-11-16, ADR-026) | 1 to 4 https URLs, none a relay name; present exactly when `gateway_url` is a relay name `https://<40 hex>.reach.p2p-ai.invalid:PORT`. Becomes `--gateway-relays` |
| `reach_rendezvous` | list, optional (added 2026-11-17, ADR-026 phase 3b) | 1 to 4 https URLs, none a relay name; only with a relay-name `gateway_url` (an empty list is refused). Beside `reach_relays` a fallback; without them (rendezvous-only gateway, 2026-12-07) the only way in, and the node punches. A relay-name URL needs `reach_relays`, `reach_rendezvous` or both. Becomes the `gateway-rendezvous` choice; the Built-in engine then writes node.json `reach` with no relays, `punch` on and the public STUN set |
| `role` | string, optional (added 2026-12-07, ADR-039 M4) | `gateway` (default) or `dev-orchestrator`. A Dev-Orchestrator file is never imported as the node's main gateway (`write_and_choices` refuses it); a node adds it with `setup.sh --also-join` |
| `enroll_token` | string, **secret** | 16 to 512 printable ASCII characters, no spaces. Required, except in a `dev-orchestrator` file, where leaving it out makes a **slot invitation** (the node is measured and capped, public trust) |
| `created`, `expires` | string | `YYYY-MM-DDTHH:MM:SSZ` (UTC); `expires` after `created`, at most 30 days later, and still in the future |

`write_and_choices(dir)` writes the token to `dir/enroll_token` and the CA to `dir/gateway-ca.pem` (new file, mode
0600 on Unix, then renamed into place) and returns the `node`-role choices `gateway-url`, `gateway-id`, `pubkey`, `pin`,
`token` (the file path) and `ca-file`, ready for `build_args`. The token is never returned, printed (also not in
`Debug`) or put in an error. Checking the pin and key against the live gateway before saving needs the network and is
done by the Tauri shell.

### Writing join files (Gateway view, added 2026-11-16)

`issue::issue(dir, now, hours)` builds a join file from a gateway's setup folder, as `setup.sh --role gateway` leaves
it. It reads only public material plus the enrollment token, never the gateway's signing key or the CA key:

| Field | Read from |
|---|---|
| `gateway_id` | `.env`, `P2P_GATEWAY_ID` |
| `gateway_url` | `.env`, `P2P_PUBLIC_HOST` (written by setup.sh since 2026-11-16), as `https://<host>:8090`; when it is empty, `P2P_REACH_NAME` (a gateway behind NAT, `setup.sh --relay`) |
| `reach_relays` | `.env`, `P2P_REACH_RELAY`, only with `P2P_REACH_NAME`; left out otherwise, so older apps (which refuse unknown fields) still read files for ordinary gateways |
| `reach_rendezvous` | `.env`, `P2P_REACH_RENDEZVOUS` (comma separated), only with `P2P_REACH_NAME`; left out when empty; alone (empty `P2P_REACH_RELAY`) for a rendezvous-only gateway, where it is required |
| `gateway_pubkey_hex` | `gateway/gateway_public_key_hex` (setup.sh copies it out of the running gateway) |
| `tls_pins` | SHA-256 of the DER of the first certificate in `tls/server/tls.crt`, the same value as `openssl x509 -outform DER \| openssl dgst -sha256` |
| `ca_pem` | `gateway/ca.pem` |
| `role` | `.env`, `P2P_GATEWAY_ROLE`: absent or `gateway` leaves the field out; `dev-orchestrator` writes `"role":"dev-orchestrator"`; any other value is refused (added 2026-12-07, ADR-039 M4) |
| `enroll_token` | `secrets/enroll_token`; left out, and the token file never read, for a **slot invitation** (`issue::issue_with(dir, now, hours, true)`, refused unless the setup is a Dev-Orchestrator) |
| `created`, `expires` | now, and now plus `hours` (1 to 720, default 24 in the app) |

Each file read is capped at 64 KB and must be a regular file (not a link). The finished text is parsed back with
`JoinFile::parse`, so the operator gets the error and not the volunteer. `issue::write_new(path, &issued)` creates the
file new (it never replaces a file or follows a link someone placed there), mode 0600 on Unix. `Issued`'s `Debug` and
every error leave the token out.

Not built yet: per-node single-use tokens, which need new gateway admin routes; until then every join file carries
the gateway's shared token and node approval stays on.

### Node approval (Gateway view, added 2026-11-16)

`admin::Admin::from_setup(dir)` builds a client for the gateway's admin API on this machine,
`https://127.0.0.1:<GATEWAY_API_PORT>` (8080 by default), from the setup folder: `secrets/admin_key` and
`tls/ca/ca.pem`. TLS trusts only that CA (no system roots), no proxy from the environment is used, redirects are
refused and every call has a 10 s limit. It offers three calls ([node approval](node-approval.md)):

| Call | Endpoint | Notes |
|---|---|---|
| `attached()` | `GET /v1/admin/nodes/attached` | Typed answer, at most 1 MiB. Entries with a malformed peer id are dropped; node names (80 characters) and models (32 entries) are cut, and control characters are removed |
| `approve(peer_id, trust)` | `POST /v1/admin/nodes/approve` | `peer_id` must be 40 lowercase hex; `trust` is `private`, `trusted`, `public` or none (the gateway's default). Limits default to what the node claims now |
| `revoke(peer_id)` | `DELETE /v1/admin/nodes/approved/{peer_id}` | The peer id is checked before any request |

Errors explain the usual statuses (401/403: key refused; 409: approval is off; 503: not saved) and never carry the
key or the answer's body. `Admin`'s `Debug` leaves the key out.

### API keys (Gateway view, added 2026-11-16)

`keys` uses the same client. People send prompts with an API key; the operator makes one per person:

| Call | Endpoint | Notes |
|---|---|---|
| `keys::list(&admin)` | `GET /v1/admin/keys` and `GET /v1/admin/usage` | One `KeyRow` per key: id, name (64 characters), role, monthly cap, lowest node trust level, tokens and requests this month. Never a secret |
| `keys::create(&admin, name, cap, trust, path)` | `POST /v1/admin/keys` | Role is always `user`. Name: 1 to 64 of letters, digits, space, `_ . @ -`. Cap: 0 to 10^12 or none (the gateway's default). Trust: `private`, `trusted`, `public` or none. The secret is written to the new file `path` (owner-only, never overwritten); a failed write deletes the key |
| `keys::update(&admin, id, cap, trust)` | `PATCH /v1/admin/keys/{id}` `{monthly_token_cap, min_trust}` | Same id rule; cap 0 to one trillion or `None` for the default; trust private, trusted, public or empty for the default; only these two fields are sent. Go gateway from 2026-11-17; older gateways answer 404 and the app says so |
| `keys::delete(&admin, id)` | `DELETE /v1/admin/keys/{id}` | `id` must be `k` and 10 lowercase hex, so `admin-root` is refused. The gateway keeps the key's projects and files |

The key file is plain text: three `#` lines (who it is for, keep it private, use it as `Authorization: Bearer`) and
`P2P_API_KEY=p2p-...`.

### More read-only gateway views (`insight`, added 2026-11-17)

`insight` (redesign R2 slice 3) uses the same client. Every string is cut and stripped of control characters, every
list capped at 1000; a feature that is off on the gateway (404 or 503) comes back as off, not as an error.

| Call | Endpoint | Notes |
|---|---|---|
| `insight::explain(&admin, model, trust)` | `POST /v1/admin/scheduler/explain` | Dry run, reserves nothing. `model` must match the gateway's own rule `[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}`; `trust` is empty, `private`, `trusted` or `public`. Returns candidates in order with the six score parts, and every excluded node with its reason |
| `insight::missions(&admin)` | `GET /v1/missions`, `GET /v1/missions/stats` | Every mission (an admin key sees all), counts per state, tokens and the daily cap; `enabled: false` when missions are off |
| `insight::experimental(&admin)` | `GET /v1/experimental`, `GET /v1/experimental/self-training` | Which features are available, the mission limits, idle evaluation counters and pass rates (clamped to 0..1) |
| `insight::federation(&admin)` | `GET /v1/admin/federation`, `/v1/admin/federation/hub`, `/v1/admin/federation/members`, `/v1/admin/discovery` | Member link, hub with its members, discovery; each part `None` when off. No session, token or key material is read |
| `insight::settings(&admin)` | `GET /v1/admin/config/schema` | Every setting (key, group, type, default, range, options, help) and the presets. Never current values |
| `insight::check_settings(&admin, pairs)` | `POST /v1/admin/config/validate` | Saves nothing. 1 to 128 `(name, value)` pairs; names with or without `GATEWAY_`, then `GATEWAY_[A-Z0-9_]{1,64}`; one-line values up to 4096 characters. Settings of type `secret` in the gateway's own schema are refused before sending. A 400 (unknown setting) is reported as a failed check |
| `insight::agent_runs(&admin)` | `GET /v1/admin/agents/runs?limit=200` | Go gateway from 2026-11-17. Every key's runs (id, key id, state, model, steps, tool calls, approvals waiting, times) and counts per state; `enabled: false` on 404 or 503. No result or tool arguments are read |

### Admin actions (`control`, added 2026-11-17)

Ported from the website's admin pages (plan section 5.5, steps 1 and 2). Each goes through `Admin`, so the admin key stays in
Rust and TLS is checked.

| Function | What it does |
|---|---|
| `control::rebalance(&admin)` | `POST /v1/admin/rebalance`; returns the nodes that moved (node, from, to), at most 500, each string cut and cleaned. An unexpected answer fails closed |
| `control::set_node_state(&admin, node, state)` | `POST /v1/admin/nodes/state`; the node name must match the gateway's `nameRe` (`^[\w .@-]{1,64}$`, ASCII) and the state must be `draining`, `quarantined` or `ready`, checked before sending (CWE-20) |
| `control::pull_model(&admin, model, digest, peer_ids, local)` | `POST /api/pull` (step 2): asks the attached nodes `peer_ids` (40 hex each, at most 64) and, when `local`, the gateway's own Ollama to download and load `model`. Checked before sending: the gateway's `modelNameRe`, a digest that is empty or `^(sha256:)?[0-9a-f]{64}$`, at least one target (CWE-20). Uses `Admin::post_long` with `PULL_TIMEOUT` (62 minutes: the gateway's 30 for the nodes in parallel, then up to 30 for its Ollama). Reads `{status, model, digest, results[{target, ok, error}]}` from both 200 and 502; status must be `success`, `partial` or `failed`, strings are cut and cleaned (CWE-117, CWE-400). 400, 404 and 409 become plain messages (digest needed, not in the catalog or attachment off, another pull running) |

`Admin::post_long(path, body, timeout, accept)` is the one long call: the same agent (same CA, no proxy, no
redirects), a per-request timeout instead of the agent's 10 s, the 1 MiB body cap, and the listed extra statuses
(here 502) read like 2xx. Every other non-2xx status is still `AdminError::Status` without its body (CWE-209).

### Federation controls (`federation`, added 2026-11-17)

Plan section 5.5, step 3. Every call goes through `Admin`; inputs are checked with the gateway's own patterns first
(CWE-20), and the gateway's refusals become plain messages.

| Function | Route | Checks and notes |
|---|---|---|
| `federation::hub_lists(&admin)` | `GET /v1/admin/federation/tokens` and `/clusters` | Tokens (id, label, who made it, the member that used it, revoked) and clusters (name, label, members, `open`); never a token or its digest. Labels cut and cleaned, at most 600 rows each, fail closed on another shape. A gateway that is not a hub says so |
| `federation::approve_member(&admin, id, trust)` | `POST .../members/approve` | `id` 40 hex; `trust` `trusted` or `public`, never `private`. A revoked member gets "must join again" (409) |
| `federation::revoke_member(&admin, id)` | `DELETE .../members/{{id}}` | Ends the link and revokes its token |
| `federation::move_member(&admin, id, cluster)` | `POST .../members/cluster` | `cluster` matches `^[a-z0-9][a-z0-9-]{{0,31}}$` or is empty (no cluster) |
| `federation::create_cluster(&admin, name, label)` / `delete_cluster` | `POST .../clusters`, `DELETE .../clusters/{{name}}` | Label `^[A-Za-z0-9 ._:@-]{{0,64}}$`; only an empty cluster can be deleted (409 message otherwise) |
| `federation::create_token(&admin, label, path)` | `POST .../tokens` | Refuses a relative or existing `path` before the token exists; checks the answer's token is `p2pfed_` and 64 hex; writes only the token (the member gateway reads the whole file) to a new owner-only file with `issue::write_owner_only`; revokes the token again when the file cannot be written. Returns the row without the token |
| `federation::revoke_token(&admin, id)` | `DELETE .../tokens/{{id}}` | `id` is `t` and 12 hex. A used token revokes its member too (the gateway's rule) |
| `federation::leave(&admin)` | `POST /v1/admin/federation/leave` | Member side; repeating it is harmless. A 500 means it left but could not record it, and says to set `GATEWAY_FEDERATION=off` |

The Tauri shell exposes these as three commands: `federation_lists`, `federation_change` (one of seven fixed actions,
anything else refused in Rust) and `create_federation_token`.

### Mission and experimental controls (`experimental_control`, added 2026-11-17)

Plan section 5.5, step 4. Only what the gateway lets its admin key do; starting missions, project switches,
proposals and step approvals belong to the project's owner or the run's own key (the gateway's least-privilege rule,
NIST AC-6) and stay with the website and TandemForge.

| Function | Route | Checks and notes |
|---|---|---|
| `experimental_control::mission_action(&admin, id, action)` | `POST /v1/missions/{id}/pause`, `/resume`, `/stop` | `action` one of the three, `id` matches `^msn_[0-9a-f]{16}$` (`action_route`), both before sending. 404 "no such mission"; 409 says why per action (not running, not paused or switched off, already ended); 503 "missions are not enabled" |
| `experimental_control::dossier(&admin, id)` | `GET /v1/missions/{id}/dossier` | Read-only. At most 16 checks and 128 tasks; each check's output keeps its last 4000 characters, without control or text-direction characters; 404 "no completion dossier yet" |
| `experimental_control::set_missions_on(&admin, on)` | `POST /v1/admin/experimental/enable` or `/disable` | Off stops every running or paused mission and answers how many; on restarts nothing |
| `experimental_control::set_self_training_paused(&admin, paused)` | `POST /v1/admin/self-training/pause` or `/resume` | Admin-only route; the gateway keeps the choice across restarts. 503 "idle evaluations are not enabled" |

The Tauri shell exposes these as three commands: `mission_action`, `mission_dossier` and `experimental_switch`
(`missions` or `self_training`, anything else refused in Rust). Missions rows now carry `has_dossier`.

### Saved gateway settings (`gwsettings`, added 2026-11-17)

Keeps checked settings in the setup folder's `gateway-settings.env`, which `compose.yml` loads into the gateway
([configuration/gateway-settings-env.md](../configuration/gateway-settings-env.md)).

| Call | What it does |
|---|---|
| `gwsettings::read(dir)` | The saved `(name, value)` pairs and the names `compose.yml` sets for the gateway. A missing file is an empty list; a missing `compose.yml` or gateway block fails closed |
| `gwsettings::save(&admin, dir, changes)` | Merges the changes (an empty value removes one), refuses Compose-managed names and unsafe values, has the gateway validate the whole merged set (`check_settings`, which also refuses secret-type names), and only then writes the file atomically (new temp file, rename; `0600` on Unix). Returns the verdict and the file's pairs |
| `gwsettings::managed_keys(compose_text)` | The `GATEWAY_*` names in the gateway service block, from `  gateway:` to the next service |
| `gwsettings::value_ok(v)` | One line, at most 512 characters, no edge spaces, none of `"` `'` `` ` `` `\` `#` `$` (Compose would read them differently) |

### This computer's node (`node_local`, added 2026-11-17)

For the Node pages (Models, Activity) the shell runs `docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - URL`
with arguments from `node_local::exec_args(probe, ollama)`; nothing is a shell string and only four URLs exist:

| Probe | URL | Parser | Kept |
|---|---|---|---|
| `Status` | `http://127.0.0.1:8081/status` | `parse_status` | node id, mode, joined, version, CPU, memory, GPUs with readings, loaded models, counters, jobs running |
| `Tags` | `{ollama}/api/tags` | `parse_tags` | name, size, digest (only 64 hex), family, parameter size, quantization, date |
| `Running` | `{ollama}/api/ps` | `parse_running` | name, size, VRAM, expiry |
| `Activity` | `http://127.0.0.1:8081/activity?limit=200` | `parse_activity` | time, command, tool, path, workspace, model, outcome (allow-listed, else `unknown`), code, ms; `total` |

`{ollama}` comes from `.env` (`P2P_NODE_OLLAMA_URL`, last line wins) and must be `http://ollama:11434` or
`http://ollama-guard:11434`; anything else is refused, so no other host can be asked (CWE-918). Every string is cut and
stripped of control characters and every list is capped at 256 rows (CWE-117, CWE-400). Shell commands: `local_node`
(status, tags, running, served models; each part fails on its own with a plain reason) and `node_activity` (when the
list cannot be read, the status probe tells an older node, "update the node image", from a stopped one, "press Start").

### Files and history page (`file_history`, added 2026-11-17)

`changes_args(None)` asks `http://127.0.0.1:8081/changes` and `changes_args(Some(id))` asks
`.../changes?workspace=<id>&limit=500` through the node container, only when `copy_id_ok(id)` (`prj-` and 32 lowercase
hex; CWE-20, CWE-88). `parse_copies` keeps only copy ids; `parse_changes` allow-lists `kind` (else `other`) and `source`
(`tool`, `sync`, else `other`), cuts paths to 512 characters without control characters and clamps numbers (CWE-117,
CWE-400). Shell command `file_history(dir, workspace?)`; when the node does not answer, the status probe tells an older
node ("update the node image") from a stopped one.

### Network page (`network`, added 2026-11-17)

`link_from_env(env)` reads the node's gateway link: `P2P_GATEWAY_ID` and `P2P_NODE_NAME` (1 to 64 of letters, digits,
`.`, `_`, `-`), `P2P_GATEWAY_NODE_URL` cut by `address()` to `scheme://host:port` (http or https, no user info, path or
query; CWE-200), the path (`remote` when `COMPOSE_FILE` has `compose.remote-gateway.yml`, else `local`), and the
certificate check: `pin` (64 hex in `P2P_NODE_TLS_PIN_SHA256`, shown as its first 16), `ca` (`P2P_NODE_TLS_CA_FILE`
set), `system`, or `none` for http. `P2P_NODE_SCALE=0` (role gateway) means no node. A malformed value is dropped and
named in `notes`. Shell command `node_link` adds the node's status from the fixed `node_local` status probe. The
gateway map in the view reuses `gateway_overview` and `gateway_federation`.

### Security page (`security`, added 2026-11-17)

* `probes_for(env)` picks the isolation probes this setup has, as setup.sh does: `probe-backend` always,
  `probe-gateway`, `probe-web` and `probe-windows` when their `P2P_PROBE_*_PASS` is set, `probe-relay` when
  `COMPOSE_FILE` has `compose.remote-gateway.yml`. Names come only from the fixed `PROBES` list.
* `probe_args(name)` gives `--profile probe run --rm -T --no-deps <name>` (None for any other name; CWE-78, CWE-88).
* `parse_probe(probe, out, exit_ok)` reads the probe's JSON lines (at most 128 checks). The verdict is `isolated` only
  with the summary line, exit 0 and no failed check; no summary is `error` (fail closed, NIST SC-7).
* `parse_egress(logs)` reads `egress kind=K host=H outcome=O bytes_up=N bytes_down=N ms=N` lines from
  `docker compose logs --no-color --timestamps`, newest first, at most 2000; `refused:<code>` outcomes are marked.
  `egress_enabled(env)` is true when `COMPOSE_PROFILES` has `web`.
* Shell commands: `isolation_check` (runs each probe in turn; keeps stdout on a non-zero exit so the failed checks
  show) and `egress_log`. Every string is cut and cleaned of control characters (CWE-117).

### Sign-ins and keys (`setup_info`, added 2026-11-17)

`setup_info::summary(env, secrets_dir, exists)` lists what setup made: plain items from `.env` (website address and
`WEBSITE_ADMIN_EMAIL` when `compose.website.yml` is in `COMPOSE_FILE`; gateway API, `P2P_GATEWAY_ID` and
`https://P2P_PUBLIC_HOST:8090` with the gateway profile; the joined gateway for a node; node name and models; the
Windows VM user) and one row per secret file it should have made or that exists, with no value. Each value is cleaned
of control characters and cut to 300 characters. `setup_info::read_secret(dir, id)` reads one secret for Show or Copy:

| id (file in `secrets/`) | Shown | Made when |
|---|---|---|
| `website_admin_password` | yes | Website |
| `admin_key` | yes | gateway profile |
| `enroll_token` | yes | gateway profile |
| `windows_password` | yes | Windows VM |
| `signing_key` | never | gateway profile |
| `website_data_key` | never | Website |

The id must be in that list (never a path), the file a regular file (no link) of at most 4 KiB of printable ASCII;
errors name the problem, never the value. Shell commands: `setup_details(dir)` and `reveal_secret(dir, name)`
(46 commands then; 48 with the Security page).

### Connectivity (`connectivity`, added 2026-11-17)

For the Connectivity page (ADR-026 phase 5). Nothing here changes the setup.

* `setup_from_env(env)` reads `P2P_REACH_RELAY`, `P2P_REACH_RENDEZVOUS`, `P2P_REACH_NAME`, `P2P_RELAY_REACH_RELAYS`,
  `P2P_RELAY_REACH_RENDEZVOUS` and `P2P_REACH_IMAGE`. Each URL must be `https://` with a plain host name or address
  and an optional port; the image must be a plain image reference. Anything else is dropped.
* `stun_servers(setup)` turns each relay into `host:port` (443 when no port is given), at most 4.
* `natcheck_args(servers, public, image)` builds the fixed `docker run` argument list (`--rm --pull never --read-only
  --cap-drop ALL --security-opt no-new-privileges:true --user 10008:10008 --memory 64m --pids-limit 32 IMAGE natcheck
  --json --timeout 5s`, then `--stun a,b` and `--use-public-stun` only when asked). It refuses when there is no server
  and the public servers are not allowed.
* `parse_natcheck(stdout)` reads the JSON from the first line that starts with `{`, at most 64 KiB, into
  `NatReport { ipv4, ipv6 }`: the NAT type (unknown types become `unknown`, a missing family `no_udp`), the public
  address, each server's answer and a sentence saying what it means.
* `agent_status(log)` reads `reach ...` and `p2preach dial` lines of a `reach-agent` or `gateway-relay` log into
  counts and last events (relay tunnel, rendezvous, punch, dial path, router mapping), and since phase 5b `links`: per
  gateway id (exactly 40 lowercase hex, at most `MAX_LINKS` = 32) the path, direct/relayed/failed connections,
  saturating byte counts, the latest `rtt_ms` (capped at 10 minutes), the first timestamp and the last punch. `mask_addrs` replaces every IPv4
  address (with its port) and bracketed IPv6 address with `<address>` before any text leaves the crate.

The shell's `reach_status(dir)` reads `.env` (shared `read_env`: a regular file, not a link, at most 64 KB) and the last 2000 log lines of the agent containers;
`nat_check(dir, public)` runs Docker with these arguments and parses its output, also after a non-zero exit, and turns
"No such image" into a plain hint.

### Account sign-in (`account`, added 2026-11-23)
`account.rs` is the logic of the Account page ([desktop-account-sign-in.md](desktop-account-sign-in.md)):
`home_url` (allow-list: https, or http on 127.0.0.1 / [::1] with a port), `start` (loopback listener on 127.0.0.1,
state and PKCE S256 verifier from the OS CSPRNG, authorize URL for client `p2p-desktop`), `Pending::finish` (waits for
the one matching callback, exchanges the code), `Signed` (refresh with rotation stored first through a `TokenStore`,
profile, sessions, End, password change, sign-out with revoke), `gateway_homes_value` (`<home>|<key>` from `/v1/keys`),
`check_gateway` (token for the setup's `P2P_GATEWAY_ID`, `GET /v1/models` over the stack's TLS client from `admin.rs`)
and `home_from_env`. The shell supplies the OS keychain as the `TokenStore`.

### The master's P2P-AI-Stuns list (`master_list`, added 2026-11-23, ADR-032 phase 5)

For the Connectivity page's P2P-AI-Stuns row and the Setup page's **Use P2P-AI-Stuns** button
([p2p-ai-stuns.md](p2p-ai-stuns.md)).

* `master_source(env)` reads `P2P_MASTER` (`off` = opted out), `P2P_MASTER_REGISTRY_URL` (else
  `DEFAULT_REGISTRY_URL`) and `P2P_MASTER_ROOT_KEYS` (one or two base64 Ed25519 keys, else `DEFAULT_ROOT_KEYS`). The
  URL must be `https://` with a plain host, or `http://127.0.0.1`/`http://localhost` for a local test (INSECURE, DEV
  ONLY). One bad key voids the key setting. Both defaults are empty until the master is live (phase 6), so nothing is
  fetched.
* `fetch_master_stuns(env, now)` returns `MasterStuns { state, registry, servers, expires_at, error, preset }`:
  `opted_out` and `dormant` send nothing. Otherwise it does `GET <registry>/v1/stuns` (no redirects, 10 s, at most
  1 MiB) and verifies the answer.
* `verify_master_list(text, root_keys, kind, now)` does what the registry's `verifyMasterList` does:
  * a strict parse that refuses duplicate keys, floats and unsafe integers;
  * the root key's signature over `P2PMASTER-CERT-V1\n` + the canonical certificate, inside its window (at most 120
    days);
  * the online key's signature over `P2PMASTER-LIST-V1\n` + the canonical list;
  * the expected kind;
  * not expired, not more than 300 s in the future, and at most one hour long.

  `canonical` sorts object keys by their UTF-8 bytes and escapes strings exactly as `JSON.stringify` does. The tests in
  `tests/master_list_vectors.rs` use lists signed by the registry's own code (`tests/data/master/make_vectors.mjs`).
* `stuns_servers(items)` keeps entries of exactly `{host, port, operator}`: a lower-case host name or IPv4 address,
  port 1-65535, and operator `project` or `volunteer`. It keeps at most 16 and drops bad ones. `preset` holds the
  first four as `host:port,...`.
* Errors reach the page as fixed sentences (signature, out of date, not a list, not reachable), never as the
  registry's own words.

The shell's `master_stuns(dir)` reads `.env` (shared `read_env`) and runs the fetch off the UI thread.

### Windows jobs on this computer (`winjobs`, added 2026-11-30, ADR-037 P2)

For `setup.sh --windows-jobs codex-elevated`: `runner(setup)` and `helper(setup)` are the fixed files
`<setup>/winbox-bin/p2psandbox.exe` and `p2p-winbox-codex.exe` (CWE-426); `action_args` maps the allow-listed
names `check`, `setup`, `uninstall` to `--check`, `--setup`, `--uninstall --yes` (CWE-78, CWE-88); `parse_check` reads
the helper's `--check` JSON (size-capped, backends allow-listed to `codex-elevated` and `codex-restricted`, the tag
cleaned); `parse_result` reads `{"ok": true}` or the helper's short reason; `runner_env(setup, env, work_dir)` builds
the runner's fixed settings (backend `codex-elevated`, listen `127.0.0.1:<P2P_WINDOWS_HOST_RUNNER_PORT, 1024-65535,
default 7400>`, the setup's gateway id and `gateway/gateway_public_key_hex`) and refuses when `.env` does not say
`P2P_WINDOWS_JOBS=codex-elevated`. The Tauri commands `winjobs_status`, `winjobs_action`, `winjobs_start` and
`winjobs_stop` own the process; tests in `core/tests/winjobs.rs`.

### Reading an existing setup back (added 2026-11-16)

`current::from_env(&catalog, env_text)` returns the role and the choices of the setup whose `.env` this is, or None
when the text is not a setup's `.env`. The role comes from `COMPOSE_PROFILES` and `P2P_NODE_SCALE` (gateway profile
and scale 0: `gateway`; gateway profile: `both`; none: `node`). These keys fill options when the role offers them and
the options list allows the value: `P2P_NODE_NAME` (name), `P2P_GATEWAY_ID` (gateway-id), `P2P_PUBLIC_HOST`
(public-host), `P2P_NODE_MODELS` (models), `P2P_HARDWARE_PROFILE` (hardware), `P2P_GATEWAY_NODE_URL` (gateway-url) and
`P2P_NODE_TLS_PIN_SHA256` (pin). Everything else keeps its default: the other keys are derived by setup or lossy (the
web mode). Hardware and models are the values setup resolved (for example `gpu-large`, not `auto`).

### Checking this computer (added 2026-11-16)

`host::ollama_version(addr)` sends a fixed `GET /api/version` to a loopback address (the app uses `127.0.0.1:11434`)
and returns the version, or None when nothing usable answers within 2 s; other addresses are refused.
`host::docker_version(stdout)` reads the output of `docker version --format {{.Server.Version}}` (the shell runs it).
Only a version of 1 to 40 letters, digits, `.`, `-` and `+` is kept. The standard library does the one HTTP request.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A value becomes a shell command | The result is an argument list for a direct process spawn, never a shell string | CWE-78 |
| A value becomes a second option | Each value is its own argument; values starting with `-` are refused, even where the list's pattern allows them (the `name` pattern allows `--force`) | CWE-88 |
| Unchecked input from the webview | Allow-lists only: choice values, integer ranges, anchored regex patterns; a text option without a pattern is never accepted | CWE-20, ASVS V5.1 |
| The token in the process list or history | Only `--token-file PATH`; the secret's own flag is never produced | CWE-214 |
| A value in logs or error text | Errors name the option id, never its value | CWE-532, CWE-117 |
| A damaged or edited options list | Size cap (1 MiB), exact schema, full validation, fail closed | NIST SI-10, CWE-400 |
| Slow regex | The `regex` crate runs in linear time | CWE-1333 |
| Opening something by accident | Every `opens` option needs a second confirmation | NIST CM-7 |
| A join file from another person | Exact fields only, fixed shapes and sizes, `https://` only, expiry checked, CA must be one certificate and never a key | CWE-20, NIST SC-8, SC-12 |
| The token from a join file on disk | Written new (no link following) with mode 0600 and renamed into place; never shown or logged | CWE-522, CWE-59, CWE-367, CWE-532 |
| A join file written over another file, or through a link | `write_new` uses `create_new`, mode 0600 on Unix; inputs must be regular files of at most 64 KB | CWE-59, CWE-522, CWE-400 |
| A gateway hands out a file nodes cannot use | The written file is parsed back by the importer's own rules before it is saved | CWE-20 |
| The admin key sent to the wrong place | Requests go only to 127.0.0.1 over TLS checked against the stack's own CA; no system roots, no proxy, no redirects | CWE-295, CWE-522, NIST SC-8 |
| A forged peer id or trust level from the webview | 40 lowercase hex and three fixed words, checked before any request | CWE-20 |
| Hostile text in node names or models | Typed parsing, size caps, control characters removed; the view shows them as text | CWE-79, CWE-400 |
| An API key secret leaks | Written once from the gateway's answer to a new owner-only file; never in the returned row, a log or an error | CWE-522, CWE-532, CWE-200 |
| Admin rights by mistake | Only `user` keys are made; `admin-root` cannot be deleted | NIST AC-6, AC-2 |
| A relative path changing meaning | File and secret paths must be absolute (`/...` or `C:\...`), no control characters | CWE-73, CWE-158 |

This follows the project's standards; it is not a compliance claim.

## 4. How to use it

```rust
use p2p_desktop_core::{build_args, Catalog, Request};
use serde_json::json;

let catalog = Catalog::from_json(&std::fs::read_to_string("deploy/volunteer/options.json")?)?;
let mut req = Request { role: "both".into(), ..Default::default() };
req.values.insert("hardware".into(), json!("gpu-large"));
req.values.insert("apply-ollama-settings".into(), json!(true));
req.confirmed.insert("apply-ollama-settings".into()); // the person said yes twice
let args = build_args(&catalog, &req)?;
// ["--role", "both", "--hardware", "gpu-large", "--apply-ollama-settings"]
// Spawn deploy/volunteer/setup.sh (or setup.ps1 on Windows) with these arguments, without a shell.
```

Run the tests: `cd P2P-AI-Desktop/core && cargo test` (they read the real `deploy/volunteer/options.json`).

## 5. Dependencies

| Crate | Version (Cargo.lock) | Purpose | CVE check |
|---|---|---|---|
| serde, serde_derive | 1.0.229 | parse the list into typed structs | OSV.dev, 2026-11-15: none known |
| serde_json | 1.0.154 | JSON | OSV.dev, 2026-11-15: none known |
| regex (regex-automata, regex-syntax, aho-corasick, memchr) | 1.13.1 | the list's patterns, linear time | OSV.dev, 2026-11-15: none known |
| sha2 (digest, block-buffer, crypto-common, cpufeatures, generic-array, typenum) | 0.10.9 | SHA-256 of the gateway certificate (the pin) | OSV.dev, 2026-11-16: none known |
| base64 | 0.23.1 | PEM body to DER | OSV.dev, 2026-11-16: none known |
| ureq (ureq-proto, http, percent-encoding, log, utf8-zero) | 3.5.2 | HTTPS client for the admin API (default features off: no gzip) | OSV.dev, 2026-11-16: none known |
| rustls (rustls-webpki, rustls-pki-types, ring, untrusted, subtle, zeroize, getrandom, webpki-roots) | 0.23.46, ring 0.17.14 | TLS 1.2/1.3 with the ring provider; roots are set to the stack's CA in code | OSV.dev, 2026-11-16: none known |

All 59 locked crates were checked on OSV.dev on 2026-11-16 with no known vulnerabilities (27 before the admin client). sha2 and base64 are the
versions the Tauri shell already locked, so the app gains no new crates. CI runs `cargo audit` on
this crate.

## 6. Limitations and known risks

* The crate checks values; it does not check host facts (`needs`, such as `kvm`), which the app reads separately.
* The patterns are copies of `setup.sh`'s; `scripts/volunteer_options.py check` keeps them identical. `setup.sh` checks
  every value again, so a gap in one layer is caught by the other.
* No Tauri window yet: the Node view is the next part of phase 1.

## 7. Troubleshooting

| Error | Meaning |
|---|---|
| `the options list has another schema` | The app is older than the list; update the app |
| `<id>: not offered for this role` | Switch the role, or leave the option out |
| `<id>: another choice rules this out` | A `requires` rule failed, for example `apply-ollama-settings` with the bundled Ollama |
| `<id>: confirm this choice first` | The option opens something; the app must ask twice |
| `the join file has expired` | Ask the gateway operator for a new one (default validity 24 hours) |
| `the join file's <field> is not valid` | The file was damaged or edited; ask for a new one |
| `the gateway's public key is not here yet` (writing) | Start the gateway, then set up again, or copy it with `docker compose cp gateway:/pub/gateway_public_key_hex gateway/` |
| `this setup has no public host name` (writing) | Set up again with the Gateway role and a public host name (setups from before 2026-11-16 lack `P2P_PUBLIC_HOST`) |
| `the gateway does not answer on this computer` | Press Start and wait until the gateway is healthy; the API listens on 127.0.0.1 only |
| `the gateway refused this setup's admin key` | The folder's `secrets/admin_key` is not the running gateway's; set up again with Replace |
| `node approval is off on this gateway` | The setup does not serve other machines' nodes; set up with the Gateway role (or `--serve-nodes`) |
| `a file with that name exists already` (writing) | Choose a new file name; join files and key files are never overwritten |
| `the gateway refused that name or limit` | The name has a character the gateway does not accept, or the cap is not a whole number |
| `the key file could not be written there, so the key was deleted again` | Pick a folder you can write to; no key was left behind |

## 8. Test evidence

* `account` (2026-11-23): unit tests ([run](../../HistoryTest/runs/2026-11-23_031537Z_desktop_32f7a22/RUN.md)); `tests/account_live.rs` against the real `cmd/p2p-accounts` ([run](../../HistoryTest/runs/2026-11-23_031721Z_desktop_32f7a22/RUN.md)).

* `file_history` (2026-11-17): unit tests for ids and arguments, copy lists and allow-listed, cleaned, clamped changes ([run](../../HistoryTest/runs/2026-11-17_130550Z_desktop_ac6eb53/RUN.md)).

* `network` (2026-11-17): unit tests for a local and a remote link, role gateway, and dropped malformed values ([run](../../HistoryTest/runs/2026-11-17_125123Z_desktop_f6b2b81/RUN.md)); `tests/network_live.rs` on a real setup's `.env` ([run](../../HistoryTest/runs/2026-11-17_125247Z_desktop_f6b2b81/RUN.md)).

* `connectivity` (2026-11-17): unit tests for the `.env` allow-lists, the fixed arguments, the parser on real natcheck output (`tests/data/natcheck-loopback.json`), address masking and the agent log parser ([run](../../HistoryTest/runs/2026-11-17_090655Z_desktop_dc53265/RUN.md)); live with Docker and the real reach image, `tests/natcheck_live.rs` (ignored by default) passes on the PC ([run](../../HistoryTest/runs/2026-11-17_090736Z_desktop_dc53265/RUN.md)).

* `security` (2026-11-17): unit tests for probe choice from `.env`, fixed arguments, fail-closed probe parsing and the cleaned, capped egress list ([run](../../HistoryTest/runs/2026-11-17_090854Z_desktop_412d9d9/RUN.md)); `tests/security_live.rs` (ignored by default) on output captured from a real PC stack passes ([run](../../HistoryTest/runs/2026-11-17_124343Z_desktop_2c13468/RUN.md)). Real proxy lines use kind `http` or `connect`, and a refused request can have host `-`.

* `setup_info` and the wider `.env` read-back (2026-11-17): unit tests for listed and hidden items, path and link refusal, damaged files; `tests/current_setup.rs` for the website, e-mail and Windows settings coming back ([run](../../HistoryTest/runs/2026-11-17_084109Z_desktop_63c480c/RUN.md)).

* `node_local` (2026-11-17): unit tests for the fixed probe arguments, the `.env` address allow-list and the bounded, cleaned parsers, including the activity list ([run](../../HistoryTest/runs/2026-11-17_071131Z_desktop_b9edb73/RUN.md)).

* `experimental_control` (2026-11-17): unit tests for mission ids, actions, the switch answer and the bounded, cleaned dossier ([run](../../HistoryTest/runs/2026-11-17_063744Z_desktop_31077f5/RUN.md)); live against a real Go gateway over TLS, `tests/experimental_live.rs` passes ([run](../../HistoryTest/runs/2026-11-17_063801Z_desktop_31077f5/RUN.md)).
* `federation` (2026-11-17): unit tests for names, labels, token ids, bodies and the bounded lists ([run](../../HistoryTest/runs/2026-11-17_051606Z_desktop_6511d9c/RUN.md)); live against a real hub and member gateway, both phases of `tests/federation_live.rs` (ignored by default) ([run](../../HistoryTest/runs/2026-11-17_051719Z_desktop_6511d9c/RUN.md)).
* `control::pull_model` (2026-11-17): unit tests for names, digests, targets and the bounded answer ([run](../../HistoryTest/runs/2026-11-17_033148Z_desktop_3cf6514/RUN.md)); live against a real Go gateway over TLS with a slow fake Ollama, 3 of 3 (`tests/pull_live.rs`, ignored by default) ([run](../../HistoryTest/runs/2026-11-17_033252Z_desktop_3cf6514/RUN.md)).
* `P2P-AI-Desktop/core/tests/options_list.rs`, 9 of 9: [2026-11-15_173456Z_desktop_da77963](../../HistoryTest/runs/2026-11-15_173456Z_desktop_da77963/RUN.md).
* With `tests/join_file.rs` (4 more): 13 of 13, [2026-11-15_173719Z_desktop_23a43d9](../../HistoryTest/runs/2026-11-15_173719Z_desktop_23a43d9/RUN.md).
* With `tests/gateway_admin.rs` (node approval client, 4 more): 21 of 21, [2026-11-16_030212Z_desktop_805747e](../../HistoryTest/runs/2026-11-16_030212Z_desktop_805747e/RUN.md).
* With `tests/current_setup.rs` (reading `.env` back, 2 more): 26 of 26, [2026-11-16_075155Z_desktop_29da40f](../../HistoryTest/runs/2026-11-16_075155Z_desktop_29da40f/RUN.md).
* With `tests/host_check.rs` (the host check, 2 more): 28 of 28, [2026-11-16_144953Z_desktop_e7d43f8](../../HistoryTest/runs/2026-11-16_144953Z_desktop_e7d43f8/RUN.md).
* With `tests/gateway_keys.rs` (API keys, 3 more): 24 of 24, [2026-11-16_062728Z_desktop_a6fbd52](../../HistoryTest/runs/2026-11-16_062728Z_desktop_a6fbd52/RUN.md); also 24 of 24 on Windows in [2026-11-16_062723Z_desktop_91738de](../../HistoryTest/runs/2026-11-16_062723Z_desktop_91738de/RUN.md), after `tests/data/test-ca.pem` was committed (it had been ignored by `*.pem`, so a fresh checkout could not build the tests).
* With `tests/join_issue.rs` (writing join files, 4 more): 17 of 17, [2026-11-16_024533Z_desktop_2a0acf7](../../HistoryTest/runs/2026-11-16_024533Z_desktop_2a0acf7/RUN.md).

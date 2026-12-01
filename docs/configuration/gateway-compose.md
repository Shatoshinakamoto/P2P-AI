# Public gateway: `deploy/gateway/compose.yml`

The gateway that peer nodes on other machines attach to. It is the counterpart of the peer-node file ([peer-node-compose.md](peer-node-compose.md)): an operator runs this, compute suppliers run that.

## Overview

The development stack (root `docker-compose.yml`) keeps the gateway's node port private and plain HTTP on an internal network. A real network needs the opposite: nodes come from other machines, over networks nobody controls. This file runs the Go gateway alone, with:

* TLS on both listeners: the API (8080) and the node port (8090);
* node approval on by default, with approvals kept across restarts;
* the node port published to the network, the API on loopback unless you open it;
* the same least-privilege container settings as every other service.

No node, Ollama, web app or database runs here.

## How it works

```mermaid
flowchart LR
  subgraph Supplier A
    na[p2p-node] --> oa[ollama]
  end
  subgraph Supplier B
    nb[p2p-node] --> ob[ollama]
  end
  subgraph Gateway host
    gw["gateway<br/>:8090 nodes (TLS)<br/>:8080 API (TLS)"]
  end
  na -- "https :8090, outbound only" --> gw
  nb -- "https :8090, outbound only" --> gw
  client[API client / web / reverse proxy] -- "https :8080" --> gw
```

1. On first start the gateway creates its command-signing key in `gateway_data` (owner-only) and writes only the public key to `gateway_pub`.
2. The operator hands each supplier the node address (`https://<host>:8090`), `GATEWAY_ID`, the public key and the enrollment token, by a channel other than the network the node will use.
3. The supplier runs `deploy/peer-node/setup.sh` ([peer-node-setup.md](../commands/peer-node-setup.md)). Their node connects out, proves the token and its own key, and waits.
4. With approval on, the operator approves the node with hardware limits ([features/node-approval.md](../features/node-approval.md)). Only then does it get work.

## How it is secure

| Threat | Control | Reference |
|---|---|---|
| Prompts, answers or the token read on the network | TLS on both listeners; the gateway refuses a non-loopback listener without TLS because `GATEWAY_ALLOW_INSECURE_HTTP` is absent; TLS 1.2 minimum (TLS 1.1 refused, checked 2026-11-08) | CWE-319, NIST SC-8, SP 800-52r2 |
| Unknown node attaches | Enrollment token on hello, proof of the node's key, optional peer allow-list | CWE-306, NIST IA-3 |
| Node over-states its hardware to attract prompts | Approval on by default; the gateway believes at most what the operator approved | CWE-345, NIST AC-3 |
| Fake jobs sent to nodes | Ed25519-signed jobs, key in `gateway_data` (0600), public key only in `gateway_pub` | NIST SP 800-57 |
| Admin API exposed to the internet | API published on `127.0.0.1` by default; put a reverse proxy, VPN or firewall in front before opening it | CIS Docker 5.13, NIST SC-7 |
| Container breakout impact | UID 10001, all capabilities dropped, no privilege escalation, read-only root, tmpfs `/tmp` | CIS Docker 5.3, 5.12, 5.25 |
| Request floods exhausting the host | `mem_limit`/`memswap_limit` 512m, `cpus` 2, `pids_limit` 256 (same as the gateway in the root `docker-compose.yml`); the Docker default seccomp profile stays on. CI checks this file with `scripts/compose-hardening-check.py --allow-public-ports` (the node port is public on purpose) | CIS Docker 5.10, 5.11, 5.21, 5.28; NIST SC-5 |
| HTTP-registered node pointing at internal hosts | `GATEWAY_ALLOW_PRIVATE_NODES=false` | CWE-918 |
| A stranger's node reads prompts meant for known suppliers | Trust levels: a node's level comes only from the gateway (`GATEWAY_NODE_TRUST`, the approval's `trust`, or the admin call); a request goes only to nodes at or above its key's `min_trust` and never falls back ([features/gateway-trust-levels.md](../features/gateway-trust-levels.md)) | CWE-807, NIST AC-4, SC-24 |

**SECURITY-WARNING:** the gateway reads `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY` from environment variables only, so `docker inspect` shows them to anyone who may use Docker on the host (CWE-526). Restrict Docker access on the gateway host (the `docker` group is root-equivalent). The gateway can read them from files instead, see "Secrets as files" below.

### Secrets as files

`GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, `GATEWAY_METRICS_TOKEN`, `GATEWAY_REDIS_URL` and (Go gateway, since 2026-11-17) `GATEWAY_ACCOUNTS_KEY` and `GATEWAY_FEDERATION_HUB_ACCOUNTS_KEY` each have a `GATEWAY_<NAME>_FILE` twin (the Python, TypeScript and Rust gateways read the first four, not the Redis URL). The file's content (one trailing newline removed) is the value. Rules: set only one of the variable and the file (both is a start-up error); the file must be a regular file of at most 4 KiB and not empty; errors never print the content. Use with Compose secrets:

```yaml
services:
  gateway:
    environment:
      GATEWAY_ADMIN_KEY_FILE: /run/secrets/gateway_admin_key
    secrets: [gateway_admin_key]
secrets:
  gateway_admin_key: { file: ./secrets/admin_key }   # chmod 600, outside git
```

This keeps the values out of `docker inspect` and `/proc/<pid>/environ` (CWE-526, ASVS V2.10.4). The admin config wizard does not read these files.

Following these controls does not make a deployment compliant with any standard by itself; that needs an assessment.

## How to use it

```bash
cd deploy/gateway
cp .env.example .env && chmod 600 .env
# Fill in the three secrets, for example with: python3 -c "import secrets; print(secrets.token_urlsafe(32))"
mkdir -p tls
cp /etc/letsencrypt/live/gw.example.org/fullchain.pem tls/gateway.crt
cp /etc/letsencrypt/live/gw.example.org/privkey.pem  tls/gateway.key
sudo chown 10001:10001 tls/gateway.key && chmod 600 tls/gateway.key   # the gateway's UID must read it
docker compose up -d --build --wait
docker compose exec gateway cat /pub/gateway_public_key_hex            # give this to node owners
```

Without `sudo` for the `chown`, keep `tls/` at 0700 and make the key file 0644 inside it: the folder then keeps other host users out, the same pattern the peer-node secret uses.

Open the node port in the host firewall for the networks your nodes come from, for example `sudo firewall-cmd --add-port=8090/tcp --permanent && sudo firewall-cmd --reload` on RHEL. Keep SELinux enforcing; on an SELinux host, add `:Z` to the `./tls` mount only if Docker reports a permission error on it.

Approve a node (admin API, on the gateway host):

```bash
curl --fail -sS https://gw.example.org:8080/v1/admin/nodes/attached --resolve gw.example.org:8080:127.0.0.1 \
     -H "Authorization: Bearer $GATEWAY_ADMIN_KEY"
curl --fail -sS -X POST https://gw.example.org:8080/v1/admin/nodes/approve --resolve gw.example.org:8080:127.0.0.1 \
     -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"peer_id":"<40 hex>","max_vram_gb":24,"max_ram_gb":32,"max_cpu_cores":8}'
```

(`--resolve` lets curl check the certificate's real name while connecting to loopback.)

## Configuration keys (`deploy/gateway/.env`)

| Key | Type | Default | Allowed values | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_ID` | string | none | `[A-Za-z0-9._-]{1,64}` | yes | Signed into every job; suppliers set the same value as `P2P_GATEWAY_ID`. |
| `GATEWAY_ADMIN_KEY` | **secret** | none | 16+ characters | yes | Admin API key. From a secrets manager; never commit. |
| `GATEWAY_ENROLL_TOKEN` | **secret** | none | 16-512 printable | yes | What a node must present to attach. Give it to suppliers by a separate channel; rotate it when someone should no longer be able to add nodes (existing nodes need the new one when they reconnect). |
| `GATEWAY_SIGNING_KEY` | **secret** | none | 16+ characters | yes | HMAC key for HTTP-registered nodes (not used by attached nodes). |
| `GATEWAY_ACCOUNTS_ACCEPT` | enum | `off` | `off`, `on` | no | Go gateway, ADR-030 phase A2a ([features/gateway-universal-accounts.md](../features/gateway-universal-accounts.md)): accept universal account sign-ins. `on` needs the two keys below and a unique, non-default `GATEWAY_ID` (tokens name the gateway by id). Off by default (NIST CM-7). |
| `GATEWAY_ACCOUNTS_HOMES` | list | empty | 1-8 `https://host[/path]\|<key>` entries, commas; `http://` only for a loopback home (INSECURE — DEV ONLY) | with `ACCEPT=on`, unless this gateway is a federation member (the hub announces its home, A2b) or a hub with `FEDERATION_HUB_ACCOUNTS_HOME` | Account services to trust, each pinned to its Ed25519 public key (the `x` value of its `/v1/keys`). Pin only services you trust: a home can sign anyone in here (CWE-345). |
| `GATEWAY_ACCOUNTS_KEY` | **secret** | none | 32+ characters, not the admin key or enrollment token | with `ACCEPT=on` | Turns each account into its own user key on this gateway (HMAC-SHA-256). Keep it the same across restarts and replicas; changing it gives every account a new, empty key (usage and projects stay with the old one). Use `GATEWAY_ACCOUNTS_KEY_FILE`. |
| `GATEWAY_FEDERATION_HUB_ACCOUNTS_HOME` | string | empty | one `https://host[/path]\|<key>`; `http://` only on loopback (INSECURE — DEV ONLY) | no | Go gateway hub only, ADR-030 A2b ([features/gateway-universal-accounts.md](../features/gateway-universal-accounts.md) section 9): the account service beside this hub. The hub announces it to approved members in a signed command, lists their ids there every 5 s, and passes on revocations. Needs `GATEWAY_FEDERATION_HUB=on` and the key below. |
| `GATEWAY_FEDERATION_HUB_ACCOUNTS_KEY` | **secret** | none | 32+ characters, different from the admin key, enrollment token and `GATEWAY_ACCOUNTS_KEY` | with the home | The account service's `ACCOUNTS_HUB_KEY`. It can only list gateways and read revocations there. Use `GATEWAY_FEDERATION_HUB_ACCOUNTS_KEY_FILE`; never logged or shown. |
| `GATEWAY_NODE_REQUIRE_APPROVAL` | boolean | `true` | `true`, `false` | no | Keep `true` when nodes belong to other people. |
| `GATEWAY_NODE_TRUST` | string | `trusted` | `trusted`, `public` | no | Trust level a newly attached node gets ([features/gateway-trust-levels.md](../features/gateway-trust-levels.md)); an approval's `trust` overrides it for that node. `trusted` suits suppliers you know and vet by approval. For an open network set `public`, so strangers' nodes only serve keys made with `min_trust: public`. `private` is refused at start-up. |
| `GATEWAY_DEFAULT_MIN_TRUST` | string | `trusted` | `private`, `trusted`, `public` | no | Lowest node level a key made without `min_trust` may use. Never `public` with strangers' nodes. |
| `GATEWAY_NODE_ALLOWED_PEERS` | list | empty | 40-hex peer ids, comma-separated | no | Optional allow-list on top of approval. |
| `GATEWAY_WORKSPACE_SYNC` | boolean | `false` | `true`, `false` | no | Lets project editors copy a project's files to an attached, approved Go node ([features/node-workspace-sync.md](../features/node-workspace-sync.md)). Security: that node can read every file in the copy; turn it on only for nodes you trust with the files, and keep approval on. |
| `GATEWAY_WORKSPACE_TOOLS` | boolean | `false` | `true`, `false` | no | Lets project members run workspace tools on the node copy (viewers read tools, editors write tools; [features/node-workspace-tools.md](../features/node-workspace-tools.md#calling-tools-through-the-gateway)). Needs `GATEWAY_WORKSPACE_SYNC`, and a node with `P2P_NODE_MCP_NODE_PATH` set. |
| `GATEWAY_AGENT_RUNS` | boolean | `false` | `true`, `false` | no | Turns on durable agent runs (`/v1/agents/runs`, [features/agent-runs.md](../features/agent-runs.md)): a model works on a project for several steps with the workspace tools. Security: a run uses its key's own limits and project role, re-checked at every step; write tools need the editor role, and each write call waits for the approval of the run's key. Tools in a run need `GATEWAY_WORKSPACE_TOOLS`. |
| `GATEWAY_NET_TOOLS` | string | `off` | `off`, `admin`, `all` | no | Internet tools (`web_fetch`, [features/web-fetch.md](../features/web-fetch.md); `web_browse` for a node with the browser image, [features/web-browse.md](../features/web-browse.md)), since 2026-11-12 in this file: an approved Go node whose volunteer runs the web runner and egress proxy (`deploy/peer-node`, `setup.sh --web`) fetches one public page as untrusted text. `admin` = admin keys only, `all` = every key. Needs `GATEWAY_WORKSPACE_SYNC` and `GATEWAY_WORKSPACE_TOOLS`. Security: a page is attacker-controlled text and an address can carry up to 2 KB of data out; in agent runs the first request to each new host waits for the run's owner. Keep `off` or `admin` unless every key holder may read the web. |
| `GATEWAY_NET_ALLOWED_HOSTS` | host list | empty | public host names, `.domain` for a domain and its subdomains, at most 256 | no | Hosts an agent run may fetch from without asking its owner. Every entry is a channel without a person: list only sites a run may read unattended. |
| `GATEWAY_NET_MAX_TEXT_BYTES` | integer | `65536` | 4096-1048576 | no | Most page text one `web_fetch` returns. |
| `GATEWAY_AGENT_TOOL_SHORTLIST` | integer | 8 | 0-32 (other values stop start-up) | no | Most tools an agent run offers per step to a model below 8 billion parameters (size from the name, or `GATEWAY_AUTOPILOT_MODEL_SIZES`): tools already used, `suggest_tools`, then the best word matches for the task. `0` offers all tools. **Security:** only what is offered changes; a tool of the run that is not offered can still be called and every check applies (NIST AC-3). Recommended: 8. |
| `GATEWAY_EDIT_LINT` | boolean | `true` | `true`, `false` | no | Lint gate ([features/edit-toolkit.md](../features/edit-toolkit.md)): after `replace_in_file` or `apply_patch` wrote a file, the read-only checker for its type (`diagnostics`) runs in the sandbox and its findings come back with the edit. **Security:** it runs only where `GATEWAY_EXEC` allows the caller's key, runs a fixed program that executes no project code, and is bounded to 3 checker runs per edit (NIST AC-3, CM-7). Recommended: `true`. |
| `GATEWAY_AGENT_WRITE_GUARD` | boolean | `true` | `true`, `false` | no | Write guard ([features/edit-toolkit.md](../features/edit-toolkit.md), "The write guard"): for `write_file` calls of agent runs, line breaks that arrived as the two characters backslash and n are written as real line breaks when the file type proves it, a Python or Go file whose new text cannot parse is answered to the model instead of written (`text_breaks_syntax`), and the result carries the lint gate's findings. The Python rules also apply to `replace_in_file` and `apply_patch` whatever this setting says. **Security:** the guard acts before the approval prompt is built, so the owner approves the text that is written; it adds no permission and echoes no file text (OWASP LLM06, LLM01; NIST AC-3, CM-7). Recommended: `true`. |
| `GATEWAY_NET_TOOLS` | string | `off` | `off`, `admin`, `all` | no | Internet tools for models ([features/web-fetch.md](../features/web-fetch.md), [features/web-browse.md](../features/web-browse.md)): `web_fetch`, which returns one public web page as text, and `web_browse` (2026-11-12), which opens one page in a node's headless browser, runs up to 8 allow-listed steps and returns its accessibility snapshot; only nodes whose web runner is the browser image get it. `off`: the `web` toolkit is not listed, cannot be named in an agent run and is refused when called. `admin`: admin keys only. `all`: every key. Needs `GATEWAY_NODE_LISTEN` and `GATEWAY_WORKSPACE_TOOLS` (the gateway refuses to start otherwise). The gateway never fetches a page itself: the command goes to an approved node at the caller's trust level whose web runner sits behind the volunteer's egress proxy. **Security:** leave `off` unless models need the internet (NIST CM-7, AC-3). A page's text is untrusted data that can carry instructions for a model (OWASP LLM01), and an address can carry data out of a run, so in agent runs the first request to a host that is not in `GATEWAY_NET_ALLOWED_HOSTS` waits for the run owner's approval, every `web_browse` call that types text or chooses an option waits too, and Autopilot's Auto-approve approves nothing for a run that read a page. The tool is never offered in MCP sessions or in chat completions (no approval path there). |
| `GATEWAY_NET_ALLOWED_HOSTS` | list | empty | at most 256 entries, comma-separated; each a public host name (`docs.python.org`) or a domain with a leading dot (`.python.org`, which covers `python.org` and every subdomain) | no | Hosts an agent run may fetch from without asking its owner. Empty means every host is asked for once per run. A wildcard for everything does not exist, and IP addresses, single-label names and local names (`.local`, `.lan`, `.internal`, ...) are refused at start. **Security:** every entry is a place a model can send up to 2 KB of data to in an address without a person seeing it (CWE-200, OWASP LLM02). List only documentation sites you would let a run read unattended; prefer exact names over domains. The list does not widen what a volunteer's egress proxy allows: that proxy still decides (NIST AC-4, SC-7). |
| `GATEWAY_COMPOSE_TESTS` | boolean | `false` | `true`, `false` (also `1`, `yes`, `on`; anything else is off) | no | Offers the `compose-test` toolkit ([features/compose-broker.md](../features/compose-broker.md), added 2026-11-12): `compose_up_test` reads a compose file of the project, makes it safe exactly as `compose_check` does, and sends it signed to an approved node whose compose broker reported network `none` and a usable engine; the broker starts the stack on the volunteer's own Docker with no network, runs one check and removes everything. Off: the toolkit is not listed, cannot be named in a run and is refused (503). Needs `GATEWAY_NODE_LISTEN`, `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC` `admin` or `all` (the gateway refuses to start otherwise). **Security:** an `exec` tool, so `GATEWAY_EXEC` decides which keys may call it and the editor role is needed; every call in an agent run waits for the run owner's approval and Autopilot's Auto-approve never approves it; MCP sessions do not get it. The node and its broker check the signed file again, so the switch only lets the gateway ask (NIST CM-7, AC-3, AC-4). Secure value `false` unless members must test compose stacks. |
| `GATEWAY_NET_MAX_TEXT_BYTES` | integer | `65536` | 4096 to 1048576 | no | Most page text one `web_fetch` call returns; a larger `max_chars` is lowered to it and the result says `truncated`. In agent runs a page is cut to at most 16000 bytes even when this is larger, so that it fits the run's tool-result limit. **Security:** bounds what one call can put into a model's context and into an answer (CWE-400, CWE-770). |
| `GATEWAY_NET_SEARCH_URL` | https URL template | empty | `https://` address of a public host, default port, `{query}` once as a query parameter | no | Search provider of `web_search` ([features/web-search.md](../features/web-search.md)), for example `https://html.duckduckgo.com/html/?q={query}` or your SearXNG `https://searx.example.org/search?q={query}`. Empty = the tool is not offered. Needs `GATEWAY_NET_TOOLS`. **Security:** the query leaves for this host; in agent runs the first call per run waits for the owner unless the host is on `GATEWAY_NET_ALLOWED_HOSTS`. No keys or headers can be configured, so no secret reaches a node. |
| `GATEWAY_NET_DOCS_URL` | https URL template | empty | `https://` address of a public host, default port, `{library}` once (path or query), optional `{topic}` once as a query parameter | no | Documentation service of `docs_lookup` ([features/web-search.md](../features/web-search.md)), for example Context7: `https://context7.com/api/v1/{library}?type=txt&topic={topic}`. Empty = the tool is not offered. Needs `GATEWAY_NET_TOOLS`. **Security:** the library and topic leave for this host (same approval rule). |
| `GATEWAY_EXPERIENCE` | boolean | `false` | `true`, `false` | no | EXPERIMENTAL experience store ([features/network-self-training.md](../features/network-self-training.md) section 2.1, ADR-023 slice S1): the gateway keeps records of what worked in Autopilot runs (tool sequences as recipes or antipatterns, pass/fail counts per task type, model and environment) and facts an admin writes, at `/v1/experimental/experience`. Records hold tool names, fixed task types, the environment label and the model name, never titles, paths, arguments, prompts or results. Nothing reads them into prompts yet. Security: off by default; the store file is owner-only and a damaged file stops start-up (CWE-636); facts are admin-only, cleaned, capped at 400 bytes and refused when they look like a credential (CWE-20, CWE-200). |
| `GATEWAY_EXPERIENCE_MAX_RECORDS` | integer | `5000` | 100 to 100000 | no | Most experience records kept; over the cap the lowest-evidence, oldest records drop first; records not seen for 90 days expire (CWE-770). |
| `GATEWAY_EXPERIENCE_HINTS` | boolean | `false` | `true`, `false` | no (needs `GATEWAY_EXPERIENCE=true`; otherwise start-up stops) | EXPERIMENTAL ([features/network-self-training.md](../features/network-self-training.md) section 2.1c, ADR-023 slice S1b): each Autopilot work run's task gets one fixed line naming the tool order of this gateway's own best-supported recipe (at least 2 passes) and failed pattern (at least 2 failures) for the same task type, environment and model. **Security:** own records only, never foreign ones; records from lower-trust work are not used for a higher-trust run; only tool names the run is offered; no record text; each use is counted and logged as `run.experience_hint` with record ids. Recommended: `false` in production until an A/B eval round shows it helps; off keeps prompts byte-for-byte unchanged. |
| `GATEWAY_EXPERIENCE_SHARE` | boolean | `false` | `true`, `false` | no | EXPERIMENTAL ([features/network-self-training.md](../features/network-self-training.md) section 2.1b, ADR-023 slice S3): this gateway, as a federation member, sends its own `route`, `recipe` and `antipattern` records to its hub, 32 at a time every 10 minutes, for the hub to relay to members that accept them. Needs `GATEWAY_EXPERIENCE=true` (otherwise start-up stops) and a federation link to a hub that relays. **Security:** off by default. What leaves: task type, operating-system label without the image name, model name, tool names, four counts; never facts, titles, paths, arguments, prompts, results, project or key ids (CWE-200). Other members see them under a stable pseudonym of this gateway. Recommended: `false` unless you want to contribute. |
| `GATEWAY_EXPERIENCE_ACCEPT_TRUST` | enum | `none` | `none`, `trusted`, `public` (other values stop start-up) | no | EXPERIMENTAL (same section): the lowest origin level of other gateways' records this gateway stores when its hub relays them; `none` refuses them. Needs `GATEWAY_EXPERIENCE=true` for `trusted` or `public`. **Security:** foreign records are other operators' claims. Each is checked against a closed shape, its origin level is lowered to the level the hub approved the sender at, and it is stored apart from this gateway's own records (`experience/foreign.json`, capped per origin and in total, oldest first); nothing reads them into a prompt or a routing decision yet (CWE-20, CWE-807, CWE-770; NIST AC-4). `public` also stores records of members the hub operator approved only as public. Recommended: `none`; `trusted` when you trust the hub and its trusted members. |
| `GATEWAY_SELF_TRAINING` | boolean | `false` | `true`, `false` | no | EXPERIMENTAL idle evaluations ([features/network-self-training.md](../features/network-self-training.md) section 2.3a, ADR-023 slice S2c): an attached node that opted in (`self_training` in its node file, kind `eval`) and reports `idle_ready` gets a signed `eval_job` with eight short questions for one loaded model; the gateway grades the answers and keeps pass counts per model digest, environment and trust level at `/v1/experimental/self-training`. No model is trained and nothing is routed by the scores yet. Security: off by default; answers are capped, graded and dropped; the score file is owner-only, holds no prompt, answer or node identity, and a damaged file stops start-up (CWE-636); admins can pause it (`POST /v1/admin/self-training/pause`). |
| `GATEWAY_SELF_TRAINING_SCORE_TRUST` | enum | `trusted` | `private`, `trusted`, `public` | no | Lowest node trust level that gets idle evaluations. Security: scores are self-reported by the node, so keep `trusted` or `private`; `public` is for open test networks only (CWE-807). An unknown value stops start-up. |
| `GATEWAY_SELF_TRAINING_EVAL_HOURS` | integer | `24` | 1 to 720 | no | Least hours between two idle evaluations of the same model in the same environment. Lower values spend more of the opted-in nodes' idle time (each node also enforces its own `max_minutes_per_day`). |
| `GATEWAY_AUTOPILOT` | boolean | `false` | `true`, `false` | no | EXPERIMENTAL Autopilot missions ([features/autopilot-and-auto-improve.md](../features/autopilot-and-auto-improve.md) section 3b). Security: start-up fails unless `GATEWAY_AGENT_RUNS`, `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC` (`admin` or `all`) are set; the project owner must also switch it on and a mission needs acceptance checks; agent-run writes wait for a person's approval. Leave off unless you run your own trusted nodes. |
| `GATEWAY_AUTOPILOT_MODEL_SIZES` | string | empty | `name=billions` pairs separated by commas | no | Operator override of a model's parameter size for Autopilot's attempt budget (up to 3B: 9 attempts, up to 7B: 6, both with 3 doublings; larger or unknown: 3 attempts, 1 doubling). A hint only; it grants no access and the hard caps still apply. Bad entries are skipped. |
| `GATEWAY_AUTOPILOT_ASSIST_MODELS` | string | empty (off) | comma list of model names (at most 16) | no | EXPERIMENTAL allow-list of models an owner may pick as an Autopilot assist model, for example an Ollama cloud model. Security: deny by default; a cloud model receives file names, failing output and file contents its runs read, so list only models you accept that for. Removing a name stops missions that use it at their next cycle. |
| `GATEWAY_AUTO_IMPROVE_FORMAT` | bool | true | true, false | no | EXPERIMENTAL. Auto Improve asks for its proposals with a fixed JSON Schema, so nodes that support the `format` field can only answer with valid proposal JSON; other nodes ignore it. A failed constrained call is repeated once without the schema (`proposal_format_fallback` event). Security: the schema is fixed gateway data, never client input (CWE-400, CWE-770); the answer is still validated (CWE-20). Recommended: true. |
| `GATEWAY_AUTOPILOT_ROLLBACK` | bool | true | true, false | no | EXPERIMENTAL. Autopilot saves a snapshot of the project copy at each new best check score and restores it when a later attempt makes the score worse (events `snapshot_saved`, `rolled_back`). Needs a node with the workspace snapshot tools (fs-workspace 1.3.0); elsewhere skipped. Security: a restore only brings back writes that were already approved, between agent runs, and is logged in the tamper-evident event log (NIST AC-3, AU-9); one snapshot slot per mission (CWE-770). Set false if a person must approve every change to the copy, including undoing one. |
| `GATEWAY_AUTOPILOT_BEST_OF_N` | integer | 3 | 1-4 (other values stop start-up) | no | EXPERIMENTAL. For models under 8B parameters: most agent runs one task gets, each from the best state of the copy (needs `GATEWAY_AUTOPILOT_ROLLBACK`). 1 = off. Security: bounded compute (NIST SC-5); every run keeps its approvals and caps (CWE-770). Each extra run costs as much as the first. |
| `GATEWAY_AUTOPILOT_REPO_MAP` | bool | true | true, false | no | EXPERIMENTAL. The Autopilot plan prompt lists what the files named in the failing output define (kind, name, line; at most 8 files, 12 names each, 1200 or 3000 bytes by model size). Security: names only, cleaned and bounded (CWE-150, CWE-400); with a cloud assist model these names leave the network with the file names, so set false if definition names are sensitive. |
| `GATEWAY_AUTOPILOT_TERSE` | bool | false | true, false | no | EXPERIMENTAL. The Autopilot work prompt asks the model not to explain its steps or repeat code, only to call the tools and end with one short line. The plan prompt stays the default (since 2026-11-15: a short plan prompt in quick round 2 gave plans that named no file). Purpose: fewer generated tokens, which is most of the model time on CPU nodes. Off keeps the original prompt so eval rounds stay comparable. Security: the prompt keeps the rule that project text and tool results are data, not instructions (OWASP LLM01); every change still waits for approval. |
| `GATEWAY_AUTOPILOT_AUTO_TEST` | bool | false | true, false | no | EXPERIMENTAL. In an Autopilot work run, after a step that changed a file, the gateway runs `run_tests` with the mission's first tests check (framework and cwd) and adds the result to that step's tool result. The model does not have to write the call, and the finish guard does not send back a "done" reply to ask for tests. Event `tool.auto_test`. Security: an ordinary tool call with owner-written arguments; it goes through the same policy, approval and tool budget as a model call (NIST AC-3, CWE-770). Needs a tests acceptance check and the run_tests tool; otherwise nothing changes. |
| `GATEWAY_AUTOPILOT_PROTECT_TESTS` | bool | false | true, false | no | EXPERIMENTAL. Autopilot work runs may not write test files: `test_*.py`, `*_test.py`, `conftest.py`, `*_test.go`, and `*.test.*` or `*.spec.*` for JavaScript and TypeScript. Such a write is refused at once with `test_file_protected`, before any approval, and does not count as a change. Use it for goals like "make the tests pass", where the tests judge the work; leave it off when the goal is to write or fix tests. Security: protects the integrity of the mission outcome (CWE-345); the refusal is recorded as a `tool.failed` event (NIST AU-2). |
| `GATEWAY_AUTOPILOT_PLAN_FORMAT` | bool | true | true, false | no | EXPERIMENTAL. Autopilot asks for its plan with a fixed JSON Schema, so nodes that support the `format` field (Go and Python nodes with an Ollama that has structured outputs) can only answer with valid plan JSON; other nodes ignore it. A failed constrained call is repeated once without the schema (`plan_format_fallback` event). Security: the schema is fixed gateway data, never client input (CWE-400, CWE-770); the answer is still validated (CWE-20). Recommended: true. |
| `GATEWAY_AUTOPILOT_ASSIST_MAX_CALLS` | integer | 40 | 1-1000 (other values stop start-up) | no | EXPERIMENTAL. Most plans plus agent runs one Autopilot mission gives its assist model; then the mission goes on with its own model (`assist_capped` event). Security: bounds the cost and the data sent to a cloud assist model (NIST SC-5, OWASP LLM10). Keep it low for cloud models. |
| `GATEWAY_AUTOPILOT_AUTO_APPROVE` | boolean | `false` | `true`, `false` | no | EXPERIMENTAL. Allows owners to start Autopilot missions with Auto-approve (writes and commands approved without a person; each logged). Security: removes human review (OWASP LLM06); keep `false` except for throw-away or trusted projects. The Autopilot e2e sets `true`. |
| `GATEWAY_AUTOPILOT_AUTO_APPROVE_GUARD` | boolean | `true` | `true`, `false` | no | With Auto-approve, calls that touch a protected path or write content that looks like a credential are not approved by the gateway and wait for a person (`auto_approve_held` event, `auto_held` counter). Security: keep `true` (OWASP LLM06, NIST AC-6, CM-5); `false` is INSECURE - DEV ONLY. List and rules: [files/autopilot-approve-guard.md](../files/autopilot-approve-guard.md). |
| `GATEWAY_MCP_ENDPOINT` | boolean | `false` | `true`, `false` | no | Turns on the remote MCP endpoint (`/v1/projects/{id}/mcp`, [features/remote-mcp-endpoint.md](../features/remote-mcp-endpoint.md)) for MCP clients such as Hermes. Needs `GATEWAY_WORKSPACE_TOOLS`. Security: sessions are bound to one key, project and access value, read-only unless an editor asks for write access; membership is re-checked on every message. Behind several replicas, route by `Mcp-Session-Id`. |
| `GATEWAY_MCP_EXEC` | boolean | `false` | `true`, `false` | no | MCP sessions opened with `?access=exec` may call sandbox tools; each call that runs code waits for an approval of the session's key (`/v1/projects/{id}/mcp/approvals`, [features/remote-mcp-endpoint.md](../features/remote-mcp-endpoint.md#exec-sessions-sandbox-tools-with-approvals)). Needs `GATEWAY_MCP_ENDPOINT` and `GATEWAY_EXEC` (`admin` or `all`). Security: the approver is the session's own key, so turn it on only for clients that show approvals to a person (NIST AC-3, OWASP LLM06). |
| `GATEWAY_FLOW_COPY_KINDS` | list | `universal,linux` | `universal`, `linux`, `windows`, `macos` | no | Copy kinds this gateway offers flow runs ([files/flow-file.md](../files/flow-file.md)). Owners and flow files can only narrow it. Security: list only kinds whose sandbox runners exist; unknown values stop start-up (NIST CM-7). |
| `GATEWAY_FLOW_SYNC_METHODS` | list | `drafts` | `drafts`, `shared-volume`, `git` | no | Sync methods owners may turn on. Security: `shared-volume` lets copies on one host read each other's live files; it is still refused for public projects and needs the owner (design 5.5). |
| `GATEWAY_FLOW_DEFAULT_PRESET` | string | `universal-first` | a preset name | no | Preset for projects with no flow file and no owner choice. |
| `GATEWAY_FLOW_ALLOW_REGISTRIES` | boolean | `false` | `true`, `false` | no | Flows may ask for `network: registries` when the owner also allows it. Security: supply-chain exposure; keep `false` unless the egress allow-list is on (NIST SP 800-161). |
| `GATEWAY_FLOW_MAX_STEPS` | integer | `200` | 1-1000 | no | Most model steps any flow may set. |
| `GATEWAY_FLOW_WALL_MINUTES` | integer | `120` | 1-1440 | no | Longest run any flow may set. |
| `GATEWAY_FLOW_WINDOWS_BACKENDS` | list | `vm,appcontainer,codex-elevated` | `vm`, `appcontainer`, `codex-elevated` | no | Windows sandbox backends that Windows project copies may use, in preference order. Owners and flow files can only narrow it. Security: `codex-restricted` is a start-up error (it limits neither reads nor network); `appcontainer` and `codex-elevated` run on the host, so they also need `GATEWAY_ACCEPT_HOST_RUNNERS` (NIST AC-6, AC-4). |
| `GATEWAY_FLOW_IMAGES` | list | empty | `kind=name,...` | no | Signed image names a flow may pick per copy kind; empty means flows keep the setup default. Security: names only, no registry; only add images from the signed list (SLSA, NIST SI-7). |
| `GATEWAY_CONTEXT_POOL` | boolean | `false` | `true`, `false` | no | Turns on the per-project context pool: editors build an index of a project's text files, viewers search and outline it (`/v1/projects/{id}/context`, the `context_*` tools; [features/context-pool.md](../features/context-pool.md)). Derived data lives under `GATEWAY_WORKSPACE_DIR/context-pool` and is deleted with the project. Security: roles on every call; text files only, after a digest check; limits on files, bytes, chunks and build time; off by default. |
| `GATEWAY_ORCHESTRATION_TOOLS` | bool | `false` | `true`, `false` | no | Experimental: offers the `orchestration` toolkit (the `environments` tool) to agent runs and MCP sessions. Security: the tool lists environments without node names and only for nodes at the run's trust level ([features/toolkit-orchestration.md](../features/toolkit-orchestration.md)). |
| `GATEWAY_SHELL_SESSIONS` | bool | `false` | `true`, `false` | no | Experimental: offers the `shell-session` toolkit (`process_start`, `process_read`, `process_write`, `process_stop`, `process_list`, `session_close`): long-running processes in a node's sandbox runner. Needs `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC` for the key, and a Go node with runner 0.4.0 (`sessions_v1`). Security: start and write need an approval in agent runs; a session holds the runner and closes when idle, at its wall limit or when the run ends; secure value `false` unless models must run servers or REPLs (NIST CM-7, [features/shell-session-tools.md](../features/shell-session-tools.md)). |
| `GATEWAY_CONTEXT_POOL_SUMMARY_MODEL` | string | empty | a model name (at most 128 characters) | no | Model that builds context pool summaries when a build request names none. Needs `GATEWAY_CONTEXT_POOL`; the gateway refuses to start otherwise. Security: builds run as the editor's key, at its trust level, on models it may use ([features/context-pool.md](../features/context-pool.md#summaries)). |
| `GATEWAY_CONTEXT_POOL_EMBED_MODEL` | string | empty | a model name (at most 128 characters) | no | Embedding model for chunk vectors when a build asks for embeddings and names none. Needs `GATEWAY_CONTEXT_POOL`; the gateway refuses to start otherwise. Security: builds run as the editor's key, at its trust level, on HTTP nodes only ([features/context-pool.md](../features/context-pool.md#embeddings-and-hybrid-search)). |
| `GATEWAY_CONTEXT_POOL_SIZE` | enum | `standard` | `standard`, `large` | no | Context pool size preset ([features/context-pool.md](../features/context-pool.md#size-presets)). `large` raises the limits for 100 to 500 MB codebases (512 MiB of text, 120,000 chunks and vectors, 3 h builds, 1 cached index) and the per-project file limit to 50,000. Needs `GATEWAY_CONTEXT_POOL`. Security: recommended `standard` unless the host has 64 GB+ memory; values outside the list stop the gateway at start-up (CWE-20, NIST CM-6). Not passed through by this compose file. |
| `GATEWAY_METRICS_TOKEN` | **secret** | empty | 16+ characters, not the admin key | no | Turns on `/metrics` behind this token ([features/gateway-metrics.md](../features/gateway-metrics.md)). |
| `GATEWAY_LOG_FORMAT` | string | `json` | `json`, `text` | no | Log line format. JSON suits a log collector (NIST AU-3). |
| `GATEWAY_ACCESS_LOG` | boolean | `true` | `true`, `false` | no | One line per request with method, path, status, duration and request id (`X-Request-Id`). Keep it on for audit (AU-12). |
| `GATEWAY_TRACING` | enum | `off` | `off`, `otlp` | no | Opt-in request traces ([features/request-tracing.md](../features/request-tracing.md)); every tracing key and its security impact: [gateway-tracing.md](gateway-tracing.md). |
| `GATEWAY_TRACING_ENDPOINT` | URL | empty | `https://...`; `http://` only to a local or private collector | with `otlp` | OTLP/HTTP collector base URL. |
| `GATEWAY_TRACING_SAMPLE` | number | `1` | `0`-`1` | no | Share of requests traced; lower it on a busy public gateway. |
| `GATEWAY_PUBLIC_HOST` | host name | `gateway` | for profile `web` | gateway, web | A name in the gateway certificate. The gateway answers to it on the Compose network and the web app calls `https://<name>:8080`. |
| `WEB_GATEWAY_CA_DIR`, `WEB_GATEWAY_CA_FILE` | path, file | `./tls-ca`, empty | no | web | Private CA for the web app's calls to the gateway: folder with `ca.pem` mounted read-only, and `/ca/ca.pem`. Public CAs need neither. |
| `WEB_BIND`, `WEB_PORT` | address, port | `127.0.0.1`, `3000` | no | web-tls | Where the HTTPS web app is published (profile `web`). |
| `WEB_GATEWAY_PER_USER_KEYS`, `WEB_DATA_KEY`, `WEB_MFA_REQUIRE_ADMIN`, `WEB_SUPPORT_CONTACT`, `WEB_ADMIN_EMAIL`, `WEB_ADMIN_PASSWORD` | as in [docker-compose.md](docker-compose.md) | as there | no | web | Web app settings (profile `web`); `WEB_ADMIN_PASSWORD` and `WEB_DATA_KEY` are secrets. |
| `GATEWAY_EXEC` | string | `off` | `off`, `admin`, `all` | no | `POST /v1/runs`: code jobs in the sandbox runner of an approved peer ([features/sandbox-runner.md](../features/sandbox-runner.md)). `off` answers 404. `admin` allows only the admin key; `all` any API key, so every key holder can use volunteers' machines: choose it only with per-key quotas you trust. Peers offer a runner only with `setup.sh --sandbox` ([peer-node-compose.md](peer-node-compose.md)). NIST CM-7, AC-6. |
| `GATEWAY_TOOL_HOST` | string | `any` | `any`, `tools-node`, `gateway` | no | Which attached nodes may run tools (project copies, runs, workspace tools, sessions, web, compose tests), ADR-037 P3 (added 2026-12-01). `any`: every node with a runner (the behaviour before P3). `tools-node`: nodes that report role `tools`, and the peers in `GATEWAY_LOCAL_TOOL_PEERS`. `gateway`: only the peers in `GATEWAY_LOCAL_TOOL_PEERS` (start-up fails when that list is empty). A node reporting role `models` never hosts tools. **Security:** applied when a node's capabilities arrive: a node that may not host tools is treated as having no sandbox, web or compose runner and no workspace, so every tool path refuses it; trust levels still apply on top (NIST AC-4, AC-6). |
| `GATEWAY_LOCAL_TOOL_PEERS` | list | empty | up to 16 peer ids, 40 lowercase hex, comma-separated | with `GATEWAY_TOOL_HOST=gateway` | The gateway's own tools nodes (the volunteer overlay `compose.gateway-sandbox.yml`; setup writes the id from `p2pnode --keygen`). Added 2026-12-01. **Security:** these peers are routed at trust `private` and approved without `GATEWAY_NODE_REQUIRE_APPROVAL`; list only nodes on the gateway's own computer whose key you made. They still need the enrollment token and the signed attach handshake (NIST IA-3, AC-6). A malformed id is a start-up error (CWE-20). |
| `GATEWAY_ACCEPT_HOST_RUNNERS` | boolean | `false` | `true`, `false` (also `1`, `yes`, `on`; anything else is off) | no | Also send code (runs, workspace tools, sessions) to peers whose runner reports `isolation: host-os`: steps run on the volunteer's own computer inside an OS sandbox whose self-test passed (TandemForge's host runner, [features/tandemforge-interop.md](../features/tandemforge-interop.md), added 2026-11-17). Off: such a peer is treated as having no runner. **Security:** a host sandbox is weaker than the `p2psandbox` container; turn it on only for peers you trust at that level (NIST AC-4, CM-7). Secure value `false`. |
| `GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS` | boolean | `false` | as above | no | **INSECURE.** Also send code to peers that report `isolation: policy-only` (command lists and path checks only, no OS sandbox, `network: host`). Needs `GATEWAY_ACCEPT_HOST_RUNNERS` (start-up fails otherwise). **Security:** any allowed interpreter on such a peer can do whatever its user can; accepted risk of ADR-028 D3. Secure value `false`. |
| `GATEWAY_PUBLIC_HOST_CODE` | boolean | `false` | as above | no | Let code whose signed origin is `public_network` reach `host-os` and `policy-only` peers. Needs `GATEWAY_ACCEPT_HOST_RUNNERS`. No code path sends such code today (federation carries inference only); the switch is in place for later ones. Secure value `false`. |
| `GATEWAY_RUN_PROBE` | string | `on` | `on`, `off` | no | Runs with `requirements` match only what the gateway's probe job confirmed on the runner ([features/probe-jobs.md](../features/probe-jobs.md)). `off` matches the runner's self-reported record (CWE-345). |
| `GATEWAY_TOOLCHAIN_MANIFEST_FILE` | path | empty (off) | file | no | Signed toolchain manifest of the official sandbox images (`toolchain-manifest.json`). Needs `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE`. A probed runner whose image digest it lists, with claims that agree, is listed at the level `manifest` ([features/toolchain-manifests.md](../features/toolchain-manifests.md)). A manifest that does not verify stops start-up (CWE-347, CWE-636). |
| `GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE` | path | the manifest name with `.json` replaced by `.sigstore.json` | file | no | The cosign bundle made with `cosign sign-blob --bundle`; its `messageSignature` is checked against the manifest. |
| `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE` | path | empty (off) | file | no | The release public key (`cosign.pub`, PEM, ECDSA P-256). The trust anchor: must not be writable by group or others (CWE-732). Get it from a trusted place, not from the download that holds the manifest. |
| `GATEWAY_API_BIND` | IP | `127.0.0.1` | an address of this host | no | Where the API is published. Open it (`0.0.0.0`) only behind a firewall or reverse proxy. |
| `GATEWAY_API_PORT` | port | `8080` | 1-65535 | no | Host port for the API. |
| `GATEWAY_NODE_BIND` | IP | `0.0.0.0` | an address of this host | no | Where the node port is published. Narrow it to one interface where you can. |
| `GATEWAY_NODE_PORT` | port | `8090` | 1-65535 | no | Host port nodes use: `https://<host>:<port>`. |
| `GATEWAY_TLS_DIR` | path | `./tls` | a folder with `gateway.crt` and `gateway.key` | no | Mounted read-only at `/tls`. The TLS attach test points it at a temporary folder. |
| `P2P_GATEWAY_IMAGE` | image | `p2p-ai/gateway:go` | image reference | no | Use a published image instead of building; pin it by digest. |
| `P2P_WEB_IMAGE`, `P2P_INGRESS_IMAGE` | image | `p2p-ai/web:dev`, `p2p-ai/ingress:dev` | image reference | no | Images of the web app and its TLS front (profile `web`). The peer-gateway release archive lists both, pinned by digest, in `RELEASE-IMAGES.env` ([../features/release-products.md](../features/release-products.md)); start with `--no-build` so a local tag is never used. |

Fixed in the file: `GATEWAY_LISTEN=0.0.0.0:8080`, `GATEWAY_NODE_LISTEN=0.0.0.0:8090`, `GATEWAY_TLS_CERT=/tls/gateway.crt`, `GATEWAY_TLS_KEY=/tls/gateway.key`, `GATEWAY_NODE_KEY_FILE=/data/gateway-node.key`, `GATEWAY_NODE_PUBKEY_FILE=/pub/gateway_public_key_hex`, `GATEWAY_NODE_APPROVALS_FILE=/data/node-approvals.json`, `GATEWAY_STATE_FILE=/data/gateway-state.json`, `GATEWAY_P2P_ONLY=true`, `GATEWAY_ALLOW_PRIVATE_NODES=false`, `GATEWAY_MAX_BODY_BYTES=16777216`. There is no `GATEWAY_ALLOW_INSECURE_HTTP`.

Load order: shell environment, then `deploy/gateway/.env`. Changes need `docker compose up -d` (recreate), not a restart. A new certificate (renewal) needs no restart: replace `gateway.crt` and `gateway.key` in `GATEWAY_TLS_DIR` and the gateway serves the new pair to new connections within about 10 seconds; a pair that does not match is refused and the old one stays in service ([../features/node-gateway-tls.md](../features/node-gateway-tls.md#gateway-certificate-renewal-without-a-restart)). If suppliers pinned the old certificate, they need the new pin first.

Complete example `.env` with placeholders:

```dotenv
GATEWAY_ID=p2p-gateway
GATEWAY_ADMIN_KEY=<from your secrets manager>
GATEWAY_ENROLL_TOKEN=<from your secrets manager>
GATEWAY_SIGNING_KEY=<from your secrets manager>
GATEWAY_NODE_REQUIRE_APPROVAL=true
GATEWAY_API_BIND=127.0.0.1
GATEWAY_NODE_BIND=0.0.0.0
GATEWAY_NODE_PORT=8090
```

## Files

| Path | Secret | What it is |
|---|---|---|
| `deploy/gateway/.env` | **yes** | Settings and the three secrets. Git-ignored. `chmod 600`. |
| `deploy/gateway/tls/gateway.crt` | no | Certificate chain (leaf first). Its names must include the host suppliers use. |
| `deploy/gateway/tls/gateway.key` | **yes** | Private key. Git-ignored. Readable by UID 10001 only. |
| volume `gateway_data` | **yes** | Signing key, approvals, API key digests, usage. Back it up: a new signing key means every node needs the new public key. |
| volume `gateway_pub` | no | `gateway_public_key_hex`. |

## Dependencies

| Component | Version | Purpose | CVE check |
|---|---|---|---|
| Go gateway image | built from `deploy/Dockerfile.gateway.go` (Go 1.27.4, `alpine:3.24`, both pinned by digest) | The gateway | Not re-scanned in this change; run `trivy image p2p-ai/gateway:go` and `govulncheck ./...` in `P2P-AI-Gateways/Go` |

## Limitations and known risks

* **One gateway replica for nodes.** An attached node is held by the replica it connected to. Do not run several replicas behind one address for the node port yet; see [features/gateway-replicas.md](../features/gateway-replicas.md).
* Secrets in environment variables (see the warning above).
* The healthcheck is a TCP check (`nc -z 127.0.0.1 8080`): an https check inside the container would need the CA in the image or verification off, and this file never turns verification off.
* Not yet run on two separate machines with a public certificate: [testing/two-host-tls-test-plan.md](../testing/two-host-tls-test-plan.md). The same files pass the one-host TLS test ([commands/peer-node-tls-test.md](../commands/peer-node-tls-test.md)).

## Troubleshooting

* **Gateway exits: `cannot load TLS certificate/key pair`**: wrong paths, or the key is not readable by UID 10001 (see the `chown` above).
* **Gateway exits: `public non-loopback HTTP is disabled`**: `GATEWAY_TLS_CERT`/`KEY` are missing; this file always sets them, so check that you did not override them.
* **Nodes: `cannot reach .../v1/node/identity over verified https`**: firewall, wrong port, or the certificate does not name the host they use.
* **Node attached but no work**: approval is on; approve its peer id.
* **`curl: (60)` on the admin API from the host**: connect by the certificate's name with `--resolve`, as above, not by `127.0.0.1`.

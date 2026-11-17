# Internet tools, compose testing and desktop-style toolkits on volunteer nodes: design

Status: **design** (2026-11-11). Built so far: step 1, `compose_check` ([compose-lab.md](compose-lab.md)); step 2, the egress proxy ([egress-proxy.md](egress-proxy.md)); step 3: the web runner, the node forwarding `web_fetch`, and the gateway's `web_fetch` tool with `GATEWAY_NET_TOOLS`, the approval of new hosts and the stop of Auto-approve for runs that read a page ([web-fetch.md](web-fetch.md)); the web runner is not yet part of the main stack `deploy/compose.yml`; step 5, the node's compose broker (2026-11-12, [compose-broker.md](compose-broker.md); the gateway tool comes next). Decided by Pheonix on 2026-11-11: tested compose stacks run on the volunteer's own Docker behind the broker (not a nested engine). Requested by Pheonix on 2026-11-11: volunteer nodes should be able
to browse and search (Context7, Playwright, web fetch, public internet only, kept apart from the volunteer's LAN), test
Docker compose set-ups with checks that stop any reach into the volunteer's file system or LAN, and offer Desktop
Commander style tools on every operating system a volunteer runs. Owner: thread "Prebundle dev MCP tools and context
pooling". This page changes three rows of the table in [tool-capability-plan.md](tool-capability-plan.md), section 2,
where these were "gateway only", "later" or "no": the request stands, so the question here is how to do them safely.

## 1. Overview

| Part | What the model gets | Where it runs | Default |
|---|---|---|---|
| A. `net` toolkit | `web_search`, `web_fetch`, `docs_lookup` (Context7 or an offline index), `browser_*` (Playwright) | A new **web runner** container on the node that can reach the public internet only through an **egress proxy** | off; the volunteer turns it on |
| B. `compose-lab` toolkit | `compose_check` (read only: findings and a safe version of the file), later `compose_up_test` (start the safe version, run a check, tear down) | The checker is pure code; the stack runs on the volunteer's Docker engine through a **broker**, never through a socket given to the job | checker on; running off until the volunteer turns it on |
| C. `shell-session` and OS toolkits | Long-running commands, read their output, send input, stop them; the same tool names on every operating system; a toolkit bundle per task with notes kept between runs | Inside the sandbox runner of each environment, never on the volunteer's desktop | follows `GATEWAY_EXEC` |

What does **not** change: the code sandbox keeps `network_mode: none`; the job never gets a Docker socket; nothing
runs on the volunteer's own desktop session; every result stays untrusted data.

## 2. How it works

### A. Internet without the LAN

```mermaid
flowchart LR
  G[gateway] -- signed job --> N[node]
  N --> W["web runner (chromium, fetcher)\nnetwork: net-internal only, no workspace mount"]
  W -- "HTTP CONNECT" --> P["egress proxy\nresolves names itself, refuses private addresses"]
  P --> I((public internet))
  P -. refused .-> L[(volunteer LAN, router, host, cloud metadata)]
  S["code sandbox\nnetwork_mode: none"] -. no link .- W
```

1. **Two containers, two networks.** The web runner is attached only to a Docker network marked `internal: true`, so
   it has no route to anything except the proxy. Only the proxy also has an outside interface. A browser that ignores
   its proxy setting (WebRTC, QUIC, DNS) therefore reaches nothing.
2. **The proxy decides by address, after resolving.** It accepts `CONNECT host:443` and plain `GET` to port 80,
   resolves the name itself, and refuses the connection when any resolved address is loopback, private (10/8,
   172.16/12, 192.168/16), link-local (169.254/16, which holds cloud metadata), carrier NAT (100.64/10), multicast,
   unspecified, or the IPv6 equivalents (`::1`, `fc00::/7`, `fe80::/10`, IPv4-mapped). It then connects to exactly
   the address it checked, which defeats DNS rebinding. Ports other than 80 and 443 are refused. It is a small Go
   program (standard library, about 300 lines): a dialer with a `Control` hook, no third-party proxy to configure.
3. **Defence in depth on Linux:** an optional firewall rule in Docker's `DOCKER-USER` chain drops packets from the
   proxy's bridge to private ranges, so a proxy bug alone does not open the LAN. Docker Desktop (Windows, macOS) has
   no such hook; there the proxy's own check is the control, and the page says so.
4. **Tools** (new access class `net`):

   | Tool | Does | Limits |
   |---|---|---|
   | `web_fetch {url}` | GET one page, return readable text | GET only, 2 MB, 20 s, text and HTML only, no cookies kept |
   | `web_search {query}` | Results from the provider the operator configured: a SearXNG address, Brave, or Ollama's web search API | provider key read from a file; without a provider the tool is not offered |
   | `docs_lookup {library, topic}` | Library documentation: Context7 when the operator opts in, else the offline index (plan item 13) | the query leaves the machine with Context7; said in the tool description |
   | `browser_open`, `browser_snapshot`, `browser_click`, `browser_type` | Playwright on chromium (the `dev-web` image has both); pages come back as an accessibility-tree text, not pixels | one page per job, 60 s, traffic only through the proxy |

   Built on 2026-11-12 as one tool, `web_browse {url, steps}` ([web-browse.md](web-browse.md)): Playwright MCP and
   Chromium in the web runner's browser image (not a sandbox image), up to 8 steps per job, a new browser each call;
   calls that type or select wait for the owner in agent runs.

5. **Three switches, all off by default.** The volunteer (`P2P_NODE_NET_TOOLS` with a mode: `docs` = a short
   allow-list of documentation and package sites, or `open` = public internet minus a block list; plus requests per
   minute and megabytes per day). The gateway operator (`GATEWAY_NET_TOOLS`, per key like `GATEWAY_EXEC`). The project
   owner (the tools are named in the run like any tool).
6. **The exfiltration rule.** A model that read private project files and can call the internet can be talked into
   leaking them by a web page it read (prompt injection). So: the web runner has no workspace mount; requests carry no
   body and a URL of at most 2 KB; the first request of a run to a host that is not on the operator's allow-list waits
   for the owner's approval (then that host is approved for the run); and once a web result is in a run, Autopilot's
   Auto-approve stops approving writes and commands for that run (a person decides).

### B. Compose testing without a back door

The danger is concrete: whoever can talk to a Docker engine can mount the host's disk and is root on it. So the job
never gets a socket, and a compose file is never run as written.

1. **`compose_check` (first build).** Reads a compose file from the workspace and answers with `verdict`, `findings`
   and `sanitized`. It is an **allow-list**, not a search for bad words: only the keys in the table below survive,
   everything else is removed and reported, so a compose feature added next year is refused until someone reviews it.

   | Area | Kept | Removed or changed, always reported |
   |---|---|---|
   | Files of the host | named volumes without options, `tmpfs` | every bind mount (`/path:/x`, `./x:/y`, `~/x`, `C:\x`, `type: bind`), the Docker socket, `volumes_from`, volume `driver`/`driver_opts`, `external` volumes, `env_file`, `secrets`/`configs` from files, `extends`, `include` |
   | Network | networks declared in the file, rewritten to `internal: true`; `expose`; `network_mode: none` or `service:x` | `ports` (nothing is published on the host), `network_mode: host`, `external` networks, `macvlan`/`ipvlan`/`host` drivers, `extra_hosts`, `dns`, `links` to outside |
   | Privilege | `user`, `read_only`, `init` | `privileged`, `cap_add`, `devices`, `security_opt`, `pid`/`ipc`/`uts`/`userns_mode`/`cgroup` host modes, `sysctls`, `runtime`, `device_cgroup_rules`, GPU reservations |
   | Build | `image` (reported when not pinned by digest) | `build` in phase 1 (a build runs arbitrary code in the engine); a service left without an image is removed |
   | Always added | `cap_drop: [ALL]`, `no-new-privileges`, `restart: "no"`, memory, CPU and process limits (clamped), one internal network | |
   | Text | literal values | `${VAR}` is escaped to `$$`, so nothing of the node's environment is filled in |

   `sanitized` is written as JSON, which compose accepts. Only this output is ever run, never the original file, so
   a difference between our reader and compose's reader can lose a feature but cannot smuggle one in.
2. **`compose_up_test` (second build).** The node's **compose broker** takes the sanitized JSON, checks it again
   with the same allow-list (the node does not trust the gateway), starts it under a unique project name with an empty
   environment, waits for health checks or runs one check command in a named service, returns logs and exit codes, and
   removes containers, networks and volumes. Images come from registries on the volunteer's allow-list. Limits: 5
   services, 10 minutes, the volunteer's memory and disk budget.
3. **Isolation level, the open choice.** Phase 1 uses the volunteer's Docker engine behind the broker: the same trust
   as today's sandbox jobs (untrusted code in a hardened container on a shared kernel), and it works on Linux, Windows
   and macOS. A nested rootless engine (Sysbox or rootless Podman) or a small virtual machine isolates more but needs
   extra set-up and does not exist on Docker Desktop. See section 6.

### C. Desktop Commander style tools on every operating system

Desktop Commander gives a model a terminal with long-running sessions, process control and file editing on the
user's own computer. On a volunteer's machine that would be the back door part B closes. What we take is the
capability, inside the sandbox of each environment:

| Capability | Tool (same name on every OS) | State |
|---|---|---|
| Run a command, tests, a Python program | `run_command`, `run_tests`, `run_python` | built |
| Read, search, write, edit, patch files | `fs-workspace`, `edit` (`replace_in_file`, `apply_patch`) | built |
| Inspect the system | `os-linux` built, with Windows builds of its five tools since 0.2.0 (2026-11-12, Windows VM part 3d); `os-windows` (services, event log) built 2026-11-12 for Windows copies | yes (Linux images and the Windows VM) |
| Start a long-running process, read output, send input, stop it | new `shell-session`: `process_start`, `process_read`, `process_write`, `process_stop`, `process_list` | runner and node built 2026-11-12 ([sandbox-sessions.md](sandbox-sessions.md)); Go gateway tools built 2026-11-12, experimental ([shell-session-tools.md](shell-session-tools.md)) |
| The same checks on every environment | `test_matrix` (plan item 10) | built 2026-11-12 for Linux ([test-matrix.md](test-matrix.md)) |
| Desktop Commander's tool set under one name | bundle `desktop-commander` (16 of the tools above, with a note mapping Desktop Commander's tool names) | built 2026-11-12 ([tool-bundles.md](tool-bundles.md) section 1.1) |

- **Sessions** hold the sandbox runner for the run, like one long job (bounded: 3 processes running and 16 started per
  session, 10-600 s idle (default 300), at most 30 minutes by default, an output ring of 256 KiB per process). That is
  what lets a model start a server and then test it, or drive a REPL or a debugger.
- **Bundles.** A bundle is a named set of toolkits with a short note per operating system (which shell, which path
  separator, which test command), for example `dev-multi-os` = files, edit, exec, quality, shell-session, os tools
  and `test_matrix`. A run names the bundle instead of twelve tools; the shortlist for small models picks from it.
- **Kept context.** What a run learned about an environment ("pytest needs `-p no:cacheprovider` on the UBI image")
  is saved as project notes (`project-memory`, plan item 7) keyed by environment, and given to the next run there.
- **Other operating systems.** Linux images exist (Debian, Ubuntu, UBI). Windows needs a runner built on Windows
  containers (process isolation with a job object, no network) and macOS has no container story, so a macOS volunteer
  contributes through a Linux VM. The upstream Desktop Commander server can still be offered inside a sandbox through
  the external toolkit adapter (pinned by digest, tool list hashed). Checked 2026-11-12: MIT licence, but 0.3.1 pulls
  650 npm packages with 2 high and 4 moderate advisories, so it is not bundled yet
  ([tool-bundles.md](tool-bundles.md) section 5).

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A job reaches the volunteer's router, NAS, other PCs or the host | web runner on an internal network; proxy refuses private, loopback, link-local and metadata addresses after resolving and pins the address; ports 80 and 443 only; optional `DOCKER-USER` rule | CWE-918, NIST SC-7, AC-4 |
| The volunteer's address is used for abuse | off by default; `docs` allow-list mode; rate and volume limits; GET only; the proxy logs host, status and bytes for the volunteer | NIST SC-5, AU-2, CM-7 |
| Project data leaves through a URL (prompt injection) | no workspace in the web runner; no request bodies; URL cap; approval of each new host; Auto-approve ends for a run that holds web content | OWASP LLM01, LLM02, LLM06 |
| A web page instructs the model | results are text, size-capped, marked untrusted, never executed | OWASP LLM01 |
| A compose file mounts the host or the Docker socket | allow-list sanitizer; only its JSON output runs; checked again on the node; the job never holds a socket | CWE-250, CWE-284, CIS Docker 5.5, 5.31 |
| A compose stack reaches the LAN or publishes a port | all networks rewritten to internal; `ports`, host and external networks removed | NIST SC-7, CIS Docker 5.9, 5.13 |
| A compose stack takes privileges or the whole machine | privileged keys removed; `cap_drop: ALL`, `no-new-privileges`, limits added; time limit; clean-up by project label | CIS Docker 5.3, 5.4, 5.10, 5.11, 5.25, 5.28 |
| Node environment or files leak into a compose file | `${VAR}` escaped, empty environment, no `env_file`, no file secrets | CWE-200, CWE-526 |
| A third-party MCP server changes its tools | pinned digest and hashed tool list (external adapter) | OWASP LLM03, CWE-494, SLSA |
| A session outlives its run | sessions belong to one job; the runner kills every process when the job ends | CWE-404, CWE-400 |

Formal compliance needs an assessment; these are the controls the design applies, not a certificate.

## 4. Build order

| Step | What | Tested where |
|---|---|---|
| 1 | `compose_check`: allow-list sanitizer and findings (gateway tool, read only). **Built 2026-11-11** | cloud |
| 2 | Egress proxy (Go, standard library) with tests for every refused address class and for rebinding. **Built 2026-11-11** | cloud, then PC |
| 3 | `web_fetch` through the proxy; node and gateway switches; approval of new hosts. **Built 2026-11-11**: node half (web runner `p2pweb`, node `web_socket`) and gateway half (tool `web_fetch`, toolkit `web`, `GATEWAY_NET_TOOLS`, `GATEWAY_NET_ALLOWED_HOSTS`, approval of new hosts, Auto-approve stops once a run read a page; [web-fetch.md](web-fetch.md)). Main stack (`deploy/compose.yml`, real-stack check) and volunteer machines (`setup.sh --web`, 2026-11-12) built too | cloud, then PC |
| 4 | `shell-session` in the sandbox runner. **Runner and node built 2026-11-12** (`session_open`, `session_op`, feature `sessions_v1`; [sandbox-sessions.md](sandbox-sessions.md)). **Go gateway tools built 2026-11-12** (`shell-session` 0.1.0, off unless `GATEWAY_SHELL_SESSIONS`; [shell-session-tools.md](shell-session-tools.md)); real gateway, node and runner check 16/16 in the cloud. Next: the PC | cloud, then PC |
| 5 | `compose_up_test` with the broker. **Broker and node built 2026-11-12** (`p2pcompose`, node `compose_socket`, volunteer overlay `compose.docker-tests.yml`; [compose-broker.md](compose-broker.md)); tested on the cloud's Docker 29. **Gateway tool built 2026-11-12** (`compose_up_test`, toolkit `compose-test` 0.1.0, `GATEWAY_COMPOSE_TESTS`) with `setup.sh --docker-tests`; end to end in the cloud through a real gateway. Next: the PC through a gateway | cloud Docker, then PC |
| 6 | `browser_*` (done as `web_browse`, 2026-11-12), `web_search` and `docs_lookup` with Context7 (done 2026-11-17 as gateway tools over `web_fetch`, [web-search.md](web-search.md)) | PC |
| 7 | Bundles and kept notes; Windows runner. **Bundles built 2026-11-12** (`dev-core`, `dev-services`, `dev-multi-os`, `review`, `desktop-commander`; run field `bundle`; [tool-bundles.md](tool-bundles.md)). Kept notes and the Windows runner later | cloud; later |

## 5. Dependencies

Planned, none added by this page. Each is checked against NVD, OSV and the Go vulnerability database when it is added.

| Dependency | For | Note |
|---|---|---|
| A YAML reader for Go (`go.yaml.in/yaml/v3`, the maintained fork of `gopkg.in/yaml.v3`) | reading compose files in `compose_check` | first dependency of that kind in the gateway; checked before it is added |
| chromium and `playwright-core` | `browser_*` | already in the `dev-web` image |
| Context7 (hosted by Upstash), Brave or Ollama web search | `docs_lookup`, `web_search` | hosted services: opt-in, keys as files, terms and licences **not verified yet** |
| Desktop Commander, Playwright MCP, Docker's MCP servers | optional, through the external adapter | licences **not verified yet**; nothing is bundled before that |

## 6. Limitations and known risks

- **Shared kernel.** Compose stacks on the volunteer's engine are as isolated as today's sandbox jobs, not more. A
  volunteer who wants more needs a nested rootless engine or a VM (not available on Docker Desktop).
- **Internal networks and the host.** On some Docker versions a container on an internal network can still reach
  services the host binds on the bridge address. The broker uses the fallback from the start: its networks have no
  host address (`inhibit_ipv4`, checked after creation), and the cloud test on Docker 29 found the host unreachable;
  the PC (Docker Desktop) is measured next.
- **The proxy is the control on Windows and macOS.** There is no firewall hook there, so the proxy's tests carry the
  weight.
- **Traffic leaves from the volunteer's address.** The volunteer must know that before choosing `open`; `docs` mode is
  the recommended one.
- **Builds are not supported in phase 1**, and bind mounts of the project folder are removed, so a compose file that
  mounts its own source needs an image that already contains it.
- **Search needs a provider** (a key or a SearXNG address); without one only `web_fetch` works.
- **macOS runners do not exist**, and the Windows runner lives only in the optional Windows VM of the "with
  Windows" release (needs KVM; [volunteer-windows-vm.md](volunteer-windows-vm.md)), so "every operating system"
  means the Linux images plus that VM where a volunteer runs it.

## 7. Troubleshooting (for the built parts, filled in as they land)

| Symptom | Cause |
|---|---|
| `compose_check` removes a mount the stack needs | Bind mounts are never allowed; put the files in the image or a named volume |
| A page cannot be fetched | The host resolves to a private address, is not on the allow-list in `docs` mode, or the volunteer's limit is used up |

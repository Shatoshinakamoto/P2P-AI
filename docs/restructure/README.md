# Restructure: one volunteer Docker setup and one desktop app

<!--
  Purpose: the goals and steps for restructuring P2P-AI around its final release shape: one heavily optimized
  all-in-one Docker setup (deploy/volunteer) and a Rust + TypeScript desktop app that deploys and watches it.
  Source: the "All-in-one volunteer node design" doc (2026-11-12) and Pheonix's restructure request (2026-11-15).
  Trust boundaries touched: none in code; this page plans changes to the volunteer host, the Docker engine,
  the host's Ollama and key handling, and each plan page lists its controls.
-->

**Status:** plan, written 2026-11-15. Nothing here is built yet. Pheonix made the four big choices on 2026-11-15 (section 6, ADR-025).
Plans: [docker-consolidation.md](docker-consolidation.md), [desktop-app.md](desktop-app.md) and
[desktop-visibility-and-redesign.md](desktop-visibility-and-redesign.md) (what the app shows, and the React redesign; for review).

## 1. The goal in one paragraph

A volunteer installs one desktop app, picks **Node** (lend my computer) or **Gateway** (run a network), and presses
Start. The app checks Docker, finds the GPU and the Ollama already on the machine, writes the settings and keys, and
starts one Docker setup, `deploy/volunteer/`, with only the parts this machine can run. It then shows the status,
the jobs and the logs. A gateway operator gets a join file from the app and hands it to a volunteer, whose app reads it
and attaches the node. Everything else in `deploy/` becomes a test or development layout, or is retired.

## 2. Why restructure

* **Too many Docker setups.** `deploy/` and the root hold 41 Compose files and 36 product Dockerfiles today. A volunteer has
  to choose between `deploy/peer-node`, `deploy/everything`, `deploy/gateway` and `deploy/volunteer`, then add
  overlays by hand for the GPU, the host Ollama, the OS images and the web tools ([dockers.md](../../dockers.md)).
* **The bundled Ollama container is often the wrong choice.** Docker Desktop passes only NVIDIA GPUs into containers.
  On Windows with an AMD GPU and on every Mac, the bundled Ollama runs on the CPU while the host's own Ollama can use
  the GPU. When a host already runs Ollama, using it through the Ollama guard is never more restrictive for the GPU or
  CPU, and it saves a second copy of every model.
* **The current desktop tool cannot deploy anything.** The Python Node Manager
  ([features/node-manager.md](../features/node-manager.md)) starts a native node and edits its settings. It cannot
  start the Docker setup we want to release, and gateway operators have no desktop tool at all.

## 3. The final release shape

| Part | What ships | Plan |
|---|---|---|
| One Docker setup | `deploy/volunteer/` with profiles for node, gateway, host Ollama, bundled Ollama (fallback), Linux sandboxes, web tools, Docker tests, and the optional Windows VM. Two releases from the same folder: **standard** and **with Windows** (decided 2026-11-12) | [docker-consolidation.md](docker-consolidation.md) |
| Ollama | **Host Ollama first.** Setup and the app look for an Ollama on the host and use it through `ollama-guard`. The bundled Ollama container starts only when the host has none, or when the volunteer asks for it | [docker-consolidation.md](docker-consolidation.md#3-host-ollama-first) |
| Desktop app | Rust (Tauri) shell with a TypeScript front end. Deploys and watches the Docker setup, generates and loads keys, shows status and logs for nodes and gateways | [desktop-app.md](desktop-app.md) |
| Backend in the containers | All five node languages selectable, **Go the default** (decided 2026-11-15); the Go gateway as the default gateway | Section 4 |
| Admin features | The web admin pages (`P2P-AI-Web/TypeScript/src/app/app/admin`) and the Go gateway's `/admin` page, brought into the app's Gateway view | [desktop-app.md](desktop-app.md#4-gateway-view-phase-2) |

The volunteer design itself is unchanged: every container on internal networks with no route to the LAN, the egress
proxy and the Ollama guard as the only ways out, isolation probes after every start, signed jobs, no inbound port on a
volunteer. Its full text is the [volunteer all-in-one guide](../features/volunteer-all-in-one.md) and the design doc
it came from.

## 4. Which backend language, and what the tests really showed

The Go node and the Go gateway did best. In the 2026-11-14 load runs two Go nodes answered with a p95 of 18.5 ms, while
Python nodes took about 1 s, and the node-crash, backend-crash and gateway-restart chaos runs all recovered
([commands/load-test.md](../commands/load-test.md#results), PR #483).

**That gap comes mostly from one feature, not from the language.** Only the Go node has instant job pickup (it holds
its heartbeat open, so the gateway hands it a job at once). The Python, TypeScript, Rust and C++ nodes wait for their
next heartbeat, 1 s in the test stack and 5 s by default, and that wait is almost all of their 1 s answers. With a real
model the GPU and the model's speed matter far more than the node's language. The runs did not compare node languages
under the same pickup, and they used the mock Ollama.

**Decided by Pheonix on 2026-11-15: keep all five node languages selectable, with Go as the default.** The Go gateway
stays the default gateway. Go is the default because it has instant pickup today, it is the only node measured under
load and chaos, and it is the only node that advertises just the models it was told to serve from a shared host
Ollama. What this decision brings with it:

* Every release builds, scans, signs and tests five node images, so the image budget in the consolidation plan
  applies to each.
* Instant pickup should be added to the Python, TypeScript, Rust and C++ nodes, then the load and chaos runs repeated
  for each language with the same model and machine. Only then can the results say anything about the language.
* With the host Ollama, the non-Go nodes still advertise every model loaded on the host. The app and setup warn about
  this when a volunteer picks one of them, until those nodes are fixed.

The desktop app's own back end is Rust in every option, because Tauri's back end is Rust. It talks to the containers
over their documented APIs, so it does not care which language they run.

## 5. Steps, in order

Each step is a pull request with its own tests archived in [HistoryTest](../../HistoryTest/README.md). Steps 1 to 5
need none of the open decisions in section 6.

1. **Host Ollama first** in `deploy/volunteer/setup.sh` (**done 2026-11-15**: `--ollama auto|host|bundled` in `setup.sh`, tried on the PC; `setup.ps1` as a launcher for `setup.sh`): use a detected host Ollama by default, and start the bundled
   Ollama only when there is none or on `--ollama bundled`. `setup.ps1` runs `setup.sh` in Git Bash, so Windows gets the
   same detection with no second copy ([commands/volunteer-setup-ps1.md](../commands/volunteer-setup-ps1.md)). Linux needs one check first (the plan's section 3).
2. **One setup for nodes and gateways.** `deploy/volunteer` already runs a node with its own gateway or for a remote
   one. Add a gateway-only role with the public settings of `deploy/gateway`, so every release role comes from one
   folder. **`setup.sh --role both|node|gateway` done 2026-11-15** (cloud tests with stubs, and a real gateway-only stack on the PC with
   a node joining over the LAN, 2026-11-15; presets still to come).
   **Hardware profile** (added 2026-11-15, spec from the GPU optimization thread, choices by Pheonix): `setup.sh
   --hardware` and `--apply-ollama-settings`, two more entries in the options list
   ([commands/volunteer-setup.md](../commands/volunteer-setup.md#hardware-profiles)).
3. **Node parity**: instant pickup and the served-models-only rule in the Python, TypeScript, Rust and C++ nodes, then
   a load and chaos run per language.
4. **Optimize the images**: five node images (Go the default) and the Go gateway image by digest, a shared pinned base for the helpers,
   smaller sandbox images, BuildKit cache mounts, and a size and start-time budget checked in tests.
   Then **the options list** (section 7, **done 2026-11-15**): `deploy/volunteer/options.json`, its checker and the
   generated reference page.
5. **Comparison runs on the PC** (layouts A, B and C from the design doc) with a real model, then Pheonix decides
   whether `deploy/peer-node`, `deploy/everything` and `deploy/gateway` are retired.
6. **Desktop app, phase 1**: the Node view (**started 2026-11-15**: [`P2P-AI-Desktop/core`](../features/desktop-app-core.md) builds the setup command from the options list and imports join files; [`P2P-AI-Desktop/app`](../features/desktop-app.md) is the window; merged 2026-11-16 in #497 after the window was used on the PC; still to do: live log, Docker and Ollama detection, update). Detect Docker and Ollama, import a join file, start, stop, update, show
   status and logs. Replaces the Python Node Manager for Docker volunteers.
7. **Desktop app, phase 2**: the Gateway view. Generate keys, TLS certificates and join files, approve nodes, the admin pages.
   (**Started 2026-11-16**: join files are written from the gateway's setup folder, and attached nodes are approved and revoked, and people's API keys are listed with their use, made and deleted in the window; editing limits, usage history and the audit log are next.)
8. **Release**: signed installers for Windows, macOS and Linux through the existing release process
   ([features/release-process.md](../features/release-process.md)), with an SBOM for the app and the images.

## 6. Decisions (Pheonix, 2026-11-15)

Put to Pheonix on 2026-11-15 and answered the same day. They are recorded as ADR-025 in [DECISIONS.md](../DECISIONS.md).

| Decision | Options | Answer |
|---|---|---|
| One app or two | One universal app with a Node/Gateway switch in the header; two separate apps; one app with the role picked at install | **One universal app with a header switch** |
| Backend language for the shipped containers | Go node and Go gateway; Rust node with Go gateway; all five node languages with Go as default | **All five node languages, Go the default** (we had recommended Go only) |
| How much key generation the app handles | Generate everything and export a join file; generate and copy by hand; join file plus TLS certificates | **Join file plus TLS certificates** |
| How far the app controls Docker Desktop | Only our own containers; our containers plus installing and configuring Docker Desktop; status only | **Only our own containers** |

## 7. The app is the front door; options live in one list

Pheonix, 2026-11-15: for the general public, less is more. The long-term goal is that a volunteer or operator never
needs to read a Compose file or a list of setup flags. They tick boxes in the app, and the app runs the right Compose
command. New and experimental features ship as one more box in the app, not as one more Compose file and one more
page explaining how to run it.

How we get there:

* **One options list, `deploy/volunteer/options.json`** (added 2026-11-15, 25 entries, [format](../files/volunteer-options.md)). Each entry is one choice a person can make:
  its id, a short label, the **hover hint** that explains in plain words what it does and what it opens, which
  Compose profile, overlay file or setting it turns on, what it needs (a GPU, KVM, a Linux engine, the gateway role),
  what it conflicts with, its cost (disk, memory), and whether it is **experimental**. Experimental entries sit under
  an "Experimental" heading with the hint saying so, and stay off by default.
* **The app reads it; `setup.sh` is held to it.** The app draws a checkbox, picker or number field per entry. The
  script stays bash-only and keeps working as the fallback for servers and CI; `scripts/volunteer_options.py check`
  fails in CI when the two disagree on a flag, a value, a range or a pattern.
* **Compose files become an implementation detail.** Overlays stay in the repository where profiles cannot do the job
  (a GPU reservation, the Windows VM), but they are no longer something people are told to combine by hand. Where an
  overlay only sets a value, it is folded into `compose.yml` behind a profile or a setting.
* **One reference page instead of many.** [run-without-the-app.md](../run-without-the-app.md) (generated 2026-11-15) explains, for people who want
  it, every option from the list and the exact Compose command the app runs. It is generated from `options.json`, so
  it cannot drift. `dockers.md` shrinks to the development and test stacks.
* **Security of the list.** The app only accepts values the list allows (allow-list, CWE-20), never builds a shell
  command from them (CWE-78), and shows each option's risk in its hint. Options that open something (web access,
  Docker tests, the Windows VM, serving nodes to the LAN) say so in the hint and need a second confirmation.

Step 1 adds `--ollama auto|host|bundled` to `setup.sh`; it becomes the first entry in the list ("Use the Ollama
already on this computer"). Simplifying the click-by-click experience further is a later discussion, once the steps
above are done.

## 8. What does not change

* The security rules in [CLAUDE.md](../../CLAUDE.md) and the threat model in [security-model.md](../security-model.md).
* The two releases (standard, and with Windows) and the comparison-run gate before old folders are removed.
* Development and test layouts (`docker-compose.yml`, `deploy/compose.yml`, the load, chaos and federation stacks) stay
  for contributors. They are not release setups and the app does not start them.
* Following these standards does not by itself make a deployment compliant with NIST, STIG or CIS. That needs an
  assessment.

## 9. Test evidence

Step 1 (`setup.sh` host Ollama first): [HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c](../../HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c/RUN.md) (14 of 14, stubs, no daemon)
and [HistoryTest/runs/2026-11-15_064110Z_volunteer_3d0526c](../../HistoryTest/runs/2026-11-15_064110Z_volunteer_3d0526c/RUN.md). On the PC (Windows, Docker Desktop, host Ollama 0.40.16) the default picked the host Ollama, ran no bundled
Ollama container, passed every isolation probe and served a chat (4 of 4):
[HistoryTest/runs/2026-11-15_073312Z_volunteer_3069a4a](../../HistoryTest/runs/2026-11-15_073312Z_volunteer_3069a4a/RUN.md). A real host Ollama on Linux is still to be tried.

Roles (step 2): [HistoryTest/runs/2026-11-15_072445Z_volunteer_fc67f4e](../../HistoryTest/runs/2026-11-15_072445Z_volunteer_fc67f4e/RUN.md) (10 of 10, stubs), the earlier checks
rerun on the same commit in [2026-11-15_072446Z_volunteer_fc67f4e](../../HistoryTest/runs/2026-11-15_072446Z_volunteer_fc67f4e/RUN.md) (27 of 27), and the Compose hardening check in
[2026-11-15_072447Z_volunteer_fc67f4e](../../HistoryTest/runs/2026-11-15_072447Z_volunteer_fc67f4e/RUN.md). On the PC, a gateway-only stack and a node-only copy
joining it over the LAN address: the node stayed unrouted until the admin approved it, then a chat passed (4 of 4):
[2026-11-15_073640Z_volunteer_3069a4a](../../HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a/RUN.md). That run also found that Git Bash's curl
needs `--ssl-no-revoke` for the local CA (setup now prints it on Windows).

Options list: [HistoryTest/runs/2026-11-15_064636Z_volunteer_9d49247](../../HistoryTest/runs/2026-11-15_064636Z_volunteer_9d49247/RUN.md) (13 of 13, check and render pass), with the
Ollama pick tests rerun on the same commit in [2026-11-15_064636Z_volunteer_9d49247-2](../../HistoryTest/runs/2026-11-15_064636Z_volunteer_9d49247-2/RUN.md) and docs checks in
[2026-11-15_064637Z_docs_9d49247](../../HistoryTest/runs/2026-11-15_064637Z_docs_9d49247/RUN.md).

Plan pages, cloud docs checks (bundle up to date, API docs check, links):
[HistoryTest/runs/2026-11-15_061128Z_docs_1c2a877](../../HistoryTest/runs/2026-11-15_061128Z_docs_1c2a877/RUN.md).

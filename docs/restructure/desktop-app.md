# Plan: the P2P-AI desktop app (Rust + TypeScript)

<!--
  Purpose: the plan for one desktop app that deploys and watches the deploy/volunteer Docker setup for volunteers
  (Node view) and operators (Gateway view). Part of the restructure (docs/restructure/README.md).
  Trust boundaries: the app and its webview; the Docker engine socket (root-equivalent on Linux); the gateway admin
  API; the node's loopback status API; key material on disk and in the OS keychain; join files passed between people.
  Controls planned: typed IPC with allow-list validation (ASVS V5, CWE-20), no shell (CWE-78), secrets in the OS keychain
  (NIST IA-5, CWE-522), no secrets in logs (CWE-532), a strict CSP and no remote content (ASVS V14), signed updates
  and installers (SLSA, NIST SI-7), least privilege on Docker (NIST AC-6, CM-7).
-->

**Status:** plan, 2026-11-15. Nothing is built yet. Pheonix made the four big choices on 2026-11-15
(section 9, ADR-025).
Back to the [restructure goals](README.md).

## 1. Overview

Volunteers today either type setup commands or use the Python Node Manager, which runs a native node but cannot start
the Docker setup we release. Operators have the Go gateway's `/admin` page and the web app's admin pages, but no
desktop tool that starts a gateway. The desktop app does both: it installs nothing into the system, finds Docker and
Ollama, writes the settings and keys for `deploy/volunteer`, starts the right profiles, and shows what is running.

It is **one app** with a header switch (decided by Pheonix on 2026-11-15). The switch sets `setup.sh --role`
(`role` in `deploy/volunteer/options.json`): Node is `node`, Gateway is `gateway`, and running both on one machine is
`both`:

* **Node / Volunteer**: lend this computer to a network.
* **Gateway / Network**: run a gateway, hand out join files, approve nodes, manage users and keys.

## 2. How it works

```mermaid
flowchart LR
  subgraph App[Desktop app]
    UI[TypeScript UI in the webview] -->|typed IPC commands| Core[Rust core]
  end
  Core -->|docker compose with a fixed argument list| Compose[deploy/volunteer]
  Core -->|Engine API: status, logs, events, label-filtered| Engine[(Docker engine)]
  Core -->|HTTPS, admin key| GW[Gateway admin API]
  Core -->|loopback| NodeAPI[Node status API]
  Core --> Keychain[(OS keychain)]
  Core -->|0600 files| Secrets[deploy/volunteer/secrets]
```

* **Shell:** Tauri 2. Its back end is Rust, so the app's back end is Rust whatever language the containers use.
* **Front end:** TypeScript with React and Vite, built as static files inside the app. React matches the web app
  (`P2P-AI-Web`, React 19), so its admin components can be moved into a shared package. Next.js server routes cannot run
  inside the app; the Rust core takes their place.
* **Rust core:** every action the UI can ask for is one typed command (for example `node_start`, `gateway_create_join_file`),
  and each command checks its arguments against an allow-list before doing anything.
* **Docker:** the app runs `docker compose` with a fixed argument list (never through a
  shell) for start, stop and update, because Compose's logic is not worth rewriting. It reads status, logs and events
  through the Docker Engine API, filtered to the Compose project label of our setup.
* **The same files as setup.** The app writes exactly the `.env` and `secrets/` layout that `setup.sh` and
  `setup.ps1` write (consolidation plan step 5), and runs the same checks, so a volunteer can switch between the app and
  the script.

## 3. Node view (phase 1)

1. **First run.** Check that Docker is installed and running (link to Docker's install page if not). Find the GPU and
   a host Ollama, and say which Ollama path will be used and why ([docker-consolidation.md](docker-consolidation.md#3-host-ollama-first)).
2. **Join a network.** Import a join file from a gateway operator (section 6), or type the gateway URL and token.
   The app checks the gateway's certificate pin and key over HTTPS before saving anything, as `deploy/peer-node/setup.sh`
   does today.
3. **Choose what to offer.** Every choice here is drawn from `deploy/volunteer/options.json` (restructure goals
   section 7): a checkbox, picker or number field with a hover hint in plain words, experimental options under their
   own heading and off by default, and a second confirmation for options that open something. The node language (Go by default; the others carry a note while they lack instant
   pickup and, with the host Ollama, advertise every loaded model), models, the Linux environments, web tools, Docker tests, and the Windows VM where KVM is
   there. Each option says what it costs (disk, memory) and what it opens.
4. **Start, stop, update.** Update pulls the new release images by digest and restarts.
5. **Dashboard.** Node status, jobs served, tokens, failures, the models loaded, every container's state and health,
   and the last isolation probe result.
6. **Logs.** Per container, searchable, with secrets already redacted by the services. A **developer panel** shows
   the exact Compose command the app ran and the resolved Compose settings (secrets masked), image digests, versions, and can save a redacted diagnostics file.

## 4. Gateway view (phase 2)

1. **Create a gateway.** Pick the role (gateway only, or gateway with a node on this machine) and the public host name.
   The gateway container makes its own Ed25519 signing key on first start, as it does today; the app reads only the
   public key.
2. **TLS certificate** (decided 2026-11-15: the app handles certificates too). Three ways, in this order of build:
   * **Local CA** (first): the app makes a private CA and a gateway certificate for the chosen names, as
     `deploy/volunteer/setup.sh` does today. The CA key stays in `secrets/` and is never mounted into a container.
     Nodes trust it through the pin and the CA file in the join file.
   * **Import**: the operator picks an existing certificate and key (PEM). The app checks that the key matches, the
     names match the host name, the chain is complete, the key is RSA 3072+ or ECDSA P-256+, and it has not expired.
   * **Let's Encrypt** (later): ACME for a gateway with a public DNS name, through a pinned, maintained ACME library.
     It needs port 80 or a DNS challenge, so it comes after the first two.
   The app shows the expiry, warns 30 days ahead, and on renewal puts both the old and new pins in fresh join files
   (up to four pins are allowed), so nodes keep working through the change.
3. **Keys**: the app generates the admin key and enrollment tokens with the operating
   system's CSPRNG, keeps the admin key in the OS keychain, and writes tokens to `secrets/` as owner-only files.
4. **Join files**: one per volunteer, with an expiry (section 6).
4. **Admin pages**, brought over from the web app's admin area (`P2P-AI-Web/TypeScript/src/app/app/admin`: gateway,
   network, peers, users) and the Go gateway's `/admin` page: node approvals, clusters and tiers, live jobs, users,
   API keys, limits, usage and the audit log. They call the gateway's documented admin API only.

## 5. Docker control (decided 2026-11-15: only our own containers)

* The app touches only containers, networks and volumes with our Compose project label. It never lists, stops or
  removes anything else.
* Allowed operations: up with the chosen profiles, down (never with `--profile`, a known Compose pitfall), pull by digest,
  restart one service, logs, inspect, events.
* Images come from the release manifest by digest; the app refuses a tag without a digest.
* It does not install or reconfigure Docker Desktop. It detects it, shows the version and whether the engine is Linux,
  and links to Docker's install page.
* **Risk to state plainly:** access to the Docker socket is root-equivalent on Linux. The app does not run as root,
  but a user in the `docker` group already has that power. The docs will say so and point to rootless Docker or
  Podman for volunteers who want less.

## 6. Keys and the join file (decided 2026-11-15, with TLS certificates)

A join file carries what a node needs to attach to one gateway:

| Field | Secret | Notes |
|---|---|---|
| Format version | no | `p2p-join/1` |
| Gateway id and node URL | no | `https://` only |
| Gateway public key | no | Ed25519, hex |
| TLS pin | no | SHA-256 of the leaf certificate, up to four for rotation |
| CA certificate | no | Only for a local-CA gateway; the public certificate, never the CA key |
| Enrollment token | **yes** | Lets one node attach |
| Expiry | no | Default 24 hours |

* The private signing key never leaves the gateway machine and is never in a join file.
* Because the token is a secret, the file is a secret: written owner-only, never logged, and the app tells the operator
  to send it over a private channel. The Node view deletes its copy after import and keeps the token in `secrets/`.
* **Gateway change needed.** Today a gateway has one shared enrollment token (`GATEWAY_ENROLL_TOKEN`). Per-node,
  single-use, expiring tokens need new gateway admin routes. Until then the join file carries the shared token, and
  node approval stays on so a leaked file cannot add a working node without the operator.

## 7. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A page in the webview calls a dangerous command | Tauri capabilities allow only our typed commands; no shell plugin, no open file-system scope; all arguments validated in Rust | ASVS V5, CWE-20, CWE-78 |
| Script injection in the UI | No remote content; strict CSP (`default-src 'self'`); log text shown as text, never as HTML | ASVS V14, CWE-79 |
| Secrets leak to disk or logs | Admin key in the OS keychain; tokens in owner-only files; redaction before display and in diagnostics files | NIST IA-5, CWE-522, CWE-532 |
| A tampered image or update | Images by digest; signed installers (Authenticode, Apple notarization) and a signed updater checked against the release key | SLSA, NIST SI-7 |
| The app stops a user's other containers | Project-label filter on every Engine API call | NIST AC-6 |
| A join file for the wrong gateway | Pin and public key checked over HTTPS before anything is saved | CWE-295 |
| A weak or expired gateway certificate | Imported certificates checked for key size (RSA 3072+, ECDSA P-256+), names, chain and expiry; TLS 1.2 minimum, 1.3 preferred; CA key never in a container | NIST SC-8, SC-12, SP 800-52, CWE-295 |

Following these controls does not by itself make the app compliant with any framework; that needs an assessment.

## 8. Building and testing

* **Build machines.** Windows builds need Rust and MSVC, which the PC has. The cloud has Rust but no webkit2gtk, so it
  can build and test the Rust core and the front end, not the packaged Linux app, until a build image adds it.
* **Tests.** Rust unit tests for every command's validation, with malicious inputs; front-end tests with Vitest and
  Playwright against a mocked IPC layer; an end-to-end run on the PC that starts the mock-Ollama stack from the app.
  Every run is archived in HistoryTest.
* **Scans.** `cargo audit`, `npm audit` and `osv-scanner` on the lockfiles, gitleaks, Semgrep.
* **Dependencies.** Expected: Tauri 2, a Docker Engine client crate, an X.509 and TLS crate for the local CA and
  certificate checks, later an ACME crate, a keychain crate, React and Vite. None is added by this plan. Each is pinned and checked against the advisory databases in the
  pull request that adds it, and listed here with its version and check date.

## 9. Decisions (Pheonix, 2026-11-15)

| Decision | Answer | What it means here |
|---|---|---|
| One app or two | **One app with a header switch** | One codebase, installer and updater |
| Backend language in the containers | **All five node languages, Go the default** | The Node view offers a language picker; the release manifest lists five node images |
| Key generation scope | **Keys, tokens, a join file and TLS certificates** | Sections 4 and 6 |
| Docker Desktop control | **Decided 2026-11-15: only our own containers** | No admin rights; the app detects Docker Desktop and links to its install page |

## 10. What happens to the current GUIs

* **Python Node Manager** (`P2P-AI-Nodes/Python/p2pmanager`, chosen 2026-11-08 over Tauri because the cloud could not
  build Tauri): keeps working for native, non-Docker nodes. Once the Node view covers Docker volunteers, Pheonix decides
  whether it stays.
* **Gateway Python admin dashboard and the Tkinter prototype**: candidates to retire once the Gateway view ships.
* **Web app admin pages and the gateway's `/admin` page**: stay for browsers. Their components move into a shared
  package so the app and the web app show the same thing.

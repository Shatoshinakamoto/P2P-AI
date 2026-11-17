# P2P-AI: a distributed AI inference network

**Pool the GPU and CPU power of many computers to run AI models, through one secure gateway that speaks the Ollama and
OpenAI APIs.**

> **Status: in development, not production ready.** Every part builds and its tests pass, and a real model runs end to
> end in Docker: client, gateway, node, the node's own Ollama. The public network, the signed release run and the
> sharded runtime's head driver are still open. What is done and what is missing: [STATUS.md](STATUS.md),
> [docs/production-readiness.md](docs/production-readiness.md), [docs/MASTER-TODO.md](docs/MASTER-TODO.md).

## Next goal: one Docker setup and one desktop app

The project is being restructured around its final release shape: **one optimized all-in-one Docker setup**
(`deploy/volunteer`) that uses the Ollama already on your computer when there is one, and **one desktop app** (Rust
and TypeScript) with a Node and a Gateway view that starts it, makes the keys and certificates, and shows what is
running. Goals, steps and the decisions made on 2026-11-15: **[docs/restructure/README.md](docs/restructure/README.md)**.

## See it

**The desktop app** lends your computer to a network, or runs your own gateway, from one window: pick Node, Both or
Gateway, choose your settings (each one has a hover hint), then press Start.

| Gateway overview | Nodes and join files |
|---|---|
| [![Gateway overview](docs/images/desktop/gateway-gateway-overview.png)](docs/user-guide.md#gateway-overview) | [![Nodes and join files](docs/images/desktop/gateway-nodes-and-join-files.png)](docs/user-guide.md#nodes-and-join-files) |
| **Activity**: everything the gateway asked of your computer | **Models**: what your node serves and what is in memory |
| [![Activity](docs/images/desktop/node-activity.png)](docs/user-guide.md#activity) | [![Models](docs/images/desktop/node-models-dark.png)](docs/user-guide.md#models) |

**The website** is where people chat with the network and where an admin manages it.

| Chat | Peers and models (admin) |
|---|---|
| [![Chat](docs/images/web/chat.png)](docs/user-guide.md#22-chat) | [![Peers and models](docs/images/web/admin-peers.png)](docs/user-guide.md#26-admin-pages) |

Every screen, with what it does and how to use it: **[the user guide, a screenshot tour](docs/user-guide.md)**.

## Start here

| I want to... | Read |
|---|---|
| See every screen of the desktop app and the website, and what each does | **[docs/user-guide.md](docs/user-guide.md)** |
| Set it up and use it, step by step | **[tutorial.md](tutorial.md)** |
| Run it in Docker: lend my computer, host a network, develop, test | **[dockers.md](dockers.md)** |
| Call its API from my own code | **[docs/api/](docs/api/README.md)**, every route of every service |
| Read all the documentation in one file | **[DOCUMENTATION.md](DOCUMENTATION.md)**, generated from `docs/` |
| Browse the documentation by topic | [docs/README.md](docs/README.md) |
| Understand the words | [docs/glossary.md](docs/glossary.md) |
| Contribute | [CONTRIBUTING.md](CONTRIBUTING.md), then [tutorial.md part 10](tutorial.md#10-set-up-a-machine-for-development) |

## How it works, in plain words

People with spare computers run **nodes**. Each node sits next to its own Ollama, which holds the AI models. A
**gateway** takes requests from people and apps, checks their keys and limits, and hands each job to a node that has
the model. Nodes are grouped into tiers by GPU memory, and a request can climb from smaller tiers to the strongest one,
the apex. People chat through the **web app**, or call the gateway's Ollama-compatible and OpenAI-compatible API.

```mermaid
flowchart LR
  User[You or your app] -->|API key| Gateway[Gateway: API 8080, node port 8090]
  User --> Web[Web app: 3000] --> Gateway
  Node[Node on a volunteer's computer] -->|calls out: enroll, heartbeat, results| Gateway
  Gateway -.->|signed jobs, in the answer to the heartbeat| Node
  Node --> Ollama[(The node's own Ollama)]
```

The node always calls the gateway, never the other way round, so a volunteer's computer opens no port. The gateway has
no route to any node's Ollama. It signs every job with its key, and the node checks that signature, runs only models its
owner listed, and never runs a shell command from the network. A plain-language walk-through of how a node joins is in
[DEPLOYMENT.md](DEPLOYMENT.md#how-a-node-joins-a-gateway-in-plain-words).

Two more parts build on this. The **decentralized gateway** adds a phone-friendly web app and discovery, where gateways
publish signed adverts that nodes can read. The **sharded runtime** splits one large model across several machines, and
it is still being built.

## Quick start

One command starts a gateway, a node, the node's own Ollama and the web app in Docker, runs every check and cleans up:

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b                   # add --node-lang go, rust, typescript or cpp
```

To lend your computer to someone else's gateway: `deploy/peer-node/setup.sh`, or `setup.ps1` on Windows
([dockers.md section 4](dockers.md#4-lend-your-computer-the-peer-node)). To try the API without Docker, run the Go gateway
in front of your own Ollama ([tutorial.md part 5](tutorial.md#5-run-a-gateway-without-docker)).

## What is in this repository

**The projects.** Each project keeps one folder per language: `<Project>/<Language>/`.

| Folder | What it is | Languages | README |
|---|---|---|---|
| `P2P-AI-Gateways/` | The gateways: accounts and keys, scheduling, tiers, the Ollama and OpenAI APIs, the node port, federation. Go only since ADR-031 (2026-11-17). | Go and a conformance suite | [README](P2P-AI-Gateways/README.md) |
| `P2P-AI-Nodes/` | The nodes that lend compute, and the node specification every language follows | C++, Go, Python, Rust, TypeScript | [README](P2P-AI-Nodes/README.md) |
| `P2P-AI-Clients/` | Client libraries and the `p2pai` command-line client for the gateway API | Go, TypeScript, Python | [README](P2P-AI-Clients/README.md) |
| `P2P-AI-Web/` | The chat and admin website | TypeScript, Next.js | [README](P2P-AI-Web/README.md) |
| `decentralized/` | The decentralized gateway, its phone web app, and the discovery directory | TypeScript | [README](decentralized/README.md) |
| `P2P-AI-Distributed/` | The sharded runtime: one model split across machines, with signed plans and mTLS | C++20 | [README](P2P-AI-Distributed/README.md) |
| `protocol/` | Shared wire schemas: the control-plane `control.proto` | Protobuf | [README](protocol/README.md) |

**Running and testing it.**

| Folder or file | What it holds |
|---|---|
| `deploy/` | Every Compose stack, Dockerfile and container helper ([map of every file](deploy/README.md)) |
| `docker-compose.yml`, `docker-compose.direct.yml` | The root development stack and its legacy direct-Ollama overlay ([dockers.md](dockers.md)) |
| `scripts/` | Build, test, lint, release and check scripts for Linux and Windows ([README](scripts/README.md)) |
| `HistoryTest/` | The record of every test run, with logs and checksums. A development record, never shipped ([README](HistoryTest/README.md)) |
| `.github/` | The CI workflow and Dependabot settings. CI is paused while the Actions minutes are used up. |

**Documentation.**

| Folder or file | What it holds |
|---|---|
| [tutorial.md](tutorial.md) | Setup and usage, from a first run to a first code change |
| [dockers.md](dockers.md) | Every Docker setup |
| [DOCUMENTATION.md](DOCUMENTATION.md) | All of `docs/` in one generated file |
| [docs/](docs/README.md) | Features, commands, configuration, the API reference, security, decisions, roadmaps, the changelog and the security log |
| [DEPLOYMENT.md](DEPLOYMENT.md), [BUILD.md](BUILD.md) | Production deployment, and building every part |
| [STATUS.md](STATUS.md), [NEXT_TODO.md](NEXT_TODO.md) | Dated status snapshots and the near-term plan |
| [CLAUDE.md](CLAUDE.md), [AI_INSTRUCTIONS.md](AI_INSTRUCTIONS.md) | The secure development standards every change follows, and the hand-off notes for AI agents |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to contribute |
| [LICENSE](LICENSE), [NOTICE](NOTICE) | Apache License 2.0, and attribution |

**Repository settings.** `.gitleaks.toml` configures the secret scan, `.sast-baseline.json` holds the reviewed static
analysis findings, and `.gitignore`, `.dockerignore` and `.gitattributes` set what git and Docker include.

## How it is secure

* **Deny by default.** Optional features are off until an operator turns them on. Admin routes need the admin key,
  and new nodes on a public gateway get no work until an admin approves them.
* **Signed work only.** The gateway signs every job with Ed25519, and the node checks the signature, the expiry and a
  one-time number. Code runs only in a sandbox runner with no network, which checks the signature again.
* **No inbound ports on volunteers.** Nodes call out. Ollama and the runners sit on private container networks.
* **Hardened containers.** Non-root users, all capabilities dropped, read-only roots, resource limits, and images
  pinned by digest.
* **Checked supply chain.** Lockfiles with hashes, a secret scan, static analysis with a reviewed baseline, and image
  scans. Every test run is archived in [HistoryTest](HistoryTest/README.md).

The full threat model is in [docs/security-model.md](docs/security-model.md), and every security change is in
[docs/SECURITY-LOG.md](docs/SECURITY-LOG.md). Following these standards does not by itself make a deployment
compliant with any framework. That needs an assessment.

## Key decisions

ADR-001 the gateway never relays tensors · 002 pipeline parallelism first · 003 a backend-neutral runtime · 004 no
arbitrary remote execution, typed operations only · 005 models are identified by SHA-256 digest · 006 nodes enforce
their own policy · 007 a failure aborts and reschedules · 008 control and data planes are separate · 009 Linux and NVIDIA
first · 010 an existing native backend first · 011 the C++ runtime and data plane first · 012 a language per subsystem ·
013 fail-closed verification · 014 an Ollama-compatible facade, and a fork only after a gap analysis · 015 compression is
optional · 016 request and model distribution before distributed execution. Full text, and the later decisions:
[docs/DECISIONS.md](docs/DECISIONS.md).

## Reading order for new contributors and AI agents

[AI_INSTRUCTIONS.md](AI_INSTRUCTIONS.md), [CLAUDE.md](CLAUDE.md), [STATUS.md](STATUS.md),
[docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md), [NEXT_TODO.md](NEXT_TODO.md),
[docs/MASTER-TODO.md](docs/MASTER-TODO.md), [docs/DECISIONS.md](docs/DECISIONS.md), then each project's README and
`docs/` folder, then the source and its tests.

## License

Licensed under the [Apache License, Version 2.0](LICENSE). Copyright 2026 Johnathan Edward Brown. See [NOTICE](NOTICE)
for attribution and third-party notes. Model weights are licensed separately by their publishers.

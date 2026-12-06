# Dev-Orchestrator mode of the Go gateway

ADR-039 phase M3 ([plan](multi-upstream-dev-orchestrators-plan.md), Part B and C). **M3a built 2026-12-06**: the mode,
its lock-down, the slot caps and the advert. Slot enrollment with measured classes, leases and the standby list follow
in M3b-M3d. Status: **EXPERIMENTAL**.

## 1. Overview

A **Dev-Orchestrator** is one developer's own hub. It gathers nodes that opted in to help Dev-Orchestrators into
capped slot pools and serves only its owner (their IDE, TandemForge, scripts and agents). It is the Go gateway with
`GATEWAY_ROLE=dev-orchestrator`, so node sign-in, signed commands, routing, tool loops and p2preach all work as on a
gateway. What changes is who may use it and how many nodes it may hold.

## 2. How it works

- **Role switch.** `GATEWAY_ROLE` is `gateway` (default) or `dev-orchestrator`. Any other value stops the start.
- **Lock-down at start.** In this mode the gateway refuses to start when any of these is set, because each would let
  other people use the hub:

  | Setting | Must be |
  |---|---|
  | `GATEWAY_FEDERATION` | `off` (no federation member) |
  | `GATEWAY_FEDERATION_HUB` | `off` (no federation hub) |
  | `GATEWAY_MASTER` | `off` (not shared with the master gateway) |
  | `GATEWAY_DISCOVERY_HUB_URL` | empty (no hub offered in the advert) |
  | `GATEWAY_DISCOVERY_CLIENT_ACCESS` | `off` (no public client access) |
  | `GATEWAY_NODE_OPEN_ENROLLMENT` | `false` (nodes come in through slots, not open enrollment) |
  | `GATEWAY_DISCOVERY_ENROLLMENT` | not `open` |

- **Slot caps.** Eight `GATEWAY_ORCH_SLOTS_*` settings cap the pools at Pheonix's numbers (section 4.2 of the plan).
  They can only be **lowered**.
- **Advert.** With `GATEWAY_DISCOVERY_ADVERTISE=on`, the signed advert adds `role: "dev-orchestrator"` and
  `open_slots` (free places per pool, swarm entry places, tools places per OS). Every strict advert parser already
  accepts these fields (ADR-039 M0). A plain gateway's advert is unchanged. Go nodes only consider a Dev-Orchestrator
  when their owner set `help_dev_orchestrators` (M1b).
- **Until M3b**, `open_slots` equals the caps, and nodes still join with the enrollment token or operator approval
  like on any gateway. Slot enrollment, class measurement and leases replace that in M3b-M3d.

```mermaid
flowchart LR
  E[GATEWAY_ROLE=dev-orchestrator] --> V{validateOrchestrator}
  V -- federation / master / open enrollment / client access --> X[start refused]
  V -- private --> S[ORCH_SLOTS caps, lower only]
  S --> A[signed advert: role + open_slots]
  A --> D[directories]
  D --> N[Go nodes with help_dev_orchestrators]
```

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| The mode used to run a public gateway past its caps | Federation, hub, master, client access and open enrollment are refused at start; the mode cannot be combined with them | NIST AC-3, AC-6, CWE-284 |
| A typo opens more slots than meant | Caps are whole numbers from 0 to the default; anything else (larger, negative, fractional, text) stops the start instead of being clamped; the per-OS tools cap may not exceed the tools total | CWE-20, NIST CM-6 |
| The advert reveals who is connected | `open_slots` holds counts only, never node names or addresses | CWE-200 |
| A malformed advert breaks nodes or other gateways | The record is built in the exact shape `advertRoleOK` checks, values clamped to `[0, cap]`, swarm places never above their Nexus pool; a test signs one and runs it through the strict parser | CWE-20 |

The lock-down errors name settings, never values (CWE-209). Formal compliance needs an assessment; these controls do
not by themselves make a deployment compliant.

## 4. How to use it

```dotenv
GATEWAY_ROLE=dev-orchestrator
# Optional: lower any pool (defaults shown in the table below).
GATEWAY_ORCH_SLOTS_SMALL_NEXUS=10
GATEWAY_ORCH_SLOTS_TOOLS=6
GATEWAY_ORCH_SLOTS_TOOLS_PER_OS=2
# Keep these as they are (the start fails otherwise):
GATEWAY_FEDERATION=off
GATEWAY_MASTER=off
GATEWAY_NODE_OPEN_ENROLLMENT=false
```

`setup.sh --role dev-orchestrator` and the desktop app's slot board come in M4.

### Configuration keys

| Key | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_ROLE` | enum | `gateway` | `gateway`, `dev-orchestrator` | no | Switches the mode on. In `dev-orchestrator` the lock-down above applies (NIST AC-6). |
| `GATEWAY_ORCH_SLOTS_BIG_NEXUS` | integer | `10` | 0-10 | no | Nexus nodes with 600B+ models or swarm entry nodes (up to half of them swarm entries). |
| `GATEWAY_ORCH_SLOTS_BIG_OLLAMA` | integer | `5` | 0-5 | no | Ollama nodes with 600B+ models. |
| `GATEWAY_ORCH_SLOTS_MEDIUM_NEXUS` | integer | `20` | 0-20 | no | Nexus nodes with 30B to under 600B models. |
| `GATEWAY_ORCH_SLOTS_MEDIUM_OLLAMA` | integer | `10` | 0-10 | no | Ollama nodes with 30B to under 600B models. |
| `GATEWAY_ORCH_SLOTS_SMALL_NEXUS` | integer | `40` | 0-40 | no | Nexus nodes with models under 30B. |
| `GATEWAY_ORCH_SLOTS_SMALL_OLLAMA` | integer | `20` | 0-20 | no | Ollama nodes with models under 30B. |
| `GATEWAY_ORCH_SLOTS_TOOLS` | integer | `12` | 0-12 | no | Tools (sandbox) places in total. |
| `GATEWAY_ORCH_SLOTS_TOOLS_PER_OS` | integer | `3` | 0-3, not above `TOOLS` | no | Places for each sandbox OS (Linux, Windows, macOS, universal). |

The caps are read on a plain gateway too (a malformed one stops the start) but have no effect there. Setting names
differ from the plan's `ORCH_SLOTS_*` only by the gateway's usual `GATEWAY_` prefix. All of them appear in the admin
page's settings schema (`GET /v1/admin/config/schema`).

## 5. Dependencies

None added: Go standard library only (`strconv`, `strings`, `errors`, `fmt`).

## 6. Limitations and known risks

- M3a only: no slot enrollment, class measurement, leases or standby list yet, so `open_slots` always shows the caps
  and nodes join only with a token or approval. Do not expect nodes to fill slots by themselves before M3b.
- The per-OS tools places each show up to `TOOLS_PER_OS` even when `TOOLS` is lower than four times that; the total
  is enforced when slots are given out (M3b).
- Owner-only API keys are a matter of who holds the admin key and which keys the owner creates; the mode adds no
  separate key check yet.

## 7. Troubleshooting

| Message at start | Fix |
|---|---|
| `GATEWAY_ROLE must be gateway or dev-orchestrator` | Fix the spelling. |
| `GATEWAY_ROLE=dev-orchestrator: GATEWAY_<X> must stay off` (or empty, or not open) | Turn that setting off; a Dev-Orchestrator serves only its owner. Run a normal gateway if you want to share. |
| `GATEWAY_ORCH_SLOTS_<POOL> must be a whole number from 0 to N (caps can only be lowered)` | Use a whole number no larger than the default. |
| `GATEWAY_ORCH_SLOTS_TOOLS_PER_OS must not exceed GATEWAY_ORCH_SLOTS_TOOLS` | Lower the per-OS value or raise the total (up to 12). |

## 8. Test evidence

- M3a cloud: `HistoryTest/runs/2026-12-06_091524Z_gateway_05ee391` (Go gateway `go vet` and `go test ./...`, including
  `orchestrator_test.go`: role and caps, lock-down, advert through the strict parser, clamping).

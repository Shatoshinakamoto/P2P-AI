# `scripts/check_api_docs.py` - developer API docs coverage check

## Purpose

The developer API reference in [docs/api/](../api/README.md) lists every HTTP route each service serves. Several project
threads add routes every day, so a page written by hand falls behind. This script reads the source of every service,
collects the routes it can see, and **fails when a route is not named on that service's API page**. It is a development
check. Product code never calls it.

```
python3 scripts/check_api_docs.py [--root DIR] [--service NAME]... [--list] [--json]
python3 -I scripts/test_check_api_docs.py        # its own unit tests
```

**Privileges.** An ordinary user. It only reads files. No network, no listener.

## How it works

```mermaid
flowchart LR
  S[Service source files] -->|route literals, route regexes, dispatcher sub-routes, Next.js route.ts files| R[Route list]
  D[docs/api pages] -->|paths in inline code spans| P[Documented paths]
  R --> C{Every route named?}
  P --> C
  C -->|yes| OK[exit 0]
  C -->|no| MISS[exit 1, missing routes listed]
```

The services and their pages are listed in the `SERVICES` table at the top of the script:

| Service | Source it scans | API page(s) |
|---|---|---|
| `gateway-go` | `P2P-AI-Gateways/Go/internal/gateway/*.go`, `cmd/*/*.go` (no tests) | [gateway.md](../api/gateway.md), [node-port.md](../api/node-port.md) |
| `gateway-reference` | Python, TypeScript and Rust gateways | [gateway.md](../api/gateway.md) |
| `nodebridge` | `P2P-AI-Gateways/NodeBridge` | [node-port.md](../api/node-port.md) |
| `web` | `P2P-AI-Web/TypeScript/src/app/api/**/route.ts` (path and method) | [web.md](../api/web.md) |
| `decentralized` | `decentralized/gateway/src`, `decentralized/directory/src` | [decentralized.md](../api/decentralized.md) |
| `node-local` | node status ports, Node Manager, sandbox runner, web runner, egress proxy, each node's Ollama client | [node-local.md](../api/node-local.md) |
| `deploy-services` | `deploy/ollama_guard.py`, `deploy/mock_ollama.py`, `deploy/ingress/main.go` | [node-local.md](../api/node-local.md) |

What counts as a route:

* **Literals.** A quoted string whose first segment is one of `v1`, `api`, `admin`, `health`, `healthz`, `metrics`,
  `status`, `n` or `static`. File paths such as `/tmp/x` are ignored.
* **Regular expressions** that start with `^/`, in Go, Python and JavaScript. A small hand-written expander turns
  each one into path templates. Alternation gives one template per branch, an optional group gives both forms, and a
  variable part becomes `{}`.
* **Dispatcher sub-routes.** Some handlers switch on the rest of the path (`sub == "/files"`). A per-file rule in
  `SERVICES` names the prefix those pieces belong to.
* **Next.js routes.** One route per exported method of each `route.ts`. The page must name the path and the method
  on the same line.
* **Left out on purpose.** Rust inline test modules, Go `_test.go` files, routes a service only calls as a client
  (`client_only`), and regex combinations the dispatcher never accepts (`not_served`).

How a route counts as documented: only paths inside inline code spans on the page count. Query strings, `[...]` hints
and a trailing `/` are dropped, and any segment with a placeholder becomes `{}`. A literal prefix such as
`/v1/projects` is covered by itself or by any longer path under it. A source template is covered by a doc path it
matches. A doc placeholder such as `{id}` covers one concrete source segment.

## Options

| Option | Type, default | What it does |
|---|---|---|
| `--root DIR` | folder, the repository | The repository root to scan. Every file read must stay inside it. |
| `--service NAME` | text, repeatable, all | Check only this service. Names are in the table above; an unknown name exits 2. |
| `--list` | flag, off | Print every route found and whether it is documented, not only the missing ones. |
| `--json` | flag, off | Print one JSON object: `services[]` with `name`, `title`, `docs`, `routes[]` (`path`, `method`, `kind`, `where`, `documented`), plus totals `routes` and `missing`. |

**Environment variables:** none. **Exit codes:** 0 every recognised route is documented; 1 at least one route is
missing; 2 bad usage, a missing API page or an unreadable file.

## How it is secure

* Repository files are read as text and never imported or run. Each file is capped at 4 MiB (CWE-400).
* Every path is resolved and must stay inside `--root`, so a symbolic link out of the repository is refused, not
  followed (CWE-22, CWE-59).
* Regular expressions found in the source are never compiled. The hand-written expander is linear in the pattern
  length, and it stops at 64 forms per pattern (CWE-1333, CWE-400).
* Output holds route paths and file names only, never file contents (CWE-200).
* Standard library only, so it adds no dependency to check (CLAUDE.md section 2).

## Examples

```
# Basic: check everything, print only what is missing.
python3 scripts/check_api_docs.py

# Common: one service, with every route it found.
python3 scripts/check_api_docs.py --service web --list

# Advanced: count routes per service from the JSON report.
python3 scripts/check_api_docs.py --json | python3 -c "import json,sys; r=json.load(sys.stdin); [print(s['name'], len(s['routes'])) for s in r['services']]"
```

## When it fails

Add the route to the service's page in `docs/api/`, in a table row with its method, path, auth and one plain sentence.
Put the path in backticks. When the route is not served but the scanner sees it, there are two other fixes:

* A route the service **calls** as a client goes in that service's `client_only` list.
* A form the regex allows but the dispatcher refuses goes in `not_served`, with a comment.

When a new dispatcher splits paths in a way the scanner does not see, add a `SubRule` for that file. Then run the
unit tests.

## Limitations

* The scan is lexical. A route built at run time from variables is not seen. A pass means every route the scanner
  recognised is named on a page. It does not mean the page is correct, so review still matters.
* The check does not read request or response bodies. Field lists on the pages are checked by review only.
* The GitHub CI step (job `scripts`) has not run on GitHub yet, because Actions minutes are used up. Run it locally.

## Troubleshooting

| Message | Cause and fix |
|---|---|
| `docs/api/<page>.md: API page missing` | The page was moved or renamed. Restore it or update `docs` in `SERVICES`. |
| `MISSING GET /api/x` on the web service | The page names the path but not on a line that also names `GET`. |
| `<file>: outside the repository` | A source glob reached a symbolic link to a file outside the root. Remove the link. |
| A route you never wrote appears | A regex alternation made a form the dispatcher refuses. List it in `not_served`. |

## Test evidence

| Date | Run | Result |
|---|---|---|
| 2026-11-12 | [2026-11-12_094705Z_docs_cfbd0f6](../../HistoryTest/runs/2026-11-12_094705Z_docs_cfbd0f6/RUN.md) | Unit tests, 15 passed, 0 failed (cloud) |
| 2026-11-12 | [2026-11-12_094713Z_docs_cfbd0f6](../../HistoryTest/runs/2026-11-12_094713Z_docs_cfbd0f6/RUN.md) | Full check: 362 routes in 7 services, 0 missing (cloud) |
| 2026-11-12 | [2026-11-12_101512Z_docs_be4dff7](../../HistoryTest/runs/2026-11-12_101512Z_docs_be4dff7/RUN.md) | After merging the latest main: unit tests 15 passed, including the full check with 0 missing (cloud) |

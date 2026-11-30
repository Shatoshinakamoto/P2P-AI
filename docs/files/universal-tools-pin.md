# `deploy/universal-tools/`: the pinned language servers of the universal image

Added 2026-11-30 (ADR-035 phase U2b). Read by `deploy/Dockerfile.sandbox.universal-lite-debian12` only (its `lsp`
build stage runs `npm ci --ignore-scripts --omit=dev --omit=optional` on these two files); nothing else in the project
reads them. The desktop app bundles the folder with the other setup files (`scripts/setup_bundle.py`). Feature:
[features/dev-images.md](../features/dev-images.md) ("universal-lite") and
[features/universal-sandbox-and-flows-design.md](../features/universal-sandbox-and-flows-design.md).

| File | What it is |
|---|---|
| `package.json` | the three pinned dependencies (below) |
| `package-lock.json` | the resolved tree, each package with its registry URL and `integrity` hash (SHA-512) |

The tree has four packages: the three below and `fsevents` 2.3.3, an optional macOS-only dependency of pyright that
`--omit=optional` leaves out on Linux (it is the only one with an install script, and install scripts are off anyway).

## `package.json` entries

JSON has no comments, so every entry is explained here.

| Entry | Value | Why | Requested by | Added |
|---|---|---|---|---|
| `dependencies.pyright` | `1.1.414` (2026-09-09) | Python language server and type checker (`pyright`, `pyright-langserver`); no runtime dependencies | ADR-035 image table (universal-lite: language servers) | 2026-11-30 |
| `dependencies.typescript` | `5.9.3` (2025-09-30) | `tsc` and `tsserver`, which typescript-language-server drives. TypeScript 7 (the native port) ships no `tsserver`, so the language server cannot use it yet | as above | 2026-11-30 |
| `dependencies.typescript-language-server` | `5.3.0` (2026-05-21) | the LSP front end for TypeScript and JavaScript. 6.x needs Node.js 22.22.2 or later; 5.3.0 needs Node.js 20 or later, which the pinned Node.js 22 image meets | as above | 2026-11-30 |

CVE check 2026-11-30 (live): OSV.dev has no advisories for the three versions; `npm audit` of the lock file found 0
vulnerabilities. Every package is older than two weeks.

## How to change it

1. Change `package.json`, then resolve the tree again: `npm install --package-lock-only --ignore-scripts` in
   `deploy/universal-tools` (add `--before=<date>` to stay on releases at least two weeks old).
2. Check it: `npm audit --package-lock-only`, entries without `integrity`, packages with `hasInstallScript`, and the
   publish dates; query OSV.dev for each version.
3. Update this page, `docs/features/dev-images.md` (dependencies table), the Dockerfile header, then run
   `python3 -I scripts/setup_bundle.py update` and build the image on the PC (`docker build -f
   deploy/Dockerfile.sandbox.universal-lite-debian12 .`) and archive the run in `HistoryTest/`.

A reviewer who owns the sandbox images approves the change. Risks of getting it wrong: a package without an integrity
hash (npm ci refuses it), an install script (off by `--ignore-scripts`), or a server version the pinned Node.js cannot
run (the build's `--version` checks fail).

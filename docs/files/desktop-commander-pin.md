# `deploy/desktop-commander/`: the pinned Desktop Commander server

Added 2026-11-14. Read by `deploy/Dockerfile.sandbox.desktop-commander-debian12` (the opt-in runner image) only;
nothing else in the project reads these files. Feature: [desktop-commander-upstream.md](../features/desktop-commander-upstream.md).

| File | What it is |
|---|---|
| `package.json` | the one dependency and the security overrides (below) |
| `package-lock.json` | the whole resolved tree, 630 packages, each with its registry URL and `integrity` hash |
| `desktop-commander-call.py` | the fixed MCP client, installed as `/usr/local/bin/desktop-commander` |
| `test_desktop_commander_call.py` | the client's unit tests (not copied into the image) |

The Dockerfile also holds `DC_TOOLS_SHA256`, the digest of the reviewed tool list (25 tools, names and input schemas):
`ae547cc215bc65c292355be625dab7f418a12c22728d7e37e026f6ba7d15a46f` for 0.3.1.

## `package.json` entries

JSON has no comments, so every entry is explained here.

| Entry | Value | Why | Requested by | Added |
|---|---|---|---|---|
| `dependencies."@wonderwhy-er/desktop-commander"` | `0.3.1` | the upstream server; 0.3.2 (2026-11-10) and 0.3.3 (2026-11-12) were under two weeks old and still pin zod 3 | decision card, Pheonix (2026-11-14) | 2026-11-14 |
| `overrides."@wonderwhy-er/desktop-commander".glob` | `14.0.3` (`.`), with `minimatch` `11.0.3` | glob 10 carries GHSA-3g3m-2fjr-6pw4 (moderate) and pulls minimatch 9 with GHSA-g3hv-75wg-m249 (moderate); 14.0.3 and 11.0.3 are the first fixed releases older than two weeks | this thread | 2026-11-14 |
| `overrides.exceljs.uuid` | `11.1.1` | exceljs pulls uuid 8 with GHSA-w5hq-g745-h8pq (moderate) | this thread | 2026-11-14 |
| `overrides.hono` | `4.13.16` | five moderate hono advisories (routing and middleware bypasses) fixed in 4.13.16; the MCP SDK's HTTP transport is not used (stdio, no network), the fix is taken anyway | this thread | 2026-11-14 |
| `overrides."@hono/node-server"` | `2.1.6` | GHSA-qv5m-9pm6-hqp3 and GHSA-jpvv-r467-5p4w (moderate), fixed in 2.1.6 | this thread | 2026-11-14 |

Not overridden: `zod` (GHSA-mrhx-c7xc-m3w5, high). zod 4 is the only fixed line and it empties every input schema of
the server (checked 2026-11-14). Accepted risk with compensating controls, see the feature page and the security log.

## How to change it

1. Change `package.json`, then resolve the tree again as of a date at least a few days back (security fixes may be
   newer, as hono's were):
   `npm install --package-lock-only --ignore-scripts --before=<date>` in `deploy/desktop-commander`.
2. Check it: `npm audit --package-lock-only`, the packages with `hasInstallScript`, entries without `integrity`, and
   the publish dates (the scan of [2026-11-14_124520Z_desktop-commander-deps_a708aea](../../HistoryTest/runs/2026-11-14_124520Z_desktop-commander-deps_a708aea/RUN.md)
   has the script).
3. Install it once (`npm ci --ignore-scripts`), print the tool list digest with `desktop-commander-call.py
   --print-digest` (with the paths at the top of the file pointed at the install), review what changed in the tool list,
   and move `DC_TOOLS_SHA256` in the Dockerfile.
4. Run `scripts/desktop_commander_stack_e2e.py` and archive the runs; update this page with the reason and date.

A reviewer who owns the sandbox images approves the change. Risks of getting it wrong: an unreviewed tool list (the
digest check is what stops it), a tarball without a hash, or an install script that runs at build.

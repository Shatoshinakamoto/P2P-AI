# Control-plane schema checks: `npm run lint` / `npm run breaking` in `protocol/control`

Added 2026-11-08. Until then `control.proto` had never been compiled or linted (MASTER-TODO section 13). The folder
moved from `p2p-ai-model-network/protocol` to `protocol/control` on 2026-11-12, unchanged.

## Purpose

Checks the control-plane schema `protocol/control/proto/p2p/v1/control.proto`:

- `npm run build`: compiles it with buf's compiler (syntax, imports, types, field numbers).
- `npm run lint`: compiles, then runs `buf lint` with the STANDARD rules from [`buf.yaml`](../configuration/protocol-buf-yaml.md).
- `npm run breaking`: compares it with `origin/main` and fails on any change that would break existing readers
  (renumbered, retyped, renamed or deleted fields, messages, enums or services; JSON names).

Nodes in five languages read the JSON mapping of these messages ([NODE-SPEC](../../P2P-AI-Nodes/spec/NODE-SPEC.md)),
so a silent schema change could make one side read a field as another.

## Synopsis

```bash
cd protocol/control
npm ci --ignore-scripts      # once: installs the pinned buf CLI from package-lock.json
npm run build
npm run lint
npm run breaking             # needs origin/main fetched: git fetch origin main
```

`scripts/lint-all.sh` and `scripts/lint-all.ps1` run `npm ci --ignore-scripts` and `npm run lint` here. CI runs a
`protocol` job: `lint` on every run and `breaking` on pull requests.

## Privileges

None. Runs as a normal user; writes only `node_modules/` in this folder.

## The commands it runs

| npm script | Command | What it does |
|---|---|---|
| `build` | `buf build` | Compiles every `.proto` file under `proto/`. Exit code non-zero on any compile error |
| `lint` | `buf build && buf lint` | As above, then the lint rules. Prints `file:line:column:message` per finding |
| `breaking` | `buf breaking --against ../../.git#ref=origin/main,subdir=protocol/control` | Builds the schema at `origin/main` from the local git data and reports every breaking difference |

### buf flags and inputs used

| Flag / input | Meaning |
|---|---|
| `--against <input>` | The schema to compare with (`buf breaking` only) |
| `../../.git#ref=origin/main` | A git input: read the repository's own `.git`, at the ref `origin/main` (a branch, tag, commit or remote ref) |
| `subdir=protocol/control` | The folder of that commit that holds `buf.yaml` |

Other buf flags that are useful here: `--error-format=json` (machine-readable findings), `--path <file>` (check one
file), `--config <file>` (another configuration). Full reference: <https://buf.build/docs/reference/cli/buf/>.

### npm flags used

| Flag | Meaning | Security |
|---|---|---|
| `npm ci` | Install exactly what `package-lock.json` lists, checking each package's `integrity` hash | Reproducible, tamper-evident install (SLSA, NIST SP 800-161) |
| `--ignore-scripts` | Do not run package install scripts | buf works without its install script, so no third-party script runs at install time |
| `--no-audit`, `--no-fund` | Skip the audit and funding notices during install (scripts only) | Run `npm audit` on its own instead |

## Environment variables

None of its own. `npm` honours the usual `HTTPS_PROXY` and `npm_config_*` settings.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Builds, lints clean, or no breaking change |
| 100 | buf found lint findings or breaking changes (they are printed) |
| other non-zero | compile error, missing `origin/main`, or npm failure |

## Examples

```bash
# Basic: check after editing control.proto.
cd protocol/control && npm ci --ignore-scripts && npm run lint

# Common: before opening a PR that touches the schema.
git fetch origin main && npm run breaking

# Advanced: findings as JSON for a script.
./node_modules/.bin/buf lint --error-format=json
```

## Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `@bufbuild/buf` (npm) and its platform package | 1.74.0, exact, with integrity hashes in `package-lock.json` | buf CLI: compiler, linter, breaking-change detector (Apache-2.0) | `npm audit` 2026-11-08: 0 vulnerabilities. OSV.dev could not be reached from the check machine (proxy refused); run `osv-scanner --lockfile=package-lock.json` to confirm |

Dependabot proposes updates monthly (`.github/dependabot.yml`).

## Troubleshooting

| Error | Cause | Fix |
|---|---|---|
| `buf: not found` | `npm ci` not run | `npm ci --ignore-scripts` |
| `could not find ... origin/main` | the remote branch was not fetched (shallow clone) | `git fetch origin main` (CI uses `fetch-depth: 0`) |
| `Previously present file ... was deleted` | comparing with a commit from before `buf.yaml` existed (before 2026-11-08) | compare with a newer commit, or use `subdir=p2p-ai-model-network/protocol/proto` for old commits |
| `subdir ... protocol/control` not found | comparing with a commit from before the move on 2026-11-12, such as `main` while the pull request that moved it is still open | use `subdir=p2p-ai-model-network/protocol` for those commits: `npx --no-install buf breaking --against "../../.git#ref=<commit>,subdir=p2p-ai-model-network/protocol"` |
| A lint rule you disagree with | | change [`buf.yaml`](../configuration/protocol-buf-yaml.md) in a PR and give the reason there |

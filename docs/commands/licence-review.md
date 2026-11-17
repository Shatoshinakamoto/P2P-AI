# `scripts/licence_review.py`: per-dependency licence review

## Purpose
Lists every third-party package in the project's lockfiles with its declared licence, checks each against the
[licence policy](../files/licence-policy.md) and writes [dependency-licences.md](../files/dependency-licences.md).
Requirement R-017. Runs as a normal user; it needs no privileges.

## Synopsis
```
python3 scripts/licence_review.py [--out FILE] [--json FILE] [--accepted FILE] [--only ECOSYSTEM]... [--offline] [--when DATE]
```

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `--out FILE` | path, repo-relative | `docs/files/dependency-licences.md` | Markdown report to write |
| `--json FILE` | path | none | Also write the full inventory (one object per package) as JSON |
| `--accepted FILE` | path, repo-relative | `docs/files/licence-exceptions.txt` | Accepted exceptions |
| `--only ECOSYSTEM` | `npm`, `cargo`, `go`, `pypi`; repeatable | all | Review only these ecosystems |
| `--offline` | flag | off | Skip the PyPI lookups; Python packages then show as review |
| `--when DATE` | text | today (UTC) | Date printed in the report (for reproducible output) |
| `-h`, `--help` | flag | | Show help |

No option is dangerous: the script only reads lockfiles and writes the report.

## What it runs and contacts
* `cargo metadata --locked` for each Cargo project (may fetch the crate index), and `go list -deps ./...` for each
  Go module (may download modules into the Go module cache). Argument lists, no shell.
* `https://pypi.org/pypi/<name>/<version>/json` for each pinned Python package, with TLS verification on.
* Nothing else. It reads no secrets and no environment variables of its own (the usual `GOFLAGS`, `GOPROXY`,
  `CARGO_HOME`, proxy and CA variables apply to the tools it runs).

## Exit codes and output
`0` every package is allowed, conditional or accepted; `1` at least one package is review or denied, or a lockfile
could not be read; `2` usage error. One summary line on stdout.

## Examples
```
python3 scripts/licence_review.py                       # full review, writes the report
python3 scripts/licence_review.py --only npm --only cargo --out /tmp/lic.md
python3 scripts/licence_review.py --offline --json /tmp/lic.json --when 2026-11-17
python3 -m unittest scripts/test_licence_review.py      # its unit tests
```

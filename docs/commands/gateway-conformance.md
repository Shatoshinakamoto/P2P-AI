# `P2P-AI-Gateways/conformance/run.py`

## Purpose

Runs the gateway API conformance suite: builds and starts each selected gateway on `127.0.0.1` with a mock node,
sends the requests in `cases.json` and checks the answers. Exit 0 only when no case failed. Design and coverage:
[features/gateway-conformance.md](../features/gateway-conformance.md).

## Synopsis

```
python3 P2P-AI-Gateways/conformance/run.py [-g LIST] [--cases FILE] [--only TEXT] [--no-build]
                                           [--report FILE] [--keep-logs DIR] [--timeout SECONDS] [--list] [-v]
python3 -m unittest P2P-AI-Gateways/conformance/test_run.py
```

It can be run from any directory; paths are resolved from the script's location.

## Privileges

An ordinary user. It opens listeners on `127.0.0.1` only (one ephemeral port per gateway and per mock), writes build
output into each gateway's usual place (`P2P-AI-Gateways/TypeScript/dist`, `P2P-AI-Gateways/Rust/target`) and a
temporary directory that it deletes at the end. It never needs root and never uses Docker.

## Options

| Option | Argument | Default | Allowed values | Description |
|---|---|---|---|---|
| `-g`, `--gateway` | comma-separated list | `go,python,ts,rust` | `go`, `python`, `ts`, `rust`, `dts` | Gateways to test, in this order. `dts` (opt-in, not in the default list) is `decentralized/gateway`; it builds the protocol library, the base TypeScript gateway and itself, and follows the `ts` rules for cases limited to some gateways. |
| `--cases` | path | `cases.json` next to the script | a suite file, format in [files/gateway-conformance-cases.md](../files/gateway-conformance-cases.md) | Use another suite file, for example while writing new cases. It is validated before anything starts. |
| `--only` | text | all cases | any text | Run only cases whose id contains the text. Setup cases (`setup.*`) and cases that save a value for later cases always run, so the selected cases have what they need. |
| `--no-build` | none | off (build first) | | Use existing builds. By default the runner builds the Go gateway into its temporary directory, runs `npm run build` (and `npm ci` when `node_modules` is missing) for TypeScript and `cargo build --release` for Rust. Python is not built; `aiohttp` must be importable. |
| `--report` | path | none | a writable file | Write a JSON report: `suite_version`, `finished` (UTC), `summary` (pass, fail, skip per gateway) and `results` (gateway, profile, id, status, detail, spec, ms). Secrets are redacted. |
| `--keep-logs` | directory | none (logs deleted) | a writable directory | Copy each gateway's log (`<gateway>-<profile>.log`) there, with the run's secrets redacted. |
| `--timeout` | seconds | `30` | 1 to 600 | Time limit for each request. |
| `--list` | none | off | | Print every case (profile, id, SPEC reference, gateway limits) and exit without starting anything. |
| `-v`, `--verbose` | none | off | | Print the detail of passing cases too, and the last lines of the gateway log after a failure. |

### Third-party commands it runs

| Command | When | Flags used | Notes |
|---|---|---|---|
| `go build -o <tmp>/gateway-go ./cmd/gateway` | Go selected | `-o` | [go build](https://pkg.go.dev/cmd/go#hdr-Compile_packages_and_dependencies) |
| `npm ci`, `npm run build` | TypeScript selected and building | none | `npm ci` only without `node_modules`; [npm ci](https://docs.npmjs.com/cli/commands/npm-ci) installs exactly the lockfile |
| `cargo build --release --manifest-path P2P-AI-Gateways/Rust/Cargo.toml` | Rust selected and building | `--release`, `--manifest-path` | Without network, set `CARGO_NET_OFFLINE=true` to use the local crate cache; [cargo build](https://doc.rust-lang.org/cargo/commands/cargo-build.html) |
| `python -m p2p_gateway` | Python selected | none | the interpreter running the runner |

None of these is given a dangerous flag. The gateways run with `GATEWAY_LISTEN=127.0.0.1:<port>` and never with
`GATEWAY_ALLOW_INSECURE_HTTP`.

## Environment variables

| Variable | Effect |
|---|---|
| `GATEWAY_*` | **Removed** from the gateways' environment, so local settings cannot change the result. The runner sets its own (listen address, fresh random admin key, enrollment token, signing key and metrics token, high rate limits, each profile's settings). |
| `CARGO_NET_OFFLINE` | Passed through to cargo (`true` builds from the local cache). |
| `PATH` | Must find `go`, `node`/`npm` and `cargo` for the gateways selected. |

## Output and exit codes

One line per case and gateway: `PASS|FAIL|SKIP <gateway> <profile> <case id>`, with ` :: <differences>` after a
failure, then a summary per gateway. Secrets are always printed as `<redacted>`.

| Exit code | Meaning |
|---|---|
| 0 | every selected case passed on every selected gateway (skips allowed) |
| 1 | at least one case failed |
| 2 | the suite could not run: bad `cases.json`, unknown gateway, missing toolchain or dependency, failed build, bad option |

## Examples

```bash
# Basic: everything.
python3 P2P-AI-Gateways/conformance/run.py

# Common: two gateways, already built, with a report for a pull request.
python3 P2P-AI-Gateways/conformance/run.py -g go,python --no-build --report /tmp/conformance.json

# Advanced: work on the trust cases in a copy of the suite, keep logs, print details.
cp P2P-AI-Gateways/conformance/cases.json /tmp/cases.json   # edit it
python3 P2P-AI-Gateways/conformance/run.py --cases /tmp/cases.json --only trust --keep-logs /tmp/conf-logs -v

# Offline Rust build (crates already cached).
CARGO_NET_OFFLINE=true python3 P2P-AI-Gateways/conformance/run.py -g rust
```

## `test_run.py`

Unit tests for the runner itself (standard library `unittest`, no gateway started): the fixture allow-list refuses
broken files (also misspelt `mock_expect`, `retry`, `mocks` and `format`), each kind of expectation fails on a wrong
answer, the check on the request a mock received, a failed "must not echo" check never prints the value, chat and
completion stream parsing, and redaction. Run them after changing `run.py`.

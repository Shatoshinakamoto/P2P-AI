# Desktop app core: options list to setup command

**Added 2026-11-15** (restructure step 6, desktop app phase 1; [plan](../restructure/desktop-app.md),
[ADR-025](../DECISIONS.md)). Code: [`P2P-AI-Desktop/core`](../../P2P-AI-Desktop/core).

## 1. Overview

The desktop app is the front door to `deploy/volunteer` ([restructure section 7](../restructure/README.md#7-the-app-is-the-front-door-options-live-in-one-list)).
Every choice a person can make lives in one list, [`deploy/volunteer/options.json`](../files/volunteer-options.md).
This Rust crate is the part of the app that reads that list and turns the person's choices into the argument list
for [`setup.sh`](../commands/volunteer-setup.md). It has no window of its own. The Tauri shell, which comes next, draws
one control per entry and calls this crate, so every rule is in one tested place and not in the UI.

## 2. How it works

```mermaid
flowchart LR
  JSON[options.json] -->|Catalog::from_json: size cap, schema, anchored patterns| Cat[Catalog]
  UI[Webview choices] -->|Request: role, values, confirmed, force| B[build_args]
  Cat --> B
  B -->|Vec of separate arguments| Spawn[spawn setup.sh, no shell]
```

* `Catalog::from_json(text)` parses the list and checks it: schema `p2p-volunteer-options/1`, ids and flags of a fixed
  shape and unique, every pattern anchored (`^...$`) and compiling, choices, ranges and `requires` references present,
  every default valid under its own rules, and no default for a secret. Any problem refuses the whole list.
* `build_args(&catalog, &request)` returns `--role ROLE` followed by one flag (and value) for each option that differs
  from its default, in the list's order, plus `--force` when the app asked the person first.
  * Options the role does not offer are refused (`NotForRole`), as are unknown ids, including internal flags such as
    `force` or `no-probe` given as options (`UnknownOption`).
  * `choice` values must be one of the list's values, `number` values integers in `range`, `text` and `list` values must
    match their pattern and must not start with `-`, `file` and `secret` values must be absolute paths.
  * `requires` rules must hold (for example `apply-ollama-settings` is refused with `ollama: bundled`).
  * Every option with `opens` needs the person's second confirmation (`Request.confirmed`), or the result is
    `NeedsConfirmation`.
  * The enrollment token (`secret`) is passed only through its file flag, `--token-file PATH`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A value becomes a shell command | The result is an argument list for a direct process spawn, never a shell string | CWE-78 |
| A value becomes a second option | Each value is its own argument; values starting with `-` are refused, even where the list's pattern allows them (the `name` pattern allows `--force`) | CWE-88 |
| Unchecked input from the webview | Allow-lists only: choice values, integer ranges, anchored regex patterns; a text option without a pattern is never accepted | CWE-20, ASVS V5.1 |
| The token in the process list or history | Only `--token-file PATH`; the secret's own flag is never produced | CWE-214 |
| A value in logs or error text | Errors name the option id, never its value | CWE-532, CWE-117 |
| A damaged or edited options list | Size cap (1 MiB), exact schema, full validation, fail closed | NIST SI-10, CWE-400 |
| Slow regex | The `regex` crate runs in linear time | CWE-1333 |
| Opening something by accident | Every `opens` option needs a second confirmation | NIST CM-7 |
| A relative path changing meaning | File and secret paths must be absolute (`/...` or `C:\...`), no control characters | CWE-73, CWE-158 |

This follows the project's standards; it is not a compliance claim.

## 4. How to use it

```rust
use p2p_desktop_core::{build_args, Catalog, Request};
use serde_json::json;

let catalog = Catalog::from_json(&std::fs::read_to_string("deploy/volunteer/options.json")?)?;
let mut req = Request { role: "both".into(), ..Default::default() };
req.values.insert("hardware".into(), json!("gpu-large"));
req.values.insert("apply-ollama-settings".into(), json!(true));
req.confirmed.insert("apply-ollama-settings".into()); // the person said yes twice
let args = build_args(&catalog, &req)?;
// ["--role", "both", "--hardware", "gpu-large", "--apply-ollama-settings"]
// Spawn deploy/volunteer/setup.sh (or setup.ps1 on Windows) with these arguments, without a shell.
```

Run the tests: `cd P2P-AI-Desktop/core && cargo test` (they read the real `deploy/volunteer/options.json`).

## 5. Dependencies

| Crate | Version (Cargo.lock) | Purpose | CVE check |
|---|---|---|---|
| serde, serde_derive | 1.0.229 | parse the list into typed structs | OSV.dev, 2026-11-15: none known |
| serde_json | 1.0.154 | JSON | OSV.dev, 2026-11-15: none known |
| regex (regex-automata, regex-syntax, aho-corasick, memchr) | 1.13.1 | the list's patterns, linear time | OSV.dev, 2026-11-15: none known |

All 15 locked crates were checked on OSV.dev on 2026-11-15 with no known vulnerabilities. CI runs `cargo audit` on
this crate.

## 6. Limitations and known risks

* The crate checks values; it does not check host facts (`needs`, such as `kvm`), which the app reads separately.
* The patterns are copies of `setup.sh`'s; `scripts/volunteer_options.py check` keeps them identical. `setup.sh` checks
  every value again, so a gap in one layer is caught by the other.
* No Tauri window yet: the Node view is the next part of phase 1.

## 7. Troubleshooting

| Error | Meaning |
|---|---|
| `the options list has another schema` | The app is older than the list; update the app |
| `<id>: not offered for this role` | Switch the role, or leave the option out |
| `<id>: another choice rules this out` | A `requires` rule failed, for example `apply-ollama-settings` with the bundled Ollama |
| `<id>: confirm this choice first` | The option opens something; the app must ask twice |

## 8. Test evidence

* `P2P-AI-Desktop/core/tests/options_list.rs`, 9 tests: see the HistoryTest run linked from the
  [changelog](../CHANGELOG.md) entry of 2026-11-15 "Desktop app core".

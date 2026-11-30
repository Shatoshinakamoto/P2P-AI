# vendor/codex

Files copied from [openai/codex](https://github.com/openai/codex) at tag `rust-v0.172.0`
(commit `3d86e43b075adeba2193ec5c22ac92f55afd82e6`), Apache-2.0.

| File here | Source in openai/codex | Why it is here |
|---|---|---|
| `command_runner/main.rs`, `command_runner/win.rs`, `command_runner/win/*.rs` | `codex-rs/windows-sandbox-rs/src/bin/command_runner/` | The library starts `codex-command-runner.exe` as the sandbox user and looks for it beside the calling program; the runner's code lives in a bin target, not the library, so we build it here |
| `setup_main/main.rs` | `codex-rs/windows-sandbox-rs/src/bin/setup_main/main.rs` | The one-time setup program `codex-windows-sandbox-setup.exe`, started elevated by the library |
| `codex-windows-sandbox-setup.manifest` | `codex-rs/windows-sandbox-rs/codex-windows-sandbox-setup.manifest` | Embedded into the setup program by `build.rs` (`asInvoker`) |
| `LICENSE`, `NOTICE` | repository root | Apache-2.0 section 4(a) and 4(d) |

The only change is a four-line header comment at the top of each `.rs` file (Apache-2.0
section 4(b)). When the tag in `../../Cargo.toml` changes, copy these files again from the new
tag; never edit them by hand.

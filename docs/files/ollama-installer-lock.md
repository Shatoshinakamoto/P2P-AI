# `core/src/ollama.rs` `LOCK`: the Ollama installers the app downloads

Added 2026-12-04. The Setup page's **Install Ollama** downloads one of these, checks its SHA-256 against the
pinned value, and runs it; see [features/desktop-ollama-install.md](../features/desktop-ollama-install.md) for
the flow and its security model.

## What the file is and who reads it

| | |
|---|---|
| Location | `P2P-AI-Desktop/core/src/ollama.rs`, the `LOCK` constant (and the duplicated copy in the tests, which must stay equal) |
| Read by | `ollama::parse_lock`, then `entry_for(os)` for the running OS; `download_entry` fetches the URL, checks the SHA-256, and `run_installer` executes the file |
| Chosen by | the OS the app runs on (`windows` → `install.ps1`, `linux` → `install.sh`); the app never accepts an OS or a URL from the webview |
| Approve changes | the project owner (Pheonix), with a SECURITY-LOG entry and a re-download check against the publisher |

## Format

`#` comment lines, then one line per installer with five whitespace-separated fields:

```
name version file sha256 url
windows 0.40.21 install.ps1 0181d1cd…ccda https://github.com/ollama/ollama/releases/download/v0.40.21/install.ps1
linux 0.40.21 install.sh 17659c24…28a8 https://github.com/ollama/ollama/releases/download/v0.40.21/install.sh
```

| Field | Allowed | Checked by |
|---|---|---|
| name | `windows` or `linux` only (a third name would need a supported installer; unknown names are refused, and the name is not echoed) | `parse_lock` |
| version | starts with a digit, at most 32 characters, `[0-9A-Za-z.+-]` only | `parse_lock` |
| file | bare name, starts alphanumeric, `[A-Za-z0-9._-]`, at most 128 characters — no slash, no `..`, no drive letter (a path would escape the temp folder) | `parse_lock` |
| sha256 | 64 lowercase hex characters | `parse_lock`, and again over the downloaded bytes |
| url | `https://` only, a plain host (letters, digits, dots, dashes; **not an IP address**), a non-empty path of path characters, no query, no fragment, no credentials | `parse_lock`, and the agent is HTTPS-only |

Duplicate names are refused, and a lock with no valid line is refused (`the lock is empty`). Errors name the
line number and the field, never the line itself, so a pasted secret cannot end up in a log.

## Entries

| Name | Version | Source of the hash (checked 2026-12-04) | Installed by the installer | How it installs |
|---|---|---|---|---|
| windows | Ollama 0.40.21 | GitHub's asset digest on the official `ollama/ollama` release (`install.ps1`, 23,242 bytes) | `%LOCALAPPDATA%\Programs\Ollama`, started per user | `install.ps1`: per-user Inno Setup, `/VERYSILENT /NORESTART /SUPPRESSMSGBOXES`, writes `%LOCALAPPDATA%\Ollama\upgraded`; Authenticode-checks what it downloads (`O=Ollama Inc.`) |
| linux | Ollama 0.40.21 | SHA-256 of the file as published with the release (`install.sh`, 15,993 bytes) | `/usr/local/bin` + `/usr/share/ollama`, `ollama` user and systemd service | `install.sh`: POSIX sh; rejects WSL1; downloads the runtime tarball from ollama.com with the pinned version (`.tar.zst` with zstd, else `.tgz`); needs `SUDO=` or `sudo`, with NVIDIA driver installation and the ollama systemd user service |

Both lines were added on 2026-12-04 at Pheonix's request for Ollama support on multi-OS desktop installs.

## How to change an entry

1. Download the new `install.ps1` / `install.sh` from the official `ollama/ollama` release page (or the release
   API's asset digest) and record its SHA-256 from the publisher, not from a copy that came from somewhere
   else. Keep the same tag that carries the version.
2. Change version, file, hash and URL on the one line together; keep the name. Both lines must name the same
   Ollama version; the version constant `VERSION` must equal it.
3. If the installer needs a different program or argument list (a new installer that no longer is a shell
   script), change `run_installer` in the same commit, and re-check the elevation and stdin assumptions.
4. Run `cargo test --test ollama` (it parses the real `LOCK` and checks every entry's shape and that its URL
   tag matches the version) and rebuild; log the change in `docs/SECURITY-LOG.md`.

To check the hash yourself on Windows:
`Get-FileHash .\install.ps1 -Algorithm SHA256` (and on Linux/macOS `sha256sum install.ps1` / `shasum -a 256 install.ps1`).

## Risks of misconfiguring it

* A wrong hash fails closed: the install does not happen and the message says the bytes differ. A hash taken
  from an untrusted copy defeats the check: only take it from the publisher.
* Editing the URL to an http address, a raw IP host, or a URL with a query is refused by `parse_lock` — an
  edit that turns the lock into a request for a different file is stopped before any download.
* The installer is pinned to the Ollama version in the lock, so a later security fix in Ollama needs a
  deliberate lock bump; there is no automatic update path and no background update.
* The Linux installer downloads its runtime tarball from ollama.com; the app pins the installer, not that
  tarball, so the trust boundary is Ollama's own download on that step.
* If only one OS line is present, the app still works on the other OS (`entry_for` refuses it and the page
  offers the download link) — the test locks that behaviour.

## Test evidence

* `core/tests/ollama.rs` (7 tests, all passing): the real lock parses into two entries; every entry's URL is
  a release asset whose tag matches the version; field shapes are enforced (name, version, file name with no
  path or drive letter, 64 lowercase hex, https-only with a plain host — including a raw `192.0.2.1` host
  refused); a realistic broken lock is refused; CRLF still parses; `entry_for` answers by OS name and refuses
  anything else; and the digest check is exact.
* Not run: a real download and install on Windows or Linux (no Ollama installer is run in this change); the
  download paths are exercised by the parser tests and by reading the release asset metadata, not by
  executing it.

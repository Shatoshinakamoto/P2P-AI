# Installing Ollama on this computer from the desktop app

Added 2026-12-04 (Ollama support for multi-OS; code `P2P-AI-Desktop/core/src/ollama.rs` and `app/src/pages/Setup.tsx`, its rules in [desktop-app-core.md](desktop-app-core.md)).

## 1. Overview

A volunteer node uses an Ollama that is already on the computer, or gets the bundled one. Most volunteers do
not have Ollama at all, so the **Setup** page now offers **Install Ollama** next to the Docker and Ollama line:
one click downloads Ollama's own installer for this operating system, checks it, runs it, and tells the person
whether Ollama answers afterwards.

The app does not ship an Ollama build, a model, or a runtime. It downloads the two installers Ollama publishes
with each release — `install.ps1` on Windows and `install.sh` on Linux, about 20 KB each — and verifies both
against a SHA-256 pinned in the repository before either is executed. The version is pinned (0.40.21, the newest
release when the lock was written) so the download and the hash stay together; a later Ollama release is a
reviewed lock change, not an automatic update.

macOS and any system the app does not install for get a link to Ollama's official download page instead. On
Windows the installer is per-user (no elevation); on Linux it needs root, and the operating system's own
prompt (`pkexec`) asks for the password — the app never stores one.

## 2. How it works

```
Setup page (React)                Rust core (authority)                        Ollama
   │  ollama_status()  ──────────►  Status::check: GET 127.0.0.1:11434/api/version
   │  ◄──────────────────────────  os, installed, version, can_install, download_url
   │  click "Install Ollama" (asks first)
   │  ollama_install() ──────────► download_entry()  ── HTTPS + SHA-256 ──► ollama/ollama release asset
   │                                    │  (4 MiB cap, 120 s, redirects ≤ 3)
   │                                    ├─ sha256 != pinned  → Err, nothing kept
   │                                    └─ sha256 == pinned  → temp folder, 0600 file
   │                                  run_installer()  powershell.exe -File  or  pkexec sh
   │                                  wait_for_ollama(15 s, 0.5 s steps)
   │  ◄──────────────────────────  one plain sentence
```

* **Status** (`core/src/ollama.rs:Status::check`) is read-only: it asks Ollama on the loopback address and
  returns what the person already saw in **Check this computer**. It decides nothing about what is installed
  beyond that answer.
* **Install** (`core/src/ollama.rs:install`) takes no input from the webview at all — no URL, no path, no flag.
  The OS name comes from `cfg`, the entry from the compiled-in [`LOCK`], and the fixed program and argument
  list from code. That is why the command cannot be pointed at a different installer even by someone who can
  edit the page's JavaScript.
* The download is HTTPS-only, with no proxy, and follows at most 3 redirects, because GitHub's release asset
  URLs 302 to a signed asset URL. The body is read through a 4 MiB reader, so a server that answers much more
  is stopped mid-stream; only then is the SHA-256 compared. A mismatch or an oversized answer deletes the
  temp folder and fails the install: the file is never created before the check.
* The installer file is written into a fresh system temp folder with `create_new` (no path can be reused or
  followed) and `0600`. The folder is removed when the action ends, success or failure (a guard also covers
  the installer failing).
* On Windows the program is `powershell.exe` with a fixed argument list and
  `OLLAMA_VERSION` in the environment, stdout/stderr closed from the person (no console). `install.ps1` is
  per-user Inno Setup, so there is no UAC. On Linux it is `pkexec sh <installer>`; the desktop's polkit
  prompt is the only place a password can appear.
* After the installer returns, the app polls `/api/version` for up to 15 s. It does not start Ollama itself and
  does not configure models: Ollama's own installer starts the service, and a node uses the first Ollama it
  finds (host Ollama first, then the bundled one, ADR-025).

## 3. How it is secure

**Threat model.** The webview is a lower-trust surface than the app: any script that runs in it must not be able
to choose what is downloaded or executed, and a swapped installer must never run. The download and the
installer come from the internet, so they are untrusted until their hash matches. The installer needs
administrator rights on Linux, so the only place a credential can appear is the OS prompt.

| Control | Standard / weakness |
|---|---|
| Installer URL, version, file name and hash come from a compiled-in lock; the command takes no input (CWE-918, CWE-20) | OWASP ASVS V5.1, NIST AC-4 |
| HTTPS only, no proxy, redirects ≤ 3, 120 s global timeout (CWE-319, CWE-400) | NIST SC-8 |
| SHA-256 checked on the exact bytes that are written, before the file exists (CWE-494) | NIST SP 800-218 PS.3, SLSA |
| Download read through a 4 MiB cap so a bad server cannot exhaust memory (CWE-400) | NIST SC-10 |
| Fixed program and argument list; the installer's own temp path is the only value (CWE-78, CWE-88) | ASVS V5.3 |
| `create_new` + `0600` in a unique temp folder; folder removed on every exit path (CWE-377, CWE-459) | STIG APSC-DV-002540 (no leftovers) |
| stdin closed, so a prompt cannot hang the app (CWE-400) | NIST SC-10 |
| Windows per-user install, no elevation; Linux elevation only through the OS's `pkexec` (NIST AC-6) | DISA STIG, FIPS 140-3 mindset (no crypto in the app) |
| Errors name what failed and the exit code; the installer's last 3 lines are control-character-filtered and capped (CWE-209, CWE-117) | NIST AU-12 (safe audit text) |
| macOS and other systems get a link to a fixed https page, not a download | NIST AC-4 |

What the app deliberately does **not** do: it does not verify Ollama's Authenticode on Windows beyond what
`install.ps1` does (the installer downloads and signature-checks the runtime itself, and the app hashes the
installer), it does not verify `install.sh`'s runtime tarball (the installer fetches it over TLS from
ollama.com with the pinned version), and it does not pin Ollama's model files.

## 4. How to use it

1. Open the app and press **Check this computer** (or let it run when the window opens). The Ollama line shows
   **Ollama 0.40.21** and a green badge when it answers, or **Not installed**.
2. If it is not installed and the badge is available, press **Install Ollama**. A confirmation card explains
   that the app downloads Ollama's own installer, checks its SHA-256, runs it, and that this computer is not
   sandboxed and Ollama will listen on 127.0.0.1:11434. **Cancel** does nothing.
3. The status line says whether Ollama answers, and a new line shows the result. On Linux the desktop will ask
   for your password once, through the OS prompt. If the installer finishes but Ollama has not answered yet,
   press **Check again** after starting Ollama.
4. On macOS, or any system without an installer in the lock, the page shows **Download Ollama instead** — a
   plain link to `https://ollama.com/download`.

To install a different version, edit `core/src/ollama.rs`'s `LOCK` (and the version constant if you change the
version): both lines must name the same Ollama version, with the SHA-256 of that release's `install.ps1` and
`install.sh`. See [ollama-installer-lock.md](../files/ollama-installer-lock.md) for the update procedure.

## 5. Dependencies

| Name | Version | Purpose | CVE check status |
|---|---|---|---|
| ureq | 3.5.2 | HTTPS download with TLS (rustls), already in the desktop core's dependencies | No new dependency. A live advisory scan was **not** run on this machine (see Security Notes) |
| sha2 | 0.10.9 | Pinned SHA-256 of the installer bytes | Already used by the setup bundle |
| stdlib | — | temp folder, fixed programs, wait loop | — |

No new crate was added: `ureq`, `sha2` and `serde` were already in `P2P-AI-Desktop/core/Cargo.toml`, so the
lock and the build are unchanged apart from the module.

## 6. Limitations & known risks

* **The installer's own trust is what the hash check can see.** The app verifies that the exact bytes it
  downloads are the published bytes. It cannot know whether Ollama's release itself was compromised; that is
  what the publisher's signing (and, for `install.ps1`, its Authenticode chain) is for.
* **A wrong or stale hash fails closed** — the install does not happen and the person sees the message. That is
  intended; bump the lock on a real Ollama release, never to "make it work".
* **Windows installer is per-user.** A machine where Ollama must be installed for all users needs the
  installer run once by an administrator (Ollama's own installer does that); the app's path is the normal
  single-user case.
* **Linux needs `pkexec` and a session polkit agent.** Over SSH or from a minimal session, the install fails
  with a clear message and nothing is kept; run Ollama's installer directly instead.
* **The app checks the answer for 15 s.** A slow first start (a large model cache is not involved, but the
  service may still be starting) may report "installer finished, but Ollama has not answered yet"; **Check
  again** is the answer.
* **The app does not update Ollama.** A pinned version means a later security fix in Ollama is a deliberate
  lock bump; there is no background update path.
* **This computer is not sandboxed by this action.** Installing Ollama puts a listening service and a user
  install on the host. A node that wants isolation should use the bundled Ollama or a sandbox (see
  `features/volunteer-all-in-one.md`), not an installed host Ollama.

## 7. Troubleshooting

| Symptom | Likely cause | What to do |
|---|---|---|
| "this computer's operating system has no installer in the lock" | macOS or an unsupported system | Use **Download Ollama instead**; Ollama's own page has the build |
| "downloading install.ps1 failed: ..." | No network, a proxy, or GitHub refusing the request | Check the connection; retry. The app uses no proxy of its own |
| "returned HTTP 404" / "503" | The release tag or asset was renamed | The lock is stale: stop, and report it. Do not edit the URL to work around it |
| "does not have the pinned SHA-256" | A different file was served (mirror, cache, wrong release) | Do not run it. Check that you are on the official GitHub release, then report it |
| "the installer did not finish successfully (exit code N)" | The installer refused, a permission problem, or a failed runtime fetch | Read the last lines shown; on Linux the exit code often names the root/polkit problem |
| Ollama installed but **Check** says no | Service not started, or on another port | Start Ollama (it starts a tray/service on Windows/Linux), then **Check again** |
| "could not create a temporary folder" | No space in `%TEMP%` / `/tmp`, or the folder is not writable | Free space and retry; nothing was kept |

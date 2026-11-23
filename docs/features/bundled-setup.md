# Bundled setup: the desktop app carries its own setup files

Added 2026-11-23 (thread "Bundle compose files into the volunteer app"). Decisions: [ADR-034](../DECISIONS.md#adr-034--go-nodes-only-in-setups-deprecate-the-python-typescript-rust-and-c-nodes-keep-their-code) (Go nodes only), and the maintainer's answers of 2026-11-23: the Windows VM is on by default "when this computer can run it", with steps and buttons to turn virtualization on; images are pulled when published, else built.

## 1. Overview

Before this change the desktop app asked the volunteer for "the deploy/volunteer folder of a release": they had to download the repository or an archive, find the folder and type its path. Now the app **carries every setup file inside its binary**: the Compose files, `setup.sh`, `setup.ps1`, `options.json`, the Dockerfiles they build, and the Go node and Go gateway sources (797 files on 2026-11-23, about 9 MB; the list grows with the Go sources). When the window opens it writes them to a data folder:

| OS | Default folder |
|---|---|
| Windows | `%APPDATA%\P2P-AI` (for example `C:\Users\<you>\AppData\Roaming\P2P-AI`) |
| Linux, macOS | `~/.p2p-ai` |

**Choose folder** picks another one with the system's own folder dialog; the app remembers it (and **Use default** goes back). Set up then saves this computer's keys, certificates, `.env` and other generated files in `<folder>/deploy/volunteer` (`secrets/`, `tls/`, `gateway/`, `gateway-settings.env`), so one folder holds everything to back up.

A new setup also starts from the **all-in-one layout** of the [volunteer design](volunteer-all-in-one.md): host Ollama when there is one (AMD GPUs on Windows, Apple GPUs), the Linux sandbox with the Desktop Commander MCP toolkit, docs-only web access with the Playwright browser, and the Windows 11 VM with Git, Python, Node.js and PowerShell **when this computer can run it**. Only the Go gateway and the Go node run.

## 2. How it works

```mermaid
flowchart LR
  B[build.rs reads setup-bundle.list] --> E[files embedded in the app]
  E -->|window opens: prepare_setup| D[data folder<br>%APPDATA%\P2P-AI or ~/.p2p-ai]
  D --> S[setup.sh in deploy/volunteer]
  S -->|images.lock lists it| P[pull by digest]
  S -->|not listed or pull fails| C[build from the bundled sources]
  S --> K[.env, secrets/, tls/ in the same folder]
```

* **The list.** `P2P-AI-Desktop/core/setup-bundle.list` names every file ([files/setup-bundle-list.md](../files/setup-bundle-list.md)). It is generated from `git ls-files` by [`scripts/setup_bundle.py`](../commands/setup-bundle.md), so untracked files (a developer's own `.env`, keys) can never be in it. `P2P-AI-Desktop/core/build.rs` embeds exactly those files and stops the build on a missing file, a link, a secret-shaped name or a shell script with CRLF line ends.
* **Writing them.** `bundle::install` (`P2P-AI-Desktop/core/src/bundle.rs`) writes the files under the data folder in the repository's own layout (`deploy/volunteer`, `deploy/Dockerfile.*`, `P2P-AI-Nodes/Go`, `P2P-AI-Gateways/Go`), so the Compose build contexts (`../..`) work unchanged. It keeps a record, `.p2p-setup-bundle.json`, with the SHA-256 of every file it wrote.
* **Updates.** A new app version brings new files. On the next start the app writes changed files, removes files an older version wrote that are gone now (only when nobody edited them), and keeps a copy `<file>.local-<id>` of any file the person had edited before replacing it. Files the app did not write are never touched: that is everything setup made.
* **Images: pull, else build.** `setup.sh --images auto` (the default) pulls each image listed in `deploy/volunteer/images.lock` by its digest and tags it with the local name; an image that is not listed or cannot be pulled is built from the bundled sources ([files/images-lock.md](../files/images-lock.md)). The lock is empty while releases are paused, so today every setup builds (the first one takes a while; later ones use Docker's cache).
* **Preselected choices.** Options in `options.json` can carry `recommended`, the value the app preselects for a new setup ([files/volunteer-options.md](../files/volunteer-options.md)). `setup.sh`'s own defaults stay minimal, so scripts and tests keep their behaviour.
* **Windows VM when possible.** The app sends `--windows-auto`: setup checks KVM, the engine and Docker's memory, and when one is missing it leaves the VM out instead of stopping, printing `setup: windows-skipped: <code>`. The Setup page then shows **Windows VM: turn on virtualization** (section 4).

Shell commands (`P2P-AI-Desktop/app/src-tauri/src/main.rs`): `setup_folder_info`, `prepare_setup`, `pick_folder`, `virt_check`, `virt_fix`. Core modules: `bundle`, `virt`.

## 3. How it is secure

Threat model (STRIDE): the embedded files are part of the app; the data folder is on disk where any program with the person's rights can change it; the chosen folder may already hold someone's files; registries can serve other content; the webview is untrusted input to every command.

| Threat | Control | Reference |
|---|---|---|
| A developer's keys or `.env` shipped inside the app | the list comes from `git ls-files` only; a name deny list in `setup_bundle.py` and again in `build.rs` (`.env`, `secrets/`, `tls/`, `*.key`, `*.pem`, `*.p12`, `*.pfx`, `gateway-settings.env`) | CWE-200, CWE-538, NIST SC-28 |
| A file written outside the folder | relative paths of plain components only, checked at build time and at install | CWE-22 |
| Writing through a link or junction planted in the folder | every folder and file on the way is checked with `symlink_metadata`; a link stops the install | CWE-59 |
| Overwriting someone else's files | a chosen folder must be empty or hold the app's record file | CWE-73, NIST AC-3 |
| A half-written compose file after a crash | temporary file, flush, rename; the record is written last | CWE-367 class |
| Keys readable by other users | the data folder is created 0700 on Unix; `%APPDATA%` is in the person's own profile on Windows | CWE-732, NIST AC-6 |
| A registry serving other content | `images.lock` holds digest-pinned references only, inside the signed app; floating tags are refused | CWE-494, SLSA, NIST SI-7 |
| A forged lock line becoming a command option | both fields allow-listed by pattern before use | CWE-20, CWE-88 |
| The webview running programs or reading files | no dialog or file system plugin: the folder dialog runs in Rust (`rfd`), the answer is only a path that `prepare_setup` checks again | CWE-78, NIST AC-6 |
| Virtualization fixes running arbitrary commands | four fixed actions mapped to fixed argument lists; elevation only through UAC or polkit, which ask the person; `.wslconfig` edited one key at a time with a backup | CWE-78, CWE-88, CWE-250, NIST AC-6 |
| The Windows VM turned on without consent | preselected, but its `opens` note still needs the two confirmations before Set up | NIST CM-7 |
| Deprecated nodes picked by mistake | `deploy/peer-node` refuses them unless `P2P_ALLOW_DEPRECATED_NODE=1` | NIST CM-7 (ADR-034) |

This applies those controls; it does not by itself make the app compliant with any standard.

## 4. How to use it

1. Install and open the desktop app. The Setup page shows **Setup folder** with the default folder; the files are written at once ("Setup files written to ...").
2. To keep the setup somewhere else, press **Choose folder** and pick an empty folder (or one the app used before). **Use default** returns to the default.
3. Check the preselected choices (hover for hints), untick what you do not want, and press **Set up**. The Windows VM asks twice, as before.
4. If setup leaves the Windows VM out, the page shows **Windows VM: turn on virtualization** with steps for this computer and **Do it for me** buttons:
   * **Windows:** turn on VT-x or AMD-V in the firmware (steps only); turn on Virtual Machine Platform (Windows asks for administrator approval); set `nestedVirtualization=true` in `%UserProfile%\.wslconfig` (backup kept as `.wslconfig.p2p-backup`); restart WSL (`wsl --shutdown`) and Docker Desktop. Windows 10 cannot pass KVM to Docker.
   * **Linux:** firmware as above; load `kvm_amd` or `kvm_intel` and join the `kvm` group (your desktop asks for your password); use Docker Engine or rootless Podman, not Docker Desktop.
   * **macOS:** the Windows VM cannot run (no KVM for Docker); untick it.
   Then press **Set up** again.
5. Developers can still open a source checkout: **Use a deploy/volunteer folder from a source checkout instead**.

Without the app, the same setup runs from a checkout: `cd deploy/volunteer && ./setup.sh --windows-auto --browser --web docs --linux desktop-commander-debian12` ([commands/volunteer-setup.md](../commands/volunteer-setup.md)).

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `rfd` (Rust File Dialog), gtk3 backend | 0.15.4 (locked in `P2P-AI-Desktop/app/src-tauri/Cargo.lock`) | the system folder dialog, called from Rust | OSV query 2026-11-23: see the HistoryTest run below |
| `sha2`, `serde`, `serde_json` | already locked | file hashes, the record file | unchanged |

`rfd` 0.18 needs `gtk-sys` 0.20, which conflicts with Tauri's GTK 0.18 on Linux, so 0.15 (the line Tauri's own dialog plugin uses) is pinned. It adds two crates to the lock (`rfd`, `windows-sys` 0.59).

## 6. Limitations and known risks

* **First setup builds everything** until signed images are published (releases are paused): Go node, gateway, sandbox, web runner, browser and, with KVM, the Windows VM image. Expect tens of minutes and several GB.
* **The app grows by about 9 MB.** The files are stored uncompressed in the binary.
* **Windows line ends.** A Windows checkout with `core.autocrlf` embeds CRLF text files (shell scripts are forced to LF by `.gitattributes` and checked by `build.rs`); Compose and Docker accept both.
* **The Windows VM is preselected** and needs about 64 GB of disk and 12 GB of memory for Docker; setup leaves it out when Docker has less memory than the VM needs.
* **Firmware settings cannot be automated**; the app only explains them.
* **Two app windows at once** could write the folder at the same time; each file is still whole, and the next start repairs the record.
* The deprecated nodes are still built by the developer stacks (`docker-compose.yml`, `deploy/compose.yml`) for their tests.

## 7. Troubleshooting

| Message | Cause | Fix |
|---|---|---|
| "this folder already holds other files; choose an empty folder or one the app set up before" | Choose folder picked a folder with someone's files | pick or make an empty folder |
| "... in the setup folder is a link; the app does not write through links" | a folder or file in the data folder was replaced by a link or junction | remove the link and open the app again |
| "no setup folder: %APPDATA% is not set" / "HOME is not set" | unusual login environment | use Choose folder |
| `setup: windows-skipped: kvm-missing` | Docker has no `/dev/kvm` | follow "turn on virtualization" |
| `setup: windows-skipped: memory` | Docker's memory is below the VM's RAM + 4 GB | give Docker Desktop more memory (Settings, Resources) or lower "Windows VM memory" |
| `--images pull: images.lock lists no published image for ...` | pull-only mode with an empty lock | use the default `--images auto` |
| `<file>.local-<id>` files appear | you edited a setup file and the app updated it | compare and move your change into `gateway-settings.env` or the options instead |

## 8. Test evidence

* Cloud, 2026-11-23: core unit tests (bundle install, updates, links, foreign folders, folder choice, virtualization text edits), options list and current-setup tests, view tests, `scripts/test_setup_images.py` and `scripts/test_peer_node_relay.py`: see [HistoryTest/runs](../../HistoryTest/README.md) (`desktop-bundle` and `peer-node-deprecated` runs of this date).
* Cloud live run of the extracted setup: blocked by Docker Hub rate limits (429) in the cloud; recorded as invalid.
* Windows PC, 2026-11-23 (Docker Desktop, Git Bash, MSVC), `desktop-bundle-pc` runs:
  * [`2026-11-23_101253Z_desktop-bundle-pc_b043ee2`](../../HistoryTest/runs/2026-11-23_101253Z_desktop-bundle-pc_b043ee2/RUN.md) (partial): core tests and the live test passed; it found a Windows-only warning and a mixed `deploy/volunteer` separator in the folder shown, both fixed in the next commit. The app build failed only because the test copy lacked `LICENSE`.
  * [`2026-11-23_103000Z_desktop-bundle-pc_0d57332`](../../HistoryTest/runs/2026-11-23_103000Z_desktop-bundle-pc_0d57332/RUN.md) (partial): core tests and the live test pass with no warnings. The 782 files are written, `setup.sh --no-start --windows-auto` exits 0 and prints `setup: windows-skipped: kvm-missing` (this PC's Docker Desktop has no `/dev/kvm`, so the Setup page offers the turn-on steps), and a second install writes nothing and keeps the keys. The app half failed on a missing `NOTICE` in the test copy.
  * [`2026-11-23_103817Z_desktop-bundle-pc_0d57332`](../../HistoryTest/runs/2026-11-23_103817Z_desktop-bundle-pc_0d57332/RUN.md) (pass): Tauri shell fmt, clippy and tests, and the Windows release build (`p2p-desktop.exe`, 25 MB with the embedded files).

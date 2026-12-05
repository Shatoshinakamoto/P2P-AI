# 13 · The barebone node: one sandboxed runner, same posture on every OS

<!--
  Purpose: make "run an untrusted command with the same guarantees as a Docker container" a
  first-class node capability on every OS, without shipping a container runtime. The Windows
  half reuses the ported Codex sandbox source (P2P-AI-Nodes/winbox-codex/, ADR-036) through one
  pinned helper program; the Linux half gives the same posture natively (non-root, capabilities
  dropped, read-only root filesystem, Landlock + seccomp, no network) and can also run the same
  runner inside the existing sandbox images when a container is available. Sandbox tools
  (dev-web images: chromium + Playwright) and other distros fit the same contract.
  Builds on ADR-037 (node roles; tools nodes), 07 (tool-only nodes as orchestrators),
  docs/features/codex-windows-sandbox.md (C1/C3/C5 built, C2/C4 open), docs/features/dev-images.md
  (dev-web-debian12 Playwright image), docs/features/tool-capability-plan.md (sandbox tools).
  Trust boundaries touched (when built): model- or job-controlled command -> runner contract
  (untrusted stdin, ASVS V5.1, CWE-20); runner -> OS confinement (NIST CM-6, AC-6, SC-7);
  the egress proxy's allowlist (NIST SC-7).
  Status: design 2026-12-04, no code yet. Each section names its state; labels follow the
  Notebook conventions (built / proposed / open).
-->

## 1. The problem, in one paragraph

A volunteer node that runs tools for a gateway is the highest-risk box in the network: it
executes commands chosen by a model it does not trust, on a machine the volunteer did not
build for it. Docker gives a strong posture for free — unprivileged user, no capabilities,
read-only root filesystem, no network by default, namespaces between the job and the host.
On a desktop there is no containerd, and on Windows the Codex sandbox is already doing most
of the job (dedicated sandbox user, WFP network block, read/write ACLs). The design goal is
to make **"sandboxed runner"** a single capability of every node: one request format, one
set of guarantees, one place to audit, on every OS. The container stays an option, never a
requirement.

## 2. What exists (checked 2026-12-04)

| Piece | State | Where |
|---|---|---|
| Codex Windows sandbox port: `p2p-winbox-codex` helper (JSON request on stdin, JSON result on stdout), backends `codex-elevated` and `codex-restricted` | **built** (C1, 2026-11-30) | `P2P-AI-Nodes/winbox-codex/` (~2,700 lines, Apache-2.0, `CODEX_TAG = rust-v0.172.0` pinned) |
| Runner-side backend for the Go node (`P2P_SANDBOX_BACKEND=codex-elevated`) | **built** (C3) | `codex-windows-sandbox.md` |
| Desktop one-time setup buttons (`--setup`, UAC prompt; `--uninstall --yes` admin) | **built** (C5) | `codex-windows-sandbox.md` |
| IDE runner picker that offers the codex backends | **open** (C2) | `codex-windows-sandbox.md` |
| TandemForge host runner behind the helper | **open** (C4) | `codex-windows-sandbox.md` |
| Linux sandbox images (dev-core, dev-systems, dev-data, dev-web) with a no-network runner | **built** | `dev-images.md` |
| Playwright (`playwright-core` 1.64.1 + Debian chromium) in `dev-web-debian12`, loopback-only | **built, with a warning** | `dev-images.md` (`--no-sandbox` SECURITY-WARNING) |
| Toolkits registry, access classes (read / write / exec), per-call approval | **built** | `tool-capability-plan.md`, ADR-019 |
| Tools-node role and `GATEWAY_TOOL_HOST=gateway|tools-node|any` | **built** | ADR-037 P3a–P3c |

## 3. The runner contract (one format, every OS)

The contract already exists in `winbox-codex/src/contract.rs` and is deliberately OS-agnostic:
`contract.rs` compiles and tests on Linux. The node's sandbox runner speaks this JSON on
stdin/stdout; a host without a container simply calls the platform helper next door.

| Field | Rule (today) | Note |
|---|---|---|
| `command` | absolute `.exe`/binary path; no `.bat`/`.cmd` (BatBadBut, CWE-78) | Windows rule; the Linux helper must mirror it: no shell wrappers |
| `args` | ≤ 256 items, each ≤ 32 KiB (CWE-400, CWE-770) | |
| `env` | ≤ 128 entries; name charset allow-listed; code-loading variables refused (CWE-426/427/454) | |
| `writable_roots` / `read_roots` / `deny_read` | ≤ 16 each; absolute, no `..`/UNC/device/NUL (CWE-22, CWE-41, CWE-73) | least privilege, NIST AC-6 |
| `network` | **must be false** (NIST SC-7) | egress goes through a separate proxy, §5 |
| `origin` | `user` or `model`; model work refuses `codex-restricted` (reads/network not OS-limited) | ADR-036 |
| `wall_s` | ≤ 1 day; output cap ≤ 64 MiB per stream | DoS bound |
| `deny_unknown_fields` | any typo is a refusal (fail closed, NIST SI-10) | |

The contract version is `1`; every field is validated **before** any sandbox call, and a
refusal is a stable code, not an echo of the input (CWE-209, CWE-532). This is the piece
that makes the Windows and Linux helpers interchangeable behind one toolkit.

## 4. Posture table: what "same as a Docker container" means, per OS

The container baseline is: unprivileged user, capabilities dropped, read-only root
filesystem, no network, namespaces, and a known small image. Each OS meets it as closely as
it can:

| Guarantee | Docker (reference) | Windows, native (Codex) | Linux, native (proposed) |
|---|---|---|---|
| Runs as unprivileged user | image user | dedicated `CodexSandboxUser` | dedicated sandbox uid (new, non-login) |
| Network off by default | `--network none` | WFP block of **all** connects incl. loopback for the sandbox account (`netblock.rs`) | network namespace, no veth |
| Writes confined | read-only root fs + mounts | write ACLs on the user's work folder only | read-only root via `--read-only`/bind-mount; workspace the only rw root (CWE-22) |
| Read confinement | image contents | not OS-enforced for `codex-restricted`; ACLs for `codex-elevated` | Landlock rules on the readable roots (CWE-22) |
| Syscall reduction | runc default seccomp | n/a (Codex runner) | seccomp profile of the runner's syscalls (NIST CM-6) |
| Capabilities | `--cap-drop ALL` | n/a (user-based) | `--cap-drop ALL`, `--cap-add` none |
| Kernel exploit surface | namespace + seccomp + cap-drop | user + ACL + WFP | Landlock + seccomp + cap-drop + userns |

Linux-standalone is the **proposed** half of the design: a `p2p-sandbox-linux` helper that
accepts the same JSON contract and enforces the row set above. It wraps one `unshare`/
`landlock` + seccomp (BPF) configuration chosen at startup; the helper itself is tiny and is
the only component that touches confinement syscalls.

## 5. Network: no egress, ever; web tools go through an egress proxy

The sandbox runner has no network, full stop. When a job needs the web (the Playwright
`dev-web` case, or an operator-approved fetch tool), the request does not leave the runner.
Instead:

1. The gateway (or the operator's local egress proxy) owns the network.
2. The proxy runs **outside** the sandbox, in its own OS process with a domain allow-list
   the operator set at review time (not a per-request model choice).
3. A loopback-only channel (a Unix domain socket on Linux, a named pipe on Windows, both
   bound to the sandbox account's rights) carries requests the proxy answers.
4. The allow-list is **narrow-only**: a run may request a domain; the operator's ceiling
   decides whether it is allowed. This mirrors the licence narrow-only rule
   (`licence-routing.md` §7, NIST AC-3/AC-6).

This is the safe form of "Playwright on a volunteer node": the browser talks to
`127.0.0.1` only, and the proxy — not the browser, not the model — is the only thing that
knows a domain. SSRF is blocked by the proxy refusing the RFC1918/loopback/link-local
ranges after its own DNS resolution (NIST SC-7, CWE-441).

**Playwright-specific:** `dev-web-debian12` already carries `playwright-core` and Debian
`chromium`, loopback-only. The `--no-sandbox` flag there (a documented SECURITY-WARNING in
`dev-images.md`) is acceptable **only** because the runner is already fully confined (user,
capabilities, Landlock, no network); the browser's own sandbox is redundant with the
stronger outer sandbox. If the runner were ever run privileged, that flag must be removed.
Keep the two facts together in the docs.

## 6. The desktop integration (closes C2, the open piece)

The desktop already runs a local gateway and a local runner. To offer the Codex backend
without making the user hand-edit environment variables:

* The desktop's runner list is built from `p2p-winbox-codex --check` (the JSON it prints).
* One click installs: `--setup` (UAC, one-time, administrator) then the runner advertises
  `offers.sandbox = codex-elevated` in its signed advert (ADR-037's `offers` key, existing).
* The picker shows only backends `--check` says are available on this machine; a machine
  without the helper or without the setup shows the container/Docker option instead, or
  nothing.

This is C2 in `codex-windows-sandbox.md`; it is UI wiring on a built helper, not new
sandbox code. C4 (TandemForge host runner) reuses the same picker shape.

## 7. Cross-distro "analogous isolation"

Other distros get the same posture by pointing the **same** runner contract at a
distro-appropriate confiner; the runner code does not change, only the confiner plugin:

| Distro / OS | Confinement plugin (proposed) | Notes |
|---|---|---|
| Debian 12 / UBI 9 / Ubuntu 26.04 | `unshare` + Landlock + seccomp (the Linux helper, §4) | Landlock needs kernel ≥ 5.13; UBI 9 is fine, Debian 12 is fine, older kernels fall back to the container image (Docker) when available |
| RHEL 8 (no Landlock) | user-ns + seccomp, read-only rootfs, no network (container or `rootless` Podman) | Landlock absent → rely on cap-drop + no-net + ro root; document the gap (open risk, §9) |
| macOS (out of scope, recorded) | `sandbox-exec` (Seatbelt) | Not part of the volunteer node story; listed so the contract does not assume Linux |

The contract's `writable_roots`/`read_roots`/`deny_read` map cleanly onto Landlock paths and
onto Podman `--read-only` + mount sets, which is why one JSON covers all of them.

## 8. Threat model (STRIDE, condensed)

| Threat | Control | Reference |
|---|---|---|
| Model writes a path outside the workspace | absolute-path check + write ACL / Landlock rw only on workspace roots | CWE-22, NIST AC-6 |
| Model reads a secret (SSH key, browser profile) | `deny_read` list honored by ACL/Landlock; reads confined to image + workspace | CWE-532, NIST AC-4 |
| Model exfiltrates to the network | runner has no network; egress only via operator-allow-listed proxy, SSRF-filtered | NIST SC-7, CWE-441 |
| `.bat`/`.cmd` or shell wrapper re-parses args | program must be an absolute binary; no shell | CWE-78 (BatBadBut) |
| A forged/tampered request widens a limit | `deny_unknown_fields`; every field allow-listed; refusal is a stable code, input never echoed | ASVS V5.1, CWE-20/209/532 |
| A runaway job exhausts CPU/disk | `wall_s` and output caps in the contract; runner kills at the cap | CWE-400, CWE-770 |
| A browser inside the sandbox escapes | Playwright only against loopback; the proxy is the sole egress owner; `--no-sandbox` is only safe because the outer sandbox is stronger (recorded pairing, §5) | CWE-693, NIST CM-11 |

## 9. Open risks and assumptions (state honestly)

* **Landlock coverage** is the weakest Linux guarantee: it bounds filesystem access, not
  syscalls. The seccomp profile is the second wall; both must be on together, and the
  helper must fail closed if either cannot be installed (NIST SI-10).
* **RHEL 8 has no Landlock**; its posture rests on cap-drop + no-net + read-only root in a
  user namespace. That is strong but one wall thinner — record it as an accepted risk, not
  a claim of equivalence.
* **The `--no-sandbox` chromium flag** is only safe because the outer sandbox is stronger;
  if the runner is ever run privileged or unsandboxed, the flag must come out. Keep the two
  facts in the same doc page so they cannot drift apart.
* **No live CVE scan** was run on `winbox-codex`'s pinned Codex crates (`CODEX_TAG =
  rust-v0.172.0`) or on the `playwright-core` 1.64.1 / Debian chromium pins in this pass. The
  lockfile is reviewed separately (Cargo workspace, `NIST SSDF PS.3`); verify with the
  commands below.
* The egress proxy is **proposed**, not built: the allow-list, the loopback channel, and the
  SSRF filter all need code before §5 is "built".

## 10. Build / test plan (one concrete step at a time)

| # | Step | Evidence of done |
|---|---|---|
| 1 | Write `p2p-sandbox-linux` helper: parse the `contract.rs` JSON, apply Landlock + seccomp + cap-drop + no-net, run the binary, emit the same result JSON | A `hello` binary runs confined; a write outside the workspace is refused |
| 2 | Port the `contract.rs` refusal tests to the Linux helper (they already compile cross-platform) | `cargo test` green on a Debian 12 CI runner |
| 3 | Point the Go node runner at the Linux helper behind `P2P_SANDBOX_BACKEND` (mirror of C3) | A gateway exec job runs on a node with no Docker |
| 4 | Desktop picker built from `--check` (C2) | Screenshot: two runners, one codex, one container, chosen per machine |
| 5 | Egress proxy with operator allow-list + loopback channel + SSRF filter | A Playwright job reaches a public domain the allow-list names, and is refused for a LAN address |
| 6 | Re-scan pinned deps | `cargo audit` in `P2P-AI-Nodes/winbox-codex/`; `trivy fs` on the dev-web image; `pip-audit`/`npm audit` on the bundled locks |

## 11. Security notes (this page)

* **Standards applied:** NIST SSDF PS.3/SR.3 (pinned, scanned helper), 800-53 CM-6/AC-6/AC-4/
  SC-7/SI-10, ASVS V5.1, CWE-20/22/40/41/73/78/209/345/441/532/770, OWASP LLM01/LLM03
  (tool inputs stay untrusted data).
* **Dependencies & CVE status:** `winbox-codex` (Codex pinned `rust-v0.172.0`, Apache-2.0)
  and `dev-web-debian12` (`playwright-core` 1.64.1, Debian chromium) were **not** live-scanned
  in this pass. Verify with the commands in §10 step 6.
* **Docs this page links:** `codex-windows-sandbox.md`, `dev-images.md`,
  `tool-capability-plan.md`, `licence-routing.md`, brainstorm 07.

### Verify with (exact commands)

```powershell
# Pinned Codex crates
cd D:\Github\P2P-AI-main\P2P-AI-Nodes\winbox-codex
cargo audit
# Dev-web image pins
trivy fs --scanners vuln,secret D:\Github\P2P-AI-main\deploy  # wherever the Dockerfile lives
```

Run `cargo audit` and `trivy` on the owner's PC (the GPU/Windows test box, per
`windows-test-pc.md`); they are not installed on this authoring machine, so no live result
is claimed.

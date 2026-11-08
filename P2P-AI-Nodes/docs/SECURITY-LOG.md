# Security log

## 2026-11-08 — Go node: workspace_tool and the fs-workspace toolkit
- **Type:** hardening (new command designed with these controls)
- **CVE / CWE / advisory:** none (project code); CWE-22, CWE-59, CWE-367, CWE-250, CWE-526, CWE-94, CWE-494, CWE-400, CWE-1333, CWE-209.
- **Severity:** no CVSS assigned. This is a new capability: model-written arguments act on files in a workspace on the node.
- **Affected:** `Go/internal/node/toolhost*.go`, `toolkits.go`, `workspace_tool.go`, `toolkits/fs-workspace/` (new); `config.go`, `node.go`, `workspace_sync.go`, `Go/cmd/p2pnode/main.go`.
- **What changed:**
  - The toolkit is embedded in the binary and its manifest is pinned.
  - The toolkit runs under the Node.js permission model:
    - it can read only its own folder and `workspace_root`, and write only `workspace_root`;
    - it cannot start child processes, workers or add-ons;
    - it gets a minimal environment;
    - on Linux, it gets an empty network namespace when allowed.
  - Every path argument is checked by the node and again by the toolkit. Links are never followed.
  - Messages, calls, time and disk use are bounded.
  - The node restarts the toolkit when it crashes, with a crash-loop limit.
  - Results are marked untrusted.
- **Why it is secure now:** NIST SP 800-53 AC-3, AC-6, SI-7, SI-10, SC-5, SC-7. Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (`toolhost_test.go`); `node --test` in the toolkit folder; mutation checks; a run inside the hardened container. Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace_delta
- **Type:** hardening (new command designed with these controls)
- **CVE / CWE / advisory:** none (project code); CWE-59 and CWE-367 (links and swapped files in the copy), CWE-22 and CWE-178 (names), CWE-345 (the copy must match the signed version), CWE-400 and CWE-770 (limits), CWE-209 (fixed errors).
- **Severity:** no CVSS assigned. New capability; the risk it addresses is a tool on the node planting a link in the copy so that a delta would read and send a file from outside it.
- **Affected:** `Go/internal/node/workspace_delta.go` (new), `Go/internal/node/workspace_sync.go`.
- **What changed:** the signed, policy-checked `workspace_delta` walks only a `prj-` copy whose manifest names the signed version and digest, under the copy's sync lock; links and special files stop it; each file must be the same inode when opened to hash and to upload; limits from the command are capped by the node's own.
- **Why it is secure now:** NIST SP 800-53 AC-3 (policy), SI-7 (integrity), SI-10 (input validation), SC-5 (bounded work). Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (`workspace_delta_test.go`); 16 node mutation checks, all caught; local run and a Docker Compose check against the Go gateway (a link in the copy gave `failed_precondition`). Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace_prune
- **Type:** hardening
- **CVE / CWE / advisory:** none (project code); CWE-459 (incomplete cleanup), CWE-22, CWE-362, CWE-770.
- **Severity:** no CVSS assigned. Copies of deleted or moved projects could stay on a node that was offline at the time.
- **Affected:** `Go/internal/node/workspace_prune.go` (new), `Go/internal/node/workspace_sync.go`.
- **What changed:** the signed, policy-checked `workspace_prune` removes `prj-` copies not on the gateway's keep-list; one malformed entry deletes nothing; busy copies are skipped.
- **Why it is secure now:** NIST SP 800-53 SI-12, SI-10, AC-3. Engineering controls, not a compliance claim.
- **Verification:** `go test -race ./...` in `Go/` (`workspace_prune_test.go`); mutation checks; local run against the Go gateway. Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace copies and a policy gate on workspace commands
- **Type:** hardening (new commands designed with these controls, plus a missing policy check fixed)
- **CVE / CWE / advisory:** none (project code); CWE-862 (workspace commands skipped policy), CWE-22, CWE-41, CWE-59, CWE-67, CWE-178 (paths), CWE-345 and CWE-354 (integrity), CWE-400 and CWE-770 (limits), CWE-209 (error text).
- **Severity:** no CVSS assigned. Only the node's trusted gateway can send signed commands, so the policy gap was not reachable by other parties; it ignored the origin rule of `PRIVATE`, `TRUSTED` and `ADMIN_ONLY` nodes for workspace and archive commands.
- **Affected:** `Go/internal/node/workspace_sync.go` (new), `Go/internal/node/node.go`.
- **What changed:** policy op `WORKSPACE` for all workspace and archive commands; `workspace_materialize` re-validates the signed file list, downloads only granted files with the session token, reads at most the declared size plus one byte, checks every SHA-256, writes files `O_EXCL` 0600 in a hidden folder and swaps in only a complete tree; `workspace_drop` removes a copy. Errors are fixed codes and messages.
- **Why it is secure now:** NIST SP 800-53 AC-3 (policy on every command), SI-7 (integrity), SI-10 (input validation), SC-5 (bounded work). Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (3 new tests in `workspace_sync_test.go`); mutation checks; a local run against the Go gateway. Details in the root `docs/CHANGELOG.md` and `docs/SECURITY-LOG.md` entries of the same date.

## 2026-11-08 — Node Manager control (start/stop, settings, token)
- **Type:** hardening (new write paths). CSRF-protected POSTs (exact Origin, JSON only, per-session token), node command fixed at launch (argv, no shell), allow-listed settings checked by the node validator, atomic owner-only writes, token never returned or logged. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Node Manager control").

## 2026-11-08 — Node Manager dashboard
- **Type:** hardening (new component). Loopback-only bind, single-use sign-in token, Host check (DNS rebinding), SameSite=Strict HttpOnly cookie, GET-only API, strict CSP, loopback-only status client without redirects and with size/time caps, allow-listed output; key and token files are never read. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Node Manager dashboard").

## 2026-11-02 — C++ node identity key file permissions
- **Type:** patch
- **CVE / CWE / advisory:** none (project code); CWE-732 (key file created world-readable), CWE-59 and CWE-367 (path could be redirected), CWE-226 (seed and signing key left in memory)
- **Severity:** no CVSS assigned. Local users on a shared POSIX host could read the node's Ed25519 seed and sign as the node.
- **Affected:** P2P-AI-Nodes/CPP/src/crypto.cpp, src/p2p.hpp (all versions before this change; POSIX builds)
- **What changed:** `Identity::load_or_create` now:
  - creates the key with `open(O_CREAT|O_EXCL|O_NOFOLLOW, 0600)` and fsyncs it;
  - loads it through `open` then `fstat`, requiring a regular file of at most 256 bytes with 64 hex characters;
  - tightens a group/other-accessible file owned by this user to 0600 with a warning, so upgrades keep working, and refuses one owned by another user;
  - wipes the hex text, the seed and (in `~Identity`) the signing key with `crypto_wipe`.
- **Why it is secure now:** the node's signing secret is owner-only from the moment it exists (NIST SP 800-57 key protection, AC-6), matching the Go, Python and TypeScript nodes, and checked again at every start. Windows still relies on directory ACLs (TODO(security)).
- **Verification:** `p2pnode_tests` 37/37 (TLS build) and 31/31 (no-TLS build) on Linux, including 3 new tests. Mutation checks, each made alone and reverted:
  - creating the file with 0644 and without `O_EXCL|O_NOFOLLOW` fails the creation test and the symlink test;
  - skipping the `fchmod` tightening fails the upgrade test.

## 2026-11-01 — Initial hardened node implementations
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-345, 294, 862, 400, 409, 494, 209, 668 addressed
- **Severity:** n/a
- **Affected:** all of P2P-AI-Nodes
- **What changed:** signed-command verification, default-deny policy, caps, loopback status, capped decompression.
- **Why it is secure now:** see [SECURITY.md](SECURITY.md).
- **Verification:** per-language test suites (see root README).

## 2026-11-01 — Accepted risks
- **Type:** accepted risk
- Rust/C++ lack mTLS and pinning (config rejects `tls.*`); C++ is plain HTTP (sidecar required); C++ key file permissions unrestricted.

## Dependency pins and CVE check status
No live CVE scan was run. C++: json 3.11.3, httplib 0.18.3, zlib 1.3.1, Monocypher 4.0.2 (SHA-256-pinned in `CPP/CMakeLists.txt`). Rust: `Cargo.lock`. TypeScript: `package-lock.json`. Run:
`cargo audit` (Rust), `govulncheck ./...` (Go), `npm audit` (TS), `pip-audit -r requirements.txt` (Py), `osv-scanner -r .` (all).

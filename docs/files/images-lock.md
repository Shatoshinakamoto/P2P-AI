# `deploy/volunteer/images.lock`

**What it is.** Published images `setup.sh` pulls instead of building ([features/bundled-setup.md](../features/bundled-setup.md), "pull, else build"). Read by `deploy/volunteer/setup.sh` (`--images auto|pull`). Ships inside the desktop app with the other setup files. Added 2026-11-23 (maintainer's answer "pull, else build").

**Format.** `#` comments and blank lines are ignored. Every other line: `<local tag> <registry/repo@sha256:<64 hex>>`.

```
p2p-ai/node:go ghcr.io/example/p2p-ai-node@sha256:0123...cdef
```

* `local tag` must match `^p2p-ai/[a-z0-9][a-z0-9-]{0,40}:[a-z0-9][a-z0-9._-]{0,40}$`: the name the Compose files use.
* the reference must be pinned by digest: `^[a-z0-9][a-z0-9.-]{0,100}(:[0-9]{1,5})?/[a-z0-9][a-z0-9._/-]{0,200}@sha256:[0-9a-f]{64}$`. A floating tag is refused and setup stops (exit 2).

**Entries.** None (2026-11-23): releases are paused, so no signed images are published and every setup builds from the bundled sources.

**How entries get there.** Only the release script, from images it built, scanned and signed with cosign; never by hand. The lock ships inside the signed app or release archive, so the digest is the trust anchor (SLSA, NIST SI-7, CWE-494). A maintainer approves the release.

**Risks.** A wrong digest means a pull failure and a local build (auto) or a stop (pull). Listing an image that was not signed and scanned would put unreviewed code on volunteers' machines.

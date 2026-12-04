# P2P-AI-Private: local mirror inside P2P-AI

<!--
  Purpose: explain why the private repository's files sit in the public-to-be P2P-AI repository, where they came
  from, how changes made here get back to the real P2P-AI-Private repository, and the rule that removes this folder
  before P2P-AI goes public.
  Trust boundaries: this folder holds private code (master registry, master web app, master deploy). It contains
  no keys, tokens, real host names or addresses: a secret scan was run on import (see "Import" below). Keys and the
  Cloudflare token live only in the operator's secrets manager and deploy/secrets/ (git-ignored).
  Status: working mirror since 2026-12-03 (P2P-AI brainstorm Pass 7). Temporary.
-->

**Why it is here.** The Arena GitHub integration gets HTTP 403 on the P2P-AI-Private repository, so an agent session
cannot read or push it. The maintainer uploaded `P2P-AI-Private-main.zip` to P2P-AI `main` (commit `bcbec64`) and asked
for a local folder here, so that private work can continue from P2P-AI sessions. P2P-AI is a **private** repository
today, so this is safe for now.

## Rules

1. **Remove before P2P-AI goes public.** The folder, the zip and their git history must not be published. This is
   item RS-5 of the repo split (P2P-AI `docs/brainstorm/06`), and it is a hard gate:
   * delete `P2P-AI-Private/` and `P2P-AI-Private-main.zip`;
   * rewrite or squash history, or publish from a fresh history (`git filter-repo --path P2P-AI-Private --path
     P2P-AI-Private-main.zip --invert-paths`), then run the history and secrets scan.
2. **Release archives already leave it out.** `.gitattributes` marks both paths `export-ignore`, so `git archive`
   (release tarballs and zips) never contains them. A clone still does, which is why rule 1 exists.
3. **No secrets, ever.** The same rule as the real repository: keys come from the secrets manager or
   `deploy/secrets/` (git-ignored). `scripts/history_test.py` redacts runs.
4. **The real repository stays the source of truth.** Sync changes back (below) and record the sync here.

## Import (2026-12-03)

| Step | Result |
|---|---|
| Source | `P2P-AI-Private-main.zip` (230,690 bytes, 136 entries) on P2P-AI `main` at `bcbec64` |
| Secret scan | Patterns for private keys, cloud and GitHub tokens, API keys and passwords; long base64 strings; IP addresses; host names. No keys or tokens found. The only addresses are RFC 5737 documentation addresses, private and loopback ranges in tests, the Compose subnet `172.31.250.0/24`, and well-known values used by the tests (`8.8.8.8`, `169.254.169.254`, `224.0.0.1`). Names are `example.org` |
| Build | `master/scripts/sync_protocol.sh <P2P-AI checkout>`, then `npm ci` and `npm test` in `master/registry` and `master/web` |
| Tests at import | registry 20/20, web 45/45 (unchanged code) |
| Tests after Pass 7 | registry 34/34, web 70/70 (see `docs/CHANGELOG.md`) |

## Working here

```bash
cd P2P-AI-Private/master
bash scripts/sync_protocol.sh ../..          # the public protocol at PROTOCOL_PIN, from this same checkout
(cd registry && npm ci && npm test)
(cd web && npm ci && npm test && npm run build)
```

`master/protocol/`, `node_modules/` and `dist/` are git-ignored, as in the real repository.

## Syncing back to the real P2P-AI-Private

From a machine or session that can push to P2P-AI-Private:

```bash
# in a P2P-AI-Private checkout, on a new branch
rsync -a --delete --exclude .git --exclude LOCAL-MIRROR.md --exclude node_modules --exclude dist \
  --exclude master/protocol <P2P-AI checkout>/P2P-AI-Private/ ./
git add -A && git commit -m "Sync from P2P-AI mirror (<P2P-AI commit>)"
```

Record each sync:

| Date | P2P-AI commit | P2P-AI-Private commit | By |
|---|---|---|---|
| — | — | — | (no sync yet) |

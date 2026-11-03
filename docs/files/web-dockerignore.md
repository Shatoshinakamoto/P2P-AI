# `p2p-ai-model-network/web/.dockerignore` (web image build context)

## What it is
The Docker ignore file for the web image. It lives next to `p2p-ai-model-network/web/Dockerfile` and is read by `docker build` / `docker compose build web` (root `docker-compose.yml`, CI jobs `component-stack` and `build-images`). Files it matches are never sent to the builder, so the `COPY . .` in the builder stage cannot pick them up.

## Format
One glob pattern per line, matched against paths relative to `p2p-ai-model-network/web/`. `#` starts a comment. A trailing `/` matches a directory. See the [Docker documentation](https://docs.docker.com/build/concepts/context/#dockerignore-files) for the full syntax, including `!` exceptions (not used here).

```
# comment
.env.*        # any file starting with ".env."
data/         # the whole data directory
```

## Entries
| Pattern | Why it is there | Requested by | Date added |
|---|---|---|---|
| `.env`, `.env.*` | Next.js reads `.env*` files during `next build` and can inline values into the bundle, so a developer's secrets could be published in the image (CWE-538, CWE-798). | Web image hardening after the first trivy image scan | 2026-11-02 |
| `*.pem`, `*.key` | Private keys and certificates never belong in an image. | same | 2026-11-02 |
| `data/` | Local SQLite database, which can hold user accounts and session tokens (CWE-200). | same | 2026-11-02 |
| `node_modules/` | Dependencies are installed inside the image from `package-lock.json` (`npm ci`). A host copy could contain other-platform native binaries or locally modified packages (CWE-494). | same | 2026-11-02 |
| `.next/`, `out/`, `build/`, `dist/` | Build output is produced inside the image. A stale host build must not be shipped. | same | 2026-11-02 |
| `playwright-report/`, `test-results/`, `coverage/`, `*.log`, `*.tsbuildinfo`, `.git`, `.DS_Store` | Tooling output and metadata that the build does not need. Keeps the context small and free of incidental data. | same | 2026-11-02 |

## Changing it safely
1. Adding an exclusion is low risk. Check that `npm run build` does not need the file, then rebuild the image.
2. Removing an exclusion, or adding a `!` exception, needs a reviewer to confirm the files can never contain secrets or personal data.
3. Record every change in the table above (reason, requester, date) and in `docs/CHANGELOG.md`. Changes to the secret patterns also need a `docs/SECURITY-LOG.md` entry.

## Risks of misconfiguring it
* Dropping `.env*` or `*.key` can put credentials into a published image, where anyone who can pull it can read them.
* Dropping `data/` can publish a developer's user database.
* Excluding a file the build needs (for example `package-lock.json` or `public/`) fails the build or ships a site without its static files. The `component-stack` CI job catches both.

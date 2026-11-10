# Results page: download run outputs and exports in the web app

Platform roadmap section 4 ("artifact download button in the web UI"). Web app only (`P2P-AI-Web/TypeScript`).
Status on 2026-11-10: built; unit tests (12), mutation checks, a production build and a browser check against a fake
gateway at 390 px and 1280 px width. Not run against a real gateway yet (batched PC pass).

## 1. Overview

A sandbox run, an Autopilot mission's agent run and an export leave an artifact (a ZIP) in the gateway's artifact
registry ([artifacts-and-exports.md](artifacts-and-exports.md)). Until now only the API could download it. The web app
now has a page **Results** (`/app/results`) that lists the signed-in user's artifacts and has a **Download** button on
each one that is available. The web app stores nothing: it relays the list and the bytes.

## 2. How it works

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as Web app (server)
  participant G as Gateway
  B->>W: GET /api/artifacts (session cookie)
  W->>G: GET /v1/artifacts (the user's own gateway key)
  G-->>W: list
  W-->>B: reduced list (known fields only)
  B->>W: GET /api/artifacts/{id}/download
  W->>G: GET /v1/artifacts/{id}/download (same key)
  G-->>W: bytes (200) or an error
  W-->>B: bytes with fixed headers: attachment, octet-stream, nosniff
```

| Piece | File |
|---|---|
| Relay (list, download, id and name checks) | `src/lib/artifacts.ts` |
| Routes | `src/app/api/artifacts/route.ts`, `src/app/api/artifacts/[id]/download/route.ts` |
| Page and menu entry | `src/app/app/results/page.tsx`, `src/components/shell.tsx` |
| Tests | `tests/unit/artifacts.test.ts` |

The list shows name, size, time, where it came from (run output or export), the job id, the expiry and the first 16
characters of the SHA-256. A file whose state is not `available` (quarantined or rejected) is shown with its state and no
button; the gateway would answer `409` anyway.

**Whose artifacts.** The gateway owns an artifact by the API key that made it. The web app signs with the user's own
per-user gateway key, so the page shows what that key owns: runs and missions the web app started for the user, and
anything else made with that key. Files made with a different gateway key you hold directly belong to that key and do
not appear here.

## 3. How it is secure

**Threat model (STRIDE).** Assets: other users' artifacts, the gateway keys, the browser session. Attackers: another
signed-in user, a page that tricks the browser into a request, a malicious artifact, a malicious or broken gateway answer.

| Threat | Control | Standard |
|---|---|---|
| User A lists or fetches user B's artifacts | The user's OWN per-user gateway key signs every call; the shared service key and the admin key are never used. Without per-user keys the page is refused (`503`, fail closed). The gateway answers `404` for an id that is not the key's | OWASP API1, CWE-639, CWE-636 |
| The id is used to reach another gateway route | The id must be exactly 32 lower-case hex digits before it is put into a URL; only two gateway routes are reachable | CWE-20, CWE-918 |
| An artifact is rendered as a page in the browser (stored XSS) | The response is always `application/octet-stream`, `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, whatever the gateway sent; the app's response policy is deny-all | CWE-79, CWE-434, CWE-116 |
| A hostile file name injects headers or a path | The name comes only from the gateway's `filename="..."` and is cleaned to letters, digits, dot, dash and underscore (at most 128 characters); an empty result becomes `artifact-<id prefix>` | CWE-113, CWE-22 |
| The bearer key is sent to another host | The key goes only to the configured gateway URL; redirects are not followed (`redirect: "manual"`) and any non-200 answer is an error, never relayed | CWE-601, CWE-522 |
| Another site makes the browser download or list | Both routes are read-only GETs behind the session; the session cookie is `SameSite=Lax` | CWE-352, ASVS V4 |
| A large file exhausts the web server | The body is streamed, not buffered; the gateway bounds file size and quota. Only the wait for the gateway's headers has a time limit (30 s) | CWE-400 |
| Gateway errors leak internals | Only a status, a fixed code and a one-line message of at most 200 characters are passed on | CWE-209 |
| The list is malformed or huge | Known fields only, types and patterns checked, at most 200 rows, rows without a valid id dropped | CWE-20, CWE-770 |

The archive itself is untrusted content ([sandbox-runner.md](sandbox-runner.md)): the page does not open it, and the
download warning applies as for any file from the internet.

## 4. How to use it

1. The web app needs a gateway (`GATEWAY_URL`) and per-user keys (`GATEWAY_PER_USER_KEYS=true` or `auto` with
   `GATEWAY_ADMIN_KEY` and `WEB_DATA_KEY`), as for the Experimental page.
2. Sign in and open **Results** in the menu.
3. Press **Download** on a file. The browser saves it with the cleaned name. Compare the shown SHA-256 prefix with
   `sha256sum <file>` if you want to check it.

Over the API (same data): `GET /api/artifacts` returns `{"data":[{id, name, bytes, sha256, createdAt, state, source,
jobId, expiresAt}]}`; `GET /api/artifacts/{id}/download` returns the file. Both accept the web app's session or API key.

## 5. Dependencies

No new package. The page uses `lucide-react` (already used; icons `Download` and `PackageOpen`), React and Next.js as the
other pages do. Lockfile unchanged. `npm audit` is part of the batched checks.

## 6. Limitations and known risks

- **Only artifacts of the web app's key.** See "Whose artifacts" above. The web app cannot yet start a run or an export
  itself, so a user sees runs started through Autopilot or any other call made with that key.
- **No delete, no share links, no Range.** Download is one 200 answer; resuming is not supported.
- **No preview.** By design, files are never rendered.
- **Not tested against a real gateway yet.** The browser check used a fake gateway with the real route shapes.
- **The menu is not made for phones.** At 390 px width the fixed sidebar takes most of the screen for every page, not only
  this one. The page itself wraps and truncates correctly.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| "Results need per-user gateway keys" (503 `per_user_keys_required`) | Set `GATEWAY_PER_USER_KEYS`, `GATEWAY_ADMIN_KEY` and `WEB_DATA_KEY` for the web app |
| "No gateway is configured" (503 `gateway_disabled`) | Set `GATEWAY_URL` |
| The list is empty | Nothing was made with your web-app key yet, or the files expired (`GATEWAY_ARTIFACT_RETENTION_SEC`) or were deleted |
| Download says `attachment_not_ready` (409) | The file is quarantined or rejected by the gateway's scan; it cannot be downloaded |
| Download says `not_found` (404) | The file expired, was deleted, or belongs to another key |
| `502 gateway_unreachable` | The web server cannot reach `GATEWAY_URL` |

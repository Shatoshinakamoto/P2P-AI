# `scripts/tandemforge_accounts_e2e.mjs`

Real-stack check of TandemForge's "Sign in with a P2P-AI account" (ADR-030 phase A3,
[../features/universal-accounts-design.md](../features/universal-accounts-design.md); TandemForge page
`docs/p2p-ai-account-sign-in.md`). It runs this checkout's real account service (`p2p-accounts`) and Go gateway,
TandemForge's backend with its built UI, and Chromium playing the person. Added 2026-11-23.

## Synopsis

```
node scripts/tandemforge_accounts_e2e.mjs --bin-dir DIR --tf DIR --python PY [--chromium PATH] [--fail-shot PNG]
```

Needs Node.js 20+, Playwright for Node.js with Chromium, `p2p-accounts` and `gateway` built from
`P2P-AI-Gateways/Go`, a TandemForge checkout with its UI built (`npx vite build` in `apps/desktop`), and a Python with
TandemForge's backend requirements. Runs as a normal user; no `sudo`, no Docker, no network beyond 127.0.0.1.

## Options

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--bin-dir` | folder | required | Holds `p2p-accounts` and `gateway` (for example `go build -o DIR ./cmd/p2p-accounts ./cmd/gateway`) |
| `--tf` | folder | required | The TandemForge checkout; `apps/desktop/dist` must exist |
| `--python` | interpreter | required | The Python that runs TandemForge's `server.py` |
| `--chromium` | file | Playwright's own | Another Chromium binary |
| `--fail-shot` | file | none | On a failure, a full-page screenshot of the TandemForge page goes here (it holds no secret: tokens never reach the page) |

No environment variable is read. Children get an environment built from scratch.

## What it checks (23)

Services up (account service, gateway with `GATEWAY_ACCOUNTS_ACCEPT=on` and the home pinned, fake model node,
operator-made account with a one-time password, TandemForge backend, two connections with consent). Then in the UI:
the accounts panel; a sign-in link to the home's `/authorize` with `client_id=tandemforge`, PKCE S256 and a
`127.0.0.1` return, opened without a referrer; the browser lands on TandemForge's "Signed in" page; the panel shows
the account and "choose your own password"; the refresh token is in an owner-only file and never in an API answer;
linking hides the key field; no gateway token before the password change; a short password refused; the password
changed; **Test** lists models with the account token; a connection linked with another gateway id is refused; a
plain-http home on a non-loopback host refused; unlink; sign out deletes the token file; no token after sign-out;
the backend still running.

## Security

- SECURITY-WARNING: plain http on 127.0.0.1 only (`ACCOUNTS_ALLOW_INSECURE_HTTP=on`, INSECURE — DEV ONLY). Never
  point it at a real account service.
- Every secret (admin keys, enrollment token, TandemForge API token, passwords) is random per run from the CSPRNG,
  goes to children through owner-only files or their environment, never argv, and is never printed (CWE-214,
  CWE-532, CWE-798). The work folder is `0700` and deleted at the end.
- Children are started with argument lists, never a shell (CWE-78). `BROWSER=true` keeps the backend from opening a
  real browser, so the UI's link fallback is used.

## Exit codes and output

One `PASS`/`FAIL` line per check, then `SUMMARY: N passed, M failed`. Exit 0 when all passed, 1 when a check failed,
2 for a usage error.

## Examples

```bash
# Build the Go binaries and TandemForge's UI, then run.
(cd P2P-AI-Gateways/Go && go build -o /tmp/a3bin ./cmd/p2p-accounts ./cmd/gateway)
(cd ../TandemForge/apps/desktop && npm ci && npx vite build)
node scripts/tandemforge_accounts_e2e.mjs --bin-dir /tmp/a3bin --tf ../TandemForge --python ../TandemForge/.venv/bin/python

# Keep a picture of the page if something fails, and record the run.
python3 scripts/history_test.py run --area tandemforge-accounts-e2e --kind e2e --commit <tf commit> -- \
  node scripts/tandemforge_accounts_e2e.mjs --bin-dir /tmp/a3bin --tf ../TandemForge --python PY --fail-shot /tmp/fail.png
```

## Test evidence

- [2026-11-23 run, TandemForge 2afa99f: 23 of 23](../../HistoryTest/runs/2026-11-23_033802Z_tandemforge-accounts-e2e_2afa99f/RUN.md)

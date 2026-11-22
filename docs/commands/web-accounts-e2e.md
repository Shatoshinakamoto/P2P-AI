# `scripts/web_accounts_e2e.py`: website account sign-in, end to end

## Purpose
Proves ADR-030 phase A3 for the website against the real services: builds `cmd/p2p-accounts`, `cmd/gateway` and the
Next.js website, starts them on 127.0.0.1, then plays a browser through "Sign in with a P2P-AI account", a chat that the
website sends to the gateway with the person's own account token, sign-out, and the refusals. Feature page:
[features/web-account-sign-in.md](../features/web-account-sign-in.md).

## Synopsis
```
python3 scripts/web_accounts_e2e.py [--no-build] [--keep]
```

Privileges: an ordinary user. Nothing listens beyond 127.0.0.1, and no root or containers are needed.

## Options
| Flag | Argument | Default | What it does |
|---|---|---|---|
| `--no-build` | none | off | Reuse the website's existing `.next` build instead of running `npx next build` (faster reruns; the build must include the current code) |
| `--keep` | none | off | Keep the temporary work folder (website log, databases) and print its path. It holds the run's throwaway secrets, so delete it when done |
| `-h`, `--help` | none | | Usage |

## What it checks
Account service up with the website as a web client. Gateway up with a fake streaming model node. Website up, and it
offers account sign-in naming the home. A one-time password not yet changed is refused (`account_password_change`).
After the password change, sign-in creates the user and lands on `/app/welcome`. The session cookie is set and the state
cookie cleared. A replayed callback is refused. `/api/auth/me` knows the person. Chat goes through the gateway on the
account's own key (`acct u_...`), not the website's key. A callback with another browser's state is refused and does
not sign that browser in. The same e-mail as a local password user is refused (no takeover). Sign-out ends the website's
session at the home. A session ended at the home makes the next chat answer 401 `account_signin_expired` and removes the
website session.

The run waits 61 seconds before the last block, because the home allows 20 credential calls a minute per IP and every
call in this run comes from 127.0.0.1.

## Environment, exit code, output
- Reads `PATH` (Go, `npx`). `GOTOOLCHAIN=go1.27.4` is recommended where the installed Go is older.
- Prints one `PASS` or `FAIL` line per check, then `<n> failed`. The exit code is the number of failures.
- **Security:** plain HTTP on loopback only (**INSECURE — DEV ONLY**). Every key is random per run and reaches the
  services through the child environment or 0600 files, never argv or output (CWE-214, CWE-532).

## Examples
```bash
GOTOOLCHAIN=go1.27.4 python3 scripts/web_accounts_e2e.py                 # build everything and run
GOTOOLCHAIN=go1.27.4 python3 scripts/web_accounts_e2e.py --no-build      # rerun on an existing website build
python3 scripts/history_test.py run --area web --kind e2e --env GOTOOLCHAIN=go1.27.4 -- python3 scripts/web_accounts_e2e.py
```

## Test evidence
[HistoryTest/runs/2026-11-22_015651Z_web_c4c9408](../../HistoryTest/runs/2026-11-22_015651Z_web_c4c9408/RUN.md) (pass).

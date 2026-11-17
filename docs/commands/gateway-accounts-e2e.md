# `scripts/gateway_accounts_e2e.py`: a real gateway accepts universal account tokens

Purpose: builds `cmd/p2p-accounts` and `cmd/gateway`, starts both on `127.0.0.1` with a small fake model node, and
signs a person in at the account service the way the IDE does. It then uses the token at the gateway, checks the
refusals, and restarts the gateway with accounts off. Development check only (ADR-030 phase A2a,
[feature](../features/gateway-universal-accounts.md)).

```sh
python3 scripts/gateway_accounts_e2e.py
```

* **Flags:** none.
* **Privileges:** normal user; writes only to a temporary folder that it deletes.
* **Needs:** Go (the `go.mod` toolchain, Go 1.27.4) and Python 3.10+. It reuses the helpers in
  `scripts/account_service_smoke.py`.
* **Environment read:** `PATH` only; each service gets a fixed minimal environment.
* **Output:** `PASS`/`FAIL` per check (14), then `<n> failed`. **Exit code:** the number of failures.
* **Security:** plain HTTP on loopback only (**INSECURE — DEV ONLY**). Every secret is random per run and passed
  through the child's environment or a 0600 file, never in argv or in the output.

Record a run:

```sh
python3 scripts/history_test.py run --area accounts --kind e2e --machine cloud -- python3 scripts/gateway_accounts_e2e.py
```

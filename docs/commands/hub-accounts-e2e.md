# `scripts/hub_accounts_e2e.py`: a federation hub carries universal accounts to a member

Purpose: builds `cmd/p2p-accounts` and `cmd/gateway` and starts, on `127.0.0.1`, three services. The first is an
account service with the hub API on and `ACCOUNTS_AUDIENCES=hub`. The second is a federation hub beside it, over HTTPS
with the repository's self-signed test certificate. The third is a member gateway with a small fake model node and **no**
`GATEWAY_ACCOUNTS_HOMES`. The script then signs a person in the way the IDE does and checks the A2b flow end to end.
Development check only (ADR-030 phase A2b, [feature](../features/gateway-universal-accounts.md) section 9).

```sh
python3 scripts/hub_accounts_e2e.py
```

* **Flags:** none.
* **Privileges:** normal user; writes only to a temporary folder (0700) that it deletes.
* **Needs:** Go (the `go.mod` toolchain, Go 1.27.4), Python 3.10+, and the test certificate in
  `P2P-AI-Gateways/Rust/tests/fixtures/`. It reuses `scripts/account_service_smoke.py` and
  `scripts/gateway_accounts_e2e.py`.
* **Environment read:** `PATH` only; each service gets a fixed minimal environment.
* **Checks (13):**
  * the services start;
  * the member joins, and once approved its account id is bound at the hub;
  * the home issues tokens for the listed gateway and refuses one that is not listed;
  * the member accepts the sign-in and answers a chat;
  * the hub accepts sign-ins itself, and its status shows the sync without the key;
  * after the account is disabled, the member and the hub refuse the same unexpired tokens. The line reports the
    measured delay.
* **Output:** `PASS`/`FAIL` per check, then `<n> failed`. **Exit code:** the number of failures.
* **Security:** the account service and member use plain HTTP on loopback, and the hub uses a self-signed test
  certificate (**INSECURE — DEV ONLY**). TLS verification stays on, pinned to that certificate. Every secret is random
  per run and passed through the child's environment or a 0600 file, never in argv or in the output.

Record a run:

```sh
python3 scripts/history_test.py run --area accounts --kind e2e --machine cloud -- python3 scripts/hub_accounts_e2e.py
```

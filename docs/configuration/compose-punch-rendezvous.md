# `deploy/compose.punch-rendezvous.yml` (hole punching with no relay, test overlay)

## What it is
A TEST ONLY Compose overlay on [deploy/compose.punch-test.yml](compose-punch-test.md), for `scripts/punch_nat_e2e.py --scenario rendezvous|rendezvous-dir|all` ([commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md)). It removes the relay from the picture: the two agents behind their NATs signal only through an HTTPS rendezvous and learn their public address from a separate STUN server (ADR-026 phase 3b, [features/reach-rendezvous.md](../features/reach-rendezvous.md)). **Never deploy it**: it uses throw-away certificates and documentation-range networks.

* **Location:** `deploy/compose.punch-rendezvous.yml`.
* **Format:** Compose Specification YAML with the `!override` merge tag (Compose 2.24+; Docker 29.9.2 tested).
* **Load order:** last: `-f deploy/compose.punch-test.yml -f deploy/compose.punch-rendezvous.yml`.
* **Reload:** the runner brings the project down with its volumes before and after each scenario.
* **Inputs:** `PUNCH_TEST_ID` (the gateway id from `keygen`), `PUNCH_TEST_RV` (the rendezvous URL; the runner sets `https://rv.test:8444/` or `https://dir.test:8787/`). Both are required (`:?`), so a missing value stops Compose.
* **Secrets:** none in the file. The certificate and key are made in the `punch_tls` volume by `tls-init` and never touch the host.

```
  "internet" wan 198.18.0.0/24 (RFC 2544 benchmark range)
    rendezvous 198.18.0.11 (rv.test:8444)   stun 198.18.0.12 (stun.test:3478/udp)   directory 198.18.0.13 (dir.test:8787)
    router-a 198.18.0.21, router-b 198.18.0.22 (from the base file); the base relay is not started
```

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `tls-init.entrypoint` | openssl P-256, SAN `rv.test`, `dir.test`, one day | yes | One certificate for both rendezvous services, with one key copy per reader UID (10008 for `p2preach`, 10001 for the directory), `chmod 600` before `chown` (root has `CAP_CHOWN` only). |
| `stun` | `p2p-ai/reach:dev stun-serve --listen :3478` | yes | The public-address responder (the relay usually plays this part). No capabilities, read-only, non-root. |
| `rendezvous` | `p2p-ai/reach:dev rendezvous --listen :8444 --cert --key` | for `rendezvous` | The Go rendezvous. TLS 1.2+, no capabilities, read-only, non-root (CIS Docker 5.3, 5.12, 5.25). |
| `directory` | `p2p-ai/directory:dev`, `DIRECTORY_TLS_CERT`/`KEY`, `DIRECTORY_REACH_RENDEZVOUS=on` | for `rendezvous-dir` | The TypeScript directory serving the rendezvous over HTTPS directly, so tokens never travel in clear (CWE-319). |
| `netns-a.extra_hosts`, `netns-b.extra_hosts` | `rv.test`, `dir.test`, `stun.test` | yes | Names for the test hosts inside the namespaces (merged with the base file's `relay.test`). |
| `agent-a.command` | `serve --rendezvous $PUNCH_TEST_RV --stun stun.test:3478 --ca /t/rv.pem ...` | yes | The gateway agent with no `--relay`: it registers at the rendezvous and logs a SECURITY-WARNING that there is no fallback path. TLS to the rendezvous is verified against the run's certificate (CWE-295). |
| `agent-b.command` | `dial --rendezvous $PUNCH_TEST_RV --stun stun.test:3478 --ca /t/rv.pem ...` | yes | The dialer with no `--relay`: its first connection is punched and goes over QUIC, verified against the gateway key. |
| `agent-a.depends_on`, `agent-b.depends_on` | `!override [netns-a, web-a]`, `!override [netns-b]` | yes | Drops the base file's dependency on the relay, so the relay is never started. |

## Example

```bash
python scripts/punch_nat_e2e.py --scenario all --out ./punch-out
```

## Security impact of misconfiguration
* Starting the relay and giving the agents `--relay` again would turn this into the phase 2 test: the rendezvous would no longer be proven on its own. The runner also checks that neither agent's log mentions the relay.
* Pointing `--ca` at a broader bundle would weaken only this test's TLS check; the gateway key still protects the punched path.
* A rendezvous on plain HTTP is refused by both implementations' settings checks outside tests; here the services always run TLS.

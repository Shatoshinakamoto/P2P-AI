# Incident Response for Gateway Operators (template)

Version: 2026-11-08 (draft). Template; see [README.md](README.md). Follows the phases of NIST SP 800-61 (preparation;
detection and analysis; containment, eradication and recovery; post-incident activity). Adapt the roles and contacts
to your own setup.

## 1. Preparation

- Name an incident lead and a deputy: `<incident lead>`, `<deputy>`. Write down how to reach them out of hours.
- Keep every secret in a secrets manager or in files only the gateway's user can read, never in git: `GATEWAY_ADMIN_KEY`,
  `GATEWAY_ENROLL_TOKEN`, `GATEWAY_METRICS_TOKEN`, the seed files `GATEWAY_NODE_KEY_FILE` and `GATEWAY_PLAN_KEY_FILE`,
  `GATEWAY_REDIS_URL` credentials, TLS keys, and the web app's admin password and database.
- Turn on the structured access log (`GATEWAY_LOG_FORMAT=json`, `GATEWAY_ACCESS_LOG=true`) and send it to storage that
  the gateway host cannot delete. Scrape `/metrics` and alert on auth failures, 5xx and lockouts.
- Back up the state file or Redis, the approvals file and the web database regularly, and test a restore (see
  [../../DEPLOYMENT.md](../../DEPLOYMENT.md)).

## 2. Severity

| Level | Examples | Start within |
|---|---|---|
| 1 critical | admin key, node key or plan key leaked; prompts exposed to an unintended party; active exploitation | 1 hour |
| 2 high | a user key or enrollment token leaked; a node returning manipulated output; a node holding prompts | 4 hours |
| 3 medium | abuse by one user; a node misreporting hardware; a vulnerability report without exploitation | 1 working day |
| 4 low | policy questions, false alarms | 1 week |

## 3. Detection and analysis

1. Write down what was reported, by whom, and when (UTC). Open a private incident record.
2. Find the requests involved by request id (`X-Request-Id`) in the access log. The log has no prompt text; do not ask
   reporters to send sensitive prompts.
3. Decide the severity and who needs to know.

## 4. Containment, eradication and recovery: playbooks

### 4.1 A user API key leaked or is abused

1. Delete the key: `DELETE /v1/admin/keys/{id}` with the admin key. It stops working at once on every replica. The key's files and projects stay (the response lists them under `data_kept`) until you transfer or purge them ([../features/retention-and-data-deletion.md](../features/retention-and-data-deletion.md)); keep them while you investigate.
2. Create a new key for the owner (`POST /v1/admin/keys`); the secret is shown once. Give the owner's projects to the
   new key with `POST /v1/admin/projects/{id}/owner` (list them with `GET /v1/admin/projects?owner=<old key id>`).
3. Check `GET /v1/admin/usage` for what the key was used for.

### 4.2 The admin key leaked

1. Generate a new value (at least 16 characters; use a password manager or `openssl rand -base64 32`), put it in the
   secrets manager as `GATEWAY_ADMIN_KEY` and restart every replica. The old value stops working on restart.
2. Review `GET /v1/admin/keys` and delete every key you did not create; review approvals
   (`GET /v1/admin/nodes/attached`) and node registrations (`GET /v1/status`) the same way.
3. Treat everything the attacker could create as untrusted: keys, approvals, signed plans.

### 4.3 The enrollment token leaked

1. Set a new `GATEWAY_ENROLL_TOKEN` and restart. Nodes registered over HTTP keep working with their own node tokens.
   Nodes on the node port send the enrollment token each time they connect, so they need the new one.
2. Remove nodes you do not recognise (`DELETE /v1/nodes/{id}`, `DELETE /v1/admin/nodes/approved/{peer_id}`).
3. Send the new token to legitimate contributors through a private channel.

### 4.4 The node-command key or plan key leaked

1. Stop the gateway, move the old seed file away (keep it for the investigation), and start again: a new owner-only
   seed is created.
2. Nodes pin the gateway's public key (`gateway_public_key_hex`), so give every node the new key from
   `GET /v1/node/identity`. For the plan key, replace the trust line in every stage worker's trust file with the one
   from `GET /v1/admin/plans/key`.
3. Plans signed with the old key expire by their own lifetime; restart stage workers to drop them sooner.

### 4.5 A node returns bad output or keeps prompts

1. Revoke its approval (`DELETE /v1/admin/nodes/approved/{peer_id}`) or remove it (`DELETE /v1/nodes/{id}`). It leaves
   routing at once.
2. Find the requests it served in the access log (field `node`) and tell the affected key owners if their data may have
   been kept.
3. Block re-enrollment from the contributor's account (when accounts exist) and rotate the enrollment token if it was
   shared with them.

### 4.6 Abuse by a user

Follow the [acceptable use policy](acceptable-use.md): warn, limit or delete the key; keep the records needed; report
illegal content to the authorities where the law requires it.

### 4.7 A vulnerability report

Follow [../SECURITY.md](../SECURITY.md): confirm receipt, reproduce, fix in a private branch, release, then publish an
entry in [../SECURITY-LOG.md](../SECURITY-LOG.md).

## 5. Telling people

- Users whose prompts or keys may have been exposed: tell them what happened, what data, and what to do.
- Contributors affected by a key rotation: send the new pin or token privately.
- Authorities: where the law requires it (for example personal-data breach rules), within the time it sets:
  `<legal contact>` decides.

## 6. After the incident

Within two weeks: write a short review (timeline, cause, what worked, what to change), add a SECURITY-LOG entry for any
code or configuration fix, and add a test that would have caught it.

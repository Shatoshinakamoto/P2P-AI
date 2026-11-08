# Acceptable Use Policy (template)

Version: 2026-11-08 (draft). Template, not legal advice; see [README.md](README.md).

This policy applies to everyone who uses a P2P-AI gateway run by `<operator name>`: people and programs that send
requests ("users") and people who run nodes for it ("contributors").

## 1. Users must not

- Send content that is illegal where the user, the operator or the node operators are, including child sexual abuse
  material, which is reported to the authorities.
- Use the service to create malware, plan or carry out attacks on systems, or produce instructions for weapons that can
  cause mass casualties.
- Harass, threaten or impersonate real people, or produce spam or fraud material.
- Try to get around rate limits, quotas or trust levels, for example by sharing keys or creating many accounts.
- Probe, scan or attack the gateway, the web app or nodes, except under the vulnerability process in
  [../SECURITY.md](../SECURITY.md).
- Try to make a node reveal another user's data, or use prompts to attack a node's machine.
- Send sensitive personal data (health, financial, identity documents, other people's data) to keys or requests that
  may use **public** nodes. Public nodes are run by unknown people and can read every prompt.

## 2. Contributors must not

- Store, read, copy or share prompts, files or answers beyond what the node needs to answer the request.
- Change answers on purpose, or serve a different model than the one the node reports (models are identified by SHA-256
  digest).
- Report hardware they do not have, or run many nodes under different names to get more traffic or rewards.
- Use the node's connection to the gateway for anything except answering requests.

Contributors also agree to the [contributor terms](contributor-terms.md).

## 3. Reporting abuse

Send reports to `<abuse contact>`. Include the time (UTC), the request id (`X-Request-Id` from the response) if you have
it, and what happened. Do not include secrets or the full text of sensitive prompts. Security vulnerabilities go to the
process in [../SECURITY.md](../SECURITY.md), not to the abuse contact.

## 4. What the operator may do

Depending on how serious the case is, and without notice when needed to protect others:

- warn the user or contributor;
- lower a key's limits or delete the key (`DELETE /v1/admin/keys/{id}`);
- quarantine or remove a node (`DELETE /v1/nodes/{id}`, or revoke its approval with
  `DELETE /v1/admin/nodes/approved/{peer_id}`);
- keep the records needed to handle the case (see section 5) and give them to authorities when the law requires it.

The operator handles serious cases with the [incident response](incident-response.md) steps.

## 5. What is recorded

The Go gateway's access log records, per request: time, request id, client IP address, key id, route, status, duration,
error code and, for inference, the job id, model, node, tier and attempts. It does **not** record prompt or answer text.
Usage counters are kept per key per month. How long logs are kept: `<retention period>`.

# Federation hub members file (`GATEWAY_FEDERATION_HUB_MEMBERS_FILE`)

## What it is

The hub's record of enrollment tokens, members and their approvals, and the key it derives user pseudonyms from
([features/federation-hub.md](../features/federation-hub.md)). Read once at start-up and rewritten by the hub
(`federation_hub.go`, `load` and `saveLocked`) after every token or member change.

- **Location:** any path the hub's user owns, for example `/data/federation-members.json`. It must not be the hub key
  file or any other key or approvals file.
- **Read and written by:** the Go gateway with `GATEWAY_FEDERATION_HUB=on` only. A missing file is created (with a new
  pseudonym key) at start-up.
- **Permissions:** owner read and write only (0600). On Linux and macOS a file group or others can read or write stops
  start-up; on Windows protect it with an ACL. Writes go to an owner-only temporary file, are synced, then renamed.

## Format

JSON, at most 4 MiB, no comments (documented here instead). Unknown keys anywhere are errors.

```json
{
  "version": 1,
  "pseudonym_key_hex": "<64 hex: secret>",
  "tokens": [
    {"id": "t0123456789ab", "label": "network A", "sha256": "<64 hex of the token>", "created_at": 1762650000,
     "created_by": "admin-root", "member_id": "<40 hex, once used>", "revoked": false}
  ],
  "members": [
    {"member_id": "<40 hex>", "public_key_hex": "<64 hex>", "token_id": "t0123456789ab", "label": "network A",
     "status": "approved", "trust": "trusted", "first_seen": 1762650100, "approved_at": 1762650200,
     "approved_by": "admin-root", "cluster": "eu-west"}
  ],
  "clusters": [
    {"name": "eu-west", "label": "EU west", "created_at": 1762650300, "created_by": "admin-root"}
  ]
}
```

| Key | Type | Rule | Meaning |
|---|---|---|---|
| `version` | integer | `1` | File format |
| `pseudonym_key_hex` | string | 64 hex | HMAC key for the per-user pseudonyms sent to members. Secret; changing it changes every pseudonym |
| `tokens[].id` | string | `t` + 12 hex | Token id shown to admins |
| `tokens[].label` | string | up to 64 of `A-Za-z0-9 ._:@-` | Admin label |
| `tokens[].sha256` | string | 64 hex, unique | SHA-256 of the token. The token itself is never stored |
| `tokens[].created_at` / `created_by` | integer / string | unix seconds / key id, up to 64 | Who issued it and when |
| `tokens[].member_id` | string | empty or 40 hex | The member the token is bound to after its first successful join |
| `tokens[].revoked` | boolean | | A revoked token is refused at hello |
| `members[].member_id` | string | 40 hex = SHA-256 of the key, first 40 | Member id |
| `members[].public_key_hex` | string | 64 hex Ed25519 key | Must hash to `member_id` |
| `members[].token_id` | string | a token id | The token it joined with; another token is refused for this member |
| `members[].status` | string | `pending`, `approved`, `revoked` | Only `approved` members get work; `revoked` is final |
| `members[].trust` | string | `trusted` or `public` | The member's level at the hub (never `private`) |
| `members[].first_seen`, `approved_at` | integer | unix seconds | |
| `members[].approved_by` | string | up to 64 | Admin key id that approved it |
| `members[].cluster` | string | omitted, or the name of a cluster in `clusters` | The member's cluster (2026-11-12). A name that is not in `clusters` stops start-up |
| `clusters` | array | omitted when empty; at most 64, unique names | Clusters (2026-11-12, slice 7e; [../features/federation-hub.md](../features/federation-hub.md) 2.6) |
| `clusters[].name` | string | `^[a-z0-9][a-z0-9-]{0,31}$` | Cluster name used in routes and in `members[].cluster` |
| `clusters[].label` | string | up to 64 of `A-Za-z0-9 ._:@-` | Display label |
| `clusters[].created_at` / `created_by` | integer / string | unix seconds / key id or `open-joining`, up to 64 | Who made it and when; `open-joining` for the open-joining cluster the hub creates itself |

At most 512 tokens and 256 members. A record that fails any rule stops start-up rather than being skipped, because a
skipped record would silently change who may join.

## Entries: why, who, when

The file has no static entries; every record is created through the admin API by a hub admin
(`POST /v1/admin/federation/tokens`, `POST /v1/admin/federation/members/approve`, the cluster routes) or by a
member's first join (which may create the open-joining cluster), and each
carries its own time and admin key id. Who should approve changes: the hub operator, after vetting the member's
operator for `trusted`.

## Changing it safely

Use the admin API, not an editor: it validates every change, writes atomically and logs it. To remove a member, revoke
it (the record stays, so it cannot rejoin with the same key). To start over, stop the hub, move the file away (every
member must then be enrolled again), and start it.

## Risks of misconfiguration

* A readable file leaks the pseudonym key (members could then link pseudonyms to guessed key ids) and the token
  digests (useless for joining, but they identify tokens).
* Approving a member as `trusted` sends it `trusted` requests and their prompts; approve `trusted` only for operators
  you have vetted, the same rule as for `trusted` nodes.
* Restoring an old copy brings back members revoked since; keep backups current or revoke again after a restore.

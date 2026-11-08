# `scripts/backup.py`

## Purpose

Backs up and restores the Docker volumes that hold a P2P-AI stack's state, so backups can be
scheduled and restores tested (NIST SP 800-53 CP-9, CP-9(1), CP-10).

What is worth keeping, by stack:

| Stack (Compose project) | Volume | Holds | Lose it and |
|---|---|---|---|
| root `docker-compose.yml` (`p2p-ai`) | `gateway_data` | API key digests and usage (`GATEWAY_STATE_FILE`), node approvals, **the gateway's Ed25519 node-signing seed** | every API key is gone; every node needs the new gateway public key |
| | `gateway_pub` | the gateway's public node key (recreated from the seed at start) | nothing (rewritten at start) |
| | `web_data` | the web app's SQLite database: accounts, **password hashes**, sessions, chats | all web accounts and history |
| | `p2p_node_data` | **the node's identity key** (peer id) | the node gets a new peer id; allow-lists and approvals must be redone |
| | `redis_data` | rate-limit and usage counters (profile `cache`) | counters reset |
| | `ollama_data`, `p2p_ollama_data` | model caches | download the models again |
| | `postgres_data` | the optional PostgreSQL (profile `postgres`); nothing uses it yet | nothing today; once a service uses it, its data |
| `deploy/compose.yml` (`p2p-ai-integration`) | `gateway_data`, `gateway_pub`, `node_data` | as above | as above |
| `deploy/gateway/compose.yml` (`p2p-gateway`, the public gateway) | `gateway_data` | API key digests and usage, node approvals, **the gateway's node-signing seed** | every API key is gone; every peer node needs the new gateway public key |
| | `gateway_pub` | the gateway's public node key | nothing (rewritten at start) |
| `deploy/peer-node/compose.yml` (`p2p-peer-node`) | `node_data` | **the node's identity key** | as above |
| | `ollama_data` | model cache | download again |

By default a backup takes every volume of the project except the Ollama model caches (any volume
whose name contains `ollama`); `--include-models` adds them.

## Synopsis

```
python3 -I scripts/backup.py list    -p PROJECT
python3 -I scripts/backup.py backup  -p PROJECT --out DIR [--volumes LIST] [--include-models] [--live]
python3 -I scripts/backup.py verify  --from BACKUP_DIR
python3 -I scripts/backup.py restore -p PROJECT --from BACKUP_DIR [--volumes LIST] [--force]
```

Run it from anywhere (it finds its own helper code). On Windows use `python`.

## Privileges

An ordinary user with access to the Docker daemon. No `sudo`. The helper containers run as root
inside the container, with all capabilities dropped except:

| Step | Capabilities added back | Why |
|---|---|---|
| backup, empty check | `DAC_READ_SEARCH` | read files the services keep owner-only (for example the 0600 signing seed owned by UID 10001) |
| restore | `CHOWN`, `FOWNER`, `DAC_OVERRIDE` | recreate each file's numeric owner and mode, so the services (fixed non-root UIDs) can use them |

They also run with `--network none`, a read-only root filesystem, `no-new-privileges`, 512 MiB
and 64 processes, and the volume mounted read-only for backup (CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28).

## Options

| Option | Subcommands | Argument | Default | Allowed values | Description |
|---|---|---|---|---|---|
| `-p`, `--project` | list, backup, restore | Compose project | required | `[a-z0-9][a-z0-9_-]{0,62}` | The project whose volumes to use (`docker compose ls`). Restore may target a different project than the backup came from (for example a test copy). |
| `--out` | backup | directory | required | | Receives a new `<project>-<YYYYmmddTHHMMSSZ>/` directory. |
| `--volumes` | backup, restore | comma list | all but model caches (backup); all in the backup (restore) | short names as in the Compose file, `[a-z0-9][a-z0-9_.-]{0,62}` | Limit the volumes. |
| `--include-models` | backup | none | off | | Also back up Ollama model caches (can be many GB). |
| `--live` | backup | none | off | | Allow volumes that a running container uses. The copy is only crash-consistent (like pulling the power): the gateway writes its files atomically, but SQLite may need its journal. **Prefer stopping the stack.** |
| `--from` | verify, restore | backup directory | required | `<project>-<YYYYmmddTHHMMSSZ>` | The backup to check or restore. |
| `--force` | restore | none | off | | Replace the contents of volumes that are not empty. Without it, restore refuses to overwrite anything. |

Internal subcommands `_pack` and `_unpack` run inside the helper container; do not call them.

## Output

```
<out>/<project>-<time>/          owner-only (0700, or an owner-only ACL on Windows)
  <volume>.tar.gz                one per volume, numeric owners, includes the volume root
  manifest.json                  format, project, time, live flag, helper image, per volume: Docker name, bytes, sha256, member count
  SHA256SUMS                     sha256sum format
```

Exit codes: 0 success, 1 a step failed (message on stderr, no file contents), 2 usage error.

## How it is secure

* **Secrets at rest.** A backup contains the gateway's signing seed, node identity keys, API key
  digests and password hashes. The directory and files are created owner-only, the script never
  prints their contents, and **you must store backups encrypted** (NIST SC-28, CP-9(8)): an
  encrypted disk (BitLocker, LUKS, FileVault), or an encrypting backup tool such as restic, borg
  or age over the backup directory. Never put an unencrypted backup in a shared folder or a
  repository.
* **Untrusted restores.** `verify` and `restore` check `SHA256SUMS`, the manifest and every archive
  member before anything is written: no absolute or drive paths, no `..`, no links leaving the
  volume, no device files (CWE-22, CWE-59). The helper extracts with Python's `tar` filter, which
  enforces the same rules again. A tampered archive fails the checksum.
* **No silent overwrite.** Restore refuses a volume a running container uses, and a non-empty
  volume without `--force`. Backup refuses volumes in use without `--live`.
* **Pinned helper.** The helper image is the digest-pinned Python base of `deploy/Dockerfile.node`
  (CWE-494); it needs no network.
* **No shell** (CWE-78); project and volume names are allow-listed (CWE-88).

Note: SHA256SUMS protects against accidental damage and against changes by someone who cannot
also rewrite the manifest. It is not a signature; the encrypted, access-controlled storage is
what protects the backup from deliberate tampering.

## Examples

Back up the root stack nightly (stop, back up, start):

```bash
docker compose -p p2p-ai stop
python3 -I scripts/backup.py backup -p p2p-ai --out /srv/backups/p2p-ai
docker compose -p p2p-ai start
```

Windows Task Scheduler (PowerShell action):

```powershell
docker compose -p p2p-ai stop; python -I C:\p2p-ai\scripts\backup.py backup -p p2p-ai --out E:\Backups\p2p-ai; docker compose -p p2p-ai start
```

Only the node identity of a peer node:

```bash
python3 -I scripts/backup.py backup -p p2p-peer-node --out ~/node-backups --volumes node_data
```

Check a backup (no Docker needed):

```bash
python3 -I scripts/backup.py verify --from /srv/backups/p2p-ai/p2p-ai-20261108T020000Z
```

Restore onto a fresh machine or after `down --volumes`:

```bash
python3 -I scripts/backup.py restore -p p2p-ai --from /srv/backups/p2p-ai/p2p-ai-20261108T020000Z
docker compose -p p2p-ai up -d --wait
```

Replace the current state with a backup (stack stopped):

```bash
docker compose -p p2p-ai stop
python3 -I scripts/backup.py restore -p p2p-ai --from <dir> --force
docker compose -p p2p-ai start
```

Restore test (CP-9(1)): restore into a throw-away project, start it, run the smoke, delete it.

## Limitations

* Backs up Docker volumes only, not bind mounts or files such as `deploy/peer-node/secrets/` and
  `.env` (keep those in your secrets manager).
* No built-in encryption or retention policy; use the storage or backup tool for both.
* A restored gateway uses the backed-up signing seed, so restoring an old backup on a new host is
  how you keep the same gateway identity. Do not run two gateways from the same backup at once.
* Archives keep numeric owners: restore works with images that use the same UIDs (all images in
  this repository do: 10001 gateway/node, web's `p2p` user, 70 for the optional PostgreSQL).

## Troubleshooting

* `stop the stack first (in use: ...)`: `docker compose -p <project> stop`, or `--live`.
* `project X has no volumes`: wrong project name; `docker volume ls` shows `<project>_<volume>`.
* `<vol> is not empty; pass --force`: you are about to replace data; check it is the right project.
* `checksum mismatch` / `unsafe member path`: the backup was changed or damaged; use another one.
* After a restore the gateway logs `permission denied` on `/data`: the backup was made with an
  older version of this script; restore with `--force` from a backup made by this version (it
  includes the volume root's owner and mode).

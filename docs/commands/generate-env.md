# `deploy/generate_env.py` - make the secrets for the Docker stacks

## Purpose

Writes fresh random secrets for the development and integration stacks, so nobody types or reuses one. Used by the
component dev stack, the everything bundle, the test layouts and the optional PostgreSQL service ([dockers.md](../../dockers.md)).

```
python deploy/generate_env.py [--force]
python deploy/generate_env.py --postgres [--force]
```

**Privileges.** An ordinary user. It writes two files in the repository and nothing else. No network.

## What it writes

| Command | File | Contents | Mode |
|---|---|---|---|
| no option | `deploy/.env` (git-ignored) | `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, each 32 random bytes in URL-safe base64 | 0600 |
| `--postgres` | `.secrets/postgres_password` (git-ignored folder) | One password, 32 random bytes in hex. Only this file is written. | folder 0700, file 0644 |

The password file is 0644 because Compose mounts it into the container, whose `postgres` user (UID 70) does not own it
on the host. The owner-only folder keeps other host users out.

## Options

| Option | Default | What it does |
|---|---|---|
| `--force` | off | Overwrite an existing file. A new PostgreSQL password does not change the password of an existing database. |
| `--postgres` | off | Write only the PostgreSQL password file. |

Any other argument prints the usage line and exits 2. **Environment variables:** none. **Output:** one line,
`wrote <path>`. The secrets are never printed.

**Exit codes:** 0 written; 1 the file exists and `--force` was not given; 2 unknown argument.

## How it is secure

* Every value comes from the operating system's secure random source, the `secrets` module (CWE-338).
* Nothing is printed, so secrets never reach a terminal log (CWE-532).
* `deploy/.env` is created owner-only (CWE-732). The password file is created with exclusive create, so an existing
  file or symbolic link is never followed (CWE-59).
* The values are for development and integration stacks only. Production secrets come from a secrets manager.

## Examples

```bash
python deploy/generate_env.py                    # first time
python deploy/generate_env.py --force            # new secrets; restart the stack and re-attach nodes afterwards
python deploy/generate_env.py --postgres         # for docker compose --profile postgres
```

## Troubleshooting

| Message | Fix |
|---|---|
| `deploy/.env exists; pass --force to overwrite` | Keep the file, or pass `--force` to replace it. Nodes enrolled with the old token must enroll again. |
| `required variable ... is missing` from Compose | Run this script, then pass `--env-file deploy/.env` to `docker compose`. |

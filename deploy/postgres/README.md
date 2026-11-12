# deploy/postgres: PostgreSQL schema for the web app (future)

`schema.sql` is the PostgreSQL schema the web app may use when it runs as several replicas. **Nothing loads it today.**
The web app keeps its data in SQLite (`P2P-AI-Web/TypeScript`), which is the right choice for one web server
([DECISIONS.md](../../docs/DECISIONS.md), the database decision).

The file moved here from `p2p-ai-model-network/database/schema.sql` on 2026-11-12, when that legacy folder was removed.
It sits next to the optional `postgres` service in the root `docker-compose.yml`, which is off by default.

## Start the optional database and load the schema by hand

```bash
python deploy/generate_env.py --postgres                 # writes .secrets/postgres_password (owner-only)
docker compose --profile postgres up -d postgres
docker compose exec -T postgres psql -U p2p -d p2p < deploy/postgres/schema.sql
```

`p2p` and `p2p` are the defaults of `POSTGRES_USER` and `POSTGRES_DB`. Use your own values if you set them.

## Limitations

* No test loads this schema, and it has not been compared with the SQLite tables the web app uses now. Treat it as a
  starting point, not a migration.
* The web app source still names the old path in a comment (`src/lib/db.ts`). That folder belongs to the web project,
  so the comment is left for that project to update.

## How it is secure

* The password comes from a Compose secret file, never from the schema or an environment value in the file (CWE-798).
* The service runs as the image's `postgres` user on a network of its own, and it is off unless the profile is named
  (NIST CM-7).

# deploy/sharded: one model split across two containers

The two-container test of the sharded runtime with a real model: the Go gateway signs an execution plan, a head stage
runs the first layers and a worker stage runs the rest, over mTLS. Run it with
`python scripts/p2p.py docker-sharded` ([p2p-docker-sharded](../../docs/commands/p2p-docker-sharded.md)).

| File | What it does |
|---|---|
| `compose.yml` | The gateway, both stages, the model download and the test ([every setting](../../docs/configuration/sharded-compose.md)) |
| `shard_e2e.py` | The test harness: compares the sharded answer with expectations and checks the plan signature |

It needs a model download. The stage image is `deploy/Dockerfile.stage`.

# Notes for 2026-11-12_101515Z_volunteer-stack_0c4d733

## 2026-11-12 10:19 UTC

Analysis: the one failure is the chat completion, 503 no_capacity, sent about 2 seconds after the node attached (gateway log: node_attempts 1, the node refused for capacity while warming). Every isolation, setup, code-job and teardown check passed. A manual repeat on a kept stack moments later answered 200. The check script now retries 503 no_capacity for at most 60 seconds, like a client (commit bc5f8b53); the rerun is the next volunteer-stack run.

## 2026-11-12 10:20 UTC

Commit mapping: after this run the branch was rebased onto main 2812339e, so commit 0c4d7338 became 3d38a207. Between the two, main changed only docs, READMEs, the docs-bundle and API-doc check scripts, lint scripts, peer-agent.mjs and deploy/postgres/schema.sql; no Dockerfile, no gateway or node source and nothing under deploy/volunteer or the scripts this run used. The result applies to 3d38a207 unchanged.

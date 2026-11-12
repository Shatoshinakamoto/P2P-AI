# Notes for 2026-11-12_101515Z_volunteer-stack_0c4d733

## 2026-11-12 10:19 UTC

Analysis: the one failure is the chat completion, 503 no_capacity, sent about 2 seconds after the node attached (gateway log: node_attempts 1, the node refused for capacity while warming). Every isolation, setup, code-job and teardown check passed. A manual repeat on a kept stack moments later answered 200. The check script now retries 503 no_capacity for at most 60 seconds, like a client (commit bc5f8b53); the rerun is the next volunteer-stack run.

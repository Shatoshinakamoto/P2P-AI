# Notes for 2026-11-12_123558Z_volunteer-compare_d722c95

## 2026-11-12 12:40 UTC

Analysis (2026-11-12): the failure did not come back. In each of the three rounds the shared gateway's log shows the first 23 chats (3 warm-ups and 20 sequential) answered 200; the 503 no_capacity and 429 answers in the log are from the concurrent phase, which runs into the per-key, per-IP and node limits by design. The node's log holds no admission refusals because the Go node does not log them, so the next step was to make the harness ask the gateway's scheduler (POST /v1/admin/scheduler/explain) after a no_capacity refusal (commit 78481ae). Of the runs so far, layout A failed in 2 of 4 runs that rebuilt the images just before (113228Z, 122953Z) and in 0 of 6 that did not; this is a pattern to test, not a cause.

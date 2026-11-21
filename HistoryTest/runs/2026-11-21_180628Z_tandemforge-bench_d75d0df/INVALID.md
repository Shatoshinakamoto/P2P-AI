# This run is marked INVALID: 2026-11-21_180628Z_tandemforge-bench_d75d0df

## 2026-11-21 18:07 UTC

Reason: The benchmark stopped with HTTP 429: it sent more than the backend's 600 requests per minute (server.py rate limiter), so no results were produced; the verdict 'pass' was given before the run and is wrong. bench.py now paces its requests outside the timings; see the next tandemforge-bench run.

The files of the run are kept as they were recorded.

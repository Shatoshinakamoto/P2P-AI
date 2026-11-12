# Notes for 2026-11-12_000014Z_web-fetch_f4ebe73

## 2026-11-12 00:01 UTC

The two *.cloudca Dockerfiles differ from deploy/Dockerfile.gateway and deploy/Dockerfile.node only in the RUN lines that download Go modules or pip packages (diff visible in projects/input). The PC builds the unmodified Dockerfiles.

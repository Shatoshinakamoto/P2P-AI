# Notes for 2026-11-12_143713Z_web-browse_35ed59e

## 2026-11-12 14:37 UTC

The helper script in command.txt was a scratch file of the cloud session (not kept); its steps are listed in the run's 'how' and printed in logs/output.log. The stand-in image was built from a scratch Dockerfile: FROM the pinned golang:1.27.4-alpine image AS build; FROM p2p-ai/web-runner:browser-dev; COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt (the exact line the fix adds to deploy/Dockerfile.web). Not shown here: an https web_fetch through the real browser image (the cloud's TLS-intercepting proxy prevents it); the PC re-runs rd21.

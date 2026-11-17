# Notes for 2026-11-17_124343Z_desktop_2c13468

## 2026-11-17 12:44 UTC

Result: probe-backend, probe-gateway and probe-web each 20 checks, 0 failed, isolated (exit 0), and parse_probe agreed. The egress log gave 4 request lines, all read with Docker's timestamp: docs.python.org status:301 (the proxy answered the docs site; busybox then tried to follow the redirect), refused:invalid_target, refused:ip_literal ([REDACTED:private-ip]) and refused:host_not_listed (example.org). Finding for the page: the proxy's kind is 'http' and refused requests can have host '-', both shown as they are. The PC stack waited about 3 hours before being taken down because this thread's turn was cut off; no effect on the results.

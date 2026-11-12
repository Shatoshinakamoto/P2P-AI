# Notes for 2026-11-12_175806Z_node-windows-portability_733ca15

## 2026-11-12 17:58 UTC

Before this run the same script was run twice by hand, unrecorded: both times the CRLF test itself passed, but the harness reported FAIL because 'go test | tee | grep -q' under pipefail fails when grep exits early (tee gets SIGPIPE). The harness now writes the log first and greps the file. No product code changed between those attempts and this run.

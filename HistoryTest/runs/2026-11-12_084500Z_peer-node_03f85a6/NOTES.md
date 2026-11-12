# Notes for 2026-11-12_084500Z_peer-node_03f85a6

## 2026-11-12 08:16 UTC

Not covered: the gateway on a second machine or network (two-host stages 2 and 3), a packet capture, gateway and node restarts. The node port was published on all interfaces for the test (TLS, fresh token, approval on). Runs before this one with harness-only faults (openssl subject path, revocation lookup, CRLF) were not archived separately; their faults are described in 2026-11-12_075900Z.

## 2026-11-12 08:16 UTC

Correction: the harness-fault runs are described in 2026-11-12_074500Z_peer-node_1e01729 and 2026-11-12_080500Z_peer-node_f3c9086, not 2026-11-12_075900Z (that record is invalid).

## 2026-11-12 08:17 UTC

Correction of the start time: the run took place on 2026-11-12 from about 08:13 to 08:16 UTC (log file times). The time in the run id was entered by hand when the logs were imported and is wrong; the results are unaffected.

## 2026-11-12 08:29 UTC

Time correction (cloud thread Prebundle dev MCP tools and context pooling, 2026-11-12 08:35Z, while opening the PR from the PC bundle): the recorded start time is later than the time this run's logs were collected (08:16:26Z per this RUN.md) and, for 03f85a6, after its commit (08:13:24Z). The start time was given by hand and is wrong; the run took place before 08:16:26Z. The results and logs are unaffected. The folder name keeps the recorded time because runs are append-only.

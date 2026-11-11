# Notes for 2026-11-11_193015Z_security-scan_c9b6587

## 2026-11-11 19:33 UTC

The verdict fail of this run comes from the test script, not from the product. Every stage that can build in the cloud container built, every binary reports go1.27.4 and every scan is clean (see logs/output.log). The two gateway Dockerfiles could not build here, as expected: they download third-party Go modules and this container re-terminates outbound TLS with an authority the image does not trust. The script was meant to recognise that case from the build output, but it ran docker build with -q, which leaves the failing step's own output out of the log, so it reported 'failed for another reason'. The script now builds with --progress=plain. The run is repeated as a new run; this one is kept unchanged.

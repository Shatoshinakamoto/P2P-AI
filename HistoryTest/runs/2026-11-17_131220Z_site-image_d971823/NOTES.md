# Notes for 2026-11-17_131220Z_site-image_d971823

## 2026-11-17 13:14 UTC

Environment: the build ran without the proxy CA secret, so npm in the build could not verify the cloud proxy (self-signed chain). Re-run passes --secret id=build_ca, which the Dockerfile already supports.

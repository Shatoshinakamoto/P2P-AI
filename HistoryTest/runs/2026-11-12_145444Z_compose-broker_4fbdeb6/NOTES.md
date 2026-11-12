# Notes for 2026-11-12_145444Z_compose-broker_4fbdeb6

## 2026-11-12 14:59 UTC

Engine: the cloud's Docker 29.9.2 (cgroup v1). Docker Hub refuses anonymous pulls here (429), so the tests use busybox pinned by digest (already present, so not pulled again) and quay.io/prometheus/busybox for the pull by tag.

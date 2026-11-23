# Notes for 2026-11-21_165000Z_container-engine_003c9ed

## 2026-11-22 20:06 UTC

Correction 2026-11-22: this test machine's rootless Podman reports CgroupsVersion v1, CgroupManager cgroupfs and no cgroup controllers, so the rootless run's containers ran without the stack's memory, pids and cpu limits (rootless cgroup v1 drops them with a warning). The isolation probes' result stands; the resource-limit part of the isolation was not in force. setup.sh now refuses such an engine (exit 3). See 2026-11-22_195800Z_container-engine_78d5d2e.

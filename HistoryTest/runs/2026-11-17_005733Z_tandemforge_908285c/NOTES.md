# Notes for 2026-11-17_005733Z_tandemforge_908285c

## 2026-11-17 00:58 UTC

Counts from the pytest log: 168 passed, 1 skipped (test_self_test_refuses_root, only meaningful as root). The self-test found user namespaces and Landlock ABI 7 on this cloud kernel; the escape test ran both with namespaces and with Landlock plus seccomp only.

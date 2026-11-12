# Notes for 2026-11-12_152741Z_sandbox-confine_f4e91bb

## 2026-11-12 15:29 UTC

Real runner container (cloud Docker 29.9.2, kernel Landlock ABI 7; image = the 3-day-old p2p-ai/sandbox:dev with this checkout's p2psandbox binary): TestSessionE2E 6/6 and the new TestConfineE2E 3/3 PASS. A confined job could not delete the runner's socket, write /tmp or the work root.

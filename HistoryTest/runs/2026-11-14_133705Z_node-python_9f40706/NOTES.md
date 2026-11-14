# Notes for 2026-11-14_133705Z_node-python_9f40706

## 2026-11-14 13:39 UTC

Before the fix, a scratch pytest plugin that lists live socketserver request threads after each test showed three threads from the AbortableStream hang tests in tests/test_selftrain.py alive through the end of the run. After the fix, the same check showed only short-lived threads, each gone by the next test. The plugin is a scratch file and is not archived.

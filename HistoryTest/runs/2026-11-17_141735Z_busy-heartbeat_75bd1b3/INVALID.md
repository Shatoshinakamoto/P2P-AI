# This run is marked INVALID: 2026-11-17_141735Z_busy-heartbeat_75bd1b3

## 2026-11-17 15:10 UTC

Reason: Environment fault, not the code under test: the cloud's Ollama 0.40.16 (CPU, llama-server runner) stopped answering every /api/chat from the start of the run (each request ended after the node's 10 min timeout with Ollama 500 'aborting completion request'), and a plain curl chat to the same Ollama also hung afterwards. The gateway logged no false departure and both nodes stayed online at all 2099 samples, but no request could be answered, so the run says nothing about request success. Re-run after an Ollama restart.

The files of the run are kept as they were recorded.

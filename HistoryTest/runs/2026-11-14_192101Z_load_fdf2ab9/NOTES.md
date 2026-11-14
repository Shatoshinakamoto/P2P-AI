# Notes for 2026-11-14_192101Z_load_fdf2ab9

## 2026-11-14 19:28 UTC

Finding still open: with the 5 s backend connect bound in place, the two requests sent to node-b right after its backend was killed still took 10.0 s (stream) and 30.0 s (non-stream) before the gateway failed over (gateway log duration_ms=10009 and 30006, node_attempts=2). So the connect timeout was not the cause. Likely cause, not confirmed: each job makes several backend calls (tags, ps, then the chat), each waiting up to the bound while the stopped container's name no longer resolves, and the node does not acknowledge or heartbeat meanwhile, so the gateway waits for its job or offline timeout. Fix to design: the node marks its backend down after the first failed call and refuses jobs at once with unavailable, without blocking its heartbeat. No request failed.

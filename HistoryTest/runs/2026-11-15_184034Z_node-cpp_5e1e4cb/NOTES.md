# Notes for 2026-11-15_184034Z_node-cpp_5e1e4cb

## 2026-11-15 18:48 UTC

Analysis (2026-11-15): the one failure, self_training_stops_reading_a_backend_that_ignores_the_token_cap, is a timing flaw in the test mock, not the breaker. The mock slept 1 ms per streamed line; on this PC a 1 ms sleep_for lasted 15.5 ms at the time (measured: 200 sleeps = 3.1 s), so the 640 lines the node reads took 9.9 s inside the client's send(), as long as the test waits for the result. The breaker code runs only after send() returns. Fixed in 15458df6 (the mock pauses every 32 lines); the test then passes in 1 s. See the rerun on that commit.

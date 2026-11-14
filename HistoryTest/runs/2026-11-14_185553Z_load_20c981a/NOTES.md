# Notes for 2026-11-14_185553Z_load_20c981a

## 2026-11-14 18:58 UTC

Product fault, not a load result: on main 20c981a4 the Compose mock Ollama answered every request with AttributeError ('Mock' object has no attribute 'active_lock'), because commit 9f407067 changed the node suite's shared handler and deploy/mock_ollama.py was not updated. The mock never turned healthy, so the stack did not start (exit 3). scripts/test_mock_ollama.py also failed on main (9 errors, 2 failures) and is not run by CI. Fixed on branch local/chaos-runs; the runs are repeated there.

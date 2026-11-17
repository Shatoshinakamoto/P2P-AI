# Notes for 2026-11-17_084638Z_node-python_24eb9fd

## 2026-11-17 08:46 UTC

Triage: Semgrep 0 findings. Bandit's 5 Low hits are all in the developer script scripts/python_node_delta_e2e.py (B404/B603/B607: subprocess with argument lists and no shell, running go and the chosen Python; B105: the number 100000 for a token cap). None in the node modules. Accepted for a test script.

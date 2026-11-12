# Notes for 2026-11-12_150747Z_compose-broker_7a8374d

## 2026-11-12 15:08 UTC

The log shows exit=0x... for the check: the test helper printed the pointer of the optional exit code, not its value (the check itself compares the outcome, which passed). The next commit prints the number; the run after it repeats every engine test.

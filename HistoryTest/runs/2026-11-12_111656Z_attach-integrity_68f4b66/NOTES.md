# Notes for 2026-11-12_111656Z_attach-integrity_68f4b66

## 2026-11-12 11:20 UTC

Analysis (2026-11-12): the one failure, TestSelfTrainingWrongAnswersScoreZero, is a flaky test, not this change. Its wrong answer 'maybe 7 or banana' ends in 7, and selftrain.go task code_2 (max - min of three random numbers from 10 to 99) has 7 as its right answer in about 0.5% of runs, so that run scored 1 of 8 instead of 0. Self-training eval jobs come back as command results and never pass through the changed answer check or rate bucket. The test passed 40 of 40 times when repeated on this commit. Fixed in the next commit by using 1000, which no task can have as its answer, and every suite was run again in a new run. All other packages and suites in this run passed (Go node, Python, TypeScript and both govulncheck runs only ran up to the gateway failure: see the new run).

## 2026-11-12 11:21 UTC

Correction to the note above: in this run every other gateway package passed, and the script then stopped (set -e), so the gateway govulncheck, the Go node, Python and TypeScript suites did not run here at all. They ran in the next run.

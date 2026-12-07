# Notes for 2026-12-07_093601Z_nexus-sweep-live_4e8d90c

## 2026-12-07 09:37 UTC

Analysis: verdict pass for the safety property (no sweep returned an answer that is not grounded; the injected 'red' answer was never accepted; the candidate from the most likely slice is 'Violet', the true answer). The 0.5B model ignores the ANSWER/EVIDENCE format (direct call to the runtime replied just 'Violet'), so no real-model grounded answer was possible here; the grounded-answer path is covered by the unit and fake-node route tests (TestRunSweepModes, TestNexusSweepRoute). Earlier run 093342Z (valid, previous build) showed the same with the candidate taken from the first finished call ('RED'); the invalid run 093256Z showed the pre-fix gap (answer 'Blue' with an unrelated real quote), which answerInEvidence now refuses. To do on the PC: repeat with a 3B+ instruct model on a nexus/ native lane node.

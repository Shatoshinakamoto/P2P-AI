# `scripts/autopilot_log_replay.py` - replay analysis of archived Autopilot eval logs

**Purpose.** Answers two questions from logs that are already archived, with no model and no PC time. First, where do the model's generated tokens and time go? Second, what would a different stall limit have done to past rounds? Use it to compare eval rounds, for example quick round 1 against quick round 2 with `GATEWAY_AUTOPILOT_TERSE`, and to judge a rule change before spending PC time on it. TEST TOOLING: it is not part of any running service.

**Synopsis.** `python3 scripts/autopilot_log_replay.py [--stall-limits L] [--tokens-only] [--verbose] FOLDER...`

**Privileges.** An ordinary user. No root, no network, no Docker. It only reads files.

## What it does

1. For each folder, it reads the task logs (`*.log`, as written by `deploy/smoke_autopilot.py`) and their agent-run events. It reports:
   - the number of model calls, and generated tokens per call (median, p90, p99, max);
   - the seconds spent inside model calls (`inference.started` to `inference.completed`);
   - how the generated tokens split into answers with a tool call, replies the finish guard sent back (`run.nudged`), and final replies.
2. Across all folders, it replays the stall rule on the mission's `N of M checks passed` events, using failing checks first and then failing tests. For each stall limit, it counts how many passing tasks that limit would have ended before they passed. The replay uses one fixed limit with no escalation.

## Options

| Option | Argument | Default | Allowed | What it does |
|---|---|---|---|---|
| `FOLDER...` | path | required | existing folders, not symlinks | Run folders that hold task logs, for example `HistoryTest/runs/<run>` |
| `--stall-limits` | list | `2,3,4,5,7` | up to 10 whole numbers from 2 to 50, comma-separated | The limits to replay |
| `--tokens-only` | none | off | | Print only the model-call summary |
| `--verbose` | none | off | | Also print one line per task in the stall replay |

Environment variables read: none. Exit codes: `0` done, `2` bad arguments.

**Security.** The logs are untrusted test output. They are parsed as JSON lines and with short, bounded regular expressions (CWE-1333). Nothing in them is executed. Symlinks are skipped (CWE-59), and each file is read only up to 64 MB (CWE-400). The output holds counts and file base names, not log content (CWE-532).

## Examples

```bash
# Basic: the round 8 token split and stall replay.
python3 scripts/autopilot_log_replay.py HistoryTest/runs/2026-11-14_193900Z_autopilot_e0bb96f

# Common: compare two quick rounds, tokens only.
python3 scripts/autopilot_log_replay.py --tokens-only HistoryTest/runs/<quick-1-run> HistoryTest/runs/<quick-2-run>

# Advanced: replay stall limits 3, 4 and 6 over rounds 5 to 8 with one line per task.
cd HistoryTest/runs && python3 ../../scripts/autopilot_log_replay.py --stall-limits 3,4,6 --verbose \
  2026-11-14_193900Z_autopilot_e0bb96f 2026-11-14_184812Z_autopilot_13f8b01 \
  2026-11-12_005200Z_autopilot_19f7c12 2026-11-11_192300Z_autopilot_c726091
```

## Limitations

- The token split relies on the event stream that the eval harness saves in each task log. Older rounds without events report zero calls.
- The stall replay counts verifications as the mission's `checks` events show them. It does not model escalation, strategy changes, or what the model would have done differently after an earlier stop.

## Test evidence

- [2026-11-15_042043Z_autopilot_4ec9b54](../../HistoryTest/runs/2026-11-15_042043Z_autopilot_4ec9b54/RUN.md): rounds 5 to 8. Round 8 had 388 model calls and 66,969 generated tokens (max 906 per call), and 29.7% were replies the finish guard sent back. A stall limit of 2 would have ended 12 of 19 passing tasks early, and a limit of 4 would have ended 4.

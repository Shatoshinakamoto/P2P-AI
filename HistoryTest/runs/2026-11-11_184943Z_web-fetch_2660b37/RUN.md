# 2026-11-11_184943Z_web-fetch_2660b37 — Web runner page-to-text fuzzing, 60 seconds

- **Date (UTC) / duration:** 2026-11-11T18:49:43Z / 65.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (other test)
- **Machine:** cloud container

## What was tested and why

Fuzzing of HTMLToText (internal/webrunner/htmltext.go), the code that turns a page written by anyone into text. The target checks that it never panics, never returns more than the text limit, returns valid UTF-8 and never returns one of the invisible characters it must drop.

## How it was run

go test ./internal/webrunner -run '^$' -fuzz FuzzHTMLToText -fuzztime 60s in P2P-AI-Nodes/Go, starting from the seed inputs in the test file.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 65.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./internal/webrunner -run '^$' -fuzz FuzzHTMLToText -fuzztime 60s

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_184943Z_web-fetch_2660b37`

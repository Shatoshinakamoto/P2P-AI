# 2026-11-12_143713Z_web-browse_35ed59e — PC follow-ups: CA bundle in the browser image, Git Bash in the token test

- **Date (UTC) / duration:** 2026-11-12T14:37:13Z / 0.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 35ed59e22a2a59c3b618b901104446831e5ee191 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** web-browse (unit test)
- **Machine:** cloud container

## What was tested and why

Two faults the PC found on 2026-11-12: (1) rd21: web_fetch over https failed in the browser image (no CA bundle; Chromium has its own store, so web_browse passed); (2) rd22: test_shell_regex_bounds.py ran the WSL launcher as bash. Checks the bash finder and the CA bundle layer

## How it was run

bash pcfix_check.sh: the regex-bound tests with three bash settings; the current browser image has no CA bundle; a stand-in image (current browser image plus the fix's COPY layer from the pinned Go image) parses the bundle with node tls. The full browser build needs npm, which the cloud proxy breaks: the PC builds it

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 2 (tests); exit code 0; duration 0.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `35ed59e22a2a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_143713Z_web-browse_35ed59e`

# `deploy/ollama_replay.py` — record and replay proxy for eval stacks

**Purpose.** Lets an engine-only Autopilot eval round (a change to the harness, sandbox or stack that does not change what the model is asked) replay the model answers of an earlier round instead of waiting hours for a CPU model. Added 2026-11-15 (rank 6 of [features/cpu-speedups.md](../features/cpu-speedups.md)), requested by Pheonix. TEST AND EVAL STACKS ONLY: it is not part of a production stack, and product code never reads its recordings.

**Synopsis.** Normally started by the compose overlay:

```
P2P_REPLAY_MODE=record P2P_REPLAY_DIR=D:\p2p-ai-ci\replay\quick-qwen7b \
docker compose -f deploy/compose.yml -f deploy/compose.ollama.yml -f deploy/compose.replay.yml --env-file deploy/.env up -d --wait
```

By hand (tests): `REPLAY_MODE=hybrid REPLAY_UPSTREAM=http://127.0.0.1:11434 REPLAY_LISTEN=127.0.0.1:11435 REPLAY_DIR=/tmp/rec python3 deploy/ollama_replay.py`

**Privileges.** None; the image runs as UID 10004 with all capabilities dropped and a read-only root. It needs write access to the recordings folder only (on Linux, make the host folder writable for UID 10004).

## How it works

```mermaid
flowchart LR
  node[node] -->|/api/chat, /api/generate| proxy[ollama-replay]
  proxy -->|record / hybrid miss| ollama[ollama]
  proxy <-->|key = SHA-256 of the request| dir[(recordings folder)]
```

- **record**: forwards every call, streams the answer back as it arrives, and saves each complete chat/generate answer.
- **replay**: answers chat/generate calls only from the recordings. An unrecorded call gets `503 {"error":"replay miss"}` and is never computed, so a replayed round that diverges fails visibly.
- **hybrid**: replays what is recorded, forwards and records the rest. Use it when a change may alter some prompts.
- Model-free calls (`/api/tags`, `/api/version`, `/api/ps`, `/api/show`, `/api/embed`, `/api/embeddings` and the node's empty-prompt load/unload calls) are always forwarded.
- **Key**: SHA-256 of the canonical JSON of the route and the fields that decide an answer (`model`, `messages`, `prompt`, `system`, `suffix`, `tools`, `format`, `options`, `think`, `stream`). `keep_alive` is ignored. With `REPLAY_NORMALIZE=1`, volatile text is replaced before hashing: sandbox job folders (`job-<digits>`), run/job/mission/proposal/event ids, UUIDs, ISO timestamps, `in 0.001s` test durations and `/tmp/...` names.

## Configuration

| Variable (compose variable) | Type | Default | Allowed | Description | Security impact |
| --- | --- | --- | --- | --- | --- |
| `REPLAY_MODE` (`P2P_REPLAY_MODE`) | string | none, required | `record`, `replay`, `hybrid` | Mode above | Required so a stack never replays by accident |
| `REPLAY_UPSTREAM` (`P2P_REPLAY_UPSTREAM`) | URL | `http://ollama:11434` (`http://ollama-guard:11434` with `compose.host-ollama.yml`) | `http://host:port`, no path or credentials | The Ollama to forward to | Fixed at start-up; the client cannot redirect calls (CWE-918) |
| `REPLAY_DIR` (`P2P_REPLAY_DIR`, host folder) | path | `/replay` | a writable folder | Where recordings live | Holds prompts and answers (test code): keep it outside the repo and images |
| `REPLAY_LISTEN` | host:port | `0.0.0.0:11434` | IPv4:port | Listen address | Compose network only; no host port is published |
| `REPLAY_NORMALIZE` (`P2P_REPLAY_NORMALIZE`) | 0/1 | `1` | `0`, `1` | Ignore volatile text when matching | `0` matches raw bytes only |
| `REPLAY_MAX_BODY` | bytes | 16 MiB | 1 KiB to 256 MiB | Largest request | Bounds memory (CWE-400) |
| `REPLAY_MAX_RESPONSE` | bytes | 64 MiB | 1 KiB to 1 GiB | Largest answer; a larger one is cut and not recorded | Bounds memory and disk (CWE-400) |
| `REPLAY_TIMEOUT_S` | seconds | 3600 | 5 to 7200 | Upstream timeout | Bounds a hung call |

Recording files: `<dir>/<first two hex digits>/<64 hex digits>.json`, JSON `{"v":1,"path","content_type","body_b64"}`, mode 0600, written atomically. Delete a folder to forget a recording set. A damaged file is treated as a miss.

## Security

Method and path allow-list (pull, push, create, delete, copy, blobs and `/v1/*` are refused with 403); strict JSON object bodies; bounded sizes and timeout; two fixed headers upstream, no redirects; file names are hex digests only (CWE-22); JSON only, no deserialisation of code; logs carry mode, route, outcome and counts, never prompts or answers (CWE-117, CWE-532). Normalisation patterns have no nested quantifiers (CWE-1333).

## Exit codes and output

Exit 2 on a bad configuration (printed reason). Otherwise it serves until stopped. Each call logs one line to stderr: `ollama-replay: <mode> <route> hit|miss|recorded|forwarded <bytes> bytes (hit=.. miss=.. recorded=.. forwarded=..)`.

## Examples

1. Record a quick-tier round once: `P2P_REPLAY_MODE=record`, run the batch as usual.
2. Engine-only change (for example a harness fix): same batch with `P2P_REPLAY_MODE=replay`. Every model call is a hit; the round takes minutes. Any `replay miss` means the change altered a prompt.
3. Prompt-touching change: `P2P_REPLAY_MODE=hybrid`; unchanged calls replay, changed ones reach the model and are added to the set.

## Limitations

- Valid only at temperature 0 with a fixed seed and the same model tag and Ollama version; record again after a model or Ollama change.
- Timings of a replayed round measure the engine, not the model; never compare them with real-model rounds, and mark them as replayed in HistoryTest.
- Best-of-N candidates at higher temperature are recorded too; replay returns the recorded answer, which is fine for engine tests but not a fresh sample.

## Tests

`python3 scripts/test_ollama_replay.py` (record then replay without the upstream, replay miss never forwarded, hybrid, normalisation and key sensitivity, pass-through routes, refusals, file names and modes).

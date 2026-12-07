# `deploy/nexus/parity-pass-list.json`: NEXUS Engine parity pass list

**What it is:** the list of models that passed the NEXUS Engine parity gate against Ollama (ADR-038 E3, ADR-033 N8).
Only these models may later run on the native runtime (`nexus-runtime`). Feature page:
[../features/nexus-parity-gate.md](../features/nexus-parity-gate.md).

**Who reads it:** the Go node (config `nexus_parity_list`, read once at start), the Go gateway
(`GATEWAY_NEXUS_PARITY_LIST_FILE`, read once at start; the gateway's copy is the authority), and
`scripts/nexus_parity_gate.py check`. A bad file stops the node or gateway at start (fail closed).

## Format

JSON object, at most 256 KiB:

| Key | Type | Required | Rule |
|---|---|---|---|
| `format` | integer | yes | `1` |
| `comment` | string | no | at most 2000 characters; for people only |
| `entries` | list | yes | at most 256 entries; no two with the same `model`, `ollama_digest`, `engine_version` and `runtime_digest` (absent counts as empty) |

Each entry has exactly these keys (exact spelling, no others), all strings:

| Key | Rule | Meaning |
|---|---|---|
| `model` | `^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$` | Ollama tag of the source model |
| `ollama_digest` | 64 lowercase hex | Ollama's digest of that tag (`/api/tags`); pins the exact build |
| `engine_version` | `^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$` | NEXUS Engine version the pass holds for (the handshake's `engine_version`) |
| `nexus_ref` | 40 lowercase hex | nexus-engine commit the runtime was built from |
| `policy` | `^[a-z0-9][a-z0-9_-]{0,31}$` | `.nexus` conversion policy (`q8_0`, `f16`, ...) |
| `passed` | `YYYY-MM-DD` | date of the passing run |
| `expires` | `YYYY-MM-DD` | after `passed`, at most 180 days later; the entry stops counting on this day |
| `evidence` | HistoryTest run folder name | the archived run that holds the result |

Optional native pin (NR-8, added 2026-12-07), **both or neither**:

| Key | Rule | Meaning |
|---|---|---|
| `runtime_model` | `^[A-Za-z0-9][A-Za-z0-9._:+-]{0,127}$` (no `/`) | the converted container's name on the runtime (`/api/tags`); served as `nexus/<runtime_model>` |
| `runtime_digest` | 64 lowercase hex | the container's own digest from the runtime's `/api/tags`; pins the exact container |

With the pin, the Go node's native lane may serve that exact container ([../features/nexus-native-lane.md](../features/nexus-native-lane.md))
and the gateway routes it. An entry without the pin never allows native serving. Two entries may share `model`,
`ollama_digest` and `engine_version` when their `runtime_digest` differs (two conversion policies).

Example (placeholder values):

```json
{
  "format": 1,
  "entries": [
    {"model": "qwen2.5:0.5b", "ollama_digest": "<64 hex>", "engine_version": "0.1.0",
     "nexus_ref": "<40 hex>", "policy": "q8_0", "passed": "2026-12-02", "expires": "2027-03-02",
     "evidence": "2026-12-02_101500Z_nexus-parity_abcdef1"}
  ]
}
```

## Entries

| Entry | Why | Requested by | Added |
|---|---|---|---|
| (none) | No model has passed the gate yet. | | |

The file itself was added on 2026-12-02 for ADR-038 E3, requested by the project owner (decision X1: native runtime
only for models that passed the parity gate).

## Changing it

- **Add:** only with `scripts/nexus_parity_gate.py add` from a passing `run` result, in a pull request that also adds
  the HistoryTest run named in `evidence` and a row in the table above. The project owner approves.
- **Remove:** delete the entry in a pull request (for example when a later run of the same build fails, or a problem
  is found). Removing never needs a new run.
- **Renew:** a new run and a new entry; never extend `expires` by hand.
- Run `python3 -I scripts/nexus_parity_gate.py check deploy/nexus/parity-pass-list.json` before committing.

Shared test vectors with the same rules: `scripts/testdata/nexus-parity/` (`valid-*.json`, `invalid-*.json`), read by
the script, node and gateway tests. NR-8 added `valid-native-pin.json` and `invalid-native-half.json`.

## Risks of misconfiguring it

- An entry without a real passing run lets an unproven engine serve that model once E4/E5 route by it (wrong answers).
  The review rule above and the `evidence` link are the control.
- A long validity hides regressions; the 180-day cap and the 90-day default limit that.
- Pointing the gateway at a list that differs from the nodes' only hides claims (the gateway's copy wins); it cannot
  widen anything.

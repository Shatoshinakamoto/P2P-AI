# `P2P-AI-Gateways/conformance/cases.json`

## What it is

The fixtures of the gateway API conformance suite: every request the suite sends and what every gateway must answer.
Read by `P2P-AI-Gateways/conformance/run.py` ([commands/gateway-conformance.md](../commands/gateway-conformance.md));
design in [features/gateway-conformance.md](../features/gateway-conformance.md). JSON has no comments, so each case
carries its own `spec` reference and, where the reason is not obvious, a `why`.

The file was added on 2026-11-08 by the "Finish the Master-TODO" work stream (MASTER-TODO section 11, language plan),
with 92 cases written from `P2P-AI-Gateways/SPEC.md` and checked against all four gateways. Later the same day the
same work stream added 26 cases for the routes PR #71 brought to all four gateways (one model, `ETag`/304, loaded
models, model metadata, legacy text completions, embeddings, the output-token cap) and for their trust rules: 118
cases in all. On 2026-11-09 the same work stream added the `tiered` and `tiered-broken` profiles (11 cases for
`tiered` routing, MASTER-TODO section 11 follow-up) and the `absent` key of `mock_expect`: 129 cases.

## Format

```json
{
  "version": 1,
  "about": "free text",
  "model": "conformance-model:1b",
  "profiles": {
    "static": {"why": "...", "env": {"GATEWAY_OLLAMA_URL": "${mock_url.node}"}, "mocks": {"node": {}}}
  },
  "cases": [
    {"id": "chat.openai", "profile": "static", "spec": "SPEC 3", "why": "...",
     "request": {"method": "POST", "path": "/v1/chat/completions", "key": "${user_key}",
                 "headers": [["X-P2P-Trust", "private"]], "body": {"model": "${model}", "messages": []}},
     "expect": {"status": 200, "json": {"object": "chat.completion"}},
     "save_headers": {"job_id": "x-p2p-job-id"}}
  ]
}
```

Every key is on an allow-list, including those inside `mocks`, `mock_expect` and `retry`; an unknown key, a duplicate id
within a profile, an unknown profile, a `mock_expect` naming a mock the profile does not start, an unknown `format` or a
case without `expect.status` stops the run with exit 2.

### Top level

| Key | Type | Required | Description |
|---|---|---|---|
| `version` | integer | yes | Must be `1`. |
| `about` | string | no | Free text. |
| `model` | string | no | The model the mock serves, available as `${model}`. Default `conformance-model:1b`. |
| `profiles` | object | yes | Gateway configurations by name (`[a-z][a-z0-9-]{0,31}`), run in file order. |
| `cases` | array | yes | Cases, run in file order within their profile. |

### Profile

| Key | Type | Default | Description |
|---|---|---|---|
| `why` | string | none | What the profile is for. |
| `env` | object of strings | `{}` | Extra `GATEWAY_*` settings (only names matching `GATEWAY_[A-Z0-9_]+`). Values may use `${...}` variables. |
| `mocks` | object | `{"node": {}}` | Mock nodes to start, by name (`[a-z][a-z0-9-]{0,31}`). The only option is `{"fail_all": true}`, which makes one answer 500 to every request. Each mock's URL is `${mock_url.<name>}`. |

### Case

| Key | Type | Required | Description |
|---|---|---|---|
| `id` | string `[a-z0-9][a-z0-9.-]{0,79}` | yes | Unique within the profile. The part before the first dot is the area (`auth`, `trust`, ...). `setup.*` cases always run, also with `--only`. |
| `profile` | string | yes | A profile name. |
| `spec` | string | no | Where the rule is written, for example `SPEC 9 X-P2P-Trust`. |
| `why` | string | no | Why the case exists, when the request does not say it. |
| `gateways` | array | no | Run only on these (`go`, `python`, `ts`, `rust`); the others report SKIP. Needs `skip_reason`. Use it only for a known parity gap. |
| `skip_reason` | string | with `gateways` | Shown on the SKIP line. |
| `request` | object | yes | See below. |
| `expect` | object | yes | See below. |
| `save` | object | no | `{"variable": "json.path"}`: store values from the answer for later cases, as strings. A name ending in `_key` or `_token` is treated as a secret and redacted. |
| `save_headers` | object | no | `{"variable": "header-name"}`. |
| `retry` | object | no | `{"attempts": n, "interval_s": s}` (no other keys): repeat until the expectations hold (for start-up). |
| `mock_expect` | object | no | Checks on the newest POST a mock received: `mock` (name, required, one of the profile's mocks), `path`, `headers_present`, `headers_absent` (lower-case names), `json` (dotted path → value in the request body the node got, compared like `expect.json`; for example `{"options.num_predict": 256}` checks the output-token cap), `absent` (list of dotted paths that must not exist in that body; for example `["tools"]` for a `tiered` draft request). |

### Request

| Key | Type | Description |
|---|---|---|
| `method` | string | Default `GET`. |
| `path` | string | Path and query. |
| `key` | string | Sent as `Authorization: Bearer <key>`; omit for no key. |
| `headers` | array of `[name, value]` | Extra headers; a name may repeat (for "header sent twice" cases). |
| `body` | any JSON | Sent as JSON. |
| `body_size` | integer | Instead of `body`: a JSON object of about this many bytes (for body-limit cases). |

Variables: `${admin_key}`, `${enroll_token}`, `${signing_key}`, `${metrics_token}`, `${model}`, `${mock_url.<name>}` and every saved
name. An unknown variable fails the case (it never becomes an empty string).

### Expect

| Key | Type | Passes when |
|---|---|---|
| `status` | integer or array | the status is this one (or one of these). Required. |
| `json` | object path → value | each dotted path (`choices.0.message.content`; negative list indexes allowed) has exactly this value (`true` is not `1`; `2` equals `2.0`). |
| `present` / `absent` | array of paths | each path exists / does not exist. |
| `types` | object path → type | `string`, `number`, `integer`, `boolean`, `object`, `array` or `null`. |
| `len` | object path → n | the list, object or string at the path has length n. |
| `ge` | object path → n | the number at the path is at least n. |
| `find` | array of `{in, where, json?}` | exactly one item of the list at `in` matches every `where` field, and has the `json` values. |
| `headers` | object name → regex | the header exists and fully matches the regular expression. |
| `headers_absent` | array | none of these headers is present. |
| `body_contains` / `body_not_contains` | array of strings | the raw body contains / does not contain each string. A failed `body_not_contains` never prints the value. |
| `format` | `sse`, `sse-completion`, `ndjson`, `ndjson-generate` | the body is a valid OpenAI SSE stream (`chat.completion.chunk` objects, or `text_completion` objects for `sse-completion`; a `: p2p` status comment; ending with `[DONE]`) or Ollama NDJSON ending with `done: true`. |
| `content` | string | with `format`: the streamed text joined together (`choices.0.delta.content`, `choices.0.text`, `message.content` or `response`). |

## How to add, change or remove a case

1. Find the rule in `P2P-AI-Gateways/SPEC.md` (or add it there first: the suite tests the written contract).
2. Add the case to the right profile with a `spec` reference. Prefer checking codes and types over message text.
3. Run `python3 P2P-AI-Gateways/conformance/run.py` against all four gateways and `python3 -m unittest
   P2P-AI-Gateways/conformance/test_run.py`.
4. If a gateway fails, fix that gateway in the same pull request. Only when the fix is too large, limit the case with
   `gateways` and `skip_reason`, and record the gap in `P2P-AI-Gateways/README.md`'s parity table.
5. Note the change in `docs/CHANGELOG.md`.

Removing or weakening a case removes a check on all four gateways. A change that does that (for example deleting a
`trust.*`, `auth.*` or `lockout.*` case, or turning an exact `json` check into `present`) needs a reviewer who owns
the gateways' security, and the reason in the pull request.

## Risks of getting it wrong

- A case limited with `gateways` hides a gap; keep those few and visible.
- Expectations copied from what one gateway happens to answer, rather than from SPEC, turn a bug into the contract.
- A `retry` on a case that is not about start-up can hide a race.

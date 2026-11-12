# `scripts/volunteer_stack_check.py`

Functional checks of a running all-in-one volunteer stack with its own gateway
([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md)), through the gateway's HTTPS API on
127.0.0.1. Added 2026-11-12. Used by [`volunteer_stack_e2e.sh`](volunteer-stack-e2e.md) and by hand.

## Synopsis

```
python3 scripts/volunteer_stack_check.py --model NAME [--dir DIR] [--gateway URL] [--sandbox] [--wait S]
```

No privileges; it reads two files in the stack's folder and talks to 127.0.0.1 only.

## Options

| Option | Type | Default | Allowed | What it does |
|---|---|---|---|---|
| `--model` | string | required | 1-128 of letters, digits, `._:-/` | the model to look for and chat with |
| `--dir` | path | `deploy/volunteer` next to the script | a folder with `tls/ca/ca.pem` and `secrets/admin_key` | the stack's folder |
| `--gateway` | URL | `https://127.0.0.1:8080` | `https` on `127.0.0.1` or `localhost`, no path | the gateway API |
| `--sandbox` | flag | off | | also run code jobs (needs `--linux` and `--dev-tools` at setup) |
| `--wait` | integer | `120` | 1-900 | seconds to wait for the node to advertise the model |

## Checks

1. `GET /v1/models` lists the model (the node attached and advertises it).
2. `POST /v1/admin/keys` makes a throwaway key; `POST /v1/chat/completions` with it returns text. A `503 no_capacity`
   (a node still warming its model) is retried for at most 60 seconds and the attempt count is printed.
   `DELETE /v1/admin/keys/<id>` removes the key in a `finally` block (NIST AC-2).
3. With `--sandbox`, `POST /v1/runs`: `python3 -c "print(6 * 7)"` prints 42; `id -u` prints 10002 (not root); a
   socket probe to `1.1.1.1:443`, `169.254.169.254:80` and `host.docker.internal:22` prints `blocked` three times.

## Security

The admin key is read into memory only, never printed or logged (CWE-532). Only `https` on a loopback host is
accepted, because the admin key is sent there (CWE-319, CWE-918). Certificate and host-name checks stay on, against the
stack's own CA, with Python's default (strict) verification (CWE-295). Answers are read with a 1 MiB cap (CWE-400),
and a failure shows only the HTTP status or the transport error's class name (CWE-209).

## Output and exit codes

`PASS name` or `FAIL name  [status]` per check, then `N/M checks passed`. Exit 0 all passed, 1 a check failed, 2 a bad
option or a missing file.

## Examples

```bash
python3 scripts/volunteer_stack_check.py --model llama3.2:1b
python3 scripts/volunteer_stack_check.py --model qwen2.5-coder:7b --sandbox --wait 600
python3 scripts/volunteer_stack_check.py --dir /path/to/deploy/volunteer --gateway https://localhost:9443 --model mock-model:1b
```

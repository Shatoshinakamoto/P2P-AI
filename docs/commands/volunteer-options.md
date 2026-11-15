# scripts/volunteer_options.py

Checks `deploy/volunteer/options.json` (the one list of setup choices behind the desktop app,
[files/volunteer-options.md](../files/volunteer-options.md)) against `setup.sh` and the Compose files, and generates
[run-without-the-app.md](../run-without-the-app.md).

```text
python3 -I scripts/volunteer_options.py check
python3 -I scripts/volunteer_options.py render [--check]
```

**Privileges:** none; an ordinary user. Reads repository files, writes only `docs/run-without-the-app.md` (`render`).
No network, no shell, standard library only.

## Commands and flags

| Command | Flag | What it does |
|---|---|---|
| `check` | | Validates the file's format and that every entry agrees with `setup.sh`: flags exist (and every `setup.sh` flag is listed or in `internal_flags`), choices equal setup's allowed values, number ranges equal setup's `in_range` bounds, `patterns` equal setup's `*_re`, profiles and overlays exist, labels and hints are plain text |
| `render` | | Writes `docs/run-without-the-app.md` from the list |
| `render` | `--check` | Writes nothing; exits 1 when the page is not what `render` would write |
| any | `-h`, `--help` | Help |

**Environment variables:** none. **Exit codes:** 0 ok; 1 problems found or the page is stale; 2 usage error.
**Output:** one line per problem (`options.json: ...`), then a count.

**Security:** the checker treats the JSON as data (`json.load`, never eval, CWE-502), and refuses markup characters in
any text the app will show (CWE-79). Requiring the patterns to match `setup.sh` means the app validates input with
the same allow-lists the script enforces (CWE-20).

## Examples

```bash
# Before committing a change to setup.sh or options.json
python3 -I scripts/volunteer_options.py check
# Regenerate the reference page after changing the list
python3 -I scripts/volunteer_options.py render
# CI: fail when the page was not regenerated
python3 -I scripts/volunteer_options.py render --check
# The checker's own tests (13 cases, including drift and markup mutations)
python3 -I scripts/test_volunteer_options.py
```

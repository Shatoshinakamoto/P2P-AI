# `decentralized/run.mjs` - build, test, start and check the decentralized folder

**Purpose.** One entry point for `decentralized/`: installs and builds every part, runs the tests, starts the gateway with
its web app for development, writes a config for an original node, starts a local discovery directory, and runs the interop
checks against the original nodes and the original Go federation hub. Tutorial: [../tutorials/decentralized-quickstart.md](../tutorials/decentralized-quickstart.md).

**Synopsis.**

```
node decentralized/run.mjs setup
node decentralized/run.mjs test
node decentralized/run.mjs start [--port N] [--node-port N] [--ollama URL] [--signup closed|open]
node decentralized/run.mjs node-config [--lang L] [--node-port N] [--ollama URL]
node decentralized/run.mjs directory [--port N]
node decentralized/run.mjs check-nodes [python|go|typescript|rust|cpp ...]
node decentralized/run.mjs check-hub <federation-hub binary>
node decentralized/run.mjs check-web
node decentralized/run.mjs help
```

**Privileges.** An ordinary user. No root, no admin rights: every port is above 1024 and bound to 127.0.0.1.

## Commands

| Command | What it does |
|---|---|
| `setup` | `npm ci` and `npm run build` in `P2P-AI-Gateways/TypeScript` (the base library), then `protocol`, `directory`, `gateway`, `web`. Stops at the first failure with its exit code. |
| `test` | `npm test` in `protocol`, `directory`, `gateway`, `web`. |
| `start` | Starts `gateway/dist/src/main.js` with the web app from `web/dist`, projects in `.dev/projects`, peer observations in `.dev/peers.json`, email accounts in `.dev/accounts.json` (sign-up closed unless `--signup open`) and signed node attachment on. Creates the dev secrets on first use (see below). Runs until `Ctrl+C`. |
| `node-config` | Writes `.dev/node.json` for an original node: gateway URL, the gateway id and public key derived from `.dev/node-attach.key`, the enrollment token file, the Ollama URL, `mode: PUBLIC`. Prints the command to start that language's node. Needs one `start` first. |
| `directory` | Starts the discovery directory from `directory/dist`. |
| `check-nodes` | Runs `gateway/scripts/interop-node.mjs` for each language: a throw-away gateway and stub Ollama, the real node from `P2P-AI-Nodes/<language>`, one chat through the gateway. Prints PASS, FAIL or "not built (skipped)". |
| `check-web` | Runs `gateway/scripts/interop-p2p-web.mjs`: a throw-away decentralized gateway and stub Ollama, the original web app P2P-Web (`P2P-AI-Web/TypeScript`, built with `npx next build`) with this gateway as `GATEWAY_URL`, and Chromium at 390x844: sign in, gateway status, and the **Decentralized network** admin page. Fails if the gateway admin key reaches the browser. Needs Playwright's Chromium. |
| `check-hub` | Runs `gateway/scripts/interop-go-hub.mjs` with the given Go `federation-hub` binary: token, join, approval and a hub user's request answered through this gateway. |

## Options

| Option | Commands | Type, default | Allowed | What it does |
|---|---|---|---|---|
| `--port` | `start`, `directory` | port, 8180 / 8787 | 1-65535 | API and web port, or directory port, on 127.0.0.1 |
| `--node-port` | `start`, `node-config` | port, 8091 | 1-65535 | node attachment port on 127.0.0.1 (use the same value in both) |
| `--ollama` | `start`, `node-config` | URL; `start`: none, `node-config`: `http://127.0.0.1:11434` | https, or http to 127.0.0.1/localhost/[::1]; no user info | `start`: the gateway also serves models from this Ollama (`GATEWAY_OLLAMA_URL`). `node-config`: the node's Ollama |
| `--signup` | `start` | word, `closed` | `closed`, `open` | `DGW_ACCOUNTS_SIGNUP`: `closed` = you create accounts under Admin > Accounts; `open` = anyone who can reach the gateway may register (this machine only, since it binds to 127.0.0.1) |
| `--lang` | `node-config` | name, `python` | python, go, typescript, rust, cpp | which node the printed command is for |
| `--bin` | `interop-node.mjs` only | path | a built node binary | node binary for go, rust or cpp when it is not at the default build path |

Default build paths `check-nodes` looks for: `P2P-AI-Nodes/Go/p2pnode`, `P2P-AI-Nodes/Rust/target/debug/p2pnode`,
`P2P-AI-Nodes/CPP/build/p2pnode` (`.exe` on Windows), `P2P-AI-Nodes/TypeScript/dist/src/cli.js`; Python runs from source.

## Files it creates (`decentralized/.dev/`, git-ignored)

| File | Contents | Mode |
|---|---|---|
| `admin.key` | random 48-hex admin key (sign in with it) | 0600, folder 0700 |
| `enroll.token` | random 48-hex enrollment token for nodes | 0600 |
| `node-attach.key` | the gateway's Ed25519 seed for node commands (created by the gateway) | 0600 |
| `node-<lang>.key` | the node's own identity key (created by the node) | per node |
| `node.json` | the node config from `node-config` | 0600 |
| `projects/`, `peers.json` | gateway data | 0700 / 0600 |
| `accounts.json` | email accounts (password hashes, TOTP secrets) | 0600 |

Delete the folder to start over with new keys.

## Environment, exit codes, output

* Reads no environment variables itself; passes its own `GATEWAY_*`/`DGW_*`/`DIRECTORY_LISTEN` settings to the child
  processes on top of the current environment (so extra `DGW_*` settings you export are kept, for example `DGW_FEDERATION`).
* Exit codes: 0 done; 1 a step or check failed; 2 bad usage or a missing build.
* Output: the children's console output, then a summary line or table.

## Security

* No shell: children are started with argument lists (CWE-78); on Windows only `npm.cmd` is run through the shell, with fixed
  arguments. Options are checked against allow-lists before use (CWE-20).
* Secrets come from `crypto.randomBytes` (CWE-338), are stored owner-only, passed as `GATEWAY_*_FILE` paths and never put on
  a command line or in the environment as values (CWE-214, CWE-526). The admin key is not printed; you read it from the file.
* Everything binds to 127.0.0.1 (NIST SC-7). Plain HTTP is for this machine only; between machines use TLS
  (**INSECURE - DEV ONLY** otherwise).
* These are development keys. In production use your own secret files and the checklist in the tutorial, step 7.

## Examples

```bash
# Basic: build, test, start with the local Ollama
node decentralized/run.mjs setup && node decentralized/run.mjs test
node decentralized/run.mjs start --ollama http://127.0.0.1:11434

# Common: attach the original Go node
node decentralized/run.mjs node-config --lang go
cd P2P-AI-Nodes/Go && go run ./cmd/p2pnode --config ../../decentralized/.dev/node.json

# Advanced: other ports, only the Rust and C++ checks, and the Go hub check
node decentralized/run.mjs start --port 8280 --node-port 8191
node decentralized/run.mjs check-nodes rust cpp
node decentralized/run.mjs check-hub P2P-AI-Gateways/Go/federation-hub
(cd P2P-AI-Web/TypeScript && npm ci && npx next build) && node decentralized/run.mjs check-web
```

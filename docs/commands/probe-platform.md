# `deploy/probe-platform.sh`

Writes the capability record v1 of the container it runs in (OS, architecture, language toolchains) as one JSON object
on stdout. The node images run it at start-up from [node-entrypoint.md](node-entrypoint.md) when
`P2P_NODE_PLATFORM=auto` (the default); the node sends the result to the gateway as `platform`
([features/peer-capabilities.md](../features/peer-capabilities.md)).

## Synopsis

```sh
sh deploy/probe-platform.sh > platform.json
```

It takes no arguments or flags. **Privileges:** none; it runs as the image's non-root user (UID 10001) and only reads
`/etc/os-release` and the version output of a few tools.

## What it probes

| Tool looked for | Record entry | Tools listed when present |
|---|---|---|
| `python3 --version` | `{"language": "python"}` | `pip3`, `pip`, `pytest`, and the modules `numpy`, `pandas`, `pyarrow` when installed (checked with `python3 -E -P` and `importlib.util.find_spec`, which finds a module without importing it) |
| `node --version` | `{"language": "javascript", "runtime": "node"}` | `npm`, `npx`, `chromium` (the dev-web image), `desktop-commander` (the opt-in Desktop Commander image's client, which the gateway's `dc_*` tools need) |
| `go version` | `{"language": "go"}` | `gofmt` |
| `rustc --version` | `{"language": "rust"}` | `cargo`, `rustfmt` |
| `gcc --version` | `{"language": "c", "runtime": "gcc"}` | `make`, `cmake` |
| `g++ --version` | `{"language": "c++", "runtime": "g++"}` | `make`, `cmake` |
| `clang --version` | `{"language": "c", "runtime": "clang"}` | `make`, `cmake` |
| `java -version` | `{"language": "java"}` (only the line with `version "` is read, because Java first prints `JAVA_TOOL_OPTIONS`) | |

The released node images and the base sandbox image do not ship package managers:
`Dockerfile.node.python` and `Dockerfile.sandbox` remove pip, and `Dockerfile.node.typescript`
and `Dockerfile.node.go` remove npm, npx and corepack (2026-11-09, fixable image findings in their
vendored packages; [files/image-vulnerability-review.md](../files/image-vulnerability-review.md)).
Their records therefore list the language without a `tools` field. A job that needs pip or npm
should ask for a toolchain image that has them, not the node or base sandbox image.

The version is the first dotted number (`N.N[.N[.N]]`) in the first five lines of output. A tool whose version cannot
be read is left out. The OS comes from `uname -s` (lower-cased), the architecture from `uname -m` (`x86_64` and `amd64`
become `amd64`, `aarch64` and `arm64` become `arm64`, `armv7l` becomes `arm`), and the distribution and its version
from `ID` and `VERSION_ID` in `/etc/os-release`.

## Environment variables

| Variable | Default | Allowed values | Effect |
|---|---|---|---|
| `P2P_NODE_LANG` | empty | `[a-z][a-z0-9+#._-]{0,31}` | Written as `node_language`; the node images set it. |
| `P2P_NODE_IMAGE_NAME` | `p2p-node` | `[A-Za-z0-9][A-Za-z0-9._-]{0,127}` | Written as `image.name`. |
| `P2P_NODE_IMAGE_TAG` | `P2P_NODE_LANG` | same as the name | Written as `image.tag`; left out when empty. |
| `P2P_NODE_IMAGE_DIGEST` | empty | `sha256:` and 64 lower-case hex | Written as `image.digest`; left out when empty or when it does not match the pattern exactly. An image cannot know its own registry digest, so the operator sets it ([features/toolchain-manifests.md](../features/toolchain-manifests.md)). |
| `P2P_NODE_MCP_TOOLKIT` | empty | `name:version`, name `[a-z0-9][a-z0-9._-]{0,31}`, version `N[.N[.N[.N]]]` | Written as `mcp_toolkit` and as the first entry of `mcp_toolkits` (roadmap phase 5 images). |
| `P2P_NODE_MCP_TOOLKITS` | empty | comma-separated `name:version` entries, each as above; at most 16, one per name (later duplicates are dropped, bad entries are dropped one by one) | Written as `mcp_toolkits`; the first entry is also written as `mcp_toolkit`. `P2P_NODE_MCP_TOOLKIT`, if set, comes first. Spaces around an entry are trimmed; spaces inside it make it invalid. |

A value that does not match its pattern is left out, never escaped and passed through. `PATH` is ignored: the script
sets its own (see Security).

## Output and exit codes

One line of JSON, for example:

```json
{"capabilities_version": 1, "os": {"family": "linux", "arch": "amd64", "distro": "debian", "version": "12"}, "node_language": "python", "image": {"name": "p2p-node", "tag": "python"}, "toolchains": [{"language": "python", "version": "3.13.1", "tools": ["pip3", "pip"]}]}
```

| Code | Meaning |
|---|---|
| 0 | A record was written. |
| 2 | The OS family or architecture could not be read as an allowed value; nothing useful was written. The entrypoint then starts the node without a record. |

## Security

* Every value it prints is checked with `grep -Eqx` against the same patterns the gateway enforces
  (`platform_caps.go`), so a strange version banner or `os-release` line cannot add JSON keys, HTML or newlines
  (CWE-20, CWE-74, CWE-79, CWE-117). The gateway checks again anyway.
* Only the fixed tool list above is run, found through a fixed
  `PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/go/bin:/usr/local/cargo/bin`, so a
  writable directory earlier in the caller's `PATH` cannot shadow a probe (CWE-426). Nothing from the environment is
  executed.
* Each probe runs under `timeout 5` when `timeout` exists, so a hanging binary cannot stall start-up (CWE-400).
* `/etc/os-release` is parsed with `grep` and `cut`, never sourced, so it cannot run code (CWE-94).
* It reads no secret and prints none. Its output is a claim; the gateway labels it `self_reported`.
* ERE repeat bounds stay at or below 255, the POSIX minimum musl (Alpine) enforces.

## Examples

```sh
# What a node image will report
docker run --rm --entrypoint /bin/sh p2p-ai/node:python /app/probe-platform.sh

# On a host, for a native node: write the file next to node.json and set "platform_file": "platform.json"
P2P_NODE_LANG=go sh deploy/probe-platform.sh > platform.json

# Advertise a bundled MCP toolkit
P2P_NODE_MCP_TOOLKIT=dev-core:1.0.0 sh deploy/probe-platform.sh
```

## Verification

`TestProbePlatformScriptOutputIsAccepted` in `P2P-AI-Gateways/Go/internal/gateway/platform_caps_test.go` runs the
script on the test host and checks that the gateway accepts its output. Checked by hand under `sh`, `dash` and `bash`
on Ubuntu 24.04 (2026-11-08).

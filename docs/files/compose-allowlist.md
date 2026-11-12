# The compose allow-list (`compose_policy.go`)

**What it is.** The list of Docker compose settings a test stack may use on a volunteer's node. It is compiled into
the Go gateway (`P2P-AI-Gateways/Go/internal/gateway/compose_policy.go`, function `sanitizeCompose` and its helpers)
and read by `compose_check` ([features/compose-lab.md](../features/compose-lab.md)). The node's compose broker
([features/compose-broker.md](../features/compose-broker.md)) carries the same list as a copy,
`P2P-AI-Nodes/Go/internal/composebroker/policy.go` (only the package line differs), and checks every document with
it again before it runs anything; `TestPolicyMatchesGateway` fails when the two files differ. It is not a file loaded
at run time: changing it means changing code and tests.

**Format.** A `switch` on the key name per level (document, service, volume, network). A key that has no `case` is
dropped and reported. Each kept key goes through a check of its form (a regular expression or a type test).

Every entry below was requested by Pheonix on 2026-11-11 (compose testing on volunteer nodes without access to the
volunteer's file system or LAN) and added on 2026-11-11 by the toolkit thread.

## Document level

| Key | Kept as | Why it is there |
|---|---|---|
| `services` | at most 16 services with plain names | the stack itself |
| `volumes` | each declared name as an empty local volume `{}` | data that lives only for the test |
| `networks` | each declared name as `{internal: true}`, plus `default` | services talk to each other and to nothing else |
| `version`, `x-*` | ignored without a finding | obsolete or extension fields with no effect |

## Service level

| Key | Form that is kept | Why it is there |
|---|---|---|
| `image` | `[A-Za-z0-9][A-Za-z0-9._/:@-]*`, at most 300 characters, no `$` | what to run; a note is added when it has no `@sha256:` |
| `command`, `entrypoint` | a string or a list of scalars | what the container runs, inside the container |
| `environment` | names `[A-Za-z_][A-Za-z0-9_]*` with a value | configuration; entries without a value are removed (compose would copy them from the node) |
| `working_dir` | an absolute container path | inside the container |
| `user` | `name` or `uid[:gid]` | lets a stack run non-root |
| `hostname` | a plain name | name inside the test network |
| `stop_signal`, `stop_grace_period` | a signal name, a duration | clean shutdown |
| `read_only`, `init`, `tty`, `stdin_open` | booleans | harmless container options; `read_only` is a hardening |
| `platform` | plain text such as `linux/amd64` | image selection |
| `profiles` | a list of plain names | which services start |
| `depends_on` | services that are in the output; `condition`, `required` | start order |
| `healthcheck` | `test`, `interval`, `timeout`, `start_period`, `start_interval`, `retries`, `disable` | lets the test wait until a service is ready; runs inside the container |
| `expose` | ports `N`, `N-M`, with `/tcp` or `/udp` | documents ports for other services; publishes nothing |
| `tmpfs` | absolute container paths (options dropped) | scratch space in memory |
| `volumes` | named volume (name of 2 or more plain characters) to an absolute container path, optional `ro`; anonymous volume; long form of type `volume` or `tmpfs` | data without any path of the node |
| `networks` | names the file declares | which isolated networks a service joins |
| `network_mode` | `none`, or `service:NAME` of a service in the output | no network, or the network of a sibling |
| `mem_limit`, `cpus`, `pids_limit` | values up to 2 GiB, 2 CPUs, 512 processes | limits; larger values are capped, missing ones get defaults |

Always written, whatever the file says: `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`,
`restart: "no"`, `memswap_limit` equal to `mem_limit`.

`security_opt` is otherwise removed. Since 2026-11-12 the one exact value the sanitizer writes itself,
`["no-new-privileges:true"]`, is kept without a finding, so a second pass over a sanitized document (the broker's)
gives `verdict: safe` and the same document (`TestSanitizeComposeIdempotent`). Any other list is still removed.

## Registries (the broker's list)

Which registries test images may come from is the volunteer's setting `P2P_COMPOSE_REGISTRIES`
([commands/p2pcompose.md](../commands/p2pcompose.md)), not part of this list. The broker accepts only plain DNS names
there (no address, port or `localhost`), so the list cannot point the engine at the LAN, and it pulls anonymously.
Default entries, requested by Pheonix on 2026-11-11 ("verify their compose works") and added on 2026-11-12 by the
thread "Prebundle dev MCP tools and context pooling":

| Entry | Why it is there |
|---|---|
| `docker.io` | Docker Hub: most public images; anonymous pulls are rate limited |
| `ghcr.io` | GitHub's registry: many project images |
| `quay.io` | Red Hat's Quay: public images; it served the cloud test's pull by tag while Docker Hub refused anonymous pulls |
| `registry.access.redhat.com` | Red Hat UBI base images (CLAUDE.md prefers UBI) |

Removing an entry is always safe; adding one lets strangers' tests pull from it with the volunteer's connection, so
only the volunteer adds entries. An image must also carry a digest of the repository it names (images built or
tagged on the volunteer's machine are refused).

## Changing the list

1. Add the key to the `switch` in `compose_policy.go` with a check of its form, and a row here with the reason,
   who asked and the date. Copy the file to the broker (`policy.go`, change only the package line) and map the
   key in the broker's `plan.go`, or the broker drops it.
2. Add a test that the key is kept in its safe form and a test for the unsafe forms.
3. A change needs the review of the project owner: the list decides what strangers' files may do on volunteers'
   machines.

## Risks of getting it wrong

- A key that accepts a path of the node (any mount source, a file option) gives a stranger the volunteer's files.
- A key that changes networking (`ports`, drivers, modes) can open the LAN or the node itself.
- A key that passes free-form options to the engine (`driver_opts`, `security_opt`, `sysctls`) is a privilege
  escalation in disguise. When in doubt, leave the key out: the stack loses a feature, the volunteer loses nothing.

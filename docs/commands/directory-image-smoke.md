# `scripts/directory-image-smoke.sh`

**Purpose:** smoke test of the discovery directory image ([files/directory-image.md](../files/directory-image.md)).

## Synopsis

```
scripts/directory-image-smoke.sh [IMAGE]
```

| Argument | Type | Default | Meaning |
|---|---|---|---|
| `IMAGE` | image reference | `p2p-ai/directory:dev` | the image to start |

The script has no other options and reads no environment variables.

**Privileges:** it needs Docker, and either root or a user who may `chown` the temporary key to uid 10001.

## What it does

1. **Creates a test certificate.** It makes a throw-away self-signed P-256 certificate for 127.0.0.1 in a `mktemp` folder. This is **INSECURE - DEV ONLY**. The folder and the container are removed on exit.
2. **Starts the image hardened.** The run uses `--read-only`, `--cap-drop ALL`, `--security-opt no-new-privileges` and `DIRECTORY_TLS_*`, and publishes the port on `127.0.0.1:18787` only.
3. **Checks the container.** It confirms that:
   - `/healthz` and `/v1/adverts` answer 200 over HTTPS;
   - a malformed advert answers 400;
   - the process runs as uid 10001;
   - the root filesystem is read-only;
   - npm is absent;
   - plain HTTP is not served.

## Output and exit codes

The script prints one `PASS` or `FAIL` line per check, then a final line `passed N, failed M`. On failure it also prints the last five container log lines.

| Exit code | Meaning |
|---|---|
| 0 | every check passed |
| 1 | at least one check failed |

## Container engine

Runs on Docker or Podman, chosen by `P2P_CONTAINER_ENGINE` (`auto`, the default, takes Docker if it answers, else
Podman; `docker`; `podman`). Any other value stops the script with exit 2. The choice goes through
[`scripts/container-engine.sh`](container-engine-sh.md); see [container engines](../features/container-engines.md).


## Examples

Build the image and run the test:

```
docker build -f deploy/Dockerfile.directory -t p2p-ai/directory:dev .
scripts/directory-image-smoke.sh
```

Test another image:

```
scripts/directory-image-smoke.sh ghcr.io/example/p2p-ai-directory:1.2.3
```

The Docker flags used are documented at https://docs.docker.com/reference/cli/docker/container/run/. Never add `--privileged` to this test.

# `scripts/site-image-smoke.sh`

**Purpose:** smoke test of the Federation Hub site image ([files/site-image.md](../files/site-image.md)).

## Synopsis

```
scripts/site-image-smoke.sh [IMAGE]
```

| Argument | Type | Default | Meaning |
|---|---|---|---|
| `IMAGE` | image reference | `p2p-ai/site:dev` | the image to start |

The script has no other options and reads no environment variables.

**Privileges:**
- It needs Docker.
- It needs root, or a user who may `chown` its temporary files to uid 10001 (the container user), because the gateway accepts only owner-only key files.

## What it does

1. **Creates throw-away credentials.** In a `mktemp` folder it makes a random admin key and a self-signed P-256 certificate for 127.0.0.1 (**INSECURE - DEV ONLY**, for the test). The folder is removed on exit, along with the container.
2. **Starts the image hardened** with these flags:
   - `--read-only`
   - `--cap-drop ALL`
   - `--security-opt no-new-privileges`
   - TLS on
   - `DGW_ADMIN_ALLOW=172.16.0.0/12`, so the host reaches the admin routes through Docker's bridge
   - port published on `127.0.0.1:18080` only
3. **Runs these checks:**
   - the web app answers 200;
   - the container runs as uid 10001;
   - the API answers 401 without a key;
   - the admin overview answers 200 with the key;
   - the hub view is `{"configured":false}`;
   - accounts are on;
   - a project is created (written to `/data`);
   - the root filesystem is read-only;
   - npm is absent;
   - plain HTTP is refused.

## Output and exit codes

The script prints one `PASS name` or `FAIL name (got, want)` line per check. On failure it also prints the last five lines of the container log. The last line is `passed N, failed M`.

| Exit code | Meaning |
|---|---|
| 0 | all checks passed |
| 1 | at least one check failed |

No secret is printed.

## Container engine

Runs on Docker or Podman, chosen by `P2P_CONTAINER_ENGINE` (`auto`, the default, takes Docker if it answers, else
Podman; `docker`; `podman`). Any other value stops the script with exit 2. The choice goes through
[`scripts/container-engine.sh`](container-engine-sh.md); see [container engines](../features/container-engines.md).

On Podman the admin routes are allowed from Podman's default bridge (`10.88.0.0/16`) instead of Docker's (`172.16.0.0/12`), because the published port reaches the container from that bridge.


## Examples

Basic build and test:

```
docker build -f deploy/Dockerfile.site -t p2p-ai/site:dev .
scripts/site-image-smoke.sh
```

Behind a TLS-inspecting proxy, give the build its CA as a BuildKit secret (it never lands in a layer):

```
docker build --network host -f deploy/Dockerfile.site --secret id=build_ca,src=/path/to/proxy-ca.pem \
  --build-arg HTTPS_PROXY -t p2p-ai/site:dev .
```

Test another tag:

```
scripts/site-image-smoke.sh ghcr.io/example/p2p-ai-site:1.2.3
```

Docker flags used: `-d`, `--name`, `--read-only`, `--cap-drop`, `--security-opt`, `-p`, `-v`, `-e`. See https://docs.docker.com/reference/cli/docker/container/run/ for the full list. Never add `--privileged` to this test.

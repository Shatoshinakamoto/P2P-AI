#!/bin/sh
# deploy/everything/setup.sh -- first-time setup of the single-host "everything" bundle.
#
# Purpose: from the repository (or release archive) root, (1) writes deploy/.env with fresh random
# secrets, (2) creates a LOCAL certificate authority and a server certificate in .local-tls/ with the
# project's own ingress image (no openssl needed), and (3) prints the start command and how to trust
# the CA. It starts nothing and changes no system trust store.
#
# Usage: sh deploy/everything/setup.sh [--names localhost,127.0.0.1,my-host.lan] [--image REF]
#   --names  DNS names and IP addresses the certificate is valid for (default localhost,127.0.0.1)
#   --image  ingress image to run gencert with (default p2p-ai/ingress:dev, always built here;
#            a release archive uses the signed one from RELEASE-IMAGES.env on its own)
# Needs: Docker with Compose v2, Python 3 (for deploy/generate_env.py). Run as a normal user.
# Exit codes: 0 done, 1 usage, 2 a file already exists (remove it deliberately), 3 tool missing.
# Security: secrets come from generate_env.py (OS CSPRNG, never printed); the CA key stays on the
# host in an owner-only folder and is never mounted into a container; gencert runs with no network,
# no capabilities and a read-only root (CIS Docker 5.3, 5.12, 5.21; NIST SC-12, SC-13).
set -eu

names="localhost,127.0.0.1" image=""
while [ $# -gt 0 ]; do
    case "$1" in
        --names) [ $# -ge 2 ] || { echo "setup: --names needs a value" >&2; exit 1; }; names="$2"; shift 2 ;;
        --image) [ $# -ge 2 ] || { echo "setup: --image needs a value" >&2; exit 1; }; image="$2"; shift 2 ;;
        -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
        *) echo "setup: unknown option $1" >&2; exit 1 ;;
    esac
done
# SECURITY: names reach a container command line, so allow only host-name characters and commas (CWE-88).
case "$names" in *[!A-Za-z0-9.,:-]*|"") echo "setup: --names may hold only letters, digits, . , : -" >&2; exit 1 ;; esac
for t in docker python3; do command -v "$t" >/dev/null 2>&1 || { echo "setup: missing tool: $t" >&2; exit 3; }; done
[ -f docker-compose.yml ] && [ -f deploy/generate_env.py ] || { echo "setup: run this from the folder that holds docker-compose.yml" >&2; exit 1; }

# Deprecation notice (ADR-025, 2026-11-17): replaced by deploy/volunteer (gateway role, --website) and the
# desktop app; still works until the release after 2026-11-17. stderr only, so stdout and exit codes are unchanged.
echo "setup: NOTE deploy/everything is deprecated (ADR-025) and will be removed after the next release; use deploy/volunteer/setup.sh --role both --website or the P2P-AI desktop app" >&2

# 1. Secrets. generate_env.py refuses to overwrite an existing deploy/.env.
if [ -f deploy/.env ]; then echo "setup: deploy/.env exists, keeping it"; else python3 deploy/generate_env.py; fi

# 1b. Release archive: RELEASE-IMAGES.env (next to docker-compose.yml) lists the signed images. Copy its
# P2P_*_IMAGE lines into deploy/.env so Compose runs those and builds nothing; use the ingress one for gencert.
# SECURITY: only lines of the exact form P2P_<NAME>_IMAGE=<name>@sha256:<64 hex> are taken, so the file
# cannot add other settings or shell syntax to deploy/.env (CWE-93, CWE-454); a variable already set in
# deploy/.env is never overwritten, and the images are digest-pinned (SLSA, NIST SA-12).
release_env=0
if [ -f RELEASE-IMAGES.env ]; then
    release_env=1
    ri='^P2P_[A-Z_]{1,40}_IMAGE=[a-z0-9][a-z0-9._/:-]{0,199}@sha256:[0-9a-f]{64}$'
    while IFS= read -r line; do
        var="${line%%=*}"
        grep -q "^$var=" deploy/.env || printf '%s\n' "$line" >> deploy/.env
        [ "$var" = "P2P_INGRESS_IMAGE" ] && [ -z "$image" ] && image="${line#*=}"
    done <<EOF
$(grep -E "$ri" RELEASE-IMAGES.env || true)
EOF
    echo "setup: using the signed images listed in RELEASE-IMAGES.env (start with --no-build)"
fi

# 2. Local CA + server certificate.
if [ -e .local-tls ]; then echo "setup: .local-tls exists; remove it to create a new certificate" >&2; exit 2; fi
if [ -z "$image" ]; then
    image="p2p-ai/ingress:dev"
    # Always build: a p2p-ai/ingress:dev left from an older checkout has no `gencert` and would just
    # start the proxy (found in the first PC test). The build is cached and runs the Go unit tests.
    docker compose --env-file deploy/.env build ingress
fi
mkdir -m 700 .local-tls
docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
    --user "$(id -u):$(id -g)" --mount "type=bind,source=$(pwd)/.local-tls,target=/certs" \
    --entrypoint /usr/local/bin/ingress "$image" gencert --dir /certs --names "$names" --days 365
# The ingress runs as UID 10002, which is not this user, so it needs to read the server key. The
# folder .local-tls is 0700 (only this user gets in); the CA key stays 0600 and is never mounted.
chmod 755 .local-tls/server && chmod 644 .local-tls/server/tls.key
chmod 700 .local-tls

cat <<MSG

Done. Start everything (HTTPS on this machine):
  docker compose --env-file deploy/.env -f docker-compose.yml -f deploy/everything/compose.tls.yml --profile p2p-node up -d --build
  (a release archive: setup copied the signed image lines into deploy/.env; add --no-build instead of --build)
Then open https://localhost:3000 (web app) or call https://localhost:8080 (API).

Browsers warn until they trust the local CA. To trust it, import this public file:
  $(pwd)/.local-tls/ca/ca.pem
  Windows: certutil -addstore -user Root ca.pem    macOS: Keychain Access > import, set "Always Trust"
  Linux:   your distribution's CA tool, or the browser's own certificate settings
For command-line clients use: curl --cacert .local-tls/ca/ca.pem https://localhost:8080/...
The CA key (.local-tls/ca/ca.key) is only needed to issue more certificates; delete it if you do not
need them. The certificate is valid 365 days: remove .local-tls and run this script again to renew.
MSG

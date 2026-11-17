<#
.SYNOPSIS
  First-time setup of the single-host "everything" bundle on Windows (PowerShell 5.1 or 7).
.DESCRIPTION
  From the repository (or release archive) root: (1) writes deploy\.env with fresh random secrets,
  (2) creates a LOCAL certificate authority and server certificate in .local-tls\ with the
  project's own ingress image (no openssl needed), (3) prints the start command and how to trust
  the CA. Starts nothing and changes no system trust store. Same behavior as setup.sh.
.PARAMETER Names
  DNS names and IP addresses the certificate is valid for (default localhost,127.0.0.1).
.PARAMETER Image
  Ingress image to run gencert with (default p2p-ai/ingress:dev, always built here).
.NOTES
  Needs Docker Desktop (Compose v2) and Python 3. Exit codes: 0 done, 1 usage, 2 a file exists, 3 tool missing.
  Security: secrets come from generate_env.py (OS CSPRNG, never printed); the CA key stays on the
  host and is never mounted into a container; gencert runs with no network, no capabilities and a
  read-only root (CIS Docker 5.3, 5.12, 5.21; NIST SC-12, SC-13).
#>
[CmdletBinding()]
param(
    [string]$Names = "localhost,127.0.0.1",
    [string]$Image = ""
)
$ErrorActionPreference = "Stop"
function Stop-Setup([int]$Code, [string]$Msg) { [Console]::Error.WriteLine("setup: $Msg"); exit $Code }

# Deprecation notice (ADR-025, 2026-11-17): replaced by deploy/volunteer and the desktop app; still works until
# the release after 2026-11-17. stderr only, so output parsing and exit codes are unchanged.
[Console]::Error.WriteLine("setup: NOTE deploy/everything is deprecated (ADR-025) and will be removed after the next release; use deploy/volunteer or the P2P-AI desktop app")

# SECURITY: names reach a container command line, so allow only host-name characters (CWE-88).
if ($Names -notmatch '^[A-Za-z0-9.,:-]+$') { Stop-Setup 1 "-Names may hold only letters, digits, . , : -" }
foreach ($t in "docker", "python") { if (-not (Get-Command $t -ErrorAction SilentlyContinue)) { Stop-Setup 3 "missing tool: $t" } }
if (-not ((Test-Path docker-compose.yml) -and (Test-Path deploy\generate_env.py))) { Stop-Setup 1 "run this from the folder that holds docker-compose.yml" }

if (Test-Path deploy\.env) { Write-Host "setup: deploy\.env exists, keeping it" } else { python deploy\generate_env.py; if ($LASTEXITCODE) { Stop-Setup 3 "generate_env.py failed" } }

# Release archive: RELEASE-IMAGES.env lists the signed images. Copy its P2P_*_IMAGE lines into deploy\.env so
# Compose runs them and builds nothing; use the ingress one for gencert. SECURITY: only lines of the exact
# form P2P_<NAME>_IMAGE=<name>@sha256:<64 hex> are taken (no other setting, no shell syntax: CWE-93, CWE-454);
# a variable already in deploy\.env is never overwritten; the images are digest-pinned (SLSA, NIST SA-12).
if (Test-Path RELEASE-IMAGES.env) {
    $envText = Get-Content deploy\.env -Raw
    foreach ($line in Get-Content RELEASE-IMAGES.env) {
        if ($line -cmatch '\A(P2P_[A-Z_]{1,40}_IMAGE)=([a-z0-9][a-z0-9._/:-]{0,199}@sha256:[0-9a-f]{64})\z') {
            if ($envText -notmatch "(?m)^$($Matches[1])=") { Add-Content -Path deploy\.env -Value $line }
            if ($Matches[1] -eq "P2P_INGRESS_IMAGE" -and -not $Image) { $Image = $Matches[2] }
        }
    }
    Write-Host "setup: using the signed images listed in RELEASE-IMAGES.env (start with --no-build)"
}

if (Test-Path .local-tls) { Stop-Setup 2 ".local-tls exists; remove it to create a new certificate" }
if (-not $Image) {
    $Image = "p2p-ai/ingress:dev"
    # Always build: a p2p-ai/ingress:dev left from an older checkout has no `gencert` and would just
    # start the proxy (found in the first PC test). The build is cached and runs the Go unit tests.
    docker compose --env-file deploy\.env build ingress
    if ($LASTEXITCODE) { Stop-Setup 3 "ingress build failed" }
}
New-Item -ItemType Directory .local-tls | Out-Null
$dir = (Resolve-Path .local-tls).Path
docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges `
    --mount "type=bind,source=$dir,target=/certs" `
    --entrypoint /usr/local/bin/ingress $Image gencert --dir /certs --names $Names --days 365
if ($LASTEXITCODE) { Stop-Setup 3 "certificate creation failed" }

Write-Host @"

Done. Start everything (HTTPS on this machine):
  docker compose --env-file deploy\.env -f docker-compose.yml -f deploy\everything\compose.tls.yml --profile p2p-node up -d --build
  (a release archive: setup copied the signed image lines into deploy\.env; add --no-build instead of --build)
Then open https://localhost:3000 (web app) or call https://localhost:8080 (API).

Browsers warn until they trust the local CA. To trust it (current user only):
  certutil -addstore -user Root "$dir\ca\ca.pem"
For command-line clients: curl.exe --ssl-no-revoke --cacert "$dir\ca\ca.pem" https://localhost:8080/...  (--ssl-no-revoke: a local CA has no revocation list)
The CA key ($dir\ca\ca.key) is only needed to issue more certificates; delete it if you do not need them.
The certificate is valid 365 days: remove .local-tls and run this script again to renew.
"@

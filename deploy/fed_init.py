"""Federation test PKI (TEST ONLY): a throw-away CA and the hub's TLS certificate for deploy/compose.federation.yml.

Where it fits: the first service of the federation Compose test (scripts/p2p.py docker-federation,
docs/commands/p2p-docker-federation.md). The hub's API and member listener are HTTPS only, so the test
needs a certificate the two member gateways and the smoke can verify. This script makes:

  <out_dir>/hub.key   the hub's private key (ECDSA P-256, PKCS#8 PEM), mode 0600
  <out_dir>/hub.crt   the hub's certificate (SAN DNS:hub, serverAuth, 2 days), mode 0644; with
                      FED_INIT_HUB_REACH_ID also DNS:<id>.reach.p2p-ai.invalid, the relay name of a hub
                      behind NAT (ADR-026 phase 3, deploy/compose.federation-reach.yml)
  <ca_dir>/ca.pem     the CA certificate the members and the smoke trust, mode 0644
  <site_dir>/site.key, site.crt  only when FED_INIT_SITE_OUT is set: the Federation Hub site's key (0600)
                      and certificate (SAN DNS:site), for deploy/compose.hub-site.yml
  <dir_dir>/directory.key, directory.crt  only when FED_INIT_DIRECTORY_OUT is set: the discovery
                      directory's key (0600) and certificate (SAN DNS:directory), same compose file

Inputs: FED_INIT_OUT (default /data, the hub's TLS volume), FED_INIT_CA (default /pub, the shared CA
volume) and the optional FED_INIT_SITE_OUT and FED_INIT_DIRECTORY_OUT (the site's and the directory's TLS volumes); each must be an absolute existing directory. Optional FED_INIT_HUB_REACH_ID: 40 lowercase hex, the hub's reach id. Output: the three files and one line "fed-init: ok".

Security:
  - Only vetted primitives from the pinned `cryptography` package (node image lock, docs/files/
    deploy-requirements.md): ECDSA P-256 with SHA-256 and random 128-bit serials from the OS CSPRNG
    (NIST SP 800-57, SP 800-131A, FIPS 186-5; CWE-327, CWE-338).
  - The CA's private key exists only in this process's memory and is never written, so nothing that
    runs later can issue another certificate the members would trust (NIST SC-12, SC-17).
  - The CA is limited to path length 0 and each leaf to serverAuth for a single name ("hub", "site" or "directory"; the hub's leaf may add its relay name), valid
    for two days, so a leaked test certificate is useless outside this run (CWE-295, CWE-298).
  - The key file is created owner-only with O_EXCL semantics (os.open 0600), never readable by others,
    and existing files are not overwritten: a re-run on an old volume fails closed instead of mixing
    keys (CWE-732, CWE-367).
  - No secret is printed (CWE-532).
"""
import datetime
import os
import re
import sys

from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import ExtendedKeyUsageOID, NameOID

# The only name the certificate is valid for: the hub's service name on the private compose network.
HUB_NAME = "hub"
SITE_NAME = "site"
DIRECTORY_NAME = "directory"
VALID_FOR = datetime.timedelta(days=2)
# ADR-026: a gateway or hub behind NAT is named <40 hex>.reach.p2p-ai.invalid (".invalid" never resolves, RFC 6761).
REACH_ID_RE = re.compile(r"[0-9a-f]{40}")
REACH_SUFFIX = ".reach.p2p-ai.invalid"


def target_dir(env_name: str, default: str) -> str:
    """Return the directory named by env_name, or exit 2 when it is not an absolute existing directory.

    Security: an allow-listed form (absolute path, no '..' parts) so the env value cannot point the key
    elsewhere (CWE-22).
    """
    path = os.environ.get(env_name, default).strip()
    if not os.path.isabs(path) or ".." in path.split(os.sep) or not os.path.isdir(path):
        print(f"{env_name} must be an absolute existing directory", file=sys.stderr)
        sys.exit(2)
    return path


def write_new(path: str, data: bytes, mode: int) -> None:
    """Create path with mode and write data; fail when it already exists.

    Security: O_CREAT|O_EXCL|O_NOFOLLOW creates the file with its final mode in one step, so it is never
    readable by others, not even for a moment, and a planted symlink or an old file is refused (CWE-732,
    CWE-59, CWE-367).
    """
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), mode)
    with os.fdopen(fd, "wb") as f:
        f.write(data)
    os.chmod(path, mode)  # the umask may have removed bits from a 0644 file


def main() -> int:
    out_dir = target_dir("FED_INIT_OUT", "/data")
    ca_dir = target_dir("FED_INIT_CA", "/pub")
    now = datetime.datetime.now(datetime.timezone.utc)
    start, end = now - datetime.timedelta(minutes=5), now + VALID_FOR

    # SECURITY: the CA key stays in memory only (see the module docstring).
    ca_key = ec.generate_private_key(ec.SECP256R1())
    ca_name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, "p2p-ai federation test CA")])
    ca_cert = (
        x509.CertificateBuilder()
        .subject_name(ca_name).issuer_name(ca_name)
        .public_key(ca_key.public_key())
        .serial_number(x509.random_serial_number())  # SECURITY: CSPRNG serial (CWE-338)
        .not_valid_before(start).not_valid_after(end)
        # SECURITY: a CA for this one leaf only: no intermediate below it (path length 0).
        .add_extension(x509.BasicConstraints(ca=True, path_length=0), critical=True)
        .add_extension(x509.KeyUsage(digital_signature=False, content_commitment=False, key_encipherment=False,
                                     data_encipherment=False, key_agreement=False, key_cert_sign=True,
                                     crl_sign=True, encipher_only=False, decipher_only=False), critical=True)
        .add_extension(x509.SubjectKeyIdentifier.from_public_key(ca_key.public_key()), critical=False)
        .sign(ca_key, hashes.SHA256())
    )

    def leaf(name: str, extra: tuple[str, ...] = ()):
        """Return (key PEM, certificate PEM) of a serverAuth leaf for the DNS name ``name`` (plus ``extra`` names)."""
        key = ec.generate_private_key(ec.SECP256R1())
        cert = (
            x509.CertificateBuilder()
            .subject_name(x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, name)]))
            .issuer_name(ca_name)
            .public_key(key.public_key())
            .serial_number(x509.random_serial_number())
            .not_valid_before(start).not_valid_after(end)
            # SECURITY: the single DNS name clients connect to; they check it (CWE-297).
            .add_extension(x509.SubjectAlternativeName([x509.DNSName(n) for n in (name, *extra)]), critical=False)
            .add_extension(x509.BasicConstraints(ca=False, path_length=None), critical=True)
            .add_extension(x509.KeyUsage(digital_signature=True, content_commitment=False, key_encipherment=False,
                                         data_encipherment=False, key_agreement=False, key_cert_sign=False,
                                         crl_sign=False, encipher_only=False, decipher_only=False), critical=True)
            # SECURITY: server authentication only, so the certificate cannot act as a client identity.
            .add_extension(x509.ExtendedKeyUsage([ExtendedKeyUsageOID.SERVER_AUTH]), critical=False)
            .add_extension(x509.AuthorityKeyIdentifier.from_issuer_public_key(ca_key.public_key()), critical=False)
            .sign(ca_key, hashes.SHA256())
        )
        pem = key.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8, serialization.NoEncryption())
        return pem, cert.public_bytes(serialization.Encoding.PEM)

    # Optional second leaf for the Federation Hub site (deploy/compose.hub-site.yml): its own volume, so the
    # site never sees the hub's key and the hub never sees the site's (NIST AC-6).
    site_dir = target_dir("FED_INIT_SITE_OUT", "/") if os.environ.get("FED_INIT_SITE_OUT", "").strip() else None
    # And for the discovery directory, again on its own volume.
    dir_dir = target_dir("FED_INIT_DIRECTORY_OUT", "/") if os.environ.get("FED_INIT_DIRECTORY_OUT", "").strip() else None
    # SECURITY: only an exact 40-hex reach id becomes a certificate name, so the setting cannot add any other name (CWE-20).
    reach_id = os.environ.get("FED_INIT_HUB_REACH_ID", "").strip()
    if reach_id and not REACH_ID_RE.fullmatch(reach_id):
        print("FED_INIT_HUB_REACH_ID must be 40 lowercase hex characters (the hub's reach id)", file=sys.stderr)
        return 2
    try:
        hub_key_pem, hub_cert_pem = leaf(HUB_NAME, (reach_id + REACH_SUFFIX,) if reach_id else ())
        # SECURITY: owner-only private keys (CWE-732); the certificates are public.
        write_new(os.path.join(out_dir, "hub.key"), hub_key_pem, 0o600)
        write_new(os.path.join(out_dir, "hub.crt"), hub_cert_pem, 0o644)
        if site_dir:
            site_key_pem, site_cert_pem = leaf(SITE_NAME)
            write_new(os.path.join(site_dir, "site.key"), site_key_pem, 0o600)
            write_new(os.path.join(site_dir, "site.crt"), site_cert_pem, 0o644)
        if dir_dir:
            d_key_pem, d_cert_pem = leaf(DIRECTORY_NAME)
            write_new(os.path.join(dir_dir, "directory.key"), d_key_pem, 0o600)
            write_new(os.path.join(dir_dir, "directory.crt"), d_cert_pem, 0o644)
        write_new(os.path.join(ca_dir, "ca.pem"), ca_cert.public_bytes(serialization.Encoding.PEM), 0o644)
    except FileExistsError:
        print("fed-init: refusing to overwrite existing files (use a fresh project)", file=sys.stderr)
        return 1
    print("fed-init: ok", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())

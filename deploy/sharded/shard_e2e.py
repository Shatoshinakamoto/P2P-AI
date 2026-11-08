#!/usr/bin/env python3
"""shard_e2e.py -- test harness for two-container sharded inference with a real model.

Purpose:
    Runs inside the ``tools`` image of deploy/Dockerfile.stage, started by deploy/sharded/compose.yml
    (normally through ``scripts/p2p.py docker-sharded``). It drives the whole path a real deployment uses:
    the Go gateway signs execution plans, ``p2p_stage_head`` (stage 0) runs in one container and
    ``p2p_stage_worker`` (stage 1) in another, over mutual TLS on a private Docker network, with the pinned
    Qwen2.5-0.5B-Instruct Q4_0 GGUF file.

Subcommands (one per Compose service):
    fetch-model  download the pinned model into /models once and check its SHA-256 (service model-init)
    init         issue a test-only CA and node certificates, create the node identity seeds, pin the
                 gateway's plan key and both nodes' keys in each node's trust file, and have the gateway
                 sign the test plans (service shard-init)
    check        run the head against the tail: generation, the llama.cpp whole-model baseline, replay,
                 tampered plan, plan for another model, prompt on stdin (service head-check)
    model-tests  run the runtime's own real-model tests, test_inference and test_sharded (service model-tests)

Inputs and trust boundaries:
    * Environment: SHARD_ADMIN_KEY (gateway admin key, secret, init only), SHARD_NET_PREFIX (first three
      octets of the private network), SHARD_GATEWAY_URL, SHARD_MODEL_URL (optional HTTPS mirror). All are
      validated before use.
    * The model download is untrusted until its SHA-256 equals the pin; it is written to a temporary name
      and only renamed into place after the check. Redirects must stay on HTTPS.
    * Gateway answers are parsed as JSON and checked for the expected fields and types.
    * Output of the stage binaries is untrusted data; it is compared, never executed.

Security controls:
    CWE-494 / NIST SI-7 (model integrity pin), CWE-319 (HTTPS only for the download, mTLS between stages),
    CWE-732 / NIST AC-6 (umask 077, secrets 0600 in 0700 volumes, owned by the unprivileged UID),
    CWE-798 (no key material in the image or the repository: everything is created per run),
    CWE-78 (every subprocess is an argument list, never a shell), CWE-532 (the admin key, seeds and private
    keys are never printed), CWE-400 (size cap on the download, timeouts on every request and subprocess).
    The CA private key exists only in a temporary directory on the init container's tmpfs and is deleted
    when init ends, so no further certificates can be issued for this test network.
    This is test tooling, not a deployment recipe; formal compliance needs an assessment.

Dependencies:
    Python 3 standard library only, the OpenSSL command line tool, and the stage binaries in the image.
"""
from __future__ import annotations

import base64
import hashlib
import json
import os
import re
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import NoReturn

# ---- Pinned test model (also in distributed-ai-model-network/docs/features/gguf-inference.md) ----------
MODEL_FILE = "qwen2.5-0.5b-instruct-q4_0.gguf"
MODEL_SHA256 = "7671c0c304e6ce5a7fc577bcb12aba01e2c155cc2efd29b2213c95b18edaf6ed"
MODEL_REVISION = "9217f5db79a29953eb74d5343926648285ec7e67"
MODEL_URL = ("https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/"
             + MODEL_REVISION + "/" + MODEL_FILE)
MODEL_LAYERS = 24          # Qwen2.5-0.5B has 24 transformer layers; the head checks this against the file
MODEL_SPLIT = 12           # head: layers [0, 12), tail: [12, 24)
MAX_MODEL_BYTES = 1 << 30  # SECURITY: the pinned file is about 428 MB; refuse anything over 1 GiB (CWE-400)

# Volume mount points in the containers. SHARD_TEST_ROOT moves them under another directory; it exists only
# so the harness itself can be exercised outside Docker (docs/commands/p2p-docker-sharded.md) and is never set
# by the Compose file.
_ROOT = Path(os.environ.get("SHARD_TEST_ROOT") or "/")
MODELS_DIR = _ROOT / "models"
SHARED_DIR = _ROOT / "shared"
SECRETS_DIR = _ROOT / "secrets"
OUT_HEAD = _ROOT / "out" / "head"
OUT_TAIL = _ROOT / "out" / "tail"

GATEWAY_ID = "gw-shard"     # must equal GATEWAY_ID of the gateway service
HEAD_ID = "node-a"
TAIL_ID = "node-b"
# SPIFFE trust domain of the per-run CA; both stages pin it (--trust-domain) and each node certificate names
# spiffe://TRUST_DOMAIN/peer/<node id> in its URI SAN (the runtime's peer identity, spiffe_id.hpp).
TRUST_DOMAIN = "p2p-ai-shard.test"
TAIL_PORT = 7400
PLAN_TTL_S = 1200           # long enough for a slow CPU run; well under the workers' 3600 s maximum

PROMPT = "The capital of France is"
NEW_TOKENS = 12


def fail(msg: str) -> NoReturn:
    """Print a one-line error to stderr and exit 1 (fail closed)."""
    print("error: " + msg, file=sys.stderr, flush=True)
    sys.exit(1)


def net_prefix() -> str:
    """Return SHARD_NET_PREFIX (three IPv4 octets, default 10.213.77) after an allow-list check (CWE-20)."""
    p = os.environ.get("SHARD_NET_PREFIX", "10.213.77")
    m = re.fullmatch(r"(\d{1,3})\.(\d{1,3})\.(\d{1,3})", p)
    if not m or any(int(x) > 255 for x in m.groups()):
        fail("SHARD_NET_PREFIX must be three IPv4 octets such as 10.213.77")
    return p


def head_ip() -> str:
    return net_prefix() + ".10"


def tail_ip() -> str:
    return net_prefix() + ".11"


def write_private(path: Path, data: bytes, mode: int = 0o600) -> None:
    """Write ``data`` atomically with an explicit mode (temporary file in the same directory, then rename).

    Security: the file is created with the final mode, never wider (CWE-732), and a reader never sees a
    half-written key or plan.
    """
    fd, tmp = tempfile.mkstemp(prefix=".tmp-", dir=str(path.parent))
    try:
        os.fchmod(fd, mode)
        with os.fdopen(fd, "wb") as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        finally:
            raise


def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


# ---- fetch-model ------------------------------------------------------------------------------------
class HttpsOnlyRedirect(urllib.request.HTTPRedirectHandler):
    """Follow redirects only to https:// URLs (the model host redirects to its CDN).

    Security: a redirect to plain HTTP would let a network attacker serve the file; the digest check would
    still refuse it, but refusing the downgrade fails earlier and clearer (CWE-319, CWE-601).
    """

    def redirect_request(self, req, fp, code, msg, headers, newurl):  # noqa: D401 - urllib signature
        if not newurl.lower().startswith("https://"):
            raise urllib.error.HTTPError(newurl, code, "refusing a non-HTTPS redirect", headers, fp)
        return super().redirect_request(req, fp, code, msg, headers, newurl)


def fetch_model() -> int:
    """Make sure /models holds the pinned model. Downloads it at most once; always re-checks the digest."""
    os.umask(0o022)  # the model is public data; the stages read it as the same UID anyway
    dest = MODELS_DIR / MODEL_FILE
    if dest.exists():
        got = sha256_file(dest)
        if got == MODEL_SHA256:
            print(f"model: {MODEL_FILE} present, SHA-256 matches the pin", flush=True)
            return 0
        # SECURITY: never use a file that does not match the pin (CWE-494). It is only our cache: replace it.
        print(f"model: cached file does not match the pin (got {got[:12]}...); downloading again", flush=True)
        dest.unlink()
    url = os.environ.get("SHARD_MODEL_URL") or MODEL_URL
    if not url.lower().startswith("https://") or any(c.isspace() for c in url) or len(url) > 2048:
        fail("SHARD_MODEL_URL must be an https:// URL without spaces")
    print(f"model: downloading {MODEL_FILE} (revision {MODEL_REVISION[:12]}...)", flush=True)
    opener = urllib.request.build_opener(HttpsOnlyRedirect())  # default HTTPS context verifies certificates
    req = urllib.request.Request(url, headers={"User-Agent": "p2p-ai-shard-e2e/1"})
    part = MODELS_DIR / (MODEL_FILE + ".part")
    h = hashlib.sha256()
    total = 0
    try:
        with opener.open(req, timeout=60) as r, open(part, "wb") as out:
            while True:
                chunk = r.read(1 << 20)
                if not chunk:
                    break
                total += len(chunk)
                if total > MAX_MODEL_BYTES:
                    raise ValueError("download is larger than the 1 GiB cap")
                h.update(chunk)
                out.write(chunk)
            out.flush()
            os.fsync(out.fileno())
    except (OSError, ValueError, urllib.error.URLError) as exc:
        part.unlink(missing_ok=True)
        fail(f"model download failed: {exc}")
    if h.hexdigest() != MODEL_SHA256:
        part.unlink(missing_ok=True)
        fail(f"model digest mismatch: got {h.hexdigest()}, pinned {MODEL_SHA256}")
    os.chmod(part, 0o644)
    os.replace(part, dest)  # SECURITY: only a verified file gets the final name
    print(f"model: {total} bytes, SHA-256 matches the pin", flush=True)
    return 0


# ---- init -------------------------------------------------------------------------------------------
def openssl(*args: str, cwd: Path) -> None:
    """Run the OpenSSL CLI with an argument list (no shell, CWE-78); print its stderr only on failure."""
    r = subprocess.run(["openssl", *args], cwd=str(cwd), capture_output=True, text=True, timeout=60, check=False)
    if r.returncode:
        fail("openssl " + args[0] + " failed: " + (r.stderr.strip().splitlines() or ["?"])[-1])


def issue_node_cert(ca_dir: Path, node_id: str, ip: str, out_dir: Path) -> None:
    """Create a P-256 key and a CA-signed certificate (SAN = its SPIFFE ID and its IP, EKU server + client)."""
    key = ca_dir / f"{node_id}.key"
    csr = ca_dir / f"{node_id}.csr"
    crt = ca_dir / f"{node_id}.pem"
    ext = ca_dir / f"{node_id}.ext"
    # SECURITY: P-256 and SHA-256 (approved algorithms, NIST SP 800-131A). The URI SAN
    # spiffe://TRUST_DOMAIN/peer/<id> is the plan peer id that the other stage checks (CWE-295, CWE-290); the
    # CN is only a label. The IP SAN is what the head dials (mtls-transport.md requirements).
    openssl("req", "-new", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-noenc",
            "-keyout", key.name, "-out", csr.name, "-subj", f"/CN={node_id}", cwd=ca_dir)
    ext.write_text("basicConstraints=critical,CA:FALSE\n"
                   "keyUsage=critical,digitalSignature\n"
                   "extendedKeyUsage=serverAuth,clientAuth\n"
                   f"subjectAltName=IP:{ip},URI:spiffe://{TRUST_DOMAIN}/peer/{node_id}\n", encoding="ascii")
    serial = "0x" + secrets.token_hex(16)  # SECURITY: random serial (CSPRNG), not a counter
    openssl("x509", "-req", "-in", csr.name, "-CA", "ca.pem", "-CAkey", "ca.key", "-set_serial", serial,
            "-days", "2", "-sha256", "-extfile", ext.name, "-out", crt.name, cwd=ca_dir)
    write_private(out_dir / f"{node_id}.key", key.read_bytes(), 0o600)
    write_private(out_dir / f"{node_id}.pem", crt.read_bytes(), 0o644)


def gateway_call(method: str, path: str, admin_key: str, body: dict | None = None) -> dict:
    """Call a gateway admin endpoint and return the decoded JSON object (fails closed on anything else)."""
    base = os.environ.get("SHARD_GATEWAY_URL") or f"http://{net_prefix()}.5:8080"
    # SECURITY-WARNING: INSECURE - DEV ONLY. Plain HTTP to the gateway on the internal test network, which has
    # no route outside the host. A real deployment calls the gateway over TLS (P2P-AI-Gateways/docs/TLS.md).
    if not re.fullmatch(r"http://[0-9.]{7,15}:\d{1,5}", base):
        fail("SHARD_GATEWAY_URL must be http://IPV4:PORT on the test network")
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(base + path, data=data, method=method,
                                 headers={"Authorization": "Bearer " + admin_key,
                                          "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            raw = r.read(1 << 20)
    except urllib.error.HTTPError as exc:
        fail(f"gateway {method} {path} answered {exc.code}")
    except (OSError, urllib.error.URLError) as exc:
        fail(f"gateway {method} {path} failed: {exc}")
    try:
        obj = json.loads(raw)
    except ValueError:
        fail(f"gateway {method} {path} did not answer JSON")
    if not isinstance(obj, dict):
        fail(f"gateway {method} {path} answered an unexpected shape")
    return obj


def sign_plan(admin_key: str, digest: str) -> dict:
    """Ask the gateway to sign a two-stage plan (head: node-a [0,12), tail: node-b [12,24))."""
    plan = gateway_call("POST", "/v1/admin/plans", admin_key, {
        "model": {"name": "qwen2.5:0.5b-instruct-q4_0", "digest": digest, "layer_count": MODEL_LAYERS},
        "stages": [
            {"peer_id": HEAD_ID, "device_index": 0, "layer_begin": 0, "layer_end": MODEL_SPLIT},
            {"peer_id": TAIL_ID, "device_index": 0, "layer_begin": MODEL_SPLIT, "layer_end": MODEL_LAYERS},
        ],
        "ttl_s": PLAN_TTL_S,
    })
    b64 = plan.get("plan_b64")
    if not isinstance(b64, str) or not b64:
        fail("the gateway's plan answer has no plan_b64")
    base64.b64decode(b64, validate=True)  # well-formed before it is stored; the head re-checks everything
    return plan


def init() -> int:
    """Create every per-run file the head and the tail need (see the module docstring)."""
    os.umask(0o077)  # SECURITY: nothing this step creates is readable by group or others by default (CWE-732)
    admin_key = os.environ.get("SHARD_ADMIN_KEY", "")
    if len(admin_key) < 16:
        fail("SHARD_ADMIN_KEY is required (at least 16 characters)")
    for d in (OUT_HEAD, OUT_TAIL, SHARED_DIR):
        if not d.is_dir():
            fail(f"{d} is not mounted")

    # 1. Test-only CA and node certificates. SECURITY: the CA key lives only in this temporary directory on
    #    tmpfs and is deleted when init ends, so nobody can issue another certificate for this network.
    with tempfile.TemporaryDirectory(prefix="shard-ca-") as tmp:
        ca_dir = Path(tmp)
        openssl("req", "-x509", "-new", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-noenc",
                "-keyout", "ca.key", "-out", "ca.pem", "-days", "2", "-sha256",
                "-subj", "/CN=p2p-ai shard e2e test CA (disposable)",
                "-addext", "basicConstraints=critical,CA:TRUE,pathlen:0",
                "-addext", "keyUsage=critical,keyCertSign,cRLSign", cwd=ca_dir)
        issue_node_cert(ca_dir, HEAD_ID, head_ip(), OUT_HEAD)
        issue_node_cert(ca_dir, TAIL_ID, tail_ip(), OUT_TAIL)
        write_private(SHARED_DIR / "ca.pem", (ca_dir / "ca.pem").read_bytes(), 0o644)

    # 2. Identity seeds: 32 bytes from the OS CSPRNG (secrets), 64 hex characters, mode 0600.
    for node_id, out in ((HEAD_ID, OUT_HEAD), (TAIL_ID, OUT_TAIL)):
        write_private(out / f"{node_id}.seed", (secrets.token_hex(32) + "\n").encode("ascii"), 0o600)

    def public_key(seed: Path) -> str:
        r = subprocess.run(["p2p_stage_worker", "--print-public-key", str(seed)],
                           capture_output=True, text=True, timeout=30, check=False)
        key = r.stdout.strip()
        if r.returncode or not re.fullmatch(r"[0-9a-f]{64}", key):
            fail("could not derive a node public key: " + r.stderr.strip())
        return key

    head_pub = public_key(OUT_HEAD / f"{HEAD_ID}.seed")
    tail_pub = public_key(OUT_TAIL / f"{TAIL_ID}.seed")

    # 3. The gateway's plan key, pinned in both trust files with the other node's key.
    key_view = gateway_call("GET", "/v1/admin/plans/key", admin_key)
    if key_view.get("gateway_id") != GATEWAY_ID or not re.fullmatch(r"[0-9a-f]{64}", str(key_view.get("public_key_hex", ""))):
        fail("unexpected answer from GET /v1/admin/plans/key")
    gw_line = f"{GATEWAY_ID} {key_view['public_key_hex']}"
    stamp = time.strftime("%Y-%m-%d", time.gmtime())
    head_trust = (f"# {GATEWAY_ID}: the test gateway's plan key (GET /v1/admin/plans/key), added {stamp}\n{gw_line}\n"
                  f"# {TAIL_ID}: the tail worker, from p2p_stage_worker --print-public-key, added {stamp}\n"
                  f"{TAIL_ID} {tail_pub}\n")
    tail_trust = (f"# {GATEWAY_ID}: the test gateway's plan key (GET /v1/admin/plans/key), added {stamp}\n{gw_line}\n"
                  f"# {HEAD_ID}: the head node, from p2p_stage_worker --print-public-key, added {stamp}\n"
                  f"{HEAD_ID} {head_pub}\n")
    write_private(OUT_HEAD / "trust.txt", head_trust.encode("ascii"), 0o644)
    write_private(OUT_TAIL / "trust.txt", tail_trust.encode("ascii"), 0o644)

    # 4. Plans: two for real sessions, one for a different model (the head must refuse it before any work).
    plans = {"plan-1": sign_plan(admin_key, MODEL_SHA256), "plan-2": sign_plan(admin_key, MODEL_SHA256),
             "plan-wrong-model": sign_plan(admin_key, "0" * 64)}
    info = {}
    for name, p in plans.items():
        write_private(SHARED_DIR / f"{name}.b64", (p["plan_b64"] + "\n").encode("ascii"), 0o644)
        view = p.get("plan") if isinstance(p.get("plan"), dict) else {}
        info[name] = {"plan_id": view.get("plan_id"), "plan_sha256": p.get("plan_sha256")}
    write_private(SHARED_DIR / "plans.json", json.dumps(info, indent=2).encode(), 0o644)
    print(f"init: CA and certificates for {HEAD_ID} ({head_ip()}) and {TAIL_ID} ({tail_ip()}), seeds, "
          f"trust files, {len(plans)} plans signed by {GATEWAY_ID}", flush=True)
    return 0


# ---- check ------------------------------------------------------------------------------------------
class Results:
    """Counts PASS/FAIL lines; the process exit code is 0 only when nothing failed."""

    def __init__(self) -> None:
        self.passed = 0
        self.failed = 0

    def check(self, name: str, ok: bool, detail: str = "") -> bool:
        if ok:
            self.passed += 1
            print(f"PASS {name}", flush=True)
        else:
            self.failed += 1
            print(f"FAIL {name}" + (f": {detail}" if detail else ""), flush=True)
        return ok


def sanitize(text: str) -> str:
    """Same filter as sanitize_model_output in stage_head.cpp: drop C0 controls except \\n and \\t, and DEL."""
    return "".join(c for c in text if not ((ord(c) < 0x20 and c not in "\n\t") or ord(c) == 0x7F))


def run_head(plan: Path, prompt_file: str, stdin: bytes | None = None) -> subprocess.CompletedProcess:
    """Run p2p_stage_head with the per-run files (argument list, no shell)."""
    args = ["p2p_stage_head", "--connect", f"{tail_ip()}:{TAIL_PORT}",
            "--ca", str(SHARED_DIR / "ca.pem"),
            "--cert", str(SECRETS_DIR / f"{HEAD_ID}.pem"), "--key", str(SECRETS_DIR / f"{HEAD_ID}.key"),
            "--peer-id", HEAD_ID, "--trust-domain", TRUST_DOMAIN,
            "--identity-seed", str(SECRETS_DIR / f"{HEAD_ID}.seed"),
            "--trust", str(SECRETS_DIR / "trust.txt"), "--trusted-gateway", GATEWAY_ID,
            "--plan", str(plan), "--model", str(MODELS_DIR / MODEL_FILE), "--model-sha256", MODEL_SHA256,
            "--prompt-file", prompt_file, "--max-new-tokens", str(NEW_TOKENS),
            "--recv-timeout-ms", "120000"]
    return subprocess.run(args, input=stdin, capture_output=True, timeout=900, check=False)


def wait_for_tail(timeout_s: int = 600) -> bool:
    """Wait until the tail accepts TCP connections (it listens only after hashing and loading its layers).

    The probe closes without a TLS handshake, so the tail logs one handshake_failed line for it.
    """
    deadline = time.monotonic() + timeout_s
    while time.monotonic() < deadline:
        try:
            with socket.create_connection((tail_ip(), TAIL_PORT), timeout=2):
                return True
        except OSError:
            time.sleep(2)
    return False


def check() -> int:
    """Head-side checks against the running tail; prints one PASS/FAIL line each and a summary."""
    os.umask(0o077)
    res = Results()
    if not res.check("tail is listening", wait_for_tail()):
        print(f"shard e2e: {res.passed} passed, {res.failed} failed", flush=True)
        return 1
    # SECURITY: the prompt goes through an owner-only file on tmpfs, never the command line (CWE-214).
    fd, prompt_path = tempfile.mkstemp(prefix="prompt-", dir="/tmp")
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write(PROMPT)

    # 1. A real session with plan-1.
    t0 = time.monotonic()
    r1 = run_head(SHARED_DIR / "plan-1.b64", prompt_path)
    took = time.monotonic() - t0
    out1 = r1.stdout.decode("utf-8", "replace")
    err1 = r1.stderr.decode("utf-8", "replace")
    res.check("head session with plan-1 exits 0", r1.returncode == 0, f"exit {r1.returncode}: {err1.strip()[-300:]}")
    text1 = out1[:-1] if out1.endswith("\n") else out1
    res.check("head printed generated text", bool(text1.strip()))
    m = re.search(r"done tokens=(\d+) hit_eos=(true|false) remote_steps=(\d+)", err1)
    res.check("head reports its token count", m is not None, err1.strip()[-200:])
    print(f"info: head output {text1!r} in {took:.1f} s", flush=True)
    if m:
        print(f"info: tokens={m.group(1)} hit_eos={m.group(2)} remote_steps={m.group(3)}", flush=True)
        res.check("every token came back from the tail", int(m.group(3)) >= int(m.group(1)) > 0)
    res.check("head stderr does not contain the prompt", PROMPT not in err1)

    # 2. Baseline: the same prompt through ordinary single-process llama.cpp (whole model).
    b = subprocess.run(["infer_cli", str(MODELS_DIR / MODEL_FILE), "cpu", PROMPT, str(NEW_TOKENS), MODEL_SHA256],
                       capture_output=True, timeout=900, check=False)
    bout = b.stdout.decode("utf-8", "replace")
    res.check("llama.cpp baseline exits 0", b.returncode == 0, b.stderr.decode("utf-8", "replace").strip()[-300:])
    base_text = bout.split("\n---\n", 1)[1] if "\n---\n" in bout else ""
    base_text = sanitize(base_text[:-1] if base_text.endswith("\n") else base_text)
    print(f"info: baseline output {base_text!r}", flush=True)
    res.check("sharded output equals the single-process baseline", text1 == base_text and bool(base_text),
              f"sharded {text1!r} vs baseline {base_text!r}")

    # 3. The same plan again: the tail's ledger refuses it and signs the reason (protocol-v0.2.md section 7),
    #    so the head exits 1 and names PlanReplay itself.
    r2 = run_head(SHARED_DIR / "plan-1.b64", prompt_path)
    err2 = r2.stderr.decode("utf-8", "replace")
    res.check("second use of plan-1 is refused (replay)", r2.returncode == 1 and not r2.stdout.strip(),
              f"exit {r2.returncode}")
    res.check("the head reports the tail's signed reason (PlanReplay)", "[PlanReplay]" in err2, err2.strip()[-200:])

    # 4. A tampered plan: refused by the head itself before any model or network work (exit 2).
    raw = bytearray(base64.b64decode((SHARED_DIR / "plan-2.b64").read_text(encoding="ascii").strip()))
    raw[60] ^= 0x01  # inside the signed model name (byte 60 of the canonical fields), so the signature breaks
    fd2, bad_plan = tempfile.mkstemp(prefix="plan-bad-", dir="/tmp")
    with os.fdopen(fd2, "w", encoding="ascii") as f:
        f.write(base64.b64encode(bytes(raw)).decode() + "\n")
    r3 = run_head(Path(bad_plan), prompt_path)
    err3 = r3.stderr.decode("utf-8", "replace")
    res.check("tampered plan is refused by the head", r3.returncode == 2 and "plan refused" in err3,
              f"exit {r3.returncode}: {err3.strip()[-200:]}")

    # 5. A correctly signed plan for another model: refused by the head (exit 2, ModelNotAllowed).
    r4 = run_head(SHARED_DIR / "plan-wrong-model.b64", prompt_path)
    err4 = r4.stderr.decode("utf-8", "replace")
    res.check("plan for another model is refused by the head", r4.returncode == 2 and "ModelNotAllowed" in err4,
              f"exit {r4.returncode}: {err4.strip()[-200:]}")

    # 6. A fresh plan with the prompt on stdin: the tail still serves after the refusals, same answer.
    r5 = run_head(SHARED_DIR / "plan-2.b64", "-", stdin=PROMPT.encode("utf-8"))
    out5 = r5.stdout.decode("utf-8", "replace")
    text5 = out5[:-1] if out5.endswith("\n") else out5
    res.check("plan-2 with the prompt on stdin exits 0", r5.returncode == 0,
              f"exit {r5.returncode}: {r5.stderr.decode('utf-8', 'replace').strip()[-300:]}")
    res.check("plan-2 output equals plan-1 output (deterministic)", text5 == text1, f"{text5!r} vs {text1!r}")

    for p in (prompt_path, bad_plan):
        Path(p).unlink(missing_ok=True)
    print(f"shard e2e: {res.passed} passed, {res.failed} failed", flush=True)
    return 0 if res.failed == 0 else 1


# ---- model-tests ------------------------------------------------------------------------------------
def model_tests() -> int:
    """Run the runtime's own real-model tests against the pinned model; a SKIPPED real test is a failure."""
    env = dict(os.environ, P2PGPU_TEST_MODEL=str(MODELS_DIR / MODEL_FILE), P2PGPU_TEST_MODEL_SHA256=MODEL_SHA256)
    failed = 0
    for exe in ("test_inference", "test_sharded"):
        # A fresh private working directory per test (the tests may write scratch files there).
        with tempfile.TemporaryDirectory(prefix=exe + "-") as work:
            r = subprocess.run([exe], cwd=work, env=env, capture_output=True, timeout=1800, check=False)
        out = (r.stdout + r.stderr).decode("utf-8", "replace")
        # Print the lines that show what ran (model results), not the whole log.
        for line in out.splitlines():
            if any(k in line for k in ("baseline", "sharded", "real", "SKIPPED", "FAIL", "passed", "layers=")):
                print(f"  {exe}: {line}", flush=True)
        skipped = "SKIPPED real" in out
        ok = r.returncode == 0 and not skipped
        failed += 0 if ok else 1
        print(("PASS " if ok else "FAIL ") + f"{exe} with the real model"
              + ("" if ok else f" (exit {r.returncode}{', real test skipped' if skipped else ''})"), flush=True)
    print(f"model tests: {2 - failed} passed, {failed} failed", flush=True)
    return 0 if failed == 0 else 1


def main(argv: list[str]) -> int:
    commands = {"fetch-model": fetch_model, "init": init, "check": check, "model-tests": model_tests}
    if len(argv) != 2 or argv[1] not in commands:
        print("usage: shard_e2e.py {" + ",".join(commands) + "}", file=sys.stderr)
        return 2
    return commands[argv[1]]()


if __name__ == "__main__":
    sys.exit(main(sys.argv))

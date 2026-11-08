#!/usr/bin/env python3
"""One cross-platform entry point for P2P-AI setup, tests and local stacks."""
from __future__ import annotations

import argparse
import getpass
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
import venv
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
VENV = ROOT / ".venv"


def venv_python() -> Path:
    return VENV / ("Scripts/python.exe" if os.name == "nt" else "bin/python")


def environment() -> dict:
    env = os.environ.copy()
    bindir = str(VENV / ("Scripts" if os.name == "nt" else "bin"))
    env["PATH"] = bindir + os.pathsep + env.get("PATH", "")
    env["VIRTUAL_ENV"] = str(VENV)
    return env


def secure_temp_file(path: Path) -> None:
    """Restrict per-run Compose secrets to the invoking user on every OS."""
    if os.name == "nt":
        icacls = shutil.which("icacls")
        if not icacls:
            raise RuntimeError("icacls is required to secure the temporary P2P secret file on Windows")
        result = subprocess.run(
            [icacls, str(path), "/inheritance:r", "/grant:r", f"{getpass.getuser()}:(F)"],
            capture_output=True, text=True, check=False)
        if result.returncode:
            raise RuntimeError("could not apply a private Windows ACL to the temporary P2P secret file: " +
                               (result.stderr.strip() or result.stdout.strip()))
    else:
        os.chmod(path, 0o600)


def compose_host_port(base: list[str], service: str, target_port: int, env: dict) -> int:
    result = subprocess.run(base + ["port", service, str(target_port)],
                            cwd=ROOT, env=env, capture_output=True, text=True, check=False)
    if result.returncode:
        raise RuntimeError(f"cannot discover published port for {service}:{target_port}: {result.stderr.strip()}")
    mapping = next((line.strip() for line in result.stdout.splitlines() if line.strip()), "")
    try:
        return int(mapping.rsplit(":", 1)[1])
    except (IndexError, ValueError) as exc:
        raise RuntimeError(f"unexpected Compose port mapping for {service}:{target_port}: {mapping!r}") from exc


def run(args: list[str], *, env=None, cwd=ROOT):
    print("\n$ " + " ".join(map(str, args)), flush=True)
    return subprocess.run(args, cwd=cwd, env=env, check=False).returncode


def shell_script(name: str) -> list[str]:
    if os.name == "nt":
        ps = shutil.which("pwsh") or shutil.which("powershell")
        if not ps:
            raise RuntimeError("PowerShell is required. Install PowerShell 7 or Windows PowerShell.")
        return [ps, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", str(ROOT / "scripts" / name)]
    bash = shutil.which("bash")
    if not bash:
        raise RuntimeError("bash is required")
    return [bash, str(ROOT / "scripts" / name.replace(".ps1", ".sh"))]


def setup(skip_toolchains: bool) -> int:
    if not skip_toolchains:
        script = "setup-toolchains.ps1" if os.name == "nt" else "setup-toolchains.sh"
        code = run(shell_script(script))
        if code:
            return code
    print("\n==> Creating isolated Python environment", flush=True)
    if not venv_python().exists():
        venv.EnvBuilder(with_pip=True).create(VENV)
    py = str(venv_python())
    requirements = [
        "P2P-AI-Gateways/Python/requirements.txt",
        "P2P-AI-Gateways/NodeBridge/requirements.txt",
        "P2P-AI-Nodes/Python/requirements.txt",
    ]
    for req in requirements:
        code = run([py, "-m", "pip", "install", "-r", str(ROOT / req)])
        if code:
            return code
    for folder in ["P2P-AI-Gateways/TypeScript", "P2P-AI-Nodes/TypeScript", "p2p-ai-model-network/web"]:
        print(f"\n==> Installing npm dependencies: {folder}", flush=True)
        lock = ROOT / folder / "package-lock.json"
        npm_args = ["npm", "ci"] if lock.exists() else ["npm", "install", "--no-package-lock"]
        code = run(npm_args, env=environment(), cwd=ROOT / folder)
        if code:
            return code
    print("\nSetup complete. Use: python scripts/p2p.py doctor|test|docker-node|docker-p2p|matrix|stack-up", flush=True)
    return doctor()


def doctor() -> int:
    checks = ["git", "go", "rustc", "cargo", "cmake", "ninja", "gcc", "g++", "node", "npm"]
    checks.append("mingw32-make" if os.name == "nt" else "make")
    missing = []
    print("P2P-AI development environment", flush=True)
    py_cmd = shutil.which("python") or shutil.which("python3")
    if py_cmd:
        print(f"OK       python: {py_cmd}")
    else:
        print("MISSING  python/python3")
        missing.append("python3")
    for name in checks:
        path = shutil.which(name)
        if not path:
            print(f"MISSING  {name}")
            missing.append(name)
        else:
            print(f"OK       {name}: {path}")
    py = venv_python()
    print(("OK       project venv: " if py.exists() else "MISSING  project venv: ") + str(py))
    if not py.exists():
        missing.append("project .venv (run setup)")
    docker = shutil.which("docker")
    if docker:
        result = subprocess.run([docker, "compose", "version"], capture_output=True, text=True)
        print(("OK       Docker Compose: " if result.returncode == 0 else "OPTIONAL  Docker Compose unavailable: ") +
              (result.stdout.strip() or result.stderr.strip()))
    else:
        print("OPTIONAL  Docker not found (needed for docker-node, docker-p2p and stack commands)")
    ollama = shutil.which("ollama")
    print(("OK       Ollama CLI: " + ollama) if ollama else "OPTIONAL  Ollama CLI not found (needed for live matrix unless using a remote URL)")
    return 1 if missing else 0


def test(e2e: bool) -> int:
    env = environment()
    if os.name == "nt":
        cmd = shell_script("test-all.ps1")
        if e2e:
            cmd.append("-E2e")
    else:
        cmd = shell_script("test-all.sh")
        if e2e:
            cmd.append("--e2e")
    return run(cmd, env=env)


# Node implementations with a deploy/Dockerfile.node.<lang> image (allow-list for --node-lang).
NODE_LANGS = ("python", "go", "rust", "typescript", "cpp")


def docker_node(keep: bool) -> int:
    """Run the fast deploy/compose.yml stack: Go gateway + Python node + test-only mock Ollama."""
    py = str(venv_python() if venv_python().exists() else Path(sys.executable))
    env_file = ROOT / "deploy/.env"
    if not env_file.exists():
        code = run([py, "deploy/generate_env.py"], env=environment())
        if code:
            return code
    base = ["docker", "compose", "-f", "deploy/compose.yml", "--env-file", str(env_file)]
    try:
        code = run(base + ["up", "--build", "--wait"])
        if code:
            return code
        return run(base + ["--profile", "test", "run", "--rm", "smoke"])
    finally:
        if not keep:
            run(base + ["--profile", "test", "down", "--volumes"])
        else:
            print("Stack left running. Stop it with: docker compose -f deploy/compose.yml --env-file deploy/.env --profile test down", flush=True)


def docker_p2p(model: str, keep: bool, node_lang: str = "python") -> int:
    """Run an isolated real-Ollama P2P path with per-run credentials, volumes and ports.

    Path under test: web/API -> gateway (built-in node attachment on :8090) -> p2p-node -> its own
    Ollama. ``node_lang`` picks the node image (deploy/Dockerfile.node.<lang>); it must be one of
    NODE_LANGS. Returns the first failing step's exit code, 0 when every stage passes.
    """
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}", model):
        print("Invalid model name. Use an Ollama model tag without shell characters.", file=sys.stderr)
        return 2
    # SECURITY: allow-list; the value becomes part of a Dockerfile path (CWE-22, CWE-73).
    if node_lang not in NODE_LANGS:
        print("Invalid node language. Use one of: " + ", ".join(NODE_LANGS), file=sys.stderr)
        return 2

    project = "p2p-ai-p2p-" + secrets.token_hex(6)
    fd, env_name = tempfile.mkstemp(prefix=project + "-", suffix=".env")
    env_file = Path(env_name)
    admin_key = secrets.token_urlsafe(32)
    enroll_token = secrets.token_urlsafe(32)
    signing_key = secrets.token_urlsafe(32)
    web_admin_email = "p2p-smoke-" + secrets.token_hex(6) + "@example.test"
    web_admin_password = secrets.token_urlsafe(32)
    try:
        # Restrict access before any secret bytes are written (especially important
        # on Windows, where tempfile creation alone does not guarantee a private ACL).
        secure_temp_file(env_file)
        with os.fdopen(fd, "w", encoding="ascii") as secret_file:
            secret_file.write(
                "GATEWAY_ADMIN_KEY=" + admin_key + "\n"
                "GATEWAY_ENROLL_TOKEN=" + enroll_token + "\n"
                "GATEWAY_SIGNING_KEY=" + signing_key + "\n"
                "WEB_ADMIN_EMAIL=" + web_admin_email + "\n"
                "WEB_ADMIN_PASSWORD=" + web_admin_password + "\n"
            )
    except Exception:
        try:
            env_file.unlink(missing_ok=True)
        finally:
            raise

    env = os.environ.copy()
    # Do not let ambient credentials, external Redis, web keys or image overrides
    # leak into or alter this disposable integration environment.
    for key in (
        "GATEWAY_ADMIN_KEY", "GATEWAY_ENROLL_TOKEN", "GATEWAY_SIGNING_KEY",
        "WEB_ADMIN_EMAIL", "WEB_ADMIN_PASSWORD",
        "P2P_GATEWAY_IMAGE", "P2P_WEB_IMAGE", "P2P_NODE_IMAGE",
        "P2P_INGRESS_IMAGE", "P2P_RUNTIME_TEST_IMAGE", "NODE_LANG",
        "COMPOSE_FILE", "COMPOSE_PROFILES", "COMPOSE_ENV_FILES",
    ):
        env.pop(key, None)
    # Explicitly disable every optional path that could create a hidden route/state dependency.
    env.update({
        "GATEWAY_OLLAMA_URL": "",
        "GATEWAY_REDIS_URL": "",
        "GATEWAY_METRICS_TOKEN": "",
        "WEB_GATEWAY_API_KEY": "",
    })
    # Empty host-port values ask Compose/Docker to allocate ephemeral loopback ports.
    # This avoids the bind-close-rebind race from probing free ports in advance.
    env.update({"GATEWAY_LANG": "go", "GATEWAY_OLLAMA_URL": "", "NODE_LANG": node_lang,
                "OLLAMA_MODEL": model, "P2P_NODE_MAX_CPU_UTIL_PCT": "100",
                "P2P_GATEWAY_HOST_PORT": "", "P2P_WEB_HOST_PORT": ""})
    print(f"Isolated P2P Docker project: {project} (node language: {node_lang})", flush=True)

    base = ["docker", "compose", "-p", project, "-f",
            str(ROOT / "docker-compose.yml"), "--env-file", str(env_file)]
    try:
        code = run(base + ["--profile", "p2p-node", "config", "--quiet"], env=env)
        if code:
            return code
        code = run(base + ["--profile", "p2p-node", "--profile", "direct-ollama",
                           "up", "--no-deps", "--build", "--wait", "--wait-timeout", "120", "-d",
                           "gateway", "web", "ollama", "p2p-ollama"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "p2p-ollama"], env=env)
            return code
        code = run(base + ["--profile", "p2p-node", "run", "--rm", "p2p-model-init"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "p2p-ollama"], env=env)
            return code
        code = run(base + ["--profile", "p2p-node", "up", "--no-deps", "--wait",
                           "--wait-timeout", "90", "-d", "gateway", "web"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web"], env=env)
            return code
        # The gateway has written its public node key (it is healthy); start the node, which
        # attaches to the gateway's node port, and the host-facing ingress.
        code = run(base + ["--profile", "p2p-node", "up", "--no-deps", "--build", "--wait",
                           "--wait-timeout", "180", "-d", "p2p-node", "ingress"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
            return code

        # The smoke image (deploy/Dockerfile.node: Python, smoke.py) also runs the network
        # checker's probes inside the node's network namespace, because the go, rust and cpp node
        # images have no Python. Build it now so a stale local image is never used.
        code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test", "build", "p2p-smoke"], env=env)
        if code:
            return code

        env["P2P_GATEWAY_HOST_PORT"] = str(compose_host_port(base, "ingress", 8080, env))
        env["P2P_WEB_HOST_PORT"] = str(compose_host_port(base, "ingress", 3000, env))
        print(f"Gateway: http://127.0.0.1:{env['P2P_GATEWAY_HOST_PORT']}", flush=True)
        print(f"Web:     http://127.0.0.1:{env['P2P_WEB_HOST_PORT']}", flush=True)

        py = str(venv_python() if venv_python().exists() else Path(sys.executable))
        code = run([py, str(ROOT / "scripts/p2p-network-check.py"),
                    "--project", project, "--env-file", str(env_file)], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
            return code
        code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test",
                           "run", "--no-deps", "--rm", "p2p-smoke"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
            return code

        # Use the same authenticated web-server smoke for the success and outage paths.
        # It exercises login/session/CSRF and /api/chat through the P2P-only gateway.
        def web_smoke(expect_unavailable: bool = False) -> int:
            smoke_env = env.copy()
            smoke_env.update({
                "COMPOSE_PROJECT_NAME": project,
                "GATEWAY_ADMIN_KEY": admin_key,
                "WEB_ADMIN_EMAIL": web_admin_email,
                "WEB_ADMIN_PASSWORD": web_admin_password,
                "COMPOSE_FILE": str(ROOT / "docker-compose.yml"),
            })
            command = [
                py, str(ROOT / "scripts/compose-smoke.py"),
                "--gateway", "http://127.0.0.1:" + env["P2P_GATEWAY_HOST_PORT"],
                "--web", "http://127.0.0.1:" + env["P2P_WEB_HOST_PORT"],
                "--model", model,
                "--compose-file", str(ROOT / "docker-compose.yml"),
                "--compose-env-file", str(env_file),
                "--timeout", "240",
            ]
            if expect_unavailable:
                command.append("--expect-unavailable")
            return run(command, env=smoke_env)

        code = web_smoke()
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
            return code

        # The web smoke restarts the gateway; confirm the peer has re-registered and
        # all forbidden Ollama routes remain blocked afterward.
        code = run([py, str(ROOT / "scripts/p2p-network-check.py"),
                    "--project", project, "--env-file", str(env_file)], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
            return code

        # Negative 1: remove the only P2P worker. The gateway must return 5xx,
        # not route to either Ollama service or synthesize a response.
        code = run(base + ["stop", "p2p-node"], env=env)
        if code:
            return code
        code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test",
                           "run", "--no-deps", "--rm", "-e", "SMOKE_EXPECT_UNAVAILABLE=1",
                           "-e", "SMOKE_EXPECT_NODE_OFFLINE=1", "p2p-smoke"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "p2p-node",
                        "ollama", "p2p-ollama"], env=env)
            return code
        code = web_smoke(expect_unavailable=True)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama"], env=env)
            return code
        code = run(base + ["--profile", "p2p-node", "up", "--no-deps", "--wait",
                           "--wait-timeout", "90", "-d", "p2p-node"], env=env)
        if code:
            return code
        code = run([py, str(ROOT / "scripts/p2p-network-check.py"),
                    "--project", project, "--env-file", str(env_file)], env=env)
        if code:
            return code

        # Negative 2: keep the peer online but stop its provider Ollama. Inference
        # must fail closed instead of being handled by the gateway or legacy canary.
        code = run(base + ["stop", "p2p-ollama"], env=env)
        if code:
            return code
        code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test",
                           "run", "--no-deps", "--rm", "-e", "SMOKE_EXPECT_UNAVAILABLE=1",
                           "p2p-smoke"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "p2p-node",
                        "ollama", "p2p-ollama"], env=env)
            return code
        code = web_smoke(expect_unavailable=True)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama"], env=env)
            return code
        code = run(base + ["--profile", "p2p-node", "up", "--no-deps", "--wait",
                           "--wait-timeout", "120", "-d", "p2p-ollama"], env=env)
        if code:
            return code
        code = run(base + ["restart", "p2p-node"], env=env)
        if code:
            return code
        code = run([py, str(ROOT / "scripts/p2p-network-check.py"),
                    "--project", project, "--env-file", str(env_file)], env=env)
        if code:
            return code

        # Recovery: after restoring the provider, inference must work again.
        code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test",
                           "run", "--no-deps", "--rm", "p2p-smoke"], env=env)
        if code:
            run(base + ["logs", "--tail=100", "gateway", "web", "p2p-node",
                        "ollama", "p2p-ollama", "ingress"], env=env)
        return code
    finally:
        if not keep:
            cleanup_code = run(base + ["--profile", "p2p-node", "--profile", "p2p-test",
                                       "--profile", "direct-ollama",
                                       "down", "--volumes", "--remove-orphans"], env=env)
            if cleanup_code == 0:
                env_file.unlink(missing_ok=True)
            else:
                # Do not discard the only per-run credentials/config needed to tear
                # down an orphaned project. Preserve the owner-only env file and
                # print a deterministic recovery command instead.
                print("WARNING: Docker cleanup failed; private env file retained:", file=sys.stderr, flush=True)
                print(str(env_file), file=sys.stderr, flush=True)
                print("Retry:", file=sys.stderr, flush=True)
                print("docker compose -p " + project + " -f docker-compose.yml --env-file " +
                      str(env_file) + " --profile p2p-node --profile p2p-test --profile direct-ollama down --volumes --remove-orphans",
                      file=sys.stderr, flush=True)
        else:
            print("P2P Docker stack left running. Credentials are in the private temp env file:", flush=True)
            print(str(env_file), flush=True)
            print("Stop it with:", flush=True)
            print("docker compose -p " + project + " -f docker-compose.yml --env-file " +
                  str(env_file) + " --profile p2p-node --profile p2p-test --profile direct-ollama down --volumes --remove-orphans",
                  flush=True)


SHARD_COMPOSE = ROOT / "deploy/sharded/compose.yml"
# Model cache shared by every docker-sharded run (deploy/sharded/compose.yml declares it external).
SHARD_MODEL_VOLUME = "p2p-ai-shard-models"


def compose_logs(base: list[str], service: str, env: dict) -> str:
    """Return a service's logs as text (empty on error). Used to check the stages' audit lines."""
    r = subprocess.run(base + ["logs", "--no-color", service], cwd=ROOT, env=env,
                       capture_output=True, text=True, encoding="utf-8", errors="replace", check=False)
    return r.stdout if r.returncode == 0 else ""


def docker_sharded(keep: bool, net_prefix: str) -> int:
    """Run the two-container sharded inference test with a real model (deploy/sharded/compose.yml).

    Path under test: the Go gateway signs execution plans; p2p_stage_head (stage 0) and p2p_stage_worker
    (stage 1) run in separate containers on an internal network and talk over mutual TLS with the pinned
    Qwen2.5-0.5B-Instruct Q4_0 model. ``net_prefix`` is the first three octets of that network's /24.
    Returns 0 when every step passes, the failing step's exit code otherwise, 2 for bad arguments.

    Security: the gateway admin key is random per run and kept in an owner-only temporary env file
    (secure_temp_file) that is deleted after cleanup; every Docker call is an argument list (no shell).
    """
    m = re.fullmatch(r"(\d{1,3})\.(\d{1,3})\.(\d{1,3})", net_prefix)
    # SECURITY: allow-list; the value becomes container addresses and a certificate SAN (CWE-20).
    if not m or any(int(x) > 255 for x in m.groups()):
        print("Invalid --net-prefix. Use three IPv4 octets, for example 10.213.77.", file=sys.stderr)
        return 2
    project = "p2p-ai-shard-" + secrets.token_hex(6)
    fd, env_name = tempfile.mkstemp(prefix=project + "-", suffix=".env")
    env_file = Path(env_name)
    try:
        secure_temp_file(env_file)  # private before any secret is written
        with os.fdopen(fd, "w", encoding="ascii") as secret_file:
            secret_file.write("SHARD_ADMIN_KEY=" + secrets.token_urlsafe(32) + "\n"
                              "SHARD_NET_PREFIX=" + net_prefix + "\n")
    except Exception:
        try:
            env_file.unlink(missing_ok=True)
        finally:
            raise
    env = os.environ.copy()
    # The env file must win: drop ambient values that Compose would otherwise prefer.
    for key in ("SHARD_ADMIN_KEY", "SHARD_NET_PREFIX", "COMPOSE_FILE", "COMPOSE_PROFILES", "COMPOSE_ENV_FILES"):
        env.pop(key, None)
    base = ["docker", "compose", "-p", project, "-f", str(SHARD_COMPOSE), "--env-file", str(env_file)]
    profiles = ["--profile", "init", "--profile", "test"]
    print(f"Isolated sharded-inference Docker project: {project} (network {net_prefix}.0/24)", flush=True)
    try:
        code = run(base + profiles + ["config", "--quiet"], env=env)
        if code:
            return code
        code = run(["docker", "volume", "create", SHARD_MODEL_VOLUME], env=env)
        if code:
            return code
        # Builds llama.cpp and runs the runtime's ctest inside the image build (slow the first time).
        code = run(base + profiles + ["build"], env=env)
        if code:
            return code
        code = run(base + profiles + ["run", "--rm", "model-init"], env=env)
        if code:
            return code
        code = run(base + ["up", "-d", "--wait", "--wait-timeout", "120", "gateway"], env=env)
        if code:
            run(base + ["logs", "--tail=50", "gateway"], env=env)
            return code
        code = run(base + profiles + ["run", "--rm", "shard-init"], env=env)
        if code:
            return code
        code = run(base + ["up", "-d", "--no-deps", "tail"], env=env)
        if code:
            return code
        # The tail hashes the model and loads its layers before it listens.
        deadline = time.monotonic() + 600
        while "event=listening" not in compose_logs(base, "tail", env):
            exited = subprocess.run(base + ["ps", "-a", "-q", "--status", "exited", "tail"], cwd=ROOT, env=env,
                                    capture_output=True, text=True, check=False).stdout.strip()
            if exited or time.monotonic() > deadline:
                print("The tail worker did not start listening.", file=sys.stderr, flush=True)
                run(base + ["logs", "--tail=50", "tail"], env=env)
                return 1
            time.sleep(3)
        head_code = run(base + profiles + ["run", "--rm", "--no-deps", "head-check"], env=env)
        tests_code = run(base + profiles + ["run", "--rm", "model-tests"], env=env)

        # The tail's and the gateway's audit lines must agree with what the head saw.
        tail_log = compose_logs(base, "tail", env)
        gateway_log = compose_logs(base, "gateway", env)
        checks = {
            "tail served exactly two sessions": tail_log.count("event=session_ok") == 2,
            "tail refused the replayed plan (PlanReplay)": "code=PlanReplay" in tail_log,
            "tail logged no prompt text": "The capital of France" not in tail_log,
            "gateway logged three signed plans": gateway_log.count('"plan signed"') == 3,
        }
        for name, ok in checks.items():
            print(("PASS " if ok else "FAIL ") + name, flush=True)
        failed = [n for n, ok in checks.items() if not ok]
        if head_code or tests_code or failed:
            run(base + ["logs", "--tail=40", "tail"], env=env)
            print(f"SHARDED E2E: FAIL (head checks exit {head_code}, model tests exit {tests_code}, "
                  f"{len(failed)} log checks failed)", flush=True)
            return head_code or tests_code or 1
        print("SHARDED E2E: PASS", flush=True)
        return 0
    finally:
        down = base + profiles + ["down", "--volumes", "--remove-orphans"]
        if not keep:
            # Removes the project's volumes (keys, plans, ledger); the external model cache stays.
            if run(down, env=env) == 0:
                env_file.unlink(missing_ok=True)
            else:
                print("WARNING: Docker cleanup failed; private env file retained:", file=sys.stderr, flush=True)
                print(str(env_file), file=sys.stderr, flush=True)
                print("Retry: " + " ".join(down), file=sys.stderr, flush=True)
        else:
            print("Sharded stack left running. Stop it with:", flush=True)
            print(" ".join(down), flush=True)
            print(f"The model cache volume {SHARD_MODEL_VOLUME} is kept; remove it with: docker volume rm {SHARD_MODEL_VOLUME}",
                  flush=True)


def stack(action: str) -> int:
    script = "dev-stack.ps1" if os.name == "nt" else "dev-stack.sh"
    cmd = shell_script(script)
    if action == "down":
        cmd.append("down")
    return run(cmd, env=environment())


def main() -> int:
    if sys.version_info < (3, 10):
        print("Python 3.10+ is required. Install it with the platform setup script, then rerun this command.", file=sys.stderr)
        return 2
    ap = argparse.ArgumentParser(description=__doc__)
    sub = ap.add_subparsers(dest="command", required=True)
    s = sub.add_parser("setup", help="install toolchains and isolated project dependencies")
    s.add_argument("--skip-toolchains", action="store_true", help="only create the venv and install project dependencies")
    sub.add_parser("doctor", help="check installed development tools")
    t = sub.add_parser("test", help="run all unit/build checks")
    t.add_argument("--e2e", action="store_true", help="also run the live Ollama node matrix")
    d = sub.add_parser("docker-node", help="run the Docker Go gateway + Python node smoke stack (mock Ollama)")
    d.add_argument("--keep", action="store_true", help="leave the containers and volumes running after the smoke test")
    dp = sub.add_parser("docker-p2p", help="run the real Ollama + Go gateway + node Docker integration")
    dp.add_argument("--model", default="llama3.2:1b")
    dp.add_argument("--keep", action="store_true", help="leave the containers and volumes running after the smoke test")
    dp.add_argument("--node-lang", default="python", choices=NODE_LANGS,
                    help="node implementation to run (default: python)")
    ds = sub.add_parser("docker-sharded",
                        help="run the two-container sharded inference test (gateway-signed plan, real model, mTLS)")
    ds.add_argument("--keep", action="store_true", help="leave the containers and volumes running after the test")
    ds.add_argument("--net-prefix", default="10.213.77",
                    help="first three octets of the test network's /24 (default: 10.213.77)")
    m = sub.add_parser("matrix", help="run live Go gateway x node-language matrix against host Ollama")
    m.add_argument("--gateways", default="go", help="go,python,rust,ts or all")
    m.add_argument("--nodes", default="all", help="python,ts,go,rust,cpp or all")
    m.add_argument("--model", default="granite4:3b")
    m.add_argument("--ollama-url", default=os.environ.get("OLLAMA_HOST", "http://127.0.0.1:11434"))
    sub.add_parser("stack-up", help="start the root web + Go gateway + Ollama development stack")
    sub.add_parser("stack-down", help="stop the root development stack")
    a = ap.parse_args()
    try:
        if a.command == "setup":
            return setup(a.skip_toolchains)
        if a.command == "doctor":
            return doctor()
        if a.command == "test":
            return test(a.e2e)
        if a.command == "docker-node":
            return docker_node(a.keep)
        if a.command == "docker-p2p":
            return docker_p2p(a.model, a.keep, a.node_lang)
        if a.command == "docker-sharded":
            return docker_sharded(a.keep, a.net_prefix)
        if a.command == "matrix":
            py = str(venv_python() if venv_python().exists() else Path(sys.executable))
            cmd = [py, str(ROOT / "scripts/e2e-matrix.py"), "--gateways", a.gateways,
                   "--nodes", a.nodes, "--model", a.model, "--ollama-url", a.ollama_url]
            return run(cmd, env=environment())
        if a.command == "stack-up":
            return stack("up")
        if a.command == "stack-down":
            return stack("down")
    except (OSError, RuntimeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2
    return 2


if __name__ == "__main__":
    raise SystemExit(main())

"""Gateway configuration (see ../../SPEC.md section 1).

Inputs: environment variables prefixed GATEWAY_. Trust boundary: operator-controlled, but still validated
(SECURITY: fail closed on weak/missing secrets, CWE-798/CWE-1188).
"""
from __future__ import annotations

import hmac
import json
import ipaddress
import os
from dataclasses import dataclass, field
from typing import Dict, List, Mapping, Optional, Tuple

from .model_catalog import CatalogError, ModelCatalog, load_model_catalog


class ConfigError(ValueError):
    pass


SECRET_FILE_VARS = ("ADMIN_KEY", "ENROLL_TOKEN", "SIGNING_KEY", "METRICS_TOKEN")
MAX_SECRET_FILE_BYTES = 4096


def with_secret_files(e: Mapping[str, str]) -> Dict[str, str]:
    """Returns a copy of ``e`` where GATEWAY_<NAME>_FILE supplies GATEWAY_<NAME> for the secret settings.

    Security: secrets in files (Compose/Kubernetes secrets) stay out of `docker inspect` and
    /proc/<pid>/environ (CWE-526, ASVS V2.10.4). Both forms set is an error (no silent precedence); the file
    must be a regular, non-empty file of at most 4 KiB (CWE-400); errors never include the content (CWE-209).
    """
    out = dict(e)
    for n in SECRET_FILE_VARS:
        path = (e.get("GATEWAY_" + n + "_FILE") or "").strip()
        if not path:
            continue
        if e.get("GATEWAY_" + n):
            raise ConfigError(f"set only one of GATEWAY_{n} and GATEWAY_{n}_FILE")
        try:
            if not os.path.isfile(path) or os.path.getsize(path) > MAX_SECRET_FILE_BYTES:
                raise OSError
            with open(path, "r", encoding="utf-8") as fh:
                v = fh.read()
        except (OSError, UnicodeDecodeError):
            raise ConfigError(f"GATEWAY_{n}_FILE must name a readable regular file of at most {MAX_SECRET_FILE_BYTES} bytes") from None
        v = v[:-1] if v.endswith("\n") else v
        v = v[:-1] if v.endswith("\r") else v
        if not v:
            raise ConfigError(f"GATEWAY_{n}_FILE is empty")
        out["GATEWAY_" + n] = v
    return out


def _access_log(v: str) -> bool:
    """GATEWAY_ACCESS_LOG: only an explicit true/false is accepted (turning audit lines off must be deliberate)."""
    v = v.strip().lower()
    if v not in ("true", "false"):
        raise ConfigError("GATEWAY_ACCESS_LOG must be true or false")
    return v == "true"


def _b(v: str, d: bool) -> bool:
    if v == "":
        return d
    return v.strip().lower() in ("1", "true", "yes", "on")


def parse_clusters(spec: str, apex_override: Optional[int] = None) -> List[Tuple[str, int]]:
    out: List[Tuple[str, int]] = []
    for part in spec.split(","):
        part = part.strip()
        if not part:
            continue
        name, _, vram = part.partition(":")
        name = name.strip()
        if not name or not name.replace("-", "").replace("_", "").isalnum():
            raise ConfigError(f"invalid cluster name {name!r}")
        try:
            out.append((name, int(vram or 0)))
        except ValueError as e:
            raise ConfigError(f"invalid cluster vram in {part!r}") from e
    if not out:
        raise ConfigError("at least one cluster is required")
    if apex_override is not None:
        out[-1] = (out[-1][0], apex_override)
    for i in range(1, len(out)):
        if out[i][1] <= out[i - 1][1]:
            raise ConfigError("cluster min_vram_gb must be strictly ascending")
    if len({n for n, _ in out}) != len(out) or any(n == "distributed" for n, _ in out):
        raise ConfigError("cluster names must be unique and not 'distributed'")
    return out


@dataclass
class Config:
    listen: str = "127.0.0.1:8080"
    admin_key: str = ""
    enroll_token: str = ""
    ollama_url: str = ""
    local_vram_gb: int = 24
    clusters: List[Tuple[str, int]] = field(default_factory=lambda: [("edge", 0), ("mid", 16), ("apex", 64)])
    distributed_models: List[str] = field(default_factory=list)
    routing_mode: str = "climb"
    signing_key: str = ""
    max_body_bytes: int = 4194304
    max_output_tokens: int = 4096  # default and cap for generated tokens per request (options.cap_output, CWE-770)
    ip_rate_rps: float = 20
    ip_rate_burst: int = 40
    key_rate_rps: float = 5
    key_rate_burst: int = 10
    max_concurrent_per_key: int = 4
    max_concurrent_global: int = 256
    auth_fail_limit: int = 10
    default_monthly_tokens: int = 1000000
    heartbeat_timeout_sec: int = 30
    rebalance_interval_sec: int = 15
    node_timeout_sec: int = 300
    compress_min_bytes: int = 1024
    context_budget_tokens: int = 32768
    allow_private_nodes: bool = True
    model_vram_gb: Dict[str, float] = field(default_factory=dict)
    state_file: str = ""
    # GATEWAY_ADMIN_ALLOW_CIDRS: only these client addresses may use admin API paths (admin_observe.py).
    admin_allow_cidrs: List[str] = field(default_factory=list)
    # GATEWAY_ADMIN_HISTORY_FILE keeps the admin usage history and audit trail across restarts; _DAYS is the audit retention.
    admin_history_file: str = ""
    admin_history_days: int = 30
    tls_cert: str = ""
    tls_key: str = ""
    allow_insecure_http: bool = False
    # Bearer token for GET /metrics (secret, from a secrets manager). Empty: the endpoint does not exist (404).
    metrics_token: str = ""
    # GATEWAY_LOG_FORMAT: "text" (default) or "json" (one object per line); GATEWAY_ACCESS_LOG: one line per request.
    log_format: str = "text"
    access_log: bool = True
    # GATEWAY_NODE_TRUST: level of every node that enrolls with the shared token (trusted or public, never private).
    node_trust: str = "trusted"
    # GATEWAY_DEFAULT_MIN_TRUST: lowest node level a key may use when its admin did not set min_trust.
    default_min_trust: str = "trusted"
    # GATEWAY_MODEL_CATALOG_FILE: the operator's model allow-list with pinned digests (model_catalog.py). Empty: off.
    model_catalog_file: str = ""
    # GATEWAY_MODEL_AUTO_PROVISION: Go gateway only (needs attached nodes); validate() refuses true here.
    model_auto_provision: bool = False
    # The loaded catalog (from_env loads it, so a bad file is a configuration error at start-up); not an env var.
    model_catalog: Optional[ModelCatalog] = None

    @staticmethod
    def from_env(env: Optional[Mapping[str, str]] = None) -> "Config":
        e = with_secret_files(os.environ if env is None else env)
        g = lambda k, d="": e.get("GATEWAY_" + k, d)
        apex = g("APEX_MIN_VRAM_GB")
        try:
            c = Config(
                listen=g("LISTEN", "127.0.0.1:8080"),
                admin_key=g("ADMIN_KEY"),
                enroll_token=g("ENROLL_TOKEN"),
                ollama_url=g("OLLAMA_URL").rstrip("/"),
                local_vram_gb=int(g("LOCAL_VRAM_GB", "24")),
                clusters=parse_clusters(g("CLUSTERS", "edge:0,mid:16,apex:64"), int(apex) if apex else None),
                distributed_models=[m.strip() for m in g("DISTRIBUTED_MODELS").split(",") if m.strip()],
                routing_mode=g("ROUTING_MODE", "climb"),
                signing_key=g("SIGNING_KEY"),
                max_body_bytes=int(g("MAX_BODY_BYTES", "4194304")),
                max_output_tokens=int(g("MAX_OUTPUT_TOKENS", "4096")),
                ip_rate_rps=float(g("IP_RATE_RPS", "20")),
                ip_rate_burst=int(g("IP_RATE_BURST", "40")),
                key_rate_rps=float(g("KEY_RATE_RPS", "5")),
                key_rate_burst=int(g("KEY_RATE_BURST", "10")),
                max_concurrent_per_key=int(g("MAX_CONCURRENT_PER_KEY", "4")),
                max_concurrent_global=int(g("MAX_CONCURRENT_GLOBAL", "256")),
                auth_fail_limit=int(g("AUTH_FAIL_LIMIT", "10")),
                default_monthly_tokens=int(g("DEFAULT_MONTHLY_TOKENS", "1000000")),
                heartbeat_timeout_sec=int(g("HEARTBEAT_TIMEOUT_SEC", "30")),
                rebalance_interval_sec=int(g("REBALANCE_INTERVAL_SEC", "15")),
                node_timeout_sec=int(g("NODE_TIMEOUT_SEC", "300")),
                compress_min_bytes=int(g("COMPRESS_MIN_BYTES", "1024")),
                context_budget_tokens=int(g("CONTEXT_BUDGET_TOKENS", "32768")),
                allow_private_nodes=_b(g("ALLOW_PRIVATE_NODES"), True),
                model_vram_gb={k: float(v) for k, v in json.loads(g("MODEL_VRAM_GB") or "{}").items()},
                state_file=g("STATE_FILE"),
                admin_allow_cidrs=[x.strip() for x in g("ADMIN_ALLOW_CIDRS").split(",") if x.strip()],
                admin_history_file=g("ADMIN_HISTORY_FILE"),
                admin_history_days=int(g("ADMIN_HISTORY_DAYS", "30")),
                tls_cert=g("TLS_CERT"),
                tls_key=g("TLS_KEY"),
                allow_insecure_http=_b(g("ALLOW_INSECURE_HTTP"), False),
                metrics_token=g("METRICS_TOKEN"),
                log_format=g("LOG_FORMAT", "text").strip().lower(),
                access_log=_access_log(g("ACCESS_LOG", "true")),
                # Checked in validate(); an unknown value stops start-up (fail closed, CWE-20).
                node_trust=g("NODE_TRUST", "trusted"),
                default_min_trust=g("DEFAULT_MIN_TRUST", "trusted"),
                model_catalog_file=g("MODEL_CATALOG_FILE"),
                model_auto_provision=_b(g("MODEL_AUTO_PROVISION"), False),
            )
        except (ValueError, json.JSONDecodeError) as ex:
            raise ConfigError(str(ex)) from ex
        c.validate()
        # SECURITY: an unreadable, unsafe or invalid catalog stops start-up instead of serving without the allow-list
        # (fail closed, CWE-636). The message names the problem, never file content (CWE-117).
        try:
            c.model_catalog = load_model_catalog(c.model_catalog_file)
        except CatalogError as ex:
            raise ConfigError(f"GATEWAY_MODEL_CATALOG_FILE: {ex}") from None
        return c

    def validate(self) -> None:
        from .admin_observe import parse_admin_allow
        parse_admin_allow(self.admin_allow_cidrs)  # raises ConfigError on a bad entry
        if not 1 <= self.admin_history_days <= 90:
            raise ConfigError("GATEWAY_ADMIN_HISTORY_DAYS must be 1..90")
        if self.log_format not in ("text", "json"):
            raise ConfigError("GATEWAY_LOG_FORMAT must be text or json")
        # SECURITY: refuse to start with a missing/weak admin secret (CWE-798, ASVS V2.10)
        if len(self.admin_key) < 16:
            raise ConfigError("GATEWAY_ADMIN_KEY is required and must be at least 16 characters")
        if self.enroll_token and len(self.enroll_token) < 16:
            raise ConfigError("GATEWAY_ENROLL_TOKEN must be at least 16 characters")
        # SECURITY: the scrape token is its own least-privilege credential (NIST AC-6): long enough to resist
        # guessing and never equal to a secret that can do more (same rule as the Go gateway).
        if self.metrics_token and len(self.metrics_token) < 16:
            raise ConfigError("GATEWAY_METRICS_TOKEN must be at least 16 characters")
        if self.metrics_token and (hmac.compare_digest(self.metrics_token.encode(), self.admin_key.encode()) or
                                   (self.enroll_token and hmac.compare_digest(self.metrics_token.encode(), self.enroll_token.encode()))):
            raise ConfigError("GATEWAY_METRICS_TOKEN must differ from GATEWAY_ADMIN_KEY and GATEWAY_ENROLL_TOKEN")
        if self.routing_mode not in ("climb", "tiered"):
            raise ConfigError("GATEWAY_ROUTING_MODE must be climb or tiered")
        # SECURITY: anyone holding the shared enrollment token would get this level, so it can never be private; an
        # admin raises single nodes instead (docs/public-network.md 2.2, CWE-807, NIST AC-6).
        if self.node_trust not in ("trusted", "public"):
            raise ConfigError("GATEWAY_NODE_TRUST must be trusted or public")
        if self.default_min_trust not in ("private", "trusted", "public"):
            raise ConfigError("GATEWAY_DEFAULT_MIN_TRUST must be private, trusted or public")
        # Auto-provisioning sends signed load_model commands to attached NODE-SPEC nodes; this gateway has none, so the
        # setting is refused rather than silently ignored (docs/features/model-catalog.md).
        if self.model_auto_provision:
            raise ConfigError("GATEWAY_MODEL_AUTO_PROVISION needs attached nodes, which only the Go gateway has")
        if not (1 <= len(self.clusters) <= 16):
            raise ConfigError("cluster count must be 1..16")
        if self.max_body_bytes < 1024:
            raise ConfigError("GATEWAY_MAX_BODY_BYTES too small")
        if not 1 <= self.max_output_tokens <= 1_000_000:
            raise ConfigError("GATEWAY_MAX_OUTPUT_TOKENS must be 1..1000000")
        if bool(self.tls_cert) != bool(self.tls_key):
            raise ConfigError("TLS_CERT and TLS_KEY must be set together")
        if not self.tls_cert and not self.allow_insecure_http and not _is_loopback_listen(self.listen):
            raise ConfigError("public non-loopback HTTP is disabled; configure TLS_CERT/TLS_KEY or explicitly set GATEWAY_ALLOW_INSECURE_HTTP=true for development")


def _is_loopback_listen(listen: str) -> bool:
    """Return whether a bind target is unambiguously loopback; unknown hosts fail closed."""
    host, sep, _ = listen.rpartition(":")
    if not sep or not host:
        return False
    host = host[1:-1] if host.startswith("[") and host.endswith("]") else host
    if host.lower() == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False

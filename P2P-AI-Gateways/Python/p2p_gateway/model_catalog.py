"""The operator's model allow-list: model identity by SHA-256 digest (port of the Go gateway's models_catalog.go).

Purpose: a model tag ("llama3.2:1b") is only a display name. Whoever controls a node, or a registry account, can put
other weights behind the same tag. With GATEWAY_MODEL_CATALOG_FILE the operator lists every model this gateway may
serve, pins each to one content digest, and names the registry hosts models may come from. Then:
  - a model that is not in the catalog answers 404 model_not_found on every route (chat, completions, embeddings,
    the model lists, /api/show, /api/pull);
  - a catalog model is routed only to a node that proves it holds exactly the pinned digest. In this gateway that
    is the operator's own local Ollama (GATEWAY_OLLAMA_URL), whose /api/tags reports digests. HTTP-registered nodes
    report names only and distributed workers get no signed execution plan here, so under a catalog they serve no
    catalog model (deny by default; the Go gateway's attached nodes and signed plans can prove a digest);
  - the admin /api/pull pulls only catalog models and always checks the pinned digest.
GATEWAY_MODEL_AUTO_PROVISION needs attached NODE-SPEC nodes, which only the Go gateway has, so config.py refuses it.

File format (JSON, docs/files/model-catalog.md), the same file the Go gateway reads:
    {"version": 1,
     "allowed_sources": ["registry.ollama.ai", "hf.co"],
     "models": [{"name": "llama3.2:1b", "digest": "sha256:<64 hex>", "vram_gb": 1.6, "auto_provision": true}]}
"auto_provision" is accepted (so one file serves every gateway) and shown on the admin route, but has no effect here.

Inputs / trust boundaries: the catalog file is operator configuration, trusted once its integrity checks pass; node
digest reports (the local Ollama's /api/tags) are only compared with it, never trusted on their own.

Security controls:
  - CWE-494 / CWE-345 / ADR-005: identity is the digest; a node serving other content under a catalog tag gets no
    work (tag-swap defence).
  - CWE-829 / CWE-918: models may come only from allow-listed registry hosts (default registry.ollama.ai only); a
    name cannot carry a URL scheme, port, IP literal or credentials (name and host patterns below).
  - CWE-732 / CWE-367: the file must be a regular file not writable by group or others, checked with fstat on the
    open handle, so the file checked is the file read; at most 1 MiB, 32 sources and 1024 models (CWE-770).
  - CWE-20 / CWE-636: unknown keys, wrong types, duplicates and bad entries stop start-up (fail closed): a misspelt
    key must not silently drop a control.

Dependencies: Python standard library only (json, os, re, stat).
"""
from __future__ import annotations

import json
import math
import os
import re
import stat
import sys
from dataclasses import dataclass
from typing import Any, Dict, List, Optional

MAX_CATALOG_FILE_BYTES = 1 << 20
MAX_CATALOG_MODELS = 1024
MAX_CATALOG_SOURCES = 32
DEFAULT_MODEL_SOURCE = "registry.ollama.ai"

# An Ollama model reference: [host/][namespace/]model[:tag]; lower-case path segments as Ollama requires; no scheme,
# port, credentials or spaces (CWE-20). The same pattern as the Go gateway's catalogNameRe. fullmatch is used, so a
# trailing newline cannot slip past "$".
CATALOG_NAME_RE = re.compile(r"[a-z0-9][a-z0-9._-]{0,99}(/[a-z0-9][a-z0-9._-]{0,99}){0,2}(:[A-Za-z0-9][A-Za-z0-9._-]{0,127})?")
# A DNS host name with at least one dot (CWE-20, CWE-918).
SOURCE_HOST_RE = re.compile(r"[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+")
# A sha256 digest, with or without Ollama's "sha256:" prefix.
CATALOG_DIGEST_RE = re.compile(r"(sha256:)?[0-9a-f]{64}")

_TOP_KEYS = {"version", "allowed_sources", "models"}
_MODEL_KEYS = {"name", "digest", "vram_gb", "auto_provision"}


class CatalogError(ValueError):
    """The catalog file is missing, unsafe or invalid; the gateway must not start (fail closed)."""


def model_key(name: str) -> str:
    """"m" and "m:latest" are one model, as Ollama treats them (the same rule as core.model_base)."""
    return name[:-7] if name.endswith(":latest") else name


def norm_digest(d: str) -> str:
    """Digests are compared as 64 lower-case hex characters without the "sha256:" prefix."""
    d = d.lower()
    return d[7:] if d.startswith("sha256:") else d


def model_source(name: str) -> str:
    """The registry host a model reference points at: its first path segment when that has a dot, else Ollama's."""
    first, sep, rest = name.partition("/")
    if sep and "." in first and rest:
        return first
    return DEFAULT_MODEL_SOURCE


@dataclass(frozen=True)
class CatalogModel:
    """One allow-listed model. digest is normalised (64 hex); source is derived from the name, never read."""
    name: str
    digest: str
    vram_gb: float
    auto_provision: bool
    source: str


class ModelCatalog:
    """The loaded, validated allow-list. Read-only after load."""

    def __init__(self, models: Dict[str, CatalogModel], sources: List[str]):
        self._by_key = models
        self.sources = sorted(sources)

    def lookup(self, name: str) -> Optional[CatalogModel]:
        """The entry for a model name ("m" and "m:latest" alike), or None when the catalog does not list it."""
        return self._by_key.get(model_key(name))

    def sizes(self) -> Dict[str, float]:
        """name -> vram_gb for entries that give a size (the scheduler's estimate unless GATEWAY_MODEL_VRAM_GB has one)."""
        return {m.name: m.vram_gb for m in self._by_key.values() if m.vram_gb > 0}

    def public(self) -> List[Dict[str, Any]]:
        """The admin view, sorted by name; the same fields as the Go gateway's GET /v1/admin/models/catalog."""
        out = []
        for m in sorted(self._by_key.values(), key=lambda x: x.name):
            e: Dict[str, Any] = {"name": m.name, "digest": "sha256:" + m.digest, "source": m.source,
                                 "auto_provision": m.auto_provision}
            if m.vram_gb > 0:
                e["vram_gb"] = m.vram_gb
            out.append(e)
        return out


def load_model_catalog(path: str) -> Optional[ModelCatalog]:
    """Read and validate the catalog file. An empty path means no catalog (None). Any problem raises CatalogError.

    Security: the permission and size checks run on the open handle (CWE-732, CWE-367); the read is bounded (CWE-770).
    On Windows the mode bits say nothing about writers, so protect the file with an ACL there.
    """
    if not path:
        return None
    try:
        # SECURITY: O_NONBLOCK so a FIFO planted at the path cannot hang start-up (CWE-400); it is refused below as
        # not a regular file. Regular files ignore the flag. Symlinks are followed, as Go's os.Open does.
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NONBLOCK", 0))
    except OSError as e:
        raise CatalogError(f"cannot open the model catalog: {e.strerror}") from None
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise CatalogError("the model catalog is not a regular file")
        # SECURITY: an allow-list others can change is no allow-list (CWE-732).
        if sys.platform != "win32" and st.st_mode & 0o022:
            raise CatalogError("the model catalog must not be writable by group or others (chmod 644 or 600)")
        with os.fdopen(fd, "rb") as f:
            fd = -1  # now owned by f
            data = f.read(MAX_CATALOG_FILE_BYTES + 1)
    finally:
        if fd >= 0:
            os.close(fd)
    if len(data) > MAX_CATALOG_FILE_BYTES:
        raise CatalogError(f"the model catalog is larger than {MAX_CATALOG_FILE_BYTES} bytes")
    return parse_model_catalog(data)


def _no_duplicate_keys(pairs):
    out = {}
    for k, v in pairs:
        if k in out:
            raise CatalogError(f"the model catalog repeats the key {k!r}")
        out[k] = v
    return out


def parse_model_catalog(data: bytes) -> ModelCatalog:
    """Validate a catalog document (see load_model_catalog); raises CatalogError naming the first problem.

    Error messages name entries by index and, once the name passed its pattern, by name: no other file content is
    echoed, so log lines stay clean (CWE-117).
    """
    try:
        doc = json.loads(data.decode("utf-8"), object_pairs_hook=_no_duplicate_keys)
    except CatalogError:
        raise
    except (UnicodeDecodeError, ValueError, RecursionError):
        raise CatalogError("the model catalog is not valid JSON") from None
    if not isinstance(doc, dict):
        raise CatalogError("the model catalog must be a JSON object")
    # SECURITY: a misspelt key must not silently drop a control (CWE-20).
    if set(doc) - _TOP_KEYS:
        raise CatalogError("the model catalog has unknown keys")
    if type(doc.get("version")) is not int or doc["version"] != 1:  # 1, not 1.0 or true (as Go's int field)
        raise CatalogError("model catalog version must be 1")
    sources = doc.get("allowed_sources")
    if sources is None or sources == []:
        sources = [DEFAULT_MODEL_SOURCE]  # deny by default: only Ollama's registry
    if not isinstance(sources, list):
        raise CatalogError("allowed_sources must be a list of host names")
    if len(sources) > MAX_CATALOG_SOURCES:
        raise CatalogError(f"the model catalog allows more than {MAX_CATALOG_SOURCES} sources")
    for i, s in enumerate(sources):
        if not isinstance(s, str) or len(s) > 253 or not SOURCE_HOST_RE.fullmatch(s):
            raise CatalogError(f"allowed_sources entry {i} is not a host name")
    allowed = set(sources)
    models = doc.get("models")
    if not isinstance(models, list) or not 1 <= len(models) <= MAX_CATALOG_MODELS:
        raise CatalogError(f"the model catalog must list 1 to {MAX_CATALOG_MODELS} models")
    by_key: Dict[str, CatalogModel] = {}
    for i, m in enumerate(models):
        if not isinstance(m, dict) or set(m) - _MODEL_KEYS:
            raise CatalogError(f"model catalog entry {i}: must be an object with name, digest, vram_gb, auto_provision")
        name = m.get("name")
        if not isinstance(name, str) or not CATALOG_NAME_RE.fullmatch(name) or ".." in name:
            raise CatalogError(f"model catalog entry {i}: invalid name")
        digest = m.get("digest")
        if not isinstance(digest, str) or not CATALOG_DIGEST_RE.fullmatch(digest):
            raise CatalogError(f"model catalog entry {i} ({name}): digest must be sha256 hex")
        vram = m.get("vram_gb", 0)
        if isinstance(vram, bool) or not isinstance(vram, (int, float)) or not math.isfinite(vram) or not 0 <= vram <= 4096:
            raise CatalogError(f"model catalog entry {i} ({name}): vram_gb must be 0..4096")
        auto = m.get("auto_provision", False)
        if not isinstance(auto, bool):
            raise CatalogError(f"model catalog entry {i} ({name}): auto_provision must be true or false")
        src = model_source(name)
        # SECURITY: only allow-listed registries (CWE-829, CWE-918).
        if src not in allowed:
            raise CatalogError(f"model catalog entry {i} ({name}): source {src} is not in allowed_sources")
        k = model_key(name)
        if k in by_key:
            raise CatalogError(f"the model catalog lists {name} twice")
        by_key[k] = CatalogModel(name, norm_digest(digest), float(vram), auto, src)
    return ModelCatalog(by_key, list(allowed))


__all__ = ["CatalogError", "CatalogModel", "ModelCatalog", "load_model_catalog", "parse_model_catalog", "norm_digest",
           "model_key", "MAX_CATALOG_FILE_BYTES", "MAX_CATALOG_MODELS"]

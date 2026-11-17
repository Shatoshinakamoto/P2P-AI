// model_catalog.ts -- the operator's model allow-list: model identity by SHA-256 digest (port of the Go gateway's
// models_catalog.go; the Python gateway's model_catalog.py is the same).
//
// Purpose: a model tag ("llama3.2:1b") is only a display name. Whoever controls a node, or a registry account, can
// put other weights behind the same tag. With GATEWAY_MODEL_CATALOG_FILE the operator lists every model this gateway
// may serve, pins each to one content digest, and names the registry hosts models may come from. Then:
//   - a model that is not in the catalog answers 404 model_not_found on every route (chat, completions, embeddings,
//     the model lists, /api/show, /api/pull);
//   - a catalog model is routed only to a node that proves it holds exactly the pinned digest. In this gateway that
//     is the operator's own local Ollama (GATEWAY_OLLAMA_URL), whose /api/tags reports digests. HTTP-registered
//     nodes report names only and distributed workers get no signed execution plan here, so under a catalog they
//     serve no catalog model (deny by default);
//   - the admin /api/pull pulls only catalog models and always checks the pinned digest.
// GATEWAY_MODEL_AUTO_PROVISION needs attached NODE-SPEC nodes (Go gateway only), so config.ts refuses it.
//
// File format (JSON, docs/files/model-catalog.md), the same file the Go gateway reads:
//   {"version": 1, "allowed_sources": ["registry.ollama.ai", "hf.co"],
//    "models": [{"name": "llama3.2:1b", "digest": "sha256:<64 hex>", "vram_gb": 1.6, "auto_provision": true}]}
// "auto_provision" is accepted (one file serves every gateway) and shown on the admin route, but has no effect here.
//
// Inputs / trust boundaries: the catalog file is operator configuration, trusted once its integrity checks pass;
// node digest reports (the local Ollama's /api/tags) are only compared with it, never trusted on their own.
//
// Security controls:
//   - CWE-494 / CWE-345 / ADR-005: identity is the digest; a node serving other content under a catalog tag gets no
//     work (tag-swap defence).
//   - CWE-829 / CWE-918: models may come only from allow-listed registry hosts (default registry.ollama.ai only); a
//     name cannot carry a URL scheme, port, IP literal or credentials (patterns below).
//   - CWE-732 / CWE-367: the file must be a regular file not writable by group or others, checked with fstat on the
//     open descriptor, so the file checked is the file read; O_NONBLOCK so a FIFO cannot hang start-up (CWE-400);
//     at most 1 MiB, 32 sources and 1024 models (CWE-770).
//   - CWE-20 / CWE-636: unknown keys, wrong types, duplicates and bad entries stop start-up (fail closed). Error
//     messages name entries by index, never echo file content (CWE-117).
//
// Dependencies: Node.js built-ins only (node:fs).
import { closeSync, constants, fstatSync, openSync, readSync } from "node:fs";

export const MAX_CATALOG_FILE_BYTES = 1 << 20;
export const MAX_CATALOG_MODELS = 1024;
const MAX_CATALOG_SOURCES = 32;
const DEFAULT_MODEL_SOURCE = "registry.ollama.ai";

// The same patterns as the Go gateway (catalogNameRe, sourceHostRe, catalogDigestRe). JS "$" without the m flag
// matches only at the end of the input, so a trailing newline cannot slip through.
const CATALOG_NAME_RE = /^[a-z0-9][a-z0-9._-]{0,99}(\/[a-z0-9][a-z0-9._-]{0,99}){0,2}(:[A-Za-z0-9][A-Za-z0-9._-]{0,127})?$/;
const SOURCE_HOST_RE = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$/;
const CATALOG_DIGEST_RE = /^(sha256:)?[0-9a-f]{64}$/;
const TOP_KEYS = new Set(["version", "allowed_sources", "models"]);
const MODEL_KEYS = new Set(["name", "digest", "vram_gb", "auto_provision"]);

/** The catalog file is missing, unsafe or invalid; the gateway must not start (fail closed). */
export class CatalogError extends Error {}

/** "m" and "m:latest" are one model, as Ollama treats them (the same rule as core.modelBase). */
export const modelKey = (name: string): string => (name.endsWith(":latest") ? name.slice(0, -7) : name);

/** Digests are compared as 64 lower-case hex characters without the "sha256:" prefix. */
export function normDigest(d: string): string {
  const l = d.toLowerCase();
  return l.startsWith("sha256:") ? l.slice(7) : l;
}

/** The registry host a model reference points at: its first path segment when that has a dot, else Ollama's. */
export function modelSource(name: string): string {
  const i = name.indexOf("/");
  if (i > 0 && name.slice(0, i).includes(".") && i < name.length - 1) return name.slice(0, i);
  return DEFAULT_MODEL_SOURCE;
}

/** One allow-listed model. digest is normalised (64 hex); source is derived from the name, never read. */
export interface CatalogModel { name: string; digest: string; vramGb: number; autoProvision: boolean; source: string; }

/** The loaded, validated allow-list. Read-only after load. */
export class ModelCatalog {
  readonly sources: string[];
  constructor(private byKey: Map<string, CatalogModel>, sources: string[]) { this.sources = [...sources].sort(); }
  /** The entry for a model name ("m" and "m:latest" alike), or undefined when the catalog does not list it. */
  lookup(name: string): CatalogModel | undefined { return this.byKey.get(modelKey(name)); }
  /** name -> vram_gb for entries that give a size (the estimate unless GATEWAY_MODEL_VRAM_GB has one). */
  sizes(): Record<string, number> {
    const out: Record<string, number> = {};
    for (const m of this.byKey.values()) if (m.vramGb > 0) out[m.name] = m.vramGb;
    return out;
  }
  /** The admin view, sorted by name; the same fields as the Go gateway's GET /v1/admin/models/catalog. */
  public(): Record<string, unknown>[] {
    return [...this.byKey.values()].sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)).map((m) => ({
      name: m.name, digest: "sha256:" + m.digest, source: m.source, auto_provision: m.autoProvision,
      ...(m.vramGb > 0 ? { vram_gb: m.vramGb } : {}),
    }));
  }
}

/**
 * Read and validate the catalog file. An empty path means no catalog (undefined). Any problem throws CatalogError.
 * Security: the type, permission and size checks run on the open descriptor (CWE-732, CWE-367); the read is bounded
 * (CWE-770). On Windows the mode bits say nothing about writers, so protect the file with an ACL there.
 */
export function loadModelCatalog(path: string): ModelCatalog | undefined {
  if (!path) return undefined;
  let fd: number;
  try {
    // SECURITY: O_NONBLOCK so a FIFO planted at the path cannot hang start-up (CWE-400); refused below.
    fd = openSync(path, constants.O_RDONLY | (constants.O_NONBLOCK ?? 0));
  } catch (e: any) {
    throw new CatalogError("cannot open the model catalog: " + (e?.code ?? "error"));
  }
  let data: Buffer;
  try {
    const st = fstatSync(fd);
    if (!st.isFile()) throw new CatalogError("the model catalog is not a regular file");
    // SECURITY: an allow-list others can change is no allow-list (CWE-732).
    if (process.platform !== "win32" && (st.mode & 0o022) !== 0) {
      throw new CatalogError("the model catalog must not be writable by group or others (chmod 644 or 600)");
    }
    const buf = Buffer.alloc(MAX_CATALOG_FILE_BYTES + 1);
    let n = 0;
    for (;;) {
      const r = readSync(fd, buf, n, buf.length - n, null);
      if (r === 0) break;
      n += r;
      if (n > MAX_CATALOG_FILE_BYTES) throw new CatalogError(`the model catalog is larger than ${MAX_CATALOG_FILE_BYTES} bytes`);
    }
    data = buf.subarray(0, n);
  } finally {
    closeSync(fd);
  }
  return parseModelCatalog(data);
}

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);

/** Validate a catalog document (see loadModelCatalog); throws CatalogError naming the first problem. */
export function parseModelCatalog(data: Buffer | string): ModelCatalog {
  let doc: unknown;
  try {
    // SECURITY: a fatal decoder, so invalid UTF-8 is refused rather than replaced (CWE-20).
    const text = typeof data === "string" ? data : new TextDecoder("utf-8", { fatal: true }).decode(data);
    doc = JSON.parse(text);
  } catch {
    throw new CatalogError("the model catalog is not valid JSON");
  }
  if (!isObj(doc)) throw new CatalogError("the model catalog must be a JSON object");
  // SECURITY: a misspelt key must not silently drop a control (CWE-20).
  if (Object.keys(doc).some((k) => !TOP_KEYS.has(k))) throw new CatalogError("the model catalog has unknown keys");
  if (doc.version !== 1) throw new CatalogError("model catalog version must be 1");
  let sources = doc.allowed_sources;
  if (sources === undefined || sources === null || (Array.isArray(sources) && sources.length === 0)) {
    sources = [DEFAULT_MODEL_SOURCE]; // deny by default: only Ollama's registry
  }
  if (!Array.isArray(sources)) throw new CatalogError("allowed_sources must be a list of host names");
  if (sources.length > MAX_CATALOG_SOURCES) throw new CatalogError(`the model catalog allows more than ${MAX_CATALOG_SOURCES} sources`);
  sources.forEach((s, i) => {
    if (typeof s !== "string" || s.length > 253 || !SOURCE_HOST_RE.test(s)) throw new CatalogError(`allowed_sources entry ${i} is not a host name`);
  });
  const allowed = new Set(sources as string[]);
  const models = doc.models;
  if (!Array.isArray(models) || models.length < 1 || models.length > MAX_CATALOG_MODELS) {
    throw new CatalogError(`the model catalog must list 1 to ${MAX_CATALOG_MODELS} models`);
  }
  const byKey = new Map<string, CatalogModel>();
  models.forEach((m, i) => {
    if (!isObj(m) || Object.keys(m).some((k) => !MODEL_KEYS.has(k))) {
      throw new CatalogError(`model catalog entry ${i}: must be an object with name, digest, vram_gb, auto_provision`);
    }
    const name = m.name;
    if (typeof name !== "string" || !CATALOG_NAME_RE.test(name) || name.includes("..")) throw new CatalogError(`model catalog entry ${i}: invalid name`);
    const digest = m.digest;
    if (typeof digest !== "string" || !CATALOG_DIGEST_RE.test(digest)) throw new CatalogError(`model catalog entry ${i} (${name}): digest must be sha256 hex`);
    const vram = m.vram_gb ?? 0;
    if (typeof vram !== "number" || !Number.isFinite(vram) || vram < 0 || vram > 4096) throw new CatalogError(`model catalog entry ${i} (${name}): vram_gb must be 0..4096`);
    const auto = m.auto_provision ?? false;
    if (typeof auto !== "boolean") throw new CatalogError(`model catalog entry ${i} (${name}): auto_provision must be true or false`);
    const source = modelSource(name);
    // SECURITY: only allow-listed registries (CWE-829, CWE-918).
    if (!allowed.has(source)) throw new CatalogError(`model catalog entry ${i} (${name}): source ${source} is not in allowed_sources`);
    const k = modelKey(name);
    if (byKey.has(k)) throw new CatalogError(`the model catalog lists ${name} twice`);
    byKey.set(k, { name, digest: normDigest(digest), vramGb: vram, autoProvision: auto, source });
  });
  return new ModelCatalog(byKey, [...allowed]);
}

// File: decentralized/gateway/src/projects.ts
// Purpose: projects, files and persistent project memory for the main gateway (ADR-021 phase 4b, ADR-020 slice 1):
//   one folder per project under the operator's data directory, files stored as blobs named by SHA-256, a manifest of
//   path -> digest, free-text memory notes, members with roles, and a lexical (BM25) search over files and notes.
// Inputs: calls from project_routes.ts after authentication (key id, admin flag) with untrusted paths and bytes.
// Outputs: JSON-ready records; files and notes on disk (folder 0700, files 0600, atomic replace).
// Security controls:
//   - roles checked on every call, deny by default; an unknown project and a project you cannot see look the same (CWE-639, OWASP API1);
//   - paths come only from validated manifest keys, never joined from request text; blob names are digests (CWE-22);
//   - caps on projects per key, files, bytes, notes and note size (CWE-400, CWE-770);
//   - file bytes are never interpreted; search hits are marked untrusted (OWASP LLM01);
//   - deleting a project removes its whole folder, so derived data goes with its source (NIST SI-12);
//   - state files are written 0600 via temp file + rename, so a crash cannot leave a half-written record (CWE-367).
// Limitation: the on-disk layout is this gateway's own; byte-compatibility with the Go gateway's context pool is not claimed.
// Dependencies: node:fs, node:crypto only.
import { chmodSync, existsSync, mkdirSync, readFileSync, readdirSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";
import path from "node:path";
import { Bm25Index, chunkText, type Chunk, type Hit } from "./search.js";

export class ProjectError extends Error {
  constructor(public status: number, message: string, public code: string) { super(message); }
}

export type Role = "owner" | "editor" | "viewer";
export interface Limits { maxProjectsPerKey: number; maxFiles: number; maxFileBytes: number; maxProjectBytes: number; maxNotes: number; maxNoteBytes: number; maxMembers: number }
export const defaultLimits = (): Limits => ({ maxProjectsPerKey: 50, maxFiles: 500, maxFileBytes: 2 * 1024 * 1024, maxProjectBytes: 64 * 1024 * 1024, maxNotes: 1000, maxNoteBytes: 8192, maxMembers: 20 });

export interface Note { id: string; title: string; text: string; created: number; by: string }
/** cluster: the federation hub cluster this project's pool requests are pinned to ("" or absent = none); set by the web admin only. */
interface Meta { id: string; name: string; instructions: string; owner: string; members: Record<string, "editor" | "viewer">; created: number; version: number; files: Record<string, { sha256: string; size: number }>; cluster?: string }
const CLUSTER_RE = /^[a-z0-9][a-z0-9-]{0,31}$/; // the hub's cluster name rule

const ID_RE = /^prj-[0-9a-f]{16}$/;
const NOTE_RE = /^note-[0-9a-f]{12}$/;
const KEY_ID_RE = /^[A-Za-z0-9._-]{1,64}$/;
const NAME_RE = /^[^\u0000-\u001f\u007f]{1,80}$/u;
export const MAX_INSTRUCTIONS = 8192;

/** Validates a project-relative file path; returns the normalised path or null. Forward slashes only, no `.`/`..`. */
export function cleanPath(p: unknown): string | null {
  if (typeof p !== "string" || p.length === 0 || p.length > 256 || /[\u0000-\u001f\u007f\\]/.test(p) || p.startsWith("/")) return null;
  const segs = p.split("/");
  if (segs.length > 16 || segs.some((s) => s === "" || s === "." || s === ".." || s.length > 128)) return null;
  return segs.join("/");
}

const sha = (b: Buffer): string => createHash("sha256").update(b).digest("hex");
const isText = (b: Buffer): boolean => { if (b.includes(0)) return false; try { new TextDecoder("utf-8", { fatal: true }).decode(b); return true; } catch { return false; } };

export class ProjectStore {
  private projects = new Map<string, Meta>();
  private notes = new Map<string, Note[]>();
  private index = new Map<string, { version: number; notes: number; idx: Bm25Index }>();
  constructor(private dir: string, public limits: Limits = defaultLimits(), private now: () => number = () => Math.floor(Date.now() / 1000)) {
    mkdirSync(dir, { recursive: true, mode: 0o700 });
    try { chmodSync(dir, 0o700); } catch { /* not supported on this platform */ }
    for (const e of readdirSync(dir)) {
      if (!ID_RE.test(e)) continue;
      try {
        const m = JSON.parse(readFileSync(path.join(dir, e, "project.json"), "utf8")) as Meta;
        if (m.id !== e) continue;
        this.projects.set(e, m);
        const nf = path.join(dir, e, "memory.json");
        this.notes.set(e, existsSync(nf) ? JSON.parse(readFileSync(nf, "utf8")) : []);
      } catch { console.error("projects: skipped an unreadable project folder"); }
    }
  }

  // ------------------------------------------------------------ helpers
  private pdir(id: string): string { if (!ID_RE.test(id)) throw new ProjectError(404, "project not found", "not_found"); return path.join(this.dir, id); }
  private write(file: string, data: string | Buffer): void {
    const tmp = file + "." + randomBytes(4).toString("hex") + ".tmp";
    writeFileSync(tmp, data, { mode: 0o600, flag: "wx" }); renameSync(tmp, file);
  }
  private save(m: Meta): void { m.version++; this.write(path.join(this.pdir(m.id), "project.json"), JSON.stringify(m)); this.index.delete(m.id); }
  private saveNotes(id: string): void { this.write(path.join(this.pdir(id), "memory.json"), JSON.stringify(this.notes.get(id) ?? [])); this.index.delete(id); }

  roleOf(m: Meta, keyId: string, admin: boolean): Role | null {
    if (admin || m.owner === keyId) return "owner"; // the admin key is the operator
    return m.members[keyId] ?? null;
  }
  /** Returns the project when the caller has at least `need`; a project the caller cannot see answers like a missing one. */
  access(id: string, keyId: string, admin: boolean, need: Role): Meta {
    this.pdir(id);
    const m = this.projects.get(id); const r = m && this.roleOf(m, keyId, admin);
    if (!m || !r) throw new ProjectError(404, "project not found", "not_found");
    const rank = { viewer: 0, editor: 1, owner: 2 };
    if (rank[r] < rank[need]) throw new ProjectError(403, `${need} role required`, "forbidden");
    return m;
  }
  private bytes(m: Meta): number { return Object.values(m.files).reduce((a, f) => a + f.size, 0); }
  view(m: Meta, keyId: string, admin: boolean): Record<string, unknown> {
    return { id: m.id, name: m.name, instructions: m.instructions, owner: m.owner, role: this.roleOf(m, keyId, admin), version: m.version, created: m.created,
      files: Object.keys(m.files).length, bytes: this.bytes(m), notes: (this.notes.get(m.id) ?? []).length,
      members: this.roleOf(m, keyId, admin) === "owner" ? m.members : undefined, cluster: this.clusterOf(m) };
  }

  // ------------------------------------------------------------ projects
  create(owner: string, name: unknown, instructions: unknown = ""): Meta {
    if (typeof name !== "string" || !NAME_RE.test(name)) throw new ProjectError(400, "name must be 1-80 printable characters", "invalid_request");
    if (typeof instructions !== "string" || instructions.length > MAX_INSTRUCTIONS) throw new ProjectError(400, `instructions must be text of at most ${MAX_INSTRUCTIONS} characters`, "invalid_request");
    if ([...this.projects.values()].filter((p) => p.owner === owner).length >= this.limits.maxProjectsPerKey) throw new ProjectError(429, "project limit reached", "limit_reached");
    const id = "prj-" + randomBytes(8).toString("hex");
    const m: Meta = { id, name, instructions, owner, members: {}, created: this.now(), version: 0, files: {} };
    mkdirSync(path.join(this.dir, id, "blobs"), { recursive: true, mode: 0o700 });
    this.projects.set(id, m); this.notes.set(id, []); this.save(m);
    return m;
  }
  list(keyId: string, admin: boolean): Record<string, unknown>[] {
    return [...this.projects.values()].filter((m) => this.roleOf(m, keyId, admin)).sort((a, b) => b.created - a.created || a.id.localeCompare(b.id)).map((m) => this.view(m, keyId, admin));
  }
  update(m: Meta, patch: { name?: unknown; instructions?: unknown }): void {
    if (patch.name !== undefined) { if (typeof patch.name !== "string" || !NAME_RE.test(patch.name)) throw new ProjectError(400, "name must be 1-80 printable characters", "invalid_request"); m.name = patch.name; }
    if (patch.instructions !== undefined) { if (typeof patch.instructions !== "string" || patch.instructions.length > MAX_INSTRUCTIONS) throw new ProjectError(400, "instructions too long", "invalid_request"); m.instructions = patch.instructions; }
    this.save(m);
  }
  /** The project's hub cluster pin, or "" (a stored value that breaks the hub's rule counts as none, CWE-20). */
  clusterOf(m: Meta): string { return typeof m.cluster === "string" && CLUSTER_RE.test(m.cluster) ? m.cluster : ""; }
  /** Pins the project's pool requests to a hub cluster ("" removes the pin). Caller must be the operator (web admin). */
  setCluster(m: Meta, cluster: unknown): void {
    if (typeof cluster !== "string" || (cluster !== "" && !CLUSTER_RE.test(cluster))) throw new ProjectError(400, "cluster must be a cluster name or empty", "invalid_request");
    if (cluster === "") delete m.cluster; else m.cluster = cluster;
    this.save(m);
  }
  /** Removes the project and everything derived from it (files, memory, index). */
  remove(m: Meta): void { rmSync(this.pdir(m.id), { recursive: true, force: true }); this.projects.delete(m.id); this.notes.delete(m.id); this.index.delete(m.id); }
  /** Removes every project the key owns (right to erasure when a key is revoked). Returns the count. */
  purgeOwner(keyId: string): number { let n = 0; for (const m of [...this.projects.values()]) if (m.owner === keyId) { this.remove(m); n++; } return n; }

  // ------------------------------------------------------------ members
  setMember(m: Meta, keyId: unknown, role: unknown): void {
    if (typeof keyId !== "string" || !KEY_ID_RE.test(keyId) || keyId === m.owner) throw new ProjectError(400, "key_id must name another key", "invalid_request");
    if (role !== "editor" && role !== "viewer") throw new ProjectError(400, "role must be editor or viewer", "invalid_request");
    if (!(keyId in m.members) && Object.keys(m.members).length >= this.limits.maxMembers) throw new ProjectError(429, "member limit reached", "limit_reached");
    m.members[keyId] = role; this.save(m);
  }
  removeMember(m: Meta, keyId: string): void { if (!(keyId in m.members)) throw new ProjectError(404, "member not found", "not_found"); delete m.members[keyId]; this.save(m); }

  // ------------------------------------------------------------ files
  putFile(m: Meta, p: unknown, data: Buffer): { path: string; sha256: string; size: number; version: number } {
    const rel = cleanPath(p); if (!rel) throw new ProjectError(400, "invalid file path", "invalid_request");
    if (data.length > this.limits.maxFileBytes) throw new ProjectError(413, "file too large", "too_large");
    const prev = m.files[rel];
    if (!prev && Object.keys(m.files).length >= this.limits.maxFiles) throw new ProjectError(429, "file limit reached", "limit_reached");
    if (this.bytes(m) - (prev?.size ?? 0) + data.length > this.limits.maxProjectBytes) throw new ProjectError(413, "project size limit reached", "too_large");
    const digest = sha(data);
    const blob = path.join(this.pdir(m.id), "blobs", digest);
    if (!existsSync(blob)) this.write(blob, data); // identical content is stored once
    m.files[rel] = { sha256: digest, size: data.length };
    this.save(m); this.gcBlob(m, prev?.sha256);
    return { path: rel, sha256: digest, size: data.length, version: m.version };
  }
  getFile(m: Meta, p: unknown): Buffer {
    const rel = cleanPath(p); const f = rel ? m.files[rel] : undefined;
    if (!f) throw new ProjectError(404, "file not found", "not_found");
    const data = readFileSync(path.join(this.pdir(m.id), "blobs", f.sha256));
    if (sha(data) !== f.sha256) throw new ProjectError(500, "stored file failed its integrity check", "integrity"); // CWE-354
    return data;
  }
  deleteFile(m: Meta, p: unknown): void {
    const rel = cleanPath(p); const f = rel ? m.files[rel] : undefined;
    if (!rel || !f) throw new ProjectError(404, "file not found", "not_found");
    delete m.files[rel]; this.save(m); this.gcBlob(m, f.sha256);
  }
  private gcBlob(m: Meta, digest?: string): void {
    if (digest && !Object.values(m.files).some((f) => f.sha256 === digest)) rmSync(path.join(this.pdir(m.id), "blobs", digest), { force: true });
  }
  listFiles(m: Meta): { path: string; sha256: string; size: number }[] {
    return Object.entries(m.files).sort(([a], [b]) => (a < b ? -1 : 1)).map(([p, f]) => ({ path: p, ...f }));
  }

  // ------------------------------------------------------------ memory
  addNote(m: Meta, by: string, title: unknown, text: unknown): Note {
    if (typeof text !== "string" || text.trim() === "" || Buffer.byteLength(text) > this.limits.maxNoteBytes) throw new ProjectError(400, `text must be non-empty and at most ${this.limits.maxNoteBytes} bytes`, "invalid_request");
    if (title !== undefined && (typeof title !== "string" || !NAME_RE.test(title))) throw new ProjectError(400, "title must be 1-80 printable characters", "invalid_request");
    const list = this.notes.get(m.id) ?? [];
    if (list.length >= this.limits.maxNotes) throw new ProjectError(429, "memory is full; delete notes first", "limit_reached");
    const n: Note = { id: "note-" + randomBytes(6).toString("hex"), title: (title as string | undefined) ?? "", text, created: this.now(), by };
    list.push(n); this.notes.set(m.id, list); this.saveNotes(m.id);
    return n;
  }
  listNotes(m: Meta): Note[] { return [...(this.notes.get(m.id) ?? [])]; }
  deleteNote(m: Meta, id: string): void {
    const list = this.notes.get(m.id) ?? []; const i = NOTE_RE.test(id) ? list.findIndex((n) => n.id === id) : -1;
    if (i < 0) throw new ProjectError(404, "note not found", "not_found");
    list.splice(i, 1); this.saveNotes(m.id);
  }

  // ------------------------------------------------------------ search
  private buildIndex(m: Meta): Bm25Index {
    const notes = this.notes.get(m.id) ?? [];
    const hit = this.index.get(m.id);
    if (hit && hit.version === m.version && hit.notes === notes.length) return hit.idx;
    const chunks: Chunk[] = [];
    for (const [p, f] of Object.entries(m.files)) {
      let data: Buffer;
      try { data = readFileSync(path.join(this.pdir(m.id), "blobs", f.sha256)); } catch { continue; }
      if (sha(data) !== f.sha256 || !isText(data)) continue; // skip binaries and damaged blobs
      chunks.push(...chunkText(p, data.toString("utf8"), f.sha256));
    }
    for (const n of notes) chunks.push(...chunkText("memory/" + n.id, (n.title ? n.title + "\n" : "") + n.text, "note-" + n.id));
    const idx = new Bm25Index(chunks);
    this.index.set(m.id, { version: m.version, notes: notes.length, idx });
    return idx;
  }
  search(m: Meta, query: unknown, k: unknown = 8, pathPrefix: unknown = ""): Hit[] {
    if (typeof query !== "string" || query.trim() === "" || query.length > 2000) throw new ProjectError(400, "query must be 1-2000 characters", "invalid_request");
    if (typeof pathPrefix !== "string" || pathPrefix.length > 512) throw new ProjectError(400, "path_prefix must be a path of at most 512 characters", "invalid_request");
    const n = Number.isInteger(k) ? Math.min(Math.max(k as number, 1), 20) : 8;
    return this.buildIndex(m).search(query, n, pathPrefix);
  }
  /** The exact text of one chunk from a search (Go pool's context_chunk). `path` picks the file when several share a digest. */
  chunk(m: Meta, chunkId: unknown, p?: unknown): { chunk_id: string; path: string; start_line: number; end_line: number; text: string; untrusted: true } {
    if (typeof chunkId !== "string" || !/^(?:[0-9a-f]{64}|note-[A-Za-z0-9_-]{1,64}):[0-9]{1,6}$/.test(chunkId)) throw new ProjectError(400, "chunk_id must come from a search", "invalid_request");
    if (p !== undefined && p !== "" && typeof p !== "string") throw new ProjectError(400, "path must be text", "invalid_request");
    const c = this.buildIndex(m).chunks.find((x) => x.id === chunkId && (!p || x.path === p));
    if (!c) throw new ProjectError(404, "chunk not found (the project may have changed; search again)", "not_found");
    return { chunk_id: c.id, path: c.path, start_line: c.startLine, end_line: c.endLine, text: c.text, untrusted: true };
  }
  /** State in the Go pool's GET /context shape. The index is built lazily from the current version, so it is never stale. */
  contextState(m: Meta): Record<string, unknown> {
    const idx = this.buildIndex(m);
    const files = new Set(idx.chunks.filter((c) => !c.path.startsWith("memory/")).map((c) => c.path)).size;
    return { enabled: true, retrieval: "lexical", project_version: m.version,
      index: { project_version: m.version, stale: false, files: Object.keys(m.files).length, indexed: files, chunks: idx.chunks.length }, build: null };
  }
  /** Forces a rebuild now (the Go pool builds in the background; this one is quick and synchronous) and returns the state. */
  rebuild(m: Meta): Record<string, unknown> { this.index.delete(m.id); return { ...this.contextState(m), build: { state: "completed" } }; }
}

// File: decentralized/web/src/api.ts
// Purpose: the only code that talks to the gateway: JSON calls, file upload, and the streaming chat reader.
// Inputs: the API key (kept in memory and sessionStorage by the caller), user text. Outputs: typed results; errors carry
//   the gateway's message and code only.
// Security controls: the key travels only in the Authorization header, never in a URL or log (CWE-598, CWE-532); all calls go
//   to the same origin (CSP connect-src 'self'); path segments are percent-encoded (CWE-22); answers are treated as text, never HTML (CWE-79).

export class ApiError extends Error {
  constructor(public status: number, message: string, public code: string) { super(message); }
}

export interface ChatMessage { role: "system" | "user" | "assistant"; content: string }
export interface Project { id: string; name: string; instructions: string; role: string; files: number; bytes: number; notes: number; version: number }
export interface Note { id: string; title: string; text: string; created: number }
export interface FileInfo { path: string; sha256: string; size: number }
export interface Hit { path: string; start_line: number; end_line: number; score: number; snippet: string }

/** Splits an SSE buffer into complete `data:` payloads and the unfinished rest. Pure, so it is unit tested. */
export function parseSSE(buffer: string): { events: string[]; rest: string } {
  const events: string[] = [];
  const blocks = buffer.split(/\r?\n\r?\n/);
  const rest = blocks.pop() ?? "";
  for (const b of blocks) {
    const data = b.split(/\r?\n/).filter((l) => l.startsWith("data:")).map((l) => l.slice(5).replace(/^ /, "")).join("\n");
    if (data) events.push(data);
  }
  return { events, rest };
}

/** The text delta of one OpenAI-style stream event, or "" for [DONE] and events without text. */
export function deltaOf(event: string): string {
  if (event === "[DONE]") return "";
  try { const c = JSON.parse(event)?.choices?.[0]; const t = c?.delta?.content ?? c?.message?.content; return typeof t === "string" ? t : ""; } catch { return ""; }
}

export class Api {
  /** Admin session from the TOTP login; memory only, never stored (CWE-922). */
  private adminSession = "";
  constructor(private key: string, private fetcher: typeof fetch = (...a) => fetch(...a)) {}

  private async req(method: string, path: string, body?: unknown, raw?: BodyInit, signal?: AbortSignal): Promise<Response> {
    const headers: Record<string, string> = { Authorization: "Bearer " + this.key };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    if (this.adminSession && path.startsWith("/v1/admin/")) headers["X-P2P-Admin-Session"] = this.adminSession;
    const r = await this.fetcher(path, { method, headers, body: raw ?? (body !== undefined ? JSON.stringify(body) : undefined), signal, cache: "no-store", credentials: "omit" });
    if (!r.ok) {
      let msg = "request failed", code = "error";
      try { const j = await r.json(); msg = j?.error?.message ?? j?.error ?? msg; code = j?.error?.code ?? code; } catch { /* keep defaults */ }
      throw new ApiError(r.status, typeof msg === "string" ? msg : "request failed", code);
    }
    return r;
  }
  private async json<T>(method: string, path: string, body?: unknown): Promise<T> { return (await this.req(method, path, body)).json() as Promise<T>; }
  private fp(id: string, p = ""): string { return `/v1/projects/${encodeURIComponent(id)}${p}`; }

  models = async (): Promise<string[]> => ((await this.json<{ data: { id: string }[] }>("GET", "/v1/models")).data ?? []).map((m) => m.id);
  /** True when the key is accepted and has the admin role. */
  isAdmin = async (): Promise<boolean> => { try { await this.req("GET", "/v1/admin/keys"); return true; } catch (e) {
    if (e instanceof ApiError && e.code === "second_factor_required") return true; // an admin key; the code is asked on the Admin page
    if (e instanceof ApiError && (e.status === 403 || e.status === 404)) return false; throw e; } };
  /** Exchanges a 6-digit authenticator code for an admin session (kept in memory). */
  totpLogin = async (code: string): Promise<void> => { const r = await this.json<{ session: string }>("POST", "/v1/admin/totp/login", { code }); this.adminSession = r.session; };

  /** Streams a chat answer; onDelta gets each piece of text. Resolves with the full text. */
  async chat(messages: ChatMessage[], opts: { model: string; project?: string; onDelta: (t: string) => void; signal?: AbortSignal }): Promise<string> {
    const r = await this.req("POST", "/v1/chat/completions", { model: opts.model, messages, stream: true, ...(opts.project ? { project: opts.project } : {}) }, undefined, opts.signal);
    if (!r.body) { const j = await r.json(); const t = deltaOf(JSON.stringify(j)); opts.onDelta(t); return t; }
    const reader = r.body.getReader(); const dec = new TextDecoder(); let buf = "", full = "";
    for (;;) {
      const { value, done } = await reader.read(); if (done) break;
      buf += dec.decode(value, { stream: true });
      const { events, rest } = parseSSE(buf); buf = rest;
      for (const e of events) { const t = deltaOf(e); if (t) { full += t; opts.onDelta(t); } }
    }
    return full;
  }

  projects = () => this.json<{ data: Project[] }>("GET", "/v1/projects").then((r) => r.data);
  createProject = (name: string, instructions: string) => this.json<Project>("POST", "/v1/projects", { name, instructions });
  deleteProject = (id: string) => this.json("DELETE", this.fp(id));
  files = (id: string) => this.json<{ data: FileInfo[] }>("GET", this.fp(id, "/files")).then((r) => r.data);
  putFile = async (id: string, path: string, data: Blob) => { await this.req("PUT", this.fp(id, "/files/" + path.split("/").map(encodeURIComponent).join("/")), undefined, data); };
  deleteFile = (id: string, path: string) => this.json("DELETE", this.fp(id, "/files/" + path.split("/").map(encodeURIComponent).join("/")));
  notes = (id: string) => this.json<{ data: Note[] }>("GET", this.fp(id, "/memory")).then((r) => r.data);
  addNote = (id: string, title: string, text: string) => this.json<Note>("POST", this.fp(id, "/memory"), { title: title || undefined, text });
  deleteNote = (id: string, noteId: string) => this.json("DELETE", this.fp(id, "/memory/" + encodeURIComponent(noteId)));
  search = (id: string, query: string) => this.json<{ hits: Hit[] }>("POST", this.fp(id, "/context/search"), { query }).then((r) => r.hits);
  overview = () => this.json<Overview>("GET", "/v1/admin/overview");
  recommendations = () => this.json<{ data: Recommendation[]; note: string }>("GET", "/v1/admin/recommendations").then((r) => r.data);
  decide = (id: string, action: "approve" | "dismiss") => this.json<Recommendation>("POST", `/v1/admin/recommendations/${encodeURIComponent(id)}/${action}`);
  refreshOverview = () => this.json<Overview>("POST", "/v1/admin/overview/refresh");
}

export interface Overview {
  gateway: { id: string | null; discovery: boolean; projects: boolean; uptime_s: number };
  own: { nodes_total: number; nodes_online: number; inflight: number; nodes: { id: string; name: string; kind: string; tier: string; trust: string; online: boolean; models: number; inflight: number; failures: number }[] };
  peers: { enabled: boolean; last_refresh_unix: number; errors: Record<string, string>; list: { gateway_id: string; region: string; enrollment: string; offers_public: boolean; models: string[]; nodes: { private: number; trusted: number; public: number }; median_ms: number | null; probe_ok: number; probe_fail: number }[] };
}

export interface Recommendation { id: string; rule: string; severity: "critical" | "warning" | "info"; title: string; why: string; steps: string[]; status: "open" | "approved" | "dismissed" }

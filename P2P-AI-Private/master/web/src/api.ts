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
export interface Project { id: string; name: string; instructions: string; role: string; files: number; bytes: number; notes: number; version: number; /** hub cluster pin ("" = none) */ cluster?: string }
export interface Note { id: string; title: string; text: string; created: number }
export interface FileInfo { path: string; sha256: string; size: number }
export interface Usage { key_id: string; name: string; role: string; period: string; prompt_tokens: number; completion_tokens: number; total_tokens: number; requests: number; monthly_cap: number | null; remaining: number | null }
export interface KeyInfo { id: string; name: string; role: string; monthly_cap: number | null; rps: number | null; min_trust: string; models: string[] | null }
export interface AuditEvent { at: number; kind: "change" | "denied"; method: string; path: string; key_id: string; ip: string; status: number }
export interface Account { id: string; email: string; name: string; created: number; last_login: number; disabled: boolean; totp: boolean; key_id: string }
export interface HubMember {
  member_id: string; label: string; status: string; trust: string; connected: boolean; last_seen: string; software: string;
  in_flight: number; entries: number; models: { name: string; nodes: Record<string, number> }[]; free_slots: number; max_concurrent: number;
  requests: number; ok: number; errors: number; reliability: number | null;
  /** 7e fields; absent on an older gateway. kind: go | decentralized | unknown. cluster: "" when in none. */
  kind?: string; cluster?: string; gateways?: number; depth?: number;
}
/** The hub's project placement summary (counts only, never project pseudonyms). */
export interface HubPlacement {
  projects: number; gateways_total: number; power_total: number; share: number; gateways_per_project: number; sampled: boolean;
  members: { member_id: string; cluster: string; kind: string; gateways: number; slots: number; reliability: number; eligible: boolean; power: number; projects: number }[];
}
export interface WhatIf { projects: number; power_total: number; share: number; gateways_per_project: number; members: { member_id: string; projects: number; power: number }[]; note: string }
/** A gateway cluster on the hub (a named group of members; it never changes trust). */
export interface HubCluster { name: string; label: string; members: string[]; open: boolean; created_at: number }
export interface HubInfo {
  configured: boolean; ok?: boolean; error?: string; self_member_id?: string | null; fetched_unix?: number;
  hub?: { hub_id: string; members: { pending: number; approved: number; revoked: number }; connected: number }; members?: HubMember[];
  /** null: the hub has no cluster API yet. can_edit_clusters: the gateway holds DGW_HUB_ADMIN_KEY_FILE. */
  clusters?: HubCluster[] | null; can_edit_clusters?: boolean;
  /** null: the hub has no placement API yet. */
  placement?: HubPlacement | null;
  /** DGW_HUB_POOL: whether project chats on this site go to the hub's pool. */
  pool?: "off" | "fallback" | "always";
}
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

/**
 * Calls an unauthenticated account route (config, register, login). Same error mapping as Api.
 * SECURITY: credentials go in the JSON body over the same origin only, never in a URL (CWE-598); no cookies (credentials: omit).
 */
async function publicCall<T>(fetcher: typeof fetch, method: string, path: string, body?: unknown): Promise<T> {
  const r = await fetcher(path, { method, headers: body !== undefined ? { "Content-Type": "application/json" } : {}, body: body !== undefined ? JSON.stringify(body) : undefined, cache: "no-store", credentials: "omit" });
  if (!r.ok) {
    let msg = "request failed", code = "error";
    try { const j = await r.json(); msg = j?.error?.message ?? msg; code = j?.error?.code ?? code; } catch { /* keep defaults */ }
    throw new ApiError(r.status, typeof msg === "string" ? msg : "request failed", code);
  }
  return r.json() as Promise<T>;
}
/** Whether this gateway has accounts and open sign-up; {enabled:false} when the routes are off (404) or unreachable. */
export async function accountsConfig(fetcher: typeof fetch = (...a) => fetch(...a)): Promise<{ enabled: boolean; signup: "open" | "closed" }> {
  try { return await publicCall(fetcher, "GET", "/v1/accounts/config"); } catch { return { enabled: false, signup: "closed" }; }
}
export const registerAccount = (fetcher: typeof fetch, email: string, password: string, name: string) =>
  publicCall<{ account: Account }>(fetcher, "POST", "/v1/accounts/register", { email, password, ...(name ? { name } : {}) });
export const loginAccount = (fetcher: typeof fetch, email: string, password: string, code?: string) =>
  publicCall<{ token: string; expires_in: number; account: Account }>(fetcher, "POST", "/v1/accounts/login", { email, password, ...(code ? { code } : {}) });
/** True for an account session token (as opposed to an API key). */
export const isSessionToken = (k: string): boolean => k.startsWith("dgs_");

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

  // Usage, API keys and audit (base gateway routes, same as P2P-Web's Usage, Keys and admin pages). The server enforces the
  // admin role on the /v1/admin/ routes; the secret of a new key is returned once and only kept in component state.
  usage = () => this.json<Usage>("GET", "/v1/usage");
  allUsage = () => this.json<{ usage: Usage[] }>("GET", "/v1/admin/usage").then((r) => r.usage);
  keys = () => this.json<{ keys: KeyInfo[] }>("GET", "/v1/admin/keys").then((r) => r.keys);
  createKey = (name: string, role: "user" | "admin", monthly_token_cap?: number) =>
    this.json<KeyInfo & { key: string }>("POST", "/v1/admin/keys", { name, role, ...(monthly_token_cap != null ? { monthly_token_cap } : {}) });
  deleteKey = (id: string) => this.json<{ deleted: boolean }>("DELETE", "/v1/admin/keys/" + encodeURIComponent(id));
  audit = () => this.json<{ events: AuditEvent[] }>("GET", "/v1/admin/audit").then((r) => r.events);
  // Accounts (DGW_ACCOUNTS): the signed-in person's own account (session tokens only) and the operator's account list.
  me = () => this.json<{ account: Account }>("GET", "/v1/accounts/me").then((r) => r.account);
  logout = () => this.json<{ signed_out: boolean }>("POST", "/v1/accounts/logout");
  changePassword = (current: string, next: string) => this.json<{ changed: boolean }>("POST", "/v1/accounts/password", { current, new: next });
  totpSetup = () => this.json<{ secret: string; otpauth_url: string }>("POST", "/v1/accounts/totp/setup", {});
  totpEnable = (code: string) => this.json<{ totp: boolean }>("POST", "/v1/accounts/totp/enable", { code });
  totpDisable = (password: string, code: string) => this.json<{ totp: boolean }>("POST", "/v1/accounts/totp/disable", { password, code });
  accounts = () => this.json<{ accounts: Account[]; signup: string; max: number }>("GET", "/v1/admin/accounts");
  createAccount = (email: string, name: string) => this.json<{ account: Account; password: string }>("POST", "/v1/admin/accounts", { email, ...(name ? { name } : {}) });
  setAccountDisabled = (id: string, disabled: boolean) => this.json<{ account: Account }>("POST", `/v1/admin/accounts/${encodeURIComponent(id)}/${disabled ? "disable" : "enable"}`);
  deleteAccount = (id: string) => this.json<{ deleted: boolean }>("DELETE", "/v1/admin/accounts/" + encodeURIComponent(id));
  /** Federation hub members as this gateway reads them (server side, DGW_HUB_ADMIN_URL); {configured:false} when not set. */
  hub = () => this.json<HubInfo>("GET", "/v1/admin/hub");
  /** How the hub's pool would split n projects (the gateway runs the placement mirror; advice only). */
  whatIf = (n: number) => this.json<WhatIf>("GET", "/v1/admin/hub/what-if?projects=" + encodeURIComponent(String(n)));
  // Cluster changes: the gateway re-checks them and sends them to the hub with its admin key (the browser never holds a hub key).
  createCluster = (name: string, label: string) => this.json<{ changed: true }>("POST", "/v1/admin/hub/clusters", { name, label });
  relabelCluster = (name: string, label: string) => this.json<{ changed: true }>("PATCH", "/v1/admin/hub/clusters/" + encodeURIComponent(name), { label });
  deleteCluster = (name: string) => this.json<{ changed: true }>("DELETE", "/v1/admin/hub/clusters/" + encodeURIComponent(name));
  /** Pins a project's pool requests to a hub cluster ("" removes the pin); web admin only. */
  pinProject = (id: string, cluster: string) => this.json<{ id: string; cluster: string }>("PUT", "/v1/admin/hub/projects/" + encodeURIComponent(id) + "/cluster", { cluster });
  moveMember = (member_id: string, cluster: string) => this.json<{ changed: true }>("POST", "/v1/admin/hub/members/cluster", { member_id, cluster });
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
  // Experimental features (ADR-022): Auto Improve toggles, missions, status log, stats and proposals.
  expOverview = () => this.json<ExpOverview>("GET", "/v1/experimental");
  expFlags = (id: string) => this.json<ExpFlags>("GET", this.fp(id, "/experimental"));
  setExpFlags = (id: string, v: { auto_improve: boolean; resource_scope: "own" | "public" }) => this.json<ExpFlags>("PUT", this.fp(id, "/experimental"), v);
  missions = () => this.json<{ data: Mission[] }>("GET", "/v1/missions").then((r) => r.data);
  missionStats = () => this.json<MissionStats>("GET", "/v1/missions/stats");
  startMission = (project_id: string, goal: string, model: string) => this.json<Mission>("POST", "/v1/missions", { project_id, kind: "improve", goal, model });
  controlMission = (id: string, verb: "pause" | "resume" | "stop") => this.json<Mission>("POST", `/v1/missions/${encodeURIComponent(id)}/${verb}`, {});
  missionEvents = (id: string) => this.json<{ data: MissionEvent[] }>("GET", `/v1/missions/${encodeURIComponent(id)}/events`).then((r) => r.data);
  proposals = (id: string) => this.json<{ data: Proposal[] }>("GET", this.fp(id, "/proposals")).then((r) => r.data);
  decideProposal = (id: string, pid: string, verb: "accept" | "dismiss" | "snooze") => this.json<Proposal>("POST", this.fp(id, `/proposals/${encodeURIComponent(pid)}/${verb}`), verb === "snooze" ? { days: 7 } : {});
  overview = () => this.json<Overview>("GET", "/v1/admin/overview");
  recommendations = () => this.json<{ data: Recommendation[]; note: string }>("GET", "/v1/admin/recommendations").then((r) => r.data);
  decide = (id: string, action: "approve" | "dismiss") => this.json<Recommendation>("POST", `/v1/admin/recommendations/${encodeURIComponent(id)}/${action}`);
  /** Model-written explanation of the open recommendations (advice only; nothing reads it). */
  advice = () => this.json<{ text: string; model: string; cached: boolean; note: string }>("POST", "/v1/admin/recommendations/advice");
  refreshOverview = () => this.json<Overview>("POST", "/v1/admin/overview/refresh");
}

export interface ExpOverview { auto_improve: { available: boolean }; autopilot: { available: boolean }; disabled?: boolean; tokens_today?: number; caps?: Record<string, number> }
export interface ExpFlags { auto_improve: boolean; autopilot: boolean; resource_scope: "own" | "public" }
export interface Mission { id: string; kind: string; project_id: string; state: string; reason: string; goal: string; cycle: number; max_cycles: number; tokens: number; proposals_created: number; resource_scope: string; model: string }
export interface MissionEvent { seq: number; at: number; type: string; text?: string }
export interface Proposal { id: string; title: string; kind: string; rationale: string; effort: string; steps: string[]; sources: string[]; state: string }
export interface MissionStats { missions: Record<string, number>; cycles: number; tokens: number; tokens_today: number; tokens_per_day_cap: number; proposals: Record<string, number> }

export interface Overview {
  gateway: { id: string | null; discovery: boolean; projects: boolean; uptime_s: number };
  own: { nodes_total: number; nodes_online: number; inflight: number; nodes: { id: string; name: string; kind: string; tier: string; trust: string; online: boolean; models: number; inflight: number; failures: number }[] };
  attach?: { enabled: boolean; gateway_id?: string; gateway_public_key_hex?: string; port?: number; tls?: boolean };
  advice?: { enabled: boolean; model: string };
  federation?: { enabled: boolean; state?: "starting" | "connected" | "disconnected" | "left"; member_id?: string; hub_id?: string | null; last_error?: string | null; running?: number; counts?: Record<string, number> };
  peers: { enabled: boolean; last_refresh_unix: number; errors: Record<string, string>; list: { gateway_id: string; region: string; enrollment: string; offers_public: boolean; models: string[]; nodes: { private: number; trusted: number; public: number }; median_ms: number | null; probe_ok: number; probe_fail: number; first_seen_unix: number; reliability: number | null; reliability_recent?: number | null; stale: boolean }[] };
}

export interface Recommendation { id: string; rule: string; severity: "critical" | "warning" | "info"; title: string; why: string; steps: string[]; status: "open" | "approved" | "dismissed" }

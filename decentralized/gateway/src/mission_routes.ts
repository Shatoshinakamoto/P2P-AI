// File: decentralized/gateway/src/mission_routes.ts
// Purpose: HTTP routes of the experimental Auto Improve missions (ADR-022, slice X6); same paths, bodies and codes as the
//   Go gateway (internal/gateway/missions_api.go) so one web app talks to both.
// Routes: GET /v1/experimental; GET|PUT /v1/projects/{id}/experimental; GET /v1/projects/{id}/proposals;
//   POST /v1/projects/{id}/proposals/{prp}/accept|dismiss|snooze; POST|GET /v1/missions; GET /v1/missions/stats;
//   GET /v1/missions/{id}[/events?after=N]; POST /v1/missions/{id}/pause|resume|stop; POST /v1/admin/experimental/disable|enable.
// Security controls: every route authenticates first (CWE-306) and counts against the key's rate limit (OWASP API4); the
//   project role is checked per call (CWE-639); a mission the caller may not see answers 404 (CWE-639); allow-listed body
//   fields and ranges (CWE-20); the kill switch is an operator route (admin key from an allowed network).
import { ApiError, type Ctx, type Gateway } from "p2p-gateway";
import type { ApiKey } from "p2p-gateway/core";
import { MissionError, type MissionEngine, type Mission, type Proposal } from "./missions.js";
import { ProjectError, type ProjectStore } from "./projects.js";
import { readJson } from "./project_routes.js";

const MISSION_RE = /^\/v1\/missions\/(msn_[0-9a-f]{16})(\/events|\/pause|\/resume|\/stop)?$/;
const PROJ_RE = /^\/v1\/projects\/(prj-[0-9a-f]{16})\/(experimental|proposals)(?:\/(prp_[0-9a-f]{16})\/(accept|dismiss|snooze))?$/;

/** True when the path belongs to this module. */
export const isMissionPath = (p: string): boolean => p === "/v1/experimental" || p === "/v1/missions" || p.startsWith("/v1/missions/") ||
  p === "/v1/admin/experimental/disable" || p === "/v1/admin/experimental/enable" || PROJ_RE.test(p);
export const isMissionAdminPath = (p: string): boolean => p.startsWith("/v1/admin/experimental/");

const view = (m: Mission) => ({ object: "mission", id: m.id, kind: m.kind, project_id: m.project_id, key_id: m.key_id, model: m.model, goal: m.goal, resource_scope: m.resource_scope,
  state: m.state, reason: m.reason, cycle: m.cycle, max_cycles: m.max_cycles, max_hours: m.max_hours, interval_s: m.interval_s, tokens: m.tokens, failures: m.failures,
  proposals_created: m.proposals_created, created_at: m.created_at, started_at: m.started_at, updated_at: m.updated_at, next_at: m.next_at });
const pview = (p: Proposal, now: number) => ({ object: "proposal", id: p.id, mission_id: p.mission_id, title: p.title, kind: p.kind, rationale: p.rationale, effort: p.effort,
  steps: p.steps, sources: p.sources, state: p.state === "snoozed" && p.snoozed_until <= now ? "new" : p.state, created_at: p.created_at, decided_at: p.decided_at, snoozed_until: p.snoozed_until, cycle: p.cycle });

/** Handles one request. Throws ApiError; the caller turns it into the JSON error answer. */
export async function missionRoute(gw: Gateway, store: ProjectStore | undefined, eng: MissionEngine | undefined, c: Ctx): Promise<void> {
  try { await dispatch(gw, store, eng, c); } catch (e) {
    if (e instanceof MissionError || e instanceof ProjectError) throw new ApiError(e.status, e.message, e.code);
    throw e;
  }
}

async function dispatch(gw: Gateway, store: ProjectStore | undefined, eng: MissionEngine | undefined, c: Ctx): Promise<void> {
  const method = c.req.method ?? "GET", p = c.url.pathname;
  const key = gw.auth(c, p.startsWith("/v1/admin/")); gw.enforce(key);
  const admin = key.role === "admin";
  const send = (b: unknown, s = 200) => gw.send(c.res, s, b);
  const off = () => new ApiError(503, "experimental missions are not enabled on this gateway", "service_unavailable");
  const now = Math.floor(Date.now() / 1000);

  if (p === "/v1/experimental" && method === "GET") {
    const out: Record<string, unknown> = { object: "experimental", auto_improve: { available: !!eng }, autopilot: { available: false } };
    if (eng) Object.assign(out, { disabled: eng.disabled, tokens_today: eng.tokensToday(key.id), caps: { max_active: eng.cfg.maxActive, max_per_key: eng.cfg.maxPerKey, max_cycles: eng.cfg.maxCycles,
      max_hours: eng.cfg.maxHours, min_cycle_s: eng.cfg.minCycleS, tokens_per_day: eng.cfg.tokensPerDay } });
    return send(out);
  }
  if (!eng || !store) throw off();

  if (isMissionAdminPath(p)) {
    if (method !== "POST") throw new ApiError(405, "method not allowed", "method_not_allowed");
    const disable = p.endsWith("/disable");
    const stopped = eng.setDisabled(disable);
    return send({ object: "experimental", disabled: disable, stopped });
  }

  const pm = PROJ_RE.exec(p);
  if (pm) {
    const [, pid, what, prp, verb] = pm;
    if (what === "experimental") {
      if (method === "GET") { store.access(pid, key.id, admin, "viewer"); return send(flagsView(pid, eng)); }
      if (method === "PUT") {
        store.access(pid, key.id, admin, "owner");
        const b = await readJson(c.req, 4096);
        let on = false, scope: "own" | "public" = "own";
        for (const [k, v] of Object.entries(b)) {
          if (k === "auto_improve") { if (typeof v !== "boolean") throw new ApiError(400, "auto_improve must be true or false", "invalid_request"); on = v; }
          else if (k === "resource_scope") { if (v !== "own" && v !== "public") throw new ApiError(400, "resource_scope must be own or public", "invalid_request"); scope = v; }
          else if (k === "autopilot") { if (v !== false) throw new ApiError(400, "autopilot is not available in this version", "not_available"); }
          else throw new ApiError(400, "unknown field", "invalid_request");
        }
        eng.setFlags(pid, key.id, { auto_improve: on, resource_scope: scope });
        return send(flagsView(pid, eng));
      }
    } else if (!prp && method === "GET") {
      store.access(pid, key.id, admin, "viewer");
      return send({ object: "list", project_id: pid, data: [...eng.proposals(pid)].sort((a, b) => b.created_at - a.created_at).map((x) => pview(x, now)) });
    } else if (prp && method === "POST") {
      store.access(pid, key.id, admin, "editor");
      let days = 0;
      if (verb === "snooze") {
        const b = await readJson(c.req, 1024);
        if (typeof b.days !== "number" || !Number.isInteger(b.days) || b.days < 1 || b.days > 90) throw new ApiError(400, "days must be a whole number from 1 to 90", "invalid_request");
        days = b.days;
      }
      return send(pview(eng.decide(pid, prp, verb as "accept" | "dismiss" | "snooze", key.id, days), now));
    }
    throw new ApiError(405, "method not allowed", "method_not_allowed");
  }

  if (p === "/v1/missions" && method === "POST") {
    const b = await readJson(c.req, 16 * 1024);
    const pid = typeof b.project_id === "string" ? b.project_id : "";
    const m = store.access(pid, key.id, admin, "editor"); // 404 for a stranger, 403 for a viewer
    const role = store.roleOf(m, key.id, admin) ?? "viewer";
    return send(view(eng.create(key, role, b)), 202);
  }
  if (p === "/v1/missions" && method === "GET") return send({ object: "list", data: [...eng.missions()].reverse().filter((m) => admin || m.key_id === key.id).map(view) });
  if (p === "/v1/missions/stats" && method === "GET") {
    const mine = eng.missions().filter((m) => admin || m.key_id === key.id), pids = new Set(mine.map((m) => m.project_id));
    const missions: Record<string, number> = {}, props: Record<string, number> = {};
    let cycles = 0, tokens = 0, created = 0;
    for (const m of mine) { missions[m.state] = (missions[m.state] ?? 0) + 1; cycles += m.cycle; tokens += m.tokens; created += m.proposals_created; }
    for (const pid of pids) for (const x of eng.proposals(pid)) { const s = pview(x, now).state; props[s] = (props[s] ?? 0) + 1; }
    return send({ object: "missions.stats", missions, cycles, tokens, proposals_created: created, proposals: props, tokens_today: eng.tokensToday(key.id), tokens_per_day_cap: eng.cfg.tokensPerDay, disabled: eng.disabled });
  }
  const mm = MISSION_RE.exec(p);
  if (mm) {
    const m = eng.mission(mm[1]);
    if (!m || !canSee(store, key, m)) throw new ApiError(404, "no such mission", "not_found"); // CWE-639
    const sub = mm[2] ?? "";
    if (sub === "" && method === "GET") return send(view(m));
    if (sub === "/events" && method === "GET") {
      const after = Number(c.url.searchParams.get("after") ?? 0) || 0;
      return send({ object: "list", mission_id: m.id, last_seq: m.seq, data: m.events.filter((e) => e.seq > after) });
    }
    if (method === "POST" && sub && sub !== "/events") { eng.control(m, sub.slice(1) as "pause" | "resume" | "stop"); return send(view(m)); }
    throw new ApiError(405, "method not allowed", "method_not_allowed");
  }
  throw new ApiError(404, "not found", "not_found");
}

/** The delegate, the project's owner (the admin key counts as owner) may read and control a mission. */
function canSee(store: ProjectStore, key: ApiKey, m: Mission): boolean {
  if (key.role === "admin" || key.id === m.key_id) return true;
  try { store.access(m.project_id, key.id, false, "owner"); return true; } catch { return false; }
}

function flagsView(pid: string, eng: MissionEngine) {
  const f = eng.flags(pid);
  return { object: "project.experimental", project_id: pid, auto_improve: f.auto_improve, autopilot: false, resource_scope: f.resource_scope, set_at: f.at };
}

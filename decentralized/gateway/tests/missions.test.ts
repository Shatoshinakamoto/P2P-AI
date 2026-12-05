// File: decentralized/gateway/tests/missions.test.ts
// Purpose: tests of the experimental Auto Improve missions (ADR-022, slice X6): off by default, toggles and roles, caps,
//   re-authorisation every cycle, proposals, restart, kill switch, project erasure and the parsers.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv, DConfigError } from "../src/config.js";
import { cleanText, defaultMissionConfig, parseProposals, type MissionConfig } from "../src/missions.js";

const ADMIN = "admin-key-0123456789abcdef";
const GOOD = `Sure! {"proposals":[
 {"title":"Add a CLI quick start","kind":"feature","rationale":"Newcomers need one command.","effort":"small","steps":["write docs","add example"],"sources":["https://example.com/docs"]},
 {"title":"Support a CI webhook","kind":"integration","rationale":"CI can trigger runs.","effort":"medium"}]}`;

async function env(over: Partial<MissionConfig> = {}, on = true) {
  const dir = mkdtempSync(path.join(tmpdir(), "dgw-m-"));
  const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.enrollToken = "enroll-token-0123456789"; cfg.signingKey = "sign"; cfg.stateFile = path.join(dir, "keys.json");
  cfg.ipRateRps = 1000; cfg.ipRateBurst = 1000; cfg.keyRateRps = 1000; cfg.keyRateBurst = 1000;
  const mk = () => new DecentralizedGateway(cfg, { ...defaultDConfig(), projectsDir: path.join(dir, "p"), missions: on ? { ...defaultMissionConfig(), ...over } : null });
  let gw = mk(); let port = await gw.listen(0, "127.0.0.1");
  const call = async (method: string, p: string, key: string | null, body?: unknown) => {
    const r = await fetch(`http://127.0.0.1:${port}${p}`, { method, headers: { ...(key ? { Authorization: "Bearer " + key } : {}), ...(body !== undefined ? { "Content-Type": "application/json" } : {}) }, body: body !== undefined ? JSON.stringify(body) : undefined });
    let json: any = null; try { json = await r.json(); } catch { /* none */ }
    return { status: r.status, json };
  };
  const newKey = async (name: string) => { const r = await call("POST", "/v1/admin/keys", ADMIN, { name }); return { key: r.json.key as string, id: r.json.id as string }; };
  const project = async (key: string) => (await call("POST", "/v1/projects", key, { name: "Demo" })).json.id as string;
  const script = (answers: string[], tokens = 100) => {
    const s = { calls: 0, need: "" };
    gw.missions!.ask = async (_k, need) => { s.calls++; s.need = need; const a = answers.shift(); if (a === undefined) throw new Error("no answer"); return { text: a, tokens }; };
    return s;
  };
  const cycle = async (id: string) => { gw.missions!.mission(id)!.next_at = 0; await Promise.all(gw.missions!.due()); };
  const start = async (key: string, pid: string, extra: Record<string, unknown> = {}) => {
    assert.equal((await call("PUT", `/v1/projects/${pid}/experimental`, key, { auto_improve: true })).status, 200);
    const r = await call("POST", "/v1/missions", key, { project_id: pid, kind: "improve", goal: "grow adoption among self-hosters", model: "m", ...extra });
    assert.equal(r.status, 202, JSON.stringify(r.json)); return r.json.id as string;
  };
  const restart = async () => { await gw.close(); gw = mk(); port = await gw.listen(0, "127.0.0.1"); };
  return { dir, call, newKey, project, script, cycle, start, restart, gw: () => gw, close: async () => { await gw.close(); rmSync(dir, { recursive: true, force: true }); } };
}

test("missions are off without DGW_AUTO_IMPROVE", async () => {
  const e = await env({}, false);
  try {
    const a = await e.newKey("a"); const pid = await e.project(a.key);
    const o = await e.call("GET", "/v1/experimental", a.key);
    assert.equal(o.status, 200); assert.equal(o.json.auto_improve.available, false); assert.equal(o.json.autopilot.available, false);
    assert.equal((await e.call("POST", "/v1/missions", a.key, { project_id: pid, kind: "improve" })).status, 503);
    assert.equal((await e.call("PUT", `/v1/projects/${pid}/experimental`, a.key, { auto_improve: true })).status, 503);
    assert.equal((await e.call("GET", "/v1/experimental", null)).status, 401);
  } finally { await e.close(); }
});

test("config: off by default, needs projects, caps are range checked", () => {
  assert.equal(dConfigFromEnv({}).missions, null);
  assert.throws(() => dConfigFromEnv({ DGW_AUTO_IMPROVE: "on" }), DConfigError);
  assert.throws(() => dConfigFromEnv({ DGW_AUTO_IMPROVE: "yes", DGW_PROJECTS_DIR: "/x" }), DConfigError);
  assert.equal(dConfigFromEnv({ DGW_AUTO_IMPROVE: "on", DGW_PROJECTS_DIR: "/x" }).missions!.maxCycles, 20);
  for (const bad of [{ DGW_MISSION_MAX_ACTIVE: "0" }, { DGW_MISSION_MAX_PER_KEY: "9" }, { DGW_MISSION_MIN_CYCLE_S: "10" }, { DGW_MISSION_TOKENS_PER_DAY: "-1" }, { DGW_MISSION_MAX_HOURS: "1.5" }, { DGW_MISSION_MAX_CYCLES: "abc" }])
    assert.throws(() => dConfigFromEnv({ DGW_AUTO_IMPROVE: "on", DGW_PROJECTS_DIR: "/x", ...bad }), DConfigError, JSON.stringify(bad));
});

test("toggle is owner only; start needs the toggle, an editor and valid input; one per project", async () => {
  const e = await env();
  try {
    const owner = await e.newKey("owner"), viewer = await e.newKey("viewer"), editor = await e.newKey("editor"), stranger = await e.newKey("stranger");
    const pid = await e.project(owner.key);
    await e.call("POST", `/v1/projects/${pid}/members`, owner.key, { key_id: viewer.id, role: "viewer" });
    await e.call("POST", `/v1/projects/${pid}/members`, owner.key, { key_id: editor.id, role: "editor" });
    const url = `/v1/projects/${pid}/experimental`;
    const g = await e.call("GET", url, viewer.key); assert.equal(g.json.auto_improve, false); assert.equal(g.json.resource_scope, "own");
    const body = { project_id: pid, kind: "improve", goal: "find integrations", model: "m" };
    assert.equal((await e.call("POST", "/v1/missions", owner.key, body)).json.error.code, "project_toggle_off");
    assert.equal((await e.call("PUT", url, editor.key, { auto_improve: true })).status, 403);
    assert.equal((await e.call("PUT", url, stranger.key, { auto_improve: true })).status, 404);
    assert.equal((await e.call("PUT", url, owner.key, { auto_improve: "yes" })).status, 400);
    assert.equal((await e.call("PUT", url, owner.key, { auto_improve: true, resource_scope: "all" })).status, 400);
    assert.equal((await e.call("PUT", url, owner.key, { auto_improve: true, extra: 1 })).status, 400);
    assert.equal((await e.call("PUT", url, owner.key, { autopilot: true })).status, 400);
    assert.equal((await e.call("PUT", url, owner.key, { auto_improve: true })).status, 200);
    assert.equal((await e.call("POST", "/v1/missions", viewer.key, body)).status, 403);
    assert.equal((await e.call("POST", "/v1/missions", stranger.key, body)).status, 404);
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, kind: "autopilot" })).json.error.code, "not_available");
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, goal: "x" })).status, 400);
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, goal: "bad\u0000goal" })).status, 400);
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, interval_s: 5 })).status, 400);
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, max_cycles: 9999 })).status, 400);
    assert.equal((await e.call("POST", "/v1/missions", owner.key, { ...body, surprise: 1 })).status, 400);
    const r = await e.call("POST", "/v1/missions", editor.key, body); assert.equal(r.status, 202); const id = r.json.id;
    assert.equal((await e.call("POST", "/v1/missions", owner.key, body)).json.error.code, "mission_exists");
    assert.equal((await e.call("GET", `/v1/missions/${id}`, owner.key)).status, 200);
    assert.equal((await e.call("GET", `/v1/missions/${id}`, viewer.key)).status, 404);
    assert.equal((await e.call("POST", `/v1/missions/${id}/stop`, stranger.key)).status, 404);
    assert.equal((await e.call("GET", "/v1/missions", viewer.key)).json.data.length, 0);
    await e.call("PUT", url, owner.key, { auto_improve: false });
    const m = (await e.call("GET", `/v1/missions/${id}`, owner.key)).json; assert.equal(m.state, "stopped"); assert.equal(m.reason, "project_toggle_off");
  } finally { await e.close(); }
});

test("a cycle stores proposals, skips duplicates, and the owner triages them", async () => {
  const e = await env();
  try {
    const o = await e.newKey("o"), s = await e.newKey("s"); const pid = await e.project(o.key);
    const sc = e.script([GOOD, GOOD]);
    const id = await e.start(o.key, pid);
    await e.cycle(id);
    let m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json;
    assert.equal(m.cycle, 1); assert.equal(m.tokens, 100); assert.equal(m.proposals_created, 2); assert.equal(m.state, "running"); assert.equal(sc.need, "trusted");
    await e.cycle(id);
    m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.cycle, 2); assert.equal(m.proposals_created, 2);
    const props = (await e.call("GET", `/v1/projects/${pid}/proposals`, o.key)).json.data; assert.equal(props.length, 2);
    const pu = `/v1/projects/${pid}/proposals/${props[0].id}`;
    assert.equal((await e.call("POST", `${pu}/accept`, s.key)).status, 404);
    assert.equal((await e.call("POST", `${pu}/accept`, o.key)).json.state, "accepted");
    assert.equal((await e.call("POST", `${pu}/snooze`, o.key, { days: 0 })).status, 400);
    assert.equal((await e.call("POST", `${pu}/snooze`, o.key, { days: 3 })).json.state, "snoozed");
    assert.equal((await e.call("POST", `/v1/projects/${pid}/proposals/prp_0000000000000000/dismiss`, o.key)).status, 404);
    const st = (await e.call("GET", "/v1/missions/stats", o.key)).json; assert.equal(st.cycles, 2); assert.equal(st.tokens, 200); assert.equal(st.tokens_today, 200);
    assert.ok((await e.call("GET", `/v1/missions/${id}/events?after=1`, o.key)).json.data.length > 0);
    assert.equal((await e.call("POST", `/v1/missions/${id}/stop`, o.key)).status, 200);
    assert.equal((await e.call("POST", `/v1/missions/${id}/stop`, o.key)).status, 409);
    assert.equal((await e.call("POST", `/v1/missions/${id}/resume`, o.key)).status, 409);
  } finally { await e.close(); }
});

test("bad answers pause after three failures; resume works; the daily token cap pauses before the next call", async () => {
  const e = await env({ tokensPerDay: 1000 });
  try {
    const o = await e.newKey("o"); const pid = await e.project(o.key);
    e.script(["no json", '{"proposals":[{"title":"x","kind":"bogus"}]}', "{broken"]);
    const id = await e.start(o.key, pid);
    for (let i = 0; i < 3; i++) await e.cycle(id);
    let m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.state, "paused"); assert.equal(m.reason, "model_errors"); assert.equal(m.cycle, 0);
    const sc = e.script([GOOD, GOOD], 1500);
    assert.equal((await e.call("POST", `/v1/missions/${id}/resume`, o.key)).status, 200);
    await e.cycle(id); await e.cycle(id);
    m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.state, "paused"); assert.equal(m.reason, "daily_tokens"); assert.equal(sc.calls, 1);
  } finally { await e.close(); }
});

test("the cycle cap completes a mission", async () => {
  const e = await env({ maxCycles: 1 });
  try {
    const o = await e.newKey("o"); const pid = await e.project(o.key);
    e.script([GOOD, GOOD]); const id = await e.start(o.key, pid);
    await e.cycle(id); await e.cycle(id);
    const m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.state, "completed"); assert.equal(m.reason, "max_cycles");
  } finally { await e.close(); }
});

test("the per-key cap refuses a second running mission", async () => {
  const e = await env();
  try {
    const o = await e.newKey("o"); const p1 = await e.project(o.key), p2 = await e.project(o.key);
    await e.start(o.key, p1);
    await e.call("PUT", `/v1/projects/${p2}/experimental`, o.key, { auto_improve: true });
    const r = await e.call("POST", "/v1/missions", o.key, { project_id: p2, kind: "improve", goal: "second one", model: "m" });
    assert.equal(r.status, 429); assert.equal(r.json.error.code, "mission_limit");
  } finally { await e.close(); }
});

test("lost access, removed key and the kill switch stop a mission without a model call", async () => {
  const e = await env();
  try {
    const o = await e.newKey("o"), ed = await e.newKey("ed"); const pid = await e.project(o.key);
    await e.call("POST", `/v1/projects/${pid}/members`, o.key, { key_id: ed.id, role: "editor" });
    const sc = e.script([GOOD, GOOD]);
    await e.call("PUT", `/v1/projects/${pid}/experimental`, o.key, { auto_improve: true });
    const id = (await e.call("POST", "/v1/missions", ed.key, { project_id: pid, kind: "improve", goal: "grow the project", model: "m" })).json.id;
    await e.call("DELETE", `/v1/projects/${pid}/members`, o.key, { key_id: ed.id });
    await e.cycle(id);
    let m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.state, "stopped"); assert.equal(m.reason, "access_lost"); assert.equal(sc.calls, 0);
    // a deleted delegate key (its own projects would go with it, so the delegate is an editor here)
    const ed2 = await e.newKey("ed2");
    await e.call("POST", `/v1/projects/${pid}/members`, o.key, { key_id: ed2.id, role: "editor" });
    await e.call("PUT", `/v1/projects/${pid}/experimental`, o.key, { auto_improve: true });
    const id2 = (await e.call("POST", "/v1/missions", ed2.key, { project_id: pid, kind: "improve", goal: "grow the project", model: "m" })).json.id;
    assert.equal((await e.call("DELETE", `/v1/admin/keys/${ed2.id}`, ADMIN)).status, 200);
    assert.equal(e.gw().missions!.mission(id2)!.state, "running");
    await e.cycle(id2);
    assert.equal(e.gw().missions!.mission(id2)!.reason, "key_revoked"); assert.equal(sc.calls, 0);
    // kill switch
    const k = await e.newKey("k"); const p3 = await e.project(k.key); const id3 = await e.start(k.key, p3);
    assert.equal((await e.call("POST", "/v1/admin/experimental/disable", k.key)).status, 403);
    assert.equal((await e.call("POST", "/v1/admin/experimental/disable", ADMIN)).json.stopped, 1);
    m = (await e.call("GET", `/v1/missions/${id3}`, k.key)).json; assert.equal(m.reason, "admin_kill");
    assert.equal((await e.call("POST", "/v1/missions", k.key, { project_id: p3, kind: "improve", goal: "again please", model: "m" })).json.error.code, "experimental_disabled");
    assert.equal((await e.call("POST", "/v1/admin/experimental/enable", ADMIN)).status, 200);
    assert.equal((await e.call("POST", "/v1/missions", k.key, { project_id: p3, kind: "improve", goal: "again please", model: "m" })).status, 202);
  } finally { await e.close(); }
});

test("a running mission comes back paused after a restart, the kill switch survives, deleting a project removes its data", async () => {
  const e = await env();
  try {
    const o = await e.newKey("o"); const pid = await e.project(o.key);
    e.script([GOOD]); const id = await e.start(o.key, pid); await e.cycle(id);
    await e.restart();
    const m = (await e.call("GET", `/v1/missions/${id}`, o.key)).json; assert.equal(m.state, "paused"); assert.equal(m.reason, "gateway_restart");
    assert.equal((await e.call("GET", `/v1/projects/${pid}/proposals`, o.key)).json.data.length, 2);
    await e.call("POST", "/v1/admin/experimental/disable", ADMIN);
    await e.restart();
    assert.equal((await e.call("GET", "/v1/experimental", o.key)).json.disabled, true);
    await e.call("POST", "/v1/admin/experimental/enable", ADMIN);
    assert.equal((await e.call("DELETE", `/v1/projects/${pid}`, o.key)).status, 200);
    assert.equal((await e.call("GET", `/v1/missions/${id}`, o.key)).status, 404);
    assert.equal(e.gw().missions!.proposals(pid).length, 0);
  } finally { await e.close(); }
});

test("parseProposals and cleanText bound and clean model text", () => {
  assert.equal(parseProposals("I cannot help").err, "no_json");
  assert.equal(parseProposals('{"proposals":[}').err, "bad_json");
  assert.equal(parseProposals('{"proposals":"many"}').err, "bad_json");
  assert.equal(parseProposals('{"proposals":[]}').err, "no_proposals");
  assert.equal(parseProposals('{"proposals":[{"title":"Good title","kind":"rm -rf"}]}').err, "no_proposals");
  assert.equal(parseProposals('{"proposals":[{"title":"ab","kind":"feature"}]}').err, "no_proposals");
  assert.equal(parseProposals("```json\n" + GOOD + "\n```").ok.length, 2);
  const many = JSON.stringify({ proposals: Array.from({ length: 15 }, (_, i) => ({ title: `Idea number ${i}\u0007\n x`, kind: "Feature", rationale: "a".repeat(5000), effort: "huge",
    steps: ["1", "2", "3", "4", "5", "6"], sources: ["http://insecure.example", "https://ok.example/a b", "https://ok.example/doc", "javascript:alert(1)"] })) });
  const r = parseProposals(many); assert.equal(r.ok.length, 10);
  const p = r.ok[0]; assert.ok(!/[\u0007\n]/.test(p.title)); assert.equal([...p.rationale].length, 600); assert.equal(p.effort, "medium"); assert.equal(p.steps.length, 5);
  assert.deepEqual(p.sources, ["https://ok.example/doc"]); assert.equal(p.kind, "feature");
  assert.equal(cleanText("  a\u0000b\r\n\tc\u202ed  ", 50), "ab cd");
  assert.equal([...cleanText("é".repeat(100), 10)].length, 10);
});

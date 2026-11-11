/**
 * Idle-time self-training in the TypeScript node (ADR-023 slice S2b): src/selftrain.ts and src/selftrain_eval.ts.
 *
 * What is covered:
 * - the shared cross-language cases in spec/vectors.json `self_training` (the Go and Python nodes run the same
 *   ones): the config block, time windows, every blocking condition of the idle detector and their order, the
 *   settling period and the daily budget, eval_job body validation, the answer cap, why a running eval stops, the
 *   probe interval and the Linux power-supply reading;
 * - the node itself against the mock gateway and mock Ollama: capabilities, heartbeat fields, the refusal gate,
 *   every precondition of eval_job in its order, a full run with the request the backend receives, one eval at a
 *   time, preemption by a real inference job, stopping when an idle condition is lost or the model is unloaded, the
 *   per-task deadline and shutdown;
 * - the abortable HTTP stream the worker uses to stop a request without waiting for the backend.
 *
 * Inputs: loopback mocks only, no real model. Host readings a CI runner does not control (load average, power
 * source) are fixed through the node's `probeHook` test seam.
 * SECURITY: these tests pin the fail-closed behaviour: nothing runs unless the operator opted in and the node itself
 * is idle_ready, nothing loads a model, real work always wins (CWE-400, CWE-636, NIST AC-3).
 */
import test from "node:test";
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import os from "node:os";
import path from "node:path";
import { ConfigError, parse } from "../src/config.js";
import { Http, HttpError } from "../src/http.js";
import { Node } from "../src/node.js";
import { IdleTracker, clock, emptyProbe, hostIdleReadings, idleBlockers, idleWorkAllowed, inWindows, linuxOnBattery, localDay,
  selfTrainingCaps, selfTrainingDefaults, type IdleProbe, type SelfTraining } from "../src/selftrain.js";
import { EVAL_MAX_ANSWER_BYTES, EVAL_MAX_PROMPT_BYTES, EVAL_MAX_TASKS, EVAL_MAX_TOKENS, EVAL_PREEMPT_POLL_MS, EVAL_TASK_TIMEOUT_S,
  capAnswer, evalTiming, parseEvalJob, probeEveryS, stopReason } from "../src/selftrain_eval.js";
import { MockGateway, MockOllama, waitFor } from "./mocks.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const SPEC = path.resolve(here, "../../../spec");
const V = JSON.parse(readFileSync(path.join(SPEC, "vectors.json"), "utf8")).self_training;
const D1 = "1".repeat(64), D2 = "2".repeat(64), D3 = "3".repeat(64);
const BASE = '{"node_name":"n","gateway_url":"http://x","gateway_id":"g","gateway_public_key_hex":"' + "a".repeat(64) + '"';
process.env.P2P_NODE_GPU_PROBE = "0"; // deterministic: tests must not depend on the host GPU
const NODE_LIMITS = { max_cpu_util_pct: 95, max_ram_util_pct: 95, max_temp_c: 85 };

// ---------------------------------------------------------------------------------------------------------------
// Shared vectors
// ---------------------------------------------------------------------------------------------------------------
test("self_training: defaults match the vectors and stay opted out", () => {
  assert.deepEqual(selfTrainingDefaults(), V.defaults);
  let cfg = parse(BASE + "}");
  assert.deepEqual(cfg.self_training, V.defaults); assert.equal(cfg.self_training.enabled, false);
  // Enabling with only the switch keeps every default cap.
  cfg = parse(BASE + ',"self_training":{"enabled":true}}');
  assert.deepEqual(cfg.self_training, { ...V.defaults, enabled: true });
});

test("self_training: spec/node.example.json shows exactly the defaults", () => {
  const example = JSON.parse(readFileSync(path.join(SPEC, "node.example.json"), "utf8"));
  assert.deepEqual(example.self_training, V.defaults); assert.equal(example.self_training.enabled, false);
});

test("self_training: config vectors", () => {
  assert.ok(V.config.length >= 50);
  for (const c of V.config) {
    const text = BASE + ',"self_training":' + c.json + "}";
    if (c.ok) {
      const st = parse(text).self_training;
      assert.deepEqual(Object.keys(st).sort(), Object.keys(V.defaults).sort(), c.name); // unknown keys never reach the running config
    } else assert.throws(() => parse(text), ConfigError, c.name);
  }
});

test("self_training: config details of this node", () => {
  // Behaviour the shared vectors leave open, pinned for the TypeScript node.
  assert.deepEqual(parse(BASE + ',"self_training":null}').self_training, V.defaults); // null block = absent
  const st = parse(BASE + ',"self_training":{"idle_after_s":null,"kinds":null,"windows":null}}').self_training;
  assert.equal(st.idle_after_s, 600); assert.deepEqual(st.kinds, []); assert.deepEqual(st.windows, []); // as the Go decoder does
  assert.throws(() => parse(BASE + ',"self_training":{"enabled":true,"kinds":null}}'), ConfigError);
  // A number too large for a double decodes as Infinity; it is not a number in range.
  for (const bad of ['{"max_gpu_util_pct":1e999}', '{"max_disk_gb":1e999}', '{"idle_after_s":1e999}'])
    assert.throws(() => parse(BASE + ',"self_training":' + bad + "}"), ConfigError, bad);
  // The error names the key.
  assert.throws(() => parse(BASE + ',"self_training":{"preempt_s":0}}'), /self_training\.preempt_s/);
  // Two configs never share one defaults list.
  const a = parse(BASE + "}"), b = parse(BASE + "}");
  a.self_training.kinds.push("train");
  assert.deepEqual(b.self_training.kinds, ["eval"]); assert.deepEqual(selfTrainingDefaults().kinds, ["eval"]);
  // SECURITY: a "__proto__" key in the block is an unknown key like any other (CWE-1321).
  const p = parse(BASE + ',"self_training":{"__proto__":{"enabled":true},"constructor":1}}').self_training;
  assert.equal(p.enabled, false); assert.equal(({} as any).enabled, undefined);
});

test("self_training: window vectors", () => {
  for (const c of V.windows) assert.equal(inWindows(c.windows, c.minute), c.expect, c.name);
});

test("self_training: blocker vectors (every condition, in the fixed order)", () => {
  assert.ok(V.blockers.length >= 30);
  for (const c of V.blockers)
    assert.deepEqual(idleBlockers({ ...c.node, self_training: c.self_training }, { ...emptyProbe(), ...c.probe }), c.expect, c.name);
});

test("self_training: tracker vectors (settling, reset by work, daily budget)", () => {
  for (const c of V.tracker) {
    const cfg = { ...NODE_LIMITS, self_training: c.self_training as SelfTraining };
    const start = new Date(c.start); // no zone in the text: local time, as the node's clock
    const tr = new IdleTracker();
    c.steps.forEach((step: any, i: number) => {
      const now = new Date(start.getTime() + step.at_s * 1000);
      if (step.spend_min !== undefined) tr.spend(localDay(now), step.spend_min);
      const p: IdleProbe = { ...emptyProbe(), active_jobs: step.active_jobs, gpu_known: true, on_battery: "no", user_input_age_s: 10000,
        user_input_known: true, ...clock(now, step.at_s) };
      const [ready, blocked] = tr.observe(cfg, p);
      assert.equal(ready, step.ready, `${c.name} step ${i}`); assert.deepEqual(blocked, step.blocked_by, `${c.name} step ${i}`);
      const snap = tr.snapshot();
      assert.equal(snap.ready, ready); assert.deepEqual(snap.blockers, blocked);
      assert.ok(Math.abs(snap.minutes - step.minutes_used) < 1e-9, `${c.name} step ${i} minutes`);
    });
  }
});

test("self_training: the settling period uses the monotonic clock", () => {
  // A wall clock that jumps forward (daylight saving, a time sync) must not make the node ready early.
  const cfg = { ...NODE_LIMITS, self_training: { ...V.defaults, enabled: true } as SelfTraining };
  const tr = new IdleTracker();
  const quiet = { ...emptyProbe(), gpu_known: true, on_battery: "no", user_input_known: false };
  const t0 = new Date(2026, 2, 29, 1, 59, 0);
  assert.deepEqual(tr.observe(cfg, { ...quiet, ...clock(t0, 100) }), [false, ["settling"]]);
  const jumped = new Date(t0.getTime() + 3601 * 1000); // the wall clock says an hour passed; one second did
  assert.deepEqual(tr.observe(cfg, { ...quiet, ...clock(jumped, 101) }), [false, ["settling"]]);
  assert.deepEqual(tr.observe(cfg, { ...quiet, ...clock(jumped, 700) }), [true, []]);
});

test("self_training: eval_job vectors", () => {
  assert.ok(V.eval_job.length >= 40);
  for (const c of V.eval_job) {
    const job = parseEvalJob(c.body);
    assert.equal(job !== undefined, c.ok, c.name);
    if (job) {
      assert.equal(job.digest, c.body.model_digest); assert.equal(job.tasks.length, c.body.tasks.length);
      assert.ok(Number.isInteger(job.maxTokens)); assert.equal(job.maxTokens, c.body.max_tokens);
    }
  }
});

test("self_training: eval_job bodies that are not objects, and odd text", () => {
  for (const body of [null, undefined, [], "x", 5, true]) assert.equal(parseEvalJob(body), undefined);
  // An unpaired surrogate (which JSON.parse lets through) is not text a backend can be given.
  const body = JSON.parse('{"model_digest":"' + D1 + '","tasks":[{"id":"a1","prompt":"x\\ud800"}],"max_tokens":8}');
  assert.equal(parseEvalJob(body), undefined);
  // SECURITY: inherited properties are not fields of the body (CWE-1321).
  const inherited = Object.create({ model_digest: D1, tasks: [{ id: "a1", prompt: "p" }], max_tokens: 8 });
  assert.equal(parseEvalJob(inherited), undefined);
});

test("self_training: eval limits match the vectors", () => {
  const lim = V.eval_limits;
  assert.deepEqual([EVAL_MAX_TASKS, EVAL_MAX_PROMPT_BYTES, EVAL_MAX_TOKENS, EVAL_MAX_ANSWER_BYTES, EVAL_TASK_TIMEOUT_S, EVAL_PREEMPT_POLL_MS],
    [lim.max_tasks, lim.max_prompt_bytes, lim.max_tokens, lim.max_answer_bytes, lim.task_timeout_s, lim.preempt_poll_ms]);
  assert.deepEqual(evalTiming, { taskTimeoutS: lim.task_timeout_s, preemptPollMs: lim.preempt_poll_ms });
});

test("self_training: eval answer vectors (trim, 400-byte cap, no split character)", () => {
  for (const c of V.eval_answer) {
    const got = capAnswer(c.text);
    assert.equal(got, c.expect, c.name); assert.ok(Buffer.byteLength(got, "utf8") <= EVAL_MAX_ANSWER_BYTES, c.name);
  }
  // An unpaired surrogate never leaves the node as broken text: it becomes U+FFFD, as in the Go node.
  assert.equal(capAnswer("ok\ud800"), "ok�");
});

test("self_training: eval stop and probe vectors", () => {
  for (const c of V.eval_stop) assert.equal(stopReason(c.blockers), c.expect, c.name);
  for (const c of V.eval_probe) assert.equal(probeEveryS(c.preempt_s) * 1000, c.every_ms, String(c.preempt_s));
});

test("self_training: Linux power-supply vectors", () => {
  assert.ok(V.power_supply.length >= 15);
  const tmp = mkdtempSync(path.join(os.tmpdir(), "p2pnode-ps-"));
  V.power_supply.forEach((c: any, i: number) => {
    const root = path.join(tmp, String(i), "power_supply");
    if (c.supplies !== null) {
      mkdirSync(root, { recursive: true });
      for (const [name, files] of Object.entries(c.supplies as Record<string, Record<string, string> | null>)) {
        if (files === null) { writeFileSync(path.join(root, name), "not a supply\n"); continue; }
        mkdirSync(path.join(root, name));
        for (const [fname, content] of Object.entries(files)) writeFileSync(path.join(root, name, fname), content);
      }
    }
    assert.equal(linuxOnBattery(root), c.expect, c.name);
  });
});

test("self_training: host readings fail closed where the host cannot be read", () => {
  const [onBattery, age, known] = hostIdleReadings();
  assert.ok(["yes", "no", "unknown"].includes(onBattery)); assert.ok(age >= 0); assert.equal(known, false);
  // Windows and macOS: Node.js has no call for the power source, and the node runs no tool to find out.
  for (const platform of ["win32", "darwin"]) assert.deepEqual(hostIdleReadings(platform), ["unknown", 0, false]);
  // With the defaults an unknown power source blocks idle work; the operator of a desktop can switch the rule off.
  const quiet = { ...emptyProbe(), gpu_known: true, on_battery: "unknown" };
  const on = { ...V.defaults, enabled: true } as SelfTraining;
  assert.deepEqual(idleBlockers({ ...NODE_LIMITS, self_training: on }, quiet), ["battery_unknown"]);
  assert.deepEqual(idleBlockers({ ...NODE_LIMITS, self_training: { ...on, never_on_battery: false } }, quiet), []);
});

test("self_training: the gate and the capabilities summary are pure", () => {
  const off = { self_training: { ...V.defaults } as SelfTraining };
  const on = { self_training: { ...V.defaults, enabled: true } as SelfTraining };
  const both = { self_training: { ...V.defaults, enabled: true, kinds: ["eval", "train"], windows: ["22:00-07:00"] } as SelfTraining };
  assert.deepEqual(idleWorkAllowed(off, "eval_job"), [true, false]);
  assert.deepEqual(idleWorkAllowed(off, "train_job"), [true, false]);
  assert.deepEqual(idleWorkAllowed(off, "run_inference"), [false, true]);
  for (const t of [null, undefined, ["eval_job"], "constructor", "__proto__", "toString"]) assert.deepEqual(idleWorkAllowed(off, t), [false, true]);
  assert.deepEqual(idleWorkAllowed(on, "eval_job"), [true, true]); assert.deepEqual(idleWorkAllowed(on, "train_job"), [true, false]);
  assert.deepEqual(idleWorkAllowed(both, "train_job"), [true, true]);
  // A node that did not opt in reveals nothing but the switch.
  assert.deepEqual(selfTrainingCaps(off), { enabled: false });
  assert.deepEqual(selfTrainingCaps(both), { enabled: true, kinds: ["eval", "train"], windows: ["22:00-07:00"], max_minutes_per_day: 180,
    max_gpu_util_pct: 10, preempt_s: 10 });
});

// ---------------------------------------------------------------------------------------------------------------
// The node against the mock gateway and mock Ollama
// ---------------------------------------------------------------------------------------------------------------
const cmd = (id: string, type: string, body: any = {}) => ({ command_id: id, type, [type]: body });
const err = (r: any) => [r?.error?.code, r?.error?.message];
const evalBody = (o: { digest?: string; maxTokens?: number; tasks?: [string, string][] } = {}) => ({ job_id: "ej1", model_digest: o.digest ?? D1,
  tasks: (o.tasks ?? [["a1", "What is 2+2?"]]).map(([id, prompt]) => ({ id, prompt })), max_tokens: o.maxTokens ?? 32 });
/** The non-empty prompts the mock backend received on /api/generate. */
const evalPrompts = (ol: MockOllama) => ol.requests.filter(([u, b]) => u === "/api/generate" && b.prompt !== "").map(([, b]) => b);
const MANY_WORDS = Array(120).fill("word").join(" ");

async function env(fn: (gw: MockGateway, ol: MockOllama, n: Node) => Promise<void>) {
  const gw = await new MockGateway().start();
  const ol = await new MockOllama({ "llama3.2:1b": D1, "llama3.2:3b": D2, "qwen2.5:7b": D3 }).start();
  const dir = mkdtempSync(path.join(os.tmpdir(), "p2pnode-st-"));
  const cfg = parse(JSON.stringify({ node_name: "t", gateway_url: gw.url, gateway_id: "gw-1", gateway_public_key_hex: gw.pub.toString("hex"),
    identity_key_file: path.join(dir, "k"), ollama_url: ol.url, status_listen: "", hardware: { cpu_cores: 4, ram_gb: 16, gpus: [] },
    max_cpu_util_pct: 100, max_ram_util_pct: 100 }));
  const n = new Node(cfg);
  try { await fn(gw, ol, n); } finally { n.shutdown(); await n.evals.work?.catch(() => {}); await gw.close(); await ol.close(); }
}

/** A node opted in for eval jobs with llama3.2:1b loaded and every host reading idle. `power.battery` lets a test
 * unplug the machine while an eval runs. */
function ev(fn: (gw: MockGateway, ol: MockOllama, n: Node, power: { battery: boolean }) => Promise<void>) {
  return env(async (gw, ol, n) => {
    const power = { battery: false };
    const st = n.cfg.self_training;
    st.enabled = true;
    st.idle_after_s = 0; // no settling period (the config parser's minimum is 60 s)
    st.allow_gpu_with_loaded_models = true; // the mock host reports no GPU figure
    n.probeHook = (p) => { p.cpu_util_pct = 0; p.ram_util_pct = 0; p.temp_c = 0; p.user_input_known = false; p.on_battery = power.battery ? "yes" : "no"; };
    ol.loaded.add("llama3.2:1b");
    await n.cycle();
    await fn(gw, ol, n, power);
  });
}

/** Send one eval_job and wait for its command_result. */
async function evalResult(gw: MockGateway, n: Node, cid: string, body: any) {
  gw.send(cmd(cid, "eval_job", body));
  await n.cycle();
  assert.ok(await waitFor(() => cid in gw.results), `no result for ${cid}`);
  return gw.results[cid];
}

/** Start an eval whose answers take seconds and wait until the backend is working on the first one. */
async function slowEval(gw: MockGateway, ol: MockOllama, n: Node, cid: string, tasks: [string, string][]) {
  ol.chunkDelay = 0.05;
  gw.send(cmd(cid, "eval_job", evalBody({ tasks, maxTokens: 64 })));
  await n.cycle();
  assert.ok(await waitFor(() => n.evals.busy() && evalPrompts(ol).length > 0));
}

test("self_training: a node that did not opt in reports nothing and refuses idle work", () => env(async (gw, ol, n) => {
  await n.cycle();
  assert.deepEqual(gw.capabilities.self_training, { enabled: false });
  const hb = gw.heartbeats.at(-1).status;
  assert.ok(!("idle_ready" in hb) && !("idle_blocked_by" in hb));
  // Refused before any handler, even with a body that would otherwise be invalid; other commands are untouched.
  gw.send(cmd("st1", "eval_job", { job_id: "e1" }));
  gw.send(cmd("st2", "train_job", { job_id: "t1" }));
  gw.send(cmd("st3", "eval_job", evalBody()));
  // SECURITY: a type that only reads as "eval_job" once it is turned into text must meet the same gate.
  gw.send({ command_id: "st4", type: ["eval_job"], eval_job: evalBody() });
  gw.send(cmd("hc", "health_check"));
  await n.cycle();
  for (const cid of ["st1", "st2", "st3", "st4"]) { assert.equal(gw.results[cid].ok, false); assert.deepEqual(err(gw.results[cid]), ["permission_denied", "self_training_disabled"]); }
  assert.equal(gw.results.hc.ok, true); assert.deepEqual(gw.results.hc.capabilities.self_training, { enabled: false });
  assert.deepEqual(evalPrompts(ol), []);
  assert.deepEqual((await n.status()).self_training, { enabled: false, idle_ready: false, idle_blocked_by: [], minutes_used_today: 0 });
}));

test("self_training: an opted-in node reports its caps, heartbeat fields and status", () => env(async (gw, ol, n) => {
  n.cfg.self_training.enabled = true;
  n.probeHook = (p) => { p.on_battery = "no"; };
  await n.cycle();
  assert.deepEqual(gw.capabilities.self_training, { enabled: true, kinds: ["eval"], windows: [], max_minutes_per_day: 180, max_gpu_util_pct: 10, preempt_s: 10 });
  const hb = gw.heartbeats.at(-1).status;
  // A node that just started cannot be ready yet: the conditions must hold for idle_after_s first.
  assert.equal(hb.idle_ready, false); assert.ok(hb.idle_blocked_by.length > 0);
  assert.ok(hb.idle_blocked_by.every((b: unknown) => typeof b === "string" && /^[a-z_]+$/.test(b))); // fixed tokens
  const st = (await n.status()).self_training;
  assert.equal(st.enabled, true); assert.equal(st.idle_ready, false); assert.deepEqual(st.idle_blocked_by, hb.idle_blocked_by);
  // Opted in for eval only: train_job is still refused; eval_job passes the gate and is then judged on its body.
  gw.send(cmd("t", "train_job", { job_id: "t2" }));
  gw.send(cmd("e", "eval_job", { job_id: "e2" }));
  gw.send(cmd("e3", "eval_job", "not an object"));
  await n.cycle();
  assert.deepEqual(err(gw.results.t), ["permission_denied", "self_training_disabled"]);
  assert.deepEqual(err(gw.results.e), ["invalid_argument", "invalid eval_job"]);
  assert.deepEqual(err(gw.results.e3), ["invalid_argument", "invalid eval_job"]);
  // Opted in for train as well: there is no handler, so the command ends as an unknown operation, not as work.
  n.cfg.self_training.kinds = ["eval", "train"];
  gw.send(cmd("t2", "train_job", { job_id: "t3" }));
  await n.cycle();
  assert.equal(gw.results.t2.ok, false); assert.deepEqual(err(gw.results.t2), ["invalid_argument", "unknown_op"]);
}));

test("self_training: the public-network gate comes before the idle gate", () => ev(async (gw, ol, n) => {
  const r = await evalResult(gw, n, "pn", { ...evalBody(), origin: "public_network" });
  assert.deepEqual(err(r), ["permission_denied", "origin_denied"]); assert.deepEqual(evalPrompts(ol), []);
}));

test("self_training: an invalid eval_job body never reaches the backend", () => ev(async (gw, ol, n) => {
  // Every invalid body of the shared vectors, sent as a real signed command to an idle, opted-in node.
  const bad = V.eval_job.filter((c: any) => !c.ok);
  assert.ok(bad.length >= 30);
  for (let i = 0; i < bad.length; i += 16) { // a heartbeat handles at most 32 commands
    bad.slice(i, i + 16).forEach((c: any, j: number) => gw.send(cmd(`bad${i + j}`, "eval_job", c.body)));
    await n.cycle();
  }
  bad.forEach((c: any, i: number) => { assert.equal(gw.results[`bad${i}`]?.ok, false, c.name); assert.deepEqual(err(gw.results[`bad${i}`]), ["invalid_argument", "invalid eval_job"], c.name); });
  assert.deepEqual(evalPrompts(ol), []); assert.equal(n.evals.busy(), false);
}));

test("self_training: an eval_job at the limits runs", () => ev(async (gw, ol, n) => {
  const tasks: [string, string][] = Array.from({ length: EVAL_MAX_TASKS }, (_, i) => ["t" + "x".repeat(i + 1), "p"]);
  tasks[0] = [tasks[0]![0], "p".repeat(EVAL_MAX_PROMPT_BYTES)];
  const r = await evalResult(gw, n, "limits", evalBody({ tasks, maxTokens: EVAL_MAX_TOKENS }));
  assert.equal(r.ok, true); assert.equal(r.eval.outputs.length, 16);
}));

test("self_training: eval_job preconditions, in their order", () => ev(async (gw, ol, n) => {
  // A digest the node does not hold; the gateway's idea of a name is never used.
  assert.deepEqual(err(await evalResult(gw, n, "p1", evalBody({ digest: "9".repeat(64) }))), ["not_found", "model not found"]);
  // Installed but not loaded: an eval never loads a model.
  assert.deepEqual(err(await evalResult(gw, n, "p2", evalBody({ digest: D2 }))), ["failed_precondition", "model_not_loaded"]);
  // allowed_models still applies to idle work (and is checked before "loaded").
  n.cfg.allowed_models = ["qwen2.5:7b"];
  assert.deepEqual(err(await evalResult(gw, n, "p3", evalBody())), ["permission_denied", "model_not_allowed"]);
  assert.deepEqual(err(await evalResult(gw, n, "p3b", evalBody({ digest: D2 }))), ["permission_denied", "model_not_allowed"]);
  n.cfg.allowed_models = [];
  // A node in mode DISABLED does no work at all (checked before the model is even looked up).
  const mode = n.cfg.mode; n.cfg.mode = "DISABLED";
  assert.deepEqual(err(await evalResult(gw, n, "p4", evalBody({ digest: "9".repeat(64) }))), ["permission_denied", "disabled"]);
  n.cfg.mode = mode;
  // Not idle long enough: the gateway asked too early (settling).
  n.cfg.self_training.idle_after_s = 600;
  assert.deepEqual(err(await evalResult(gw, n, "p5", evalBody())), ["resource_exhausted", "not_idle"]);
  n.cfg.self_training.idle_after_s = 0;
  // The day's minute budget is spent.
  n.idle.spend(localDay(), n.cfg.self_training.max_minutes_per_day);
  assert.deepEqual(err(await evalResult(gw, n, "p6", evalBody())), ["resource_exhausted", "not_idle"]);
  assert.deepEqual(evalPrompts(ol), [], "a refused eval_job must never reach the backend");
  assert.deepEqual([...ol.loaded], ["llama3.2:1b"], "an eval must not load or unload a model");
}));

test("self_training: a backend that is down is reported as unavailable", () => ev(async (gw, ol, n) => {
  n.ollama.tags = async () => { throw new Error("down"); };
  assert.deepEqual(err(await evalResult(gw, n, "down", evalBody())), ["unavailable", "backend unavailable"]);
}));

test("self_training: an eval_job runs and returns the answers", () => ev(async (gw, ol, n) => {
  const r = await evalResult(gw, n, "e1", evalBody({ maxTokens: 64, tasks: [["arith_1", "What is 2+2?"], ["str_1", "Reverse abc"]] }));
  assert.equal(r.ok, true); assert.ok(!("error" in r));
  const e = r.eval;
  assert.equal(e.model_digest, D1);
  assert.deepEqual(e.outputs, [{ id: "arith_1", text: "echo:What is 2+2?" }, { id: "str_1", text: "echo:Reverse abc" }]);
  assert.ok(Number.isInteger(e.duration_ms) && e.duration_ms >= 0); assert.deepEqual(Object.keys(e).sort(), ["duration_ms", "model_digest", "outputs"]);
  // What the backend was asked: the node's own model name, fixed sampling, a token cap, and keep_alive -1 so the
  // eval does not change how long the model stays loaded.
  const reqs = evalPrompts(ol);
  assert.equal(reqs.length, 2);
  for (const b of reqs) {
    assert.equal(b.model, "llama3.2:1b"); assert.equal(b.keep_alive, -1); assert.equal(b.stream, true);
    assert.deepEqual(b.options, { num_predict: 64, temperature: 0, seed: 42 });
    assert.deepEqual(Object.keys(b).sort(), ["keep_alive", "model", "options", "prompt", "stream"]); // no tools, no files, no format
  }
  // The time spent is booked against the daily budget, and the worker slot is free again.
  assert.ok(await waitFor(() => !n.evals.busy()));
  assert.ok(n.idle.snapshot().minutes > 0);
}));

test("self_training: the answer is capped at 400 bytes without splitting a character", () => ev(async (gw, ol, n) => {
  // The mock echoes the prompt: about 900 bytes of two-byte characters come back, far over the 400-byte cap.
  const r = await evalResult(gw, n, "cap", evalBody({ maxTokens: 256, tasks: [["long_1", "é ".repeat(300).trim()]] }));
  assert.equal(r.ok, true);
  const text: string = r.eval.outputs[0].text;
  assert.ok(!text.includes("�"), "the cut left half a character");
  const size = Buffer.byteLength(text, "utf8");
  assert.ok(size >= EVAL_MAX_ANSWER_BYTES - 4 && size <= EVAL_MAX_ANSWER_BYTES);
}));

test("self_training: the log names the model and the outcome, never a prompt or an answer", () => ev(async (gw, ol, n) => {
  const lines: string[] = []; const real = console.error;
  console.error = (...a: unknown[]) => { lines.push(a.map(String).join(" ")); };
  let r: any;
  try { r = await evalResult(gw, n, "log", evalBody({ tasks: [["a1", "SECRETPROMPT"]] })); assert.ok(await waitFor(() => !n.evals.busy())); }
  finally { console.error = real; }
  assert.equal(r.ok, true);
  const text = lines.join("\n");
  assert.ok(text.includes('self-training: eval of "llama3.2:1b" started (1 tasks)') && text.includes("completed"), text);
  assert.ok(!text.includes("SECRETPROMPT")); // CWE-532: neither the prompt nor the answer (the mock echoes it) is logged
}));

test("self_training: one eval at a time, and real work preempts it", () => ev(async (gw, ol, n) => {
  await slowEval(gw, ol, n, "slow", [["a1", MANY_WORDS]]);
  // A second eval is refused while the first runs.
  assert.deepEqual(err(await evalResult(gw, n, "second", evalBody({ tasks: [["a1", "hi"]] }))), ["resource_exhausted", "busy"]);
  // The heartbeat says why the node is not idle: its own idle job.
  const hb = gw.heartbeats.at(-1).status;
  assert.equal(hb.idle_ready, false); assert.deepEqual(hb.idle_blocked_by, ["idle_work"]);
  // Real work arrives: the eval yields at once and the inference job runs.
  const started = Date.now();
  gw.send(cmd("real", "run_inference", { job_id: "jr", model_digest: D1, prompt: "w ".repeat(30).trim() }));
  await n.cycle();
  assert.ok(await waitFor(() => "slow" in gw.results));
  assert.equal(gw.results.slow.ok, false); assert.deepEqual(err(gw.results.slow), ["aborted", "preempted"]);
  assert.ok(Date.now() - started < 3000);
  assert.ok(await waitFor(() => (gw.events.jr ?? []).some((e) => e.type === "completed")));
  assert.ok(await waitFor(() => !n.evals.busy()));
  assert.ok(n.idle.snapshot().minutes > 0, "a preempted eval still counts against the daily budget");
  // Only the first prompt was ever sent for the eval (plus the real job's prompt).
  assert.deepEqual(evalPrompts(ol).map((b) => b.prompt), [MANY_WORDS, "w ".repeat(30).trim()]);
}));

test("self_training: an eval stops when an idle condition is lost", () => ev(async (gw, ol, n, power) => {
  n.cfg.self_training.preempt_s = 1; // a full idle probe every 0.5 s
  await slowEval(gw, ol, n, "slow", [["a1", MANY_WORDS]]);
  power.battery = true; // the laptop is unplugged while the eval runs
  const started = Date.now();
  assert.ok(await waitFor(() => "slow" in gw.results));
  assert.equal(gw.results.slow.ok, false); assert.deepEqual(err(gw.results.slow), ["aborted", "idle_lost"]);
  assert.ok(Date.now() - started < 3000, "stopping must fit preempt_s");
}));

test("self_training: an eval does not stop for its own load", () => ev(async (gw, ol, n) => {
  n.cfg.self_training.preempt_s = 1;
  const hook = n.probeHook!;
  n.probeHook = (p) => { hook(p); if (n.evals.busy()) p.cpu_util_pct = 100; }; // the eval itself keeps the processor busy
  ol.chunkDelay = 0.05;
  const r = await evalResult(gw, n, "own", evalBody({ tasks: [["a1", Array(30).fill("w").join(" ")]] })); // about 1.5 s: three full probes
  assert.equal(r.ok, true, JSON.stringify(r));
}));

test("self_training: an eval stops when its model is unloaded", () => ev(async (gw, ol, n) => {
  await slowEval(gw, ol, n, "slow", [["a1", "one two three four five six"], ["a2", "second task"]]);
  ol.loaded.delete("llama3.2:1b"); // an operator, unload_model or memory pressure, while the first task runs
  assert.ok(await waitFor(() => "slow" in gw.results));
  assert.equal(gw.results.slow.ok, false); assert.deepEqual(err(gw.results.slow), ["aborted", "model_unloaded"]);
  // SECURITY: the second prompt was never sent; sending it would have made the backend load the model again.
  assert.equal(evalPrompts(ol).length, 1);
}));

test("self_training: the per-task deadline ends a stalled backend", () => ev(async (gw, ol, n) => {
  evalTiming.taskTimeoutS = 0.2;
  try {
    ol.hang = 3; // the backend accepts the request and never answers
    const started = Date.now();
    const r = await evalResult(gw, n, "hang", evalBody({ tasks: [["a1", "hello"]] }));
    assert.equal(r.ok, false); assert.deepEqual(err(r), ["unavailable", "backend unavailable"]);
    assert.ok(Date.now() - started < 2500, "the deadline must not wait for the backend");
    assert.ok(await waitFor(() => !n.evals.busy()));
  } finally { evalTiming.taskTimeoutS = EVAL_TASK_TIMEOUT_S; }
}));

test("self_training: a backend error is reported as unavailable", () => ev(async (gw, ol, n) => {
  n.ollama.generateStream = () => ({ lines: (async function* (): AsyncGenerator<any> { throw new HttpError(500); })(), abort() {} });
  assert.deepEqual(err(await evalResult(gw, n, "e500", evalBody())), ["unavailable", "backend unavailable"]);
  assert.ok(await waitFor(() => !n.evals.busy()));
  // A line that is not an object is a backend fault too, never an answer.
  n.ollama.generateStream = () => ({ lines: (async function* (): AsyncGenerator<any> { yield "text"; })(), abort() {} });
  assert.deepEqual(err(await evalResult(gw, n, "eline", evalBody())), ["unavailable", "backend unavailable"]);
}));

test("self_training: the node stops reading a backend that ignores the token cap", () => ev(async (gw, ol, n) => {
  let seen = 0;
  n.ollama.generateStream = () => ({ lines: (async function* (): AsyncGenerator<any> { for (;;) { seen++; yield { response: "x".repeat(100), done: false }; } })(), abort() {} });
  const r = await evalResult(gw, n, "endless", evalBody());
  assert.equal(r.ok, true); assert.equal(r.eval.outputs[0].text, "x".repeat(400));
  assert.equal(seen, 32); // 8 x 400 bytes, then the node stops reading
}));

test("self_training: a running eval ends on shutdown and does not hold it", () => ev(async (gw, ol, n) => {
  ol.hang = 4;
  gw.send(cmd("sd", "eval_job", evalBody({ tasks: [["a1", "hello"]] })));
  await n.cycle();
  assert.ok(await waitFor(() => n.evals.busy() && evalPrompts(ol).length > 0));
  const started = Date.now();
  n.shutdown();
  assert.equal(await n.drain(), true);
  // Seen on the 100 ms poll, not on the next full probe (2 s with the default preempt_s).
  assert.equal(n.evals.busy(), false); assert.ok(Date.now() - started < 1500, "the idle worker must not hold shutdown");
  assert.deepEqual(err(gw.results.sd), ["aborted", "shutdown"]);
}));

// ---------------------------------------------------------------------------------------------------------------
// The abortable stream
// ---------------------------------------------------------------------------------------------------------------
const stream = (ol: MockOllama, prompt = "a b c", url = "/api/generate") => new Http(ol.url, undefined, 30000).abortableLines("POST", url, { model: "m", prompt, stream: true });
async function drainLines(s: { lines: AsyncGenerator<any> }) { const out: any[] = []; for await (const l of s.lines) out.push(l); return out; }

test("abortable stream: reads every line", () => env(async (gw, ol) => {
  const lines = await drainLines(stream(ol));
  assert.deepEqual(lines.map((l) => l.response), ["echo:a ", "b ", "c ", ""]); assert.equal(lines.at(-1).done, true);
}));

test("abortable stream: abort before the start sends nothing; abort after the end is harmless", () => env(async (gw, ol) => {
  let s = stream(ol);
  s.abort();
  assert.deepEqual(await drainLines(s), []); assert.deepEqual(ol.requests, []);
  s = stream(ol);
  assert.equal((await drainLines(s)).length, 4);
  s.abort(); s.abort();
}));

test("abortable stream: abort while the backend is silent does not wait for it", () => env(async (gw, ol) => {
  ol.hang = 5;
  const s = stream(ol);
  const out: any[] = []; let settled = false;
  const reading = (async () => { try { for await (const l of s.lines) out.push(l); } catch { /* a connection error is as good as an early end */ } settled = true; })();
  assert.ok(await waitFor(() => ol.requests.length === 1));
  const started = Date.now();
  s.abort();
  assert.ok(await waitFor(() => settled, 3000)); await reading;
  assert.ok(Date.now() - started < 2000, "abort must not wait for the backend");
  assert.deepEqual(out, []);
}));

test("abortable stream: abort between lines ends the stream early", () => env(async (gw, ol) => {
  ol.chunkDelay = 0.2;
  const s = stream(ol, "one two three four five six seven eight");
  const got: any[] = [];
  try { for await (const l of s.lines) { got.push(l); s.abort(); } } catch { /* the reader sees the destroyed request as an error */ }
  assert.ok(got.length >= 1 && got.length < 9);
}));

test("abortable stream: an HTTP error status is an HttpError", () => env(async (gw, ol) => {
  await assert.rejects(drainLines(stream(ol, "x", "/api/nope")), (e: unknown) => e instanceof HttpError && e.status === 404);
}));

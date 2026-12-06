/**
 * model.test.ts -- tests for src/model.ts against the real deploy/volunteer/options.json.
 * Run: node --test tests/ (Node 22.18 or newer strips the types itself).
 * Security exercised: hidden or switched-off options never reach the request (CWE-20 defense in depth; the Rust
 * core checks again), `opens` options need confirming, and the confirmed list only holds sent options.
 */
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
import { baseShortfalls, choiceShortfalls, fitToHardware, optionShortfalls, vramOf, type Facts } from "../src/model.ts";
import { capFromText, effective, hostText, LiveLog, enabled, fromInput, layout, needsConfirmation, parseList, presetsOf, recommendedValues, selectAllIds, toRequest, usageText, warningsFor } from "../src/model.ts";

const here = dirname(fileURLToPath(import.meta.url));
const list = parseList(readFileSync(join(here, "../../../deploy/volunteer/options.json"), "utf8"));
const opt = (id: string) => list.options.find((o) => o.id === id)!;

test("another schema is refused", () => {
  assert.throws(() => parseList(JSON.stringify({ ...list, schema: "p2p-volunteer-options/2" })));
});

test("layout shows only the role's options, without the role switch", () => {
  for (const role of ["both", "node", "gateway"]) {
    const ids = layout(list, role).flatMap((g) => g.options.map((o) => o.id));
    assert.ok(!ids.includes("role"));
    for (const id of ids) assert.ok(opt(id).roles.includes(role), `${id} in ${role}`);
  }
  const gw = layout(list, "gateway").flatMap((g) => g.options.map((o) => o.id));
  assert.ok(gw.includes("public-host") && !gw.includes("models") && !gw.includes("gateway-url"));
});

test("a node-only computer has no 'Your own gateway' group; its gateway id sits with the join settings", () => {
  const node = layout(list, "node");
  assert.ok(!node.some((g) => g.id === "gateway"));
  assert.ok(node.find((g) => g.id === "join")!.options.some((o) => o.id === "gateway-id"));
  assert.ok(layout(list, "both").find((g) => g.id === "gateway")!.options.some((o) => o.id === "gateway-id"));
});

test("requires switches options off and toRequest drops them", () => {
  const apply = opt("apply-ollama-settings");
  assert.equal(enabled(list, apply, {}), true);
  assert.equal(enabled(list, apply, { ollama: "bundled" }), false);
  const r = toRequest(list, "both", { ollama: "bundled", "apply-ollama-settings": true }, new Set(["apply-ollama-settings"]), false);
  assert.deepEqual(r.values, { ollama: "bundled" });
  assert.deepEqual(r.confirmed, []);
  assert.equal(enabled(list, opt("windows-ram"), {}), false);
  assert.equal(enabled(list, opt("windows-ram"), { windows: true }), true);
});

test("hidden, default and unknown values never reach the request", () => {
  const r = toRequest(list, "gateway", { models: "qwen2.5-coder:7b", name: "volunteer-node", "public-host": "gw.example.org", nope: "x" }, new Set(), true);
  assert.deepEqual(r, { role: "gateway", values: { "public-host": "gw.example.org" }, confirmed: [], force: true });
});

test("opens options must be confirmed", () => {
  const v = { "serve-nodes": true, hardware: "gpu-large" };
  assert.deepEqual(needsConfirmation(list, v, new Set()).map((o) => o.id), ["serve-nodes"]);
  assert.deepEqual(needsConfirmation(list, v, new Set(["serve-nodes"])), []);
  assert.equal(effective(opt("hardware"), {}), "auto");
});

test("form input becomes the option's type", () => {
  assert.equal(fromInput(opt("windows-ram"), "16"), 16);
  assert.equal(fromInput(opt("windows-ram"), "16.5"), "16.5");
  assert.equal(fromInput(opt("serve-nodes"), true), true);
  assert.equal(fromInput(opt("name"), "  my-node "), "my-node");
});

test("API key cap box: empty is the default, only whole numbers pass", () => {
  assert.equal(capFromText(""), null);
  assert.equal(capFromText(" 5000 "), 5000);
  assert.equal(capFromText("0"), 0);
  for (const bad of ["-1", "1e9", "2.5", "abc", "12345678901234"]) assert.equal(capFromText(bad), "bad", bad);
  assert.equal(usageText(420, 3, 100000), "420 of 100000 tokens, 3 requests");
  assert.equal(usageText(0, 1, null), "0 tokens (no cap), 1 request");
});

test("live setup log keeps only the newest lines", () => {
  const log = new LiveLog(3);
  assert.equal(log.push("a"), "a");
  log.push("b");
  log.push("c");
  assert.equal(log.push("d"), "b\nc\nd");
});

test("host line says what is missing", () => {
  assert.match(hostText("29.1.0", "0.12.3"), /^Docker 29\.1\.0 is running\. Ollama 0\.12\.3 is on this computer/);
  assert.match(hostText(null, null), /^No container engine is running.*Podman Desktop.*No Ollama answers/);
  assert.match(hostText("5.6.2", null, "Podman"), /^Podman 5\.6\.2 is running\./);
  // Only the two known names are shown; other text from the shell falls back to Docker.
  assert.match(hostText("29.1.0", null, "<img src=x>"), /^Docker 29\.1\.0 is running\./);
});

test("Select all ticks the Windows VM and its four toolkits, and nothing in groups without the mark", () => {
  // The Windows group carries select_all in options.json; its yes/no options are the VM and the four toolkits.
  assert.deepEqual(selectAllIds(list, "both", "windows").sort(), ["windows", "windows-git", "windows-node", "windows-pwsh", "windows-python"]);
  // SECURITY: groups without the mark (Advanced, Internet tools) give nothing, so no risky option is ticked at once.
  assert.deepEqual(selectAllIds(list, "both", "advanced"), []);
  assert.deepEqual(selectAllIds(list, "both", "web"), []);
  assert.deepEqual(selectAllIds(list, "both", "no-such-group"), []);
  // The gateway role has no Windows VM, so nothing to tick there.
  assert.deepEqual(selectAllIds(list, "gateway", "windows"), []);
  // After Select all the toolkits are enabled (their requirement on the VM holds) and reach the request.
  const values: Record<string, boolean> = {};
  for (const id of selectAllIds(list, "both", "windows")) values[id] = true;
  const req = toRequest(list, "both", values, new Set(), false);
  assert.equal(req.values["windows-python"], true);
  // The VM "opens" something, so it still needs its confirmation before Set up.
  assert.ok(needsConfirmation(list, values, new Set()).some((o) => o.id === "windows"));
});

test("ADR-032: the STUN servers option offers the TandemForge template, and only valid presets", () => {
  const o = opt("stun-servers");
  const p = presetsOf(list, o);
  assert.equal(p.length, 1);
  assert.equal(p[0].label, "Use TandemForge template");
  assert.equal(p[0].value.split(",").length, 4);
  // ADR-037: the typed list counts only with STUN set to "custom"; with the default (public) it is not sent at all.
  assert.deepEqual(
    toRequest(list, "both", { stun: "custom", "stun-servers": p[0].value }, new Set(["stun", "stun-servers"]), false).values,
    { stun: "custom", "stun-servers": p[0].value },
  );
  assert.deepEqual(toRequest(list, "both", { "stun-servers": p[0].value }, new Set(["stun-servers"]), false).values, {});
  assert.equal(opt("stun").default, "public");
  // SECURITY: a preset that breaks the pattern or reads as an option is never offered (CWE-20, CWE-88).
  const bad = { ...o, presets: [{ label: "x", value: "--force" }, { label: "y", value: "stun:a.example.org:1" }] };
  assert.deepEqual(presetsOf(list, bad), []);
  assert.deepEqual(presetsOf(list, { ...opt("browser"), presets: [{ label: "On", value: "1" }] }), []);
});

test("ADR-037: the master switch is off by default (opt in) and warns while off", () => {
  const o = opt("master");
  assert.equal(o.default, "off");
  assert.deepEqual(warningsFor(o, "on"), []);
  const w = warningsFor(o, "off");
  assert.equal(w.length, 1);
  assert.match(w[0], /port forwarding/);
  // Turning it on sends the gateway's advert to the master, so it needs the second confirmation.
  assert.ok(needsConfirmation(list, { master: "on" }, new Set()).some((x) => x.id === "master"));
  assert.deepEqual(toRequest(list, "node", { master: "on" }, new Set(["master"]), false).values, { master: "on" });
});

test("a new setup starts from the all-in-one layout, and the Windows VM still needs its confirmations", () => {
  const rec = recommendedValues(list);
  assert.equal(rec.linux, "desktop-commander-debian12");
  assert.equal(rec.web, "docs");
  assert.equal(rec.browser, true);
  assert.equal(rec.windows, true);
  const r = toRequest(list, "both", rec, new Set(), false);
  assert.equal(r.values.browser, true);
  assert.equal(r.values["windows-git"], true);
  assert.ok(needsConfirmation(list, rec, new Set()).some((o) => o.id === "windows"));
  // The gateway role offers none of them, so nothing preselected reaches its setup.
  assert.deepEqual(toRequest(list, "gateway", rec, new Set(), false).values, {});
});

test("ADR-037 P2: the container engine sits right after the role, in every role", () => {
  for (const role of ["both", "node", "gateway"]) {
    const groups = layout(list, role);
    assert.equal(groups[0].id, "engine", role);
    assert.deepEqual(groups[0].options.map((o) => o.id), ["engine"]);
  }
});

// ADR-037 P3a: the node's work (models, tools or both) sits with the models settings, so the engine stays first.
test("ADR-037 P3a: the node's work choice sits in the models group, only where a node runs", () => {
  for (const role of ["both", "node"]) {
    const g = layout(list, role).find((x) => x.options.some((o) => o.id === "node-role"));
    assert.equal(g?.id, "model", role);
  }
  assert.ok(!layout(list, "gateway").some((g) => g.options.some((o) => o.id === "node-role")));
});

test("ADR-037 P2: Windows jobs on this computer switch the VM off and must be confirmed", () => {
  const jobs = list.options.find((o) => o.id === "windows-jobs")!;
  assert.deepEqual(jobs.choices?.map((c) => c.value), ["vm", "codex-elevated"]);
  assert.ok(!layout(list, "gateway").some((g) => g.options.some((o) => o.id === "windows-jobs")));
  const vm = list.options.find((o) => o.id === "windows")!;
  const values = { "windows-jobs": "codex-elevated", windows: true };
  assert.equal(enabled(list, vm, values), false);
  // The VM's checkbox is dropped from the request; the new choice opens something, so it needs a confirmation.
  assert.deepEqual(needsConfirmation(list, values, new Set()).map((o) => o.id), ["windows-jobs"]);
  const req = toRequest(list, "both", values, new Set(["windows-jobs"]), false);
  assert.deepEqual(req.values, { "windows-jobs": "codex-elevated" });
  // Select all in the Windows VM group still only ticks checkboxes; with codex-elevated they are dropped.
  assert.ok(selectAllIds(list, "both", "windows").includes("windows"));
});

test("ADR-037 P4: Find one for me drops the join-file values; the directories and want-sandbox need it", () => {
  const dirs = "https://dir.example.org";
  const fileJoin = { "gateway-url": "https://gw.example.org:8090", pin: "c".repeat(64), "join-directories": dirs, "want-sandbox": true };
  // A join file: the discovery fields are switched off and never sent.
  const req = toRequest(list, "node", fileJoin, new Set(), false);
  assert.deepEqual(Object.keys(req.values).sort(), ["gateway-url", "pin"]);
  // Find one for me: the operator's gateway values are dropped (they would contradict the pick), the discovery fields
  // are sent, and the choice opens something, so it needs a confirmation.
  const auto = { ...fileJoin, join: "auto", "gateway-id": "gw1" };
  assert.deepEqual(needsConfirmation(list, auto, new Set()).map((o) => o.id), ["join"]);
  const a = toRequest(list, "node", auto, new Set(["join"]), false);
  assert.deepEqual(a.values, { join: "auto", "join-directories": dirs, "want-sandbox": true });
  // The gateway side has its own flag (one flag per side, never passed twice) and needs the switch.
  assert.notEqual(opt("join-directories").flag, opt("advert-directories").flag);
  const off = toRequest(list, "gateway", { "advert-directories": dirs }, new Set(), false);
  assert.deepEqual(off.values, {});
  const on = toRequest(list, "gateway", { "open-enrollment": true, "advert-directories": dirs }, new Set(["open-enrollment"]), false);
  assert.deepEqual(on.values, { "open-enrollment": true, "advert-directories": dirs });
  assert.ok(!layout(list, "node").some((g) => g.options.some((o) => o.id === "open-enrollment")));
  assert.ok(!layout(list, "gateway").some((g) => g.options.some((o) => o.id === "join")));
});

// ---- Minimum hardware (docs/features/hardware-gating.md) --------------------------------------------------------
const pc: Facts = {
  os: "windows", cpus: 32, ram_gib: 64, disk_free_gib: 500, virtualization: true, unified_memory: false,
  gpus: [{ vendor: "amd", vram_gib: 20 }, { vendor: "amd", vram_gib: 8 }], gpus_known: true, rocm: null,
};
const laptop: Facts = { ...pc, cpus: 4, ram_gib: 8, disk_free_gib: 40, gpus: [{ vendor: "intel", vram_gib: 0 }] };

test("a big PC meets the baseline and the Windows VM", () => {
  assert.deepEqual(baseShortfalls(list, pc, {}), []);
  assert.deepEqual(optionShortfalls(list, opt("windows"), pc, { windows: true }), []);
});

test("unknown facts block nothing", () => {
  assert.deepEqual(baseShortfalls(list, null, {}), []);
  const unknown: Facts = { os: "linux", cpus: null, ram_gib: null, disk_free_gib: null, virtualization: null, unified_memory: false, gpus: [], gpus_known: false, rocm: null };
  for (const o of list.options) assert.deepEqual(optionShortfalls(list, o, unknown, {}), [], o.id);
});

test("Docker cannot run on Windows without virtualization, and the reason is named", () => {
  const s = baseShortfalls(list, { ...pc, virtualization: false }, {});
  assert.ok(s.some((x) => x.what === "virtualization"));
  // Docker Engine on Linux needs none.
  assert.deepEqual(baseShortfalls(list, { ...pc, os: "linux", virtualization: false }, {}), []);
  assert.ok(baseShortfalls(list, { ...pc, ram_gib: 2 }, {}).some((x) => x.what === "ram"));
});

test("the Windows VM needs its own memory plus 4 GB, and never runs on a Mac", () => {
  const s = optionShortfalls(list, opt("windows"), laptop, { windows: true });
  assert.ok(s.some((x) => x.what === "ram" && x.text.includes("12 GB")), JSON.stringify(s));
  assert.ok(optionShortfalls(list, opt("windows"), { ...pc, os: "macos" }, {}).some((x) => x.what === "os"));
  assert.ok(optionShortfalls(list, opt("windows"), pc, { "windows-ram": 64 }).some((x) => x.text.includes("68 GB")));
});

test("choice values are gated: GPU profiles, GPU vendor, Codex on Windows only", () => {
  assert.deepEqual(choiceShortfalls(list, opt("hardware"), "gpu-large", pc, {}), []);
  assert.ok(choiceShortfalls(list, opt("hardware"), "gpu-small", laptop, {}).some((x) => x.what === "vram"));
  assert.ok(choiceShortfalls(list, opt("hardware"), "unified-128", pc, {}).some((x) => x.what === "ram"));
  assert.ok(choiceShortfalls(list, opt("gpu"), "nvidia", pc, {}).some((x) => x.what === "gpu_vendor"));
  assert.ok(choiceShortfalls(list, opt("windows-jobs"), "codex-elevated", { ...pc, os: "linux" }, {}).some((x) => x.what === "os"));
  // No default value ever needs hardware.
  for (const o of list.options) assert.deepEqual(choiceShortfalls(list, o, String(o.default), laptop, {}), [], o.id);
});

test("unified memory counts three quarters of the main memory as GPU memory", () => {
  assert.equal(vramOf({ ...pc, os: "macos", unified_memory: true, ram_gib: 64 }), 48);
});

test("fitToHardware puts unrunnable values back and toRequest drops them", () => {
  const rec = recommendedValues(list);
  const v = { ...rec, windows: true, hardware: "gpu-large", nexus: true };
  const f = fitToHardware(list, laptop, v);
  assert.ok(f.reset.includes("windows") && f.reset.includes("hardware"), f.reset.join(","));
  assert.equal(f.values.windows, false);
  assert.equal(f.values.hardware, "auto");
  assert.deepEqual(fitToHardware(list, pc, { windows: true, hardware: "gpu-large" }).reset, []);
  const req = toRequest(list, "both", { windows: true, hardware: "gpu-large" }, new Set(["windows"]), false, laptop);
  assert.ok(!("windows" in req.values) && !("hardware" in req.values));
  assert.ok(!req.confirmed.includes("windows"));
});

test("Show anyway: with no gating facts nothing is dropped or put back", () => {
  const req = toRequest(list, "both", { windows: true, hardware: "gpu-large" }, new Set(["windows"]), false, null);
  assert.equal(req.values.windows, true);
  assert.equal(req.values.hardware, "gpu-large");
  assert.deepEqual(fitToHardware(list, null, { windows: true }).reset, []);
});

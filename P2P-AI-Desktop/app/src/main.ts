/**
 * main.ts -- the Node and Gateway views: one control per options-list entry, join file import (node) and join file
 * writing and node approval (gateway), all through the app's Rust commands.
 *
 * Trust boundaries: text from the options list, from join files and from setup/Docker output is shown with
 * textContent only, never as HTML (CWE-79, ASVS V5.3.3). Every choice is checked again in Rust before anything runs.
 * Security: an option with `opens` asks twice (window.confirm), as Pheonix decided for apply-ollama-settings and as the
 * plan requires for every `opens` entry (NIST CM-7). Secrets (the token) never come into this page: the join file is
 * read in Rust and only the token's file path comes back.
 */
import { invoke } from "@tauri-apps/api/core";
import { enabled, fromInput, layout, needsConfirmation, parseList, toRequest, type OptionDef, type OptionsList, type Value } from "./model.ts";

let list: OptionsList | null = null;
let role = "both";
const values: Record<string, Value> = {};
const confirmed = new Set<string>();

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const out = (text: string) => { $("out").textContent = text; };
const dir = () => $<HTMLInputElement>("dir").value.trim();

function el<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text; // SECURITY: text only, never innerHTML (CWE-79)
  return e;
}

function control(o: OptionDef): HTMLElement {
  const row = el("div");
  row.className = "row";
  row.title = o.hint; // the hover hint
  const label = el("label", o.label + (o.experimental ? " (experimental)" : ""));
  const current = Object.prototype.hasOwnProperty.call(values, o.id) ? values[o.id] : o.default;
  let input: HTMLInputElement | HTMLSelectElement;
  if (o.type === "choice") {
    const s = el("select");
    for (const c of o.choices ?? []) {
      const opt = el("option", c.label);
      opt.value = c.value;
      if (c.hint) opt.title = c.hint;
      s.append(opt);
    }
    s.value = String(current);
    input = s;
  } else {
    const i = el("input");
    i.type = o.type === "bool" ? "checkbox" : o.type === "number" ? "number" : "text";
    if (o.type === "bool") i.checked = current === true;
    else i.value = String(current);
    if (o.range) { i.min = String(o.range.min); i.max = String(o.range.max); }
    if (o.type === "secret" || o.type === "file") i.placeholder = "full path of the file";
    input = i;
  }
  input.disabled = list !== null && !enabled(list, o, values);
  input.addEventListener("change", () => {
    const raw = input instanceof HTMLInputElement && input.type === "checkbox" ? input.checked : input.value;
    values[o.id] = fromInput(o, raw);
    confirmed.delete(o.id); // a changed value is confirmed again
    draw();
  });
  label.prepend(input);
  row.append(label);
  return row;
}

function draw(): void {
  const form = $("options");
  form.replaceChildren();
  document.querySelectorAll<HTMLButtonElement>(".switch button").forEach((b) => b.setAttribute("aria-checked", String(b.dataset.role === role)));
  ($("join").parentElement!.parentElement as HTMLElement).hidden = role !== "node";
  // Join files are written by a computer that runs a gateway for other machines' nodes.
  (document.querySelector(".issue") as HTMLElement).hidden = role === "node";
  (document.querySelector(".approve") as HTMLElement).hidden = role === "node";
  if (!list) return;
  for (const g of layout(list, role)) {
    const fs = el("fieldset");
    fs.append(el("legend", g.label));
    for (const o of g.options) fs.append(control(o));
    form.append(fs);
  }
}

/** Asks twice for every changed option that opens something. Returns false when the person said no. */
function confirmOpens(): boolean {
  if (!list) return false;
  for (const o of needsConfirmation(list, values, confirmed)) {
    const msg = `${o.label}: ${o.opens}`;
    if (!window.confirm(msg) || !window.confirm(`Are you sure? ${msg}`)) return false;
    confirmed.add(o.id);
  }
  return true;
}

function request() {
  return toRequest(list!, role, values, confirmed, $<HTMLInputElement>("force").checked);
}

async function call<T>(cmd: string, args: Record<string, unknown>): Promise<T | null> {
  try {
    return await invoke<T>(cmd, args);
  } catch (e) {
    out(String(e)); // errors from Rust name the option, never a secret
    return null;
  }
}

type RunResult = { code: number | null; output: string };
// An empty `docker compose ps` means nothing of this setup exists yet; say so instead of a bare exit code.
const show = (r: RunResult | null) => {
  if (!r) return;
  const text = r.output.trim() === "" && r.code === 0 ? "Nothing of this setup is running yet." : r.output;
  out(`${text}\n(exit code ${r.code ?? "none"})`);
};

$("load").addEventListener("click", async () => {
  const text = await call<string>("load_options", { dir: dir() });
  if (text === null) return;
  list = parseList(text);
  out("Options loaded. Hover over a setting to see what it does.");
  draw();
});
document.querySelectorAll<HTMLButtonElement>(".switch button").forEach((b) =>
  b.addEventListener("click", () => { role = b.dataset.role ?? "both"; draw(); }));
$("import").addEventListener("click", async () => {
  const got = await call<Record<string, Value>>("import_join", { path: $<HTMLInputElement>("join").value.trim() });
  if (!got) return;
  Object.assign(values, got);
  out("Join file imported. The token is kept in the app's private folder; you can delete the file you received.");
  draw();
});
$("preview").addEventListener("click", async () => {
  if (!list || !confirmOpens()) return;
  const args = await call<string[]>("preview_command", { dir: dir(), request: request() });
  if (args) out(["setup.sh", ...args].join(" "));
});
$("run").addEventListener("click", async () => {
  if (!list || !confirmOpens()) return;
  out("Setting up. This can take several minutes the first time.");
  show(await call<RunResult>("run_setup", { dir: dir(), request: request() }));
});
type IssuedJoin = { gateway_id: string; gateway_url: string; expires: string; path: string };
$("issue").addEventListener("click", async () => {
  const hours = Number($<HTMLInputElement>("issue-hours").value);
  const got = await call<IssuedJoin>("issue_join", { dir: dir(), hours, path: $<HTMLInputElement>("issue-path").value.trim() });
  if (!got) return;
  out(`Join file written: ${got.path}\nGateway ${got.gateway_id} at ${got.gateway_url}, valid until ${got.expires} (UTC).\n` +
    "It holds your enrollment token: send it privately (not in a public chat), and delete your copy once it is sent.");
});
type Node = {
  peer_id: string; node_name: string; routed: boolean; approved: boolean | null;
  claimed: { vram_gb: number; ram_gb: number; cpu_cores: number }; models: string[]; last_seen_s: number;
};
type NodeList = { approval_required: boolean; nodes: Node[] };

/** One table row per attached node; every value is set with textContent (names are other people's claims, CWE-79). */
function drawNodes(list: NodeList): void {
  const table = $("node-list");
  table.replaceChildren();
  if (list.nodes.length === 0) { out("No node is attached yet. Send a join file, then press Refresh."); return; }
  const head = el("tr");
  for (const h of ["Node", "Claims", "Models", "State", ""]) head.append(el("th", h));
  table.append(head);
  for (const n of list.nodes) {
    const tr = el("tr");
    const name = el("td", n.node_name || "(no name)");
    name.title = `peer id ${n.peer_id}, last seen ${n.last_seen_s} s ago`;
    const c = n.claimed;
    tr.append(name, el("td", `${c.vram_gb} GB GPU, ${c.ram_gb} GB RAM, ${c.cpu_cores} cores`),
      el("td", n.models.join(", ") || "none loaded"),
      el("td", n.approved === null ? "approval off" : n.approved ? (n.routed ? "approved, working" : "approved") : "waiting for you"));
    const act = el("td");
    if (n.approved !== null) {
      const b = el("button", n.approved ? "Revoke" : "Approve");
      b.type = "button";
      b.addEventListener("click", () => void setApproval(n, !n.approved));
      act.append(b);
    }
    tr.append(act);
    table.append(tr);
  }
  const waiting = list.nodes.filter((n) => n.approved === false).length;
  out(`${list.nodes.length} node(s) attached, ${waiting} waiting for approval.`);
}

async function refreshNodes(): Promise<void> {
  const got = await call<NodeList>("nodes", { dir: dir() });
  if (got) drawNodes(got);
}

async function setApproval(n: Node, approve: boolean): Promise<void> {
  const c = n.claimed;
  // SECURITY: an approved node receives users' prompts, so the operator confirms who and what (NIST AC-3).
  if (approve && !window.confirm(`Approve ${n.node_name || n.peer_id}? It will receive your users' prompts, ` +
    `limited to what it claims now: ${c.vram_gb} GB GPU, ${c.ram_gb} GB RAM, ${c.cpu_cores} cores.`)) return;
  const trust = $<HTMLSelectElement>("trust").value;
  try {
    await invoke("set_approval", { dir: dir(), peerId: n.peer_id, approve, trust });
  } catch (e) {
    out(String(e)); // the error names the problem, never the admin key
    return;
  }
  await refreshNodes();
  out(`${n.node_name || n.peer_id} ${approve ? "approved" : "revoked"}.`);
}
$("refresh-nodes").addEventListener("click", () => void refreshNodes());
$("start").addEventListener("click", async () => show(await call<RunResult>("compose", { dir: dir(), action: "start" })));
$("stop").addEventListener("click", async () => show(await call<RunResult>("compose", { dir: dir(), action: "stop" })));
$("status").addEventListener("click", async () => show(await call<RunResult>("status", { dir: dir() })));

draw();

// File: decentralized/gateway/src/coordinator.ts
// Purpose: the coordinator role (ADR-021 phase 6, first slice): collects capacity facts this gateway already has (its own
//   nodes, the models they serve, the peers it measured) and turns them into explainable recommendations with ready-to-run
//   steps. It NEVER changes anything by itself: the operator approves or dismisses, the decision is recorded, and an approved
//   recommendation only returns the steps for the operator to run. Deterministic rules, no model call, no network.
// Inputs: the node registry (own nodes only) and the peer list. Outputs: Recommendation[]; decisions in a small JSON file.
// Security controls: recommendations carry node NAMES and counts only, never endpoints or tokens (CWE-200); ids are derived
//   from rule+subject so a decision cannot be applied to a different recommendation (CWE-639); the decision file is written
//   0600 atomically (CWE-732, CWE-367); operator routes sit behind the allow-list and admin key (dgateway.ts).
// Limitation: model sizes below are approximate 4-bit sizes used only for suggestions; the operator decides.
import { createHash, randomBytes } from "node:crypto";
import { existsSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import type { Registry } from "p2p-gateway/core";
import type { Peer } from "./peers.js";

export type Severity = "critical" | "warning" | "info";
export interface Recommendation { id: string; rule: string; severity: Severity; title: string; why: string; steps: string[]; status: "open" | "approved" | "dismissed"; decided_unix?: number }

/** Approximate download sizes (GB, 4-bit) of common models; heuristic for "fits in this node's memory". */
export const MODEL_SUGGESTIONS: { model: string; gb: number }[] = [
  { model: "llama3.2:1b", gb: 1.5 }, { model: "llama3.2:3b", gb: 3 }, { model: "qwen2.5:7b", gb: 6 }, { model: "qwen2.5:14b", gb: 10 }, { model: "qwen2.5:32b", gb: 22 }, { model: "llama3.3:70b", gb: 45 },
];

const idOf = (rule: string, subject: string): string => "rec-" + createHash("sha256").update(rule + "\n" + subject).digest("hex").slice(0, 12);
const mk = (rule: string, subject: string, severity: Severity, title: string, why: string, steps: string[]): Omit<Recommendation, "status"> => ({ id: idOf(rule, subject), rule, severity, title, why, steps });

/** Pure: facts in, recommendations out (sorted by severity, then id). */
export function recommend(registry: Registry, peers: Peer[]): Omit<Recommendation, "status">[] {
  const out: Omit<Recommendation, "status">[] = [];
  const nodes = [...registry.nodes.values()]; const online = nodes.filter((n) => registry.online(n));
  if (online.length === 0) out.push(mk("no_nodes_online", "-", "critical", "No node is online", "Requests cannot be served: every enrolled node is offline or none are enrolled.", ["Start a node and enroll it with the gateway's enrollment token.", "Check the node's log for connection errors."]));
  const providers = new Map<string, string[]>();
  for (const n of online) for (const m of n.models) providers.set(m, [...(providers.get(m) ?? []), n.name]);
  if (online.length > 1) for (const [m, who] of providers) if (who.length === 1) out.push(mk("single_provider", m, "info", `Only one node serves ${m}`, `${who[0]} is the only online provider; if it goes offline ${m} is unavailable.`, [`Pull ${m} on a second node (for example: ollama pull ${m}).`]));
  if (online.length > 0 && online.every((n) => n.trust === "public")) out.push(mk("only_public_nodes", "-", "warning", "Only public-trust nodes are online", "Keys default to trusted nodes, so their requests will fail.", ["Enroll a node you operate at trusted or private level, or lower a key's min_trust on purpose."]));
  for (const n of nodes) if (n.failures >= 5) out.push(mk("failing_node", n.name, "warning", `${n.name} keeps failing`, `${n.failures} failures recorded for this node.`, [`Check ${n.name}'s log and model availability; remove it with DELETE /v1/nodes/${n.id} if it stays broken.`]));
  const served = new Set(providers.keys());
  for (const n of online) {
    const mem = n.kind === "cpu" ? n.ramGb * 0.8 : n.vramGb;
    const fit = [...MODEL_SUGGESTIONS].reverse().find((s) => s.gb <= mem && !served.has(s.model) && !served.has(s.model + ":latest"));
    if (fit && n.kind !== "distributed") out.push(mk("model_to_pull", n.name + "|" + fit.model, "info", `${n.name} could also serve ${fit.model}`, `About ${fit.gb} GB (approximate) fits in ${Math.round(mem)} GB and no online node serves it.`, [`On ${n.name}: ollama pull ${fit.model}`, "The gateway lists it after the node's next heartbeat."]));
  }
  // Peer suggestion: only peers THIS gateway measured as answering lately (CWE-345: never trust a peer's own claims for
  // the choice). A peer under 80% of its last 20 probes, or a stale record from an unreachable directory, is not suggested.
  // Among the rest, peers first seen a day or more ago come before new ones (a throw-away key is always new), then latency.
  const now = Math.floor(Date.now() / 1000);
  const aged = (p: Peer) => (p.first_seen_unix ?? now) <= now - 86400;
  const reachable = peers.filter((p) => p.median_ms !== null && !p.stale && (p.reliability_recent == null || p.reliability_recent >= 0.8))
    .sort((x, y) => Number(aged(y)) - Number(aged(x)) || (x.median_ms ?? Infinity) - (y.median_ms ?? Infinity));
  if (online.length === 0 && reachable.length > 0) {
    const b = reachable[0]; const days = Math.floor((now - (b.first_seen_unix ?? now)) / 86400);
    const seen = days >= 1 ? `first seen ${days} day${days === 1 ? "" : "s"} ago` : "first seen today (new: be careful)";
    const answered = b.reliability_recent != null ? `, answered ${Math.round(b.reliability_recent * 100)}% of recent probes` : "";
    out.push(mk("peer_capacity", b.gateway_id, "info", "Another gateway is reachable", `${b.gateway_id.slice(0, 12)}… answers in ${b.median_ms} ms with ${b.models.length} models (self-reported); ${seen}${answered}.`, ["Join its public network only if you accept its terms: set GATEWAY_PUBLIC_OFFER on a Go gateway, or enroll with its operator."]));
  }
  // Degraded directory: the peer list is the last known one because no directory answered.
  if (peers.some((p) => p.stale)) out.push(mk("peer_directories_down", "-", "warning", "Peer directories are unreachable", "No directory in DGW_PEER_DIRECTORIES answered the last refresh, so the peer list is the last known one and drops entries as their adverts expire.", ["Check that this gateway can reach the directories over https (DNS, firewall, proxy).", "Add a second, independent directory to DGW_PEER_DIRECTORIES so one outage does not hide every peer."]));
  const rank = { critical: 0, warning: 1, info: 2 };
  return out.sort((a, b) => rank[a.severity] - rank[b.severity] || a.id.localeCompare(b.id));
}

export class Decisions {
  private map = new Map<string, { status: "approved" | "dismissed"; at: number }>();
  constructor(private file: string = "", private now: () => number = () => Math.floor(Date.now() / 1000)) {
    if (file && existsSync(file)) { try { for (const [k, v] of Object.entries(JSON.parse(readFileSync(file, "utf8")))) if (/^rec-[0-9a-f]{12}$/.test(k) && v && typeof v === "object") this.map.set(k, v as any); } catch { console.error("coordinator: decisions file unreadable, starting empty"); } }
  }
  apply(recs: Omit<Recommendation, "status">[]): Recommendation[] {
    return recs.map((r) => { const d = this.map.get(r.id); return { ...r, status: d?.status ?? "open", ...(d ? { decided_unix: d.at } : {}) }; });
  }
  /** Records a decision for a CURRENT recommendation id; returns false for an unknown id. */
  decide(id: string, status: "approved" | "dismissed", current: Omit<Recommendation, "status">[]): boolean {
    if (!current.some((r) => r.id === id)) return false;
    this.map.set(id, { status, at: this.now() });
    if (this.file) { const tmp = this.file + "." + randomBytes(4).toString("hex") + ".tmp"; writeFileSync(tmp, JSON.stringify(Object.fromEntries(this.map)), { mode: 0o600, flag: "wx" }); renameSync(tmp, this.file); }
    return true;
  }
}

/**
 * ipc.ts -- one typed wrapper per Rust command of the desktop app (src-tauri/src/main.rs).
 *
 * Purpose: the React views call these functions instead of `invoke` with loose strings, so a command name or argument
 * name cannot be mistyped in a view. The Rust core is the authority: it checks every argument against its allow-lists
 * before anything runs (CWE-20, ASVS V5.1), so nothing here is a security check.
 * Trust boundary: the webview and the Rust core (Tauri IPC, limited by capabilities/default.json to these commands).
 * Security: no secret ever comes back through these calls. The join file's token and new API keys stay in Rust and in
 * owner-only files (CWE-522, CWE-532); errors from Rust name the problem, never a secret.
 * Dependencies: @tauri-apps/api (pinned in package.json) for invoke and Channel.
 */
import { Channel, invoke } from "@tauri-apps/api/core";
import type { RequestDto, Value } from "./model.ts";
import type { RunResult } from "./view.ts";

/** The outcome of one command: its value, or the error text from Rust. */
export type Outcome<T> = { ok: true; value: T } | { ok: false; error: string };

/** Runs one command and turns a thrown error into an Outcome, so views never see an unhandled rejection. */
async function call<T>(cmd: string, args: Record<string, unknown>): Promise<Outcome<T>> {
  try {
    return { ok: true, value: await invoke<T>(cmd, args) };
  } catch (e) {
    return { ok: false, error: String(e) };
  }
}

export interface HostReport { docker: string | null; ollama: string | null }
export interface CurrentSetup { role: string; values: Record<string, Value> }
export interface IssuedJoin { gateway_id: string; gateway_url: string; expires: string; path: string }
export interface AttachedNode {
  peer_id: string; node_name: string; routed: boolean; approved: boolean | null;
  claimed: { vram_gb: number; ram_gb: number; cpu_cores: number }; models: string[]; last_seen_s: number;
}
export interface NodeList { approval_required: boolean; nodes: AttachedNode[] }
export interface KeyRow { id: string; name: string; role: string; monthly_cap: number | null; min_trust: string; total_tokens: number; requests: number }

/** Reads deploy/volunteer/options.json from the setup folder (checked in Rust). */
export const loadOptions = (dir: string) => call<string>("load_options", { dir });
/** An existing setup's role and choices, read back from its .env, or null for a new folder. */
export const currentSetup = (dir: string) => call<CurrentSetup | null>("current_setup", { dir });
/** Docker's and a local Ollama's versions. */
export const checkHost = () => call<HostReport>("check_host", {});
/** The setup argument list the request would run (no token in it; the token goes on standard input). */
export const previewCommand = (dir: string, request: RequestDto) => call<string[]>("preview_command", { dir, request });
/** Imports a join file; the token is kept in Rust and only non-secret fields come back. */
export const importJoin = (path: string) => call<Record<string, Value>>("import_join", { path });
/** Writes a join file for a volunteer (owner-only), valid for `hours`. */
export const issueJoin = (dir: string, hours: number, path: string) => call<IssuedJoin>("issue_join", { dir, hours, path });
/** The nodes attached to this setup's gateway. */
export const listNodes = (dir: string) => call<NodeList>("nodes", { dir });
/** Approves or revokes one node, with an optional trust level for approvals. */
export const setApproval = (dir: string, peerId: string, approve: boolean, trust: string) =>
  call<null>("set_approval", { dir, peerId, approve, trust });
/** The gateway's API keys with this month's use. */
export const listKeys = (dir: string) => call<KeyRow[]>("keys", { dir });
/** Makes a user key and writes it to `path` (owner-only); the key itself never comes back. */
export const createKey = (dir: string, name: string, cap: number | null, trust: string, path: string) =>
  call<KeyRow>("create_key", { dir, name, cap, trust, path });
/** Deletes one user key. */
export const deleteKey = (dir: string, id: string) => call<null>("delete_key", { dir, id });
/** Changes a user key's monthly cap (null: the gateway's default) and lowest node trust ("" for the default). */
export const updateKey = (dir: string, id: string, cap: number | null, trust: string) =>
  call<null>("update_key", { dir, id, cap, trust });
/** Container status of this setup. */
export const status = (dir: string) => call<RunResult>("status", { dir });
/** Starts or stops this setup's containers. */
/**
 * Starts or stops this setup's containers; `onLine` gets each output line as Docker prints it (masked in Rust).
 * Security: lines are shown as React text only (CWE-79); the caller keeps a bounded number (CWE-400).
 */
export function compose(dir: string, action: "start" | "stop", onLine: (line: string) => void): Promise<Outcome<RunResult>> {
  const lines = new Channel<string>();
  lines.onmessage = onLine;
  return call<RunResult>("compose", { dir, action, onLine: lines });
}

/** One container of this setup (`docker compose ps`), names allow-listed in Rust. */
export interface ContainerRow { service: string; state: string; status: string; health: string; image: string }
/** This setup's containers. Read-only. */
export const containers = (dir: string) => call<ContainerRow[]>("containers", { dir });
/** The newest `lines` (10 to 2000) log lines of one service, timestamps on, masked in Rust. Read-only. */
export const containerLogs = (dir: string, service: string, lines: number) =>
  call<string>("container_logs", { dir, service, lines });

export interface StatusNode { name: string; kind: string; trust: string; online: boolean; inflight: number; models: string[]; last_seen_s: number }
export interface UsageHour { start: number; tokens: number; requests: number }
export interface Overview {
  version: string; routing_mode: string; uptime_s: number; nodes: StatusNode[];
  hours: UsageHour[]; top_keys: { key_id: string; tokens: number }[]; replica_only: boolean;
}
export interface JobRow {
  id: string; state: string; stage: string; progress: number; eta_s: number; tier: string; model: string;
  trust: string; owner_key_id: string; age_s: number;
}
export interface Jobs { jobs: JobRow[]; running: number; replica_only: boolean }
export interface AuditRow {
  at: number; kind: string; method: string; path: string; key_id: string; ip: string; status: number; subject: string; replica: string;
}
export interface Audit { events: AuditRow[]; replica_only: boolean }
/** The gateway at a glance (status, nodes, 24 hours of tokens). Read-only; the admin key stays in Rust. */
export const gatewayOverview = (dir: string) => call<Overview>("gateway_overview", { dir });
/** The gateway's newest jobs. Read-only. */
export const gatewayJobs = (dir: string) => call<Jobs>("gateway_jobs", { dir });
/** The gateway's admin audit log. Read-only. */
export const gatewayAudit = (dir: string) => call<Audit>("gateway_audit", { dir });

export interface ToolRow {
  tool: string; toolkit: string; kind: string; calls: number; ok: number; tool_errors: number; refused: number;
  approved: number; rejected: number; expired: number; avg_ms: number; max_ms: number; last_at: number;
}
export interface ToolCall { at: number; tool: string; outcome: string; ms: number; source: string }
export interface ToolStats { since: number; calls: number; tool_errors: number; refused: number; tools: ToolRow[]; recent: ToolCall[] }
export interface CatalogModel { name: string; digest: string; source: string; auto_provision: boolean; vram_gb: number }
export interface ModelCatalog {
  enabled: boolean; auto_provision: boolean; models: CatalogModel[]; allowed_sources: string[];
  provisioning: { peer_id: string; model: string }[];
}
/** The gateway's toolkit call counters and newest calls (no arguments). Read-only. */
export const gatewayTools = (dir: string) => call<ToolStats>("gateway_tools", { dir });
/** The gateway's model catalog and pulls in progress. Read-only. */
export const gatewayModels = (dir: string) => call<ModelCatalog>("gateway_models", { dir });

/**
 * Runs setup; `onLine` gets each output line while it runs (already masked and bounded in Rust).
 * Security: the lines are shown as React text only (CWE-79); the view keeps a bounded number (CWE-400).
 */
export function runSetup(dir: string, request: RequestDto, onLine: (line: string) => void): Promise<Outcome<RunResult>> {
  const lines = new Channel<string>();
  lines.onmessage = onLine;
  return call<RunResult>("run_setup", { dir, request, onLine: lines });
}

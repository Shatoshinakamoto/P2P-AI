// activity.ts - the node's activity list (NODE-SPEC section 9.1): the last commands the gateway sent this node and how
// each ended, for the volunteer's desktop app. TypeScript port of the Go node's activity.go; every language runs the
// shared cases in spec/vectors.json "activity".
//
// What it keeps, per command: arrival time (unix seconds), the command type, and only metadata: the workspace id for
// workspace_* and archive_*, the tool and its "path" argument for workspace_tool, the model name for load_model; then
// the outcome (ok, refused, failed, forwarded), the error code when not ok and the milliseconds to the result. Served
// read-only by the loopback status server as GET /activity?limit=N (1 to 500, default 100), newest first.
//
// Inputs / trust boundaries: commands are signed by the trusted gateway, but tool paths and model names were written by
// a model or a gateway operator, so they are untrusted text.
//
// SECURITY controls: metadata only, never a prompt, an answer, file contents, a key, a token, an error message or any
// other argument (CWE-200, CWE-532); every kept string is cut to a fixed number of code points and stripped of control
// (Cc), format (Cf) and lone surrogate (Cs) characters (CWE-117); a ring of 500 entries and at most 256 commands
// waiting for a result (CWE-400, CWE-770). JavaScript is single-threaded, so no lock is needed.
//
// Dependencies: none (ECMAScript Unicode property escapes).

export const ACTIVITY_CAP = 500;
export const ACTIVITY_WAIT = 256;
export const ACTIVITY_DEFAULT_LIMIT = 100;
const PATH_CAP = 256;
// SECURITY: control, format and lone-surrogate characters never reach a viewer or a log (CWE-117).
const DROP = /^[\p{Cc}\p{Cf}\p{Cs}]$/u;
const FAILED = new Set(["internal", "unavailable", "deadline_exceeded"]);

export interface ActivityEntry {
  time: number; command: string; tool?: string; path?: string; workspace?: string; model?: string;
  outcome: string; code?: string; ms: number;
}

/** At most n code points of s without Cc, Cf or Cs characters; removed ones do not count. A non-string is "". */
export function cleanText(s: unknown, n: number): string {
  if (typeof s !== "string" || n <= 0) return "";
  let out = "", k = 0;
  // for..of walks code points, so an emoji counts once and a surrogate pair is never split (CWE-400 cut is exact).
  for (const ch of s) {
    if (k >= n) break;
    if (DROP.test(ch)) continue;
    out += ch;
    k++;
  }
  return out;
}

/** Sort a result into [outcome, kept code]: ok; failed (internal, unavailable, deadline_exceeded); else refused. */
export function outcomeOf(ok: boolean, code: unknown): [string, string] {
  if (ok) return ["ok", ""];
  const c = cleanText(typeof code === "string" ? code : "", 40);
  return [FAILED.has(c) ? "failed" : "refused", c];
}

const str = (d: unknown, k: string): string => {
  if (d && typeof d === "object" && !Array.isArray(d)) { const v = (d as Record<string, unknown>)[k]; if (typeof v === "string") return v; }
  return "";
};
const sub = (d: unknown, k: string): unknown => {
  if (d && typeof d === "object" && !Array.isArray(d)) { const v = (d as Record<string, unknown>)[k]; if (v && typeof v === "object" && !Array.isArray(v)) return v; }
  return {};
};

/** The metadata kept for a command of type ctype with body body (NODE-SPEC 9.1). SECURITY: metadata only (CWE-200). */
function entryOf(ctype: unknown, body: unknown): Omit<ActivityEntry, "time" | "outcome" | "ms"> {
  const t = typeof ctype === "string" ? ctype : "";
  const e: Omit<ActivityEntry, "time" | "outcome" | "ms"> = { command: cleanText(t, 40) };
  if (t.startsWith("workspace_") || t.startsWith("archive_")) { const w = cleanText(str(body, "workspace_id"), 80); if (w) e.workspace = w; }
  if (t === "workspace_tool") {
    const tool = cleanText(str(body, "tool"), 64); if (tool) e.tool = tool;
    // SECURITY: only the path argument, never contents or any other argument (CWE-200).
    const p = cleanText(str(sub(body, "arguments"), "path"), PATH_CAP); if (p) e.path = p;
  } else if (t === "load_model") {
    const m = cleanText(str(sub(body, "model"), "name"), 120); if (m) e.model = m;
  }
  return e;
}

/** Fixed-size ring of command entries: begin on arrival, end on the result, settle when a runner answers itself. */
export class Activity {
  private ring: ActivityEntry[] = [];
  private total = 0;
  private seq = 0;
  private pending = new Map<string, { e: ActivityEntry; start: number; seq: number }>();
  constructor(private now: () => number = Date.now) {}

  private add(e: ActivityEntry) {
    this.ring.push(e);
    if (this.ring.length > ACTIVITY_CAP) this.ring.shift(); // SECURITY: bounded ring (CWE-400)
    this.total++;
  }

  /** Record that command cid of type ctype arrived; ignored without an id. */
  begin(cid: unknown, ctype: unknown, body: unknown) {
    const id = cleanText(cid, 128); // SECURITY: bounded key (CWE-400)
    if (!id) return;
    const t = this.now();
    const e: ActivityEntry = { time: Math.floor(t / 1000), ...entryOf(ctype, body), outcome: "", ms: 0 };
    if (this.pending.size >= ACTIVITY_WAIT) {
      // The oldest waiting command never got a result here (forwarded or lost): record it as such.
      let oldK = "", old: { e: ActivityEntry; seq: number } | undefined;
      for (const [k, p] of this.pending) if (!old || p.seq < old.seq) { oldK = k; old = p; }
      if (old) { this.pending.delete(oldK); old.e.outcome = "forwarded"; this.add(old.e); }
    }
    this.pending.set(id, { e, start: t, seq: ++this.seq });
  }

  /** Record the result of command cid; a result for a command begin never saw is ignored. */
  end(cid: unknown, ok: boolean, code: unknown) {
    const id = cleanText(cid, 128);
    const p = this.pending.get(id);
    if (!p) return;
    this.pending.delete(id);
    p.e.ms = Math.max(0, Math.round(this.now() - p.start));
    const [o, c] = outcomeOf(ok, code);
    p.e.outcome = o;
    if (c) p.e.code = c;
    this.add(p.e);
  }

  /** Record command cid as forwarded if it is still waiting (a runner sends its result itself). */
  settle(cid: unknown) {
    const id = cleanText(cid, 128);
    const p = this.pending.get(id);
    if (!p) return;
    this.pending.delete(id);
    p.e.ms = Math.max(0, Math.round(this.now() - p.start));
    p.e.outcome = "forwarded";
    this.add(p.e);
  }

  /** Record a command that ended before any handler, such as an envelope that failed verification. */
  refused(ctype: unknown, code: unknown) {
    const e: ActivityEntry = { time: Math.floor(this.now() / 1000), command: cleanText(ctype, 40), outcome: "refused", ms: 0 };
    const c = cleanText(code, 40);
    if (c) e.code = c;
    this.add(e);
  }

  /** At most limit entries newest first (copies), and the count since start; a limit outside 1..500 means 100. */
  list(limit: number): [ActivityEntry[], number] {
    if (!Number.isInteger(limit) || limit < 1 || limit > ACTIVITY_CAP) limit = ACTIVITY_DEFAULT_LIMIT;
    return [this.ring.slice(-limit).reverse().map((e) => ({ ...e })), this.total];
  }
}

/** The limit of a GET /activity query string ("limit=10"), parsed like the Go node's strconv.Atoi: an optional sign
 *  and ASCII digits, nothing else (no spaces); anything unusable means the default. A number too long to matter is
 *  out of range anyway. SECURITY: parsed as base 10, never evaluated (CWE-20). */
export function parseLimit(query: string): number {
  const v = new URLSearchParams(query).get("limit");
  if (v === null || !/^[+-]?[0-9]{1,18}$/.test(v)) return ACTIVITY_DEFAULT_LIMIT;
  return parseInt(v, 10);
}

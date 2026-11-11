/**
 * Node side of idle-time self-training: the `self_training` config block, the idle detector and the refusal gate.
 *
 * Purpose: lets an operator opt this node in to background work while it has nothing else to do (ADR-023 slice S2b,
 * docs/features/network-self-training.md). This module decides *when the node is idle*; the work itself is in
 * `selftrain_eval.ts`. It is the TypeScript port of the Go node's `selftrain.go` and the Python node's `selftrain.py`
 * and behaves the same: all three run the shared cases in `spec/vectors.json` (`self_training`).
 *
 * Inputs and trust boundaries:
 * - the operator's `node.json` block (trusted, but typos are refused at start-up);
 * - the node's own readings: jobs in flight, CPU, RAM, GPU, temperature, power source, the clock. Nothing here comes
 *   from the gateway (ADR-006, NODE-SPEC section 4).
 * Outputs: `idle_ready` and `idle_blocked_by` for the heartbeat and the loopback status page, the `self_training`
 * summary of the capabilities message, and the yes/no of the refusal gate for `eval_job` and `train_job`.
 *
 * Security controls:
 * - opt-in, off by default, fails closed (NIST SP 800-53 AC-6, CM-7; CWE-636): a node that did not enable the block
 *   never reports idle and refuses every idle-work command before any handler;
 * - every range is checked at start-up whether or not the block is enabled, and a value outside it is a config
 *   error, never clamped, so a typo cannot lift a cap (CWE-1287, CWE-770). Types are strict: `"false"` is not `false`
 *   and `true` is not `1` (CWE-20);
 * - an unknown power source counts as on battery. Node.js has no call for the power source or the last user input
 *   on Windows and macOS and this node starts no program to find out (CWE-78), so there the power source is unknown:
 *   with the default `never_on_battery: true` the node is never idle on those systems;
 * - the reasons a node is not idle are fixed tokens, never text from outside (CWE-117);
 * - host readings open fixed sysfs paths with a 64-byte cap (CWE-400).
 *
 * Dependencies: Node.js standard library only.
 */
import { closeSync, openSync, readdirSync, readSync } from "node:fs";
import path from "node:path";
import { MAX_MODEL_DISK_GB } from "./pull_quota.js";

/** The `self_training` block of node.json (NODE-SPEC section 10). */
export interface SelfTraining {
  /** The operator's opt-in. */
  enabled: boolean;
  /** Idle job kinds the node accepts: "eval" (scorecard) and "train" (adapters, not built). */
  kinds: string[];
  /** How long every idle condition must hold before idle_ready turns true (60-86400 s). */
  idle_after_s: number;
  /** Local-time ranges "HH:MM-HH:MM", at most 8, may wrap midnight; empty = always. */
  windows: string[];
  /** Idle work per local day (1-1440 minutes). */
  max_minutes_per_day: number;
  /** Idle-work files on disk (0-1048576 GB; 0 = none). */
  max_disk_gb: number;
  /** GPU utilisation above which the node is not idle (0-100). */
  max_gpu_util_pct: number;
  /** Without a GPU figure, idle only while no model is loaded unless true. */
  allow_gpu_with_loaded_models: boolean;
  /** A person using the machine blocks idle work (on hosts that report it; this node reports it nowhere). */
  require_no_user_input: boolean;
  /** On battery, or power source unknown, is never idle. */
  never_on_battery: boolean;
  /** How long an idle job may take to stop when real work arrives (1-120 s). */
  preempt_s: number;
}

/** The part of the node config the idle detector reads. */
export interface IdleConfig { self_training: SelfTraining; max_cpu_util_pct: number; max_ram_util_pct: number; max_temp_c: number }

/** The block with every default applied; `enabled` stays false. A fresh object on every call. */
export function selfTrainingDefaults(): SelfTraining {
  return { enabled: false, kinds: ["eval"], idle_after_s: 600, windows: [], max_minutes_per_day: 180, max_disk_gb: 20,
    max_gpu_util_pct: 10, allow_gpu_with_loaded_models: false, require_no_user_input: true, never_on_battery: true, preempt_s: 10 };
}

export const KINDS = ["eval", "train"];
/** Idle-work command types and the kind the operator must have listed for each. */
export const IDLE_WORK_KINDS: Record<string, string> = { eval_job: "eval", train_job: "train" };
export const MAX_WINDOWS = 8;

/** A `self_training` block is invalid; the message names the key and is safe to show. */
export class SelfTrainingError extends Error {}

/**
 * Turn `"HH:MM-HH:MM"` into `[start, end]` minutes after local midnight.
 * @param w one entry of `self_training.windows`.
 * @throws SelfTrainingError when the text is not two `HH:MM` times (two ASCII digits each, 00-23 and 00-59) joined
 *   by one `-`, or start equals end (an empty and a whole-day range would look the same; an empty list already
 *   means "always").
 * SECURITY: only ASCII digits are accepted, so a sign, a space or another script's digits cannot silently become a
 * different time (CWE-20). `[0-9]` and `$` are exact in JavaScript: no Unicode digits, no trailing newline.
 */
export function parseWindow(w: unknown): [number, number] {
  if (typeof w !== "string") throw new SelfTrainingError("a window must be a string HH:MM-HH:MM");
  const m = /^([0-9]{2}):([0-9]{2})-([0-9]{2}):([0-9]{2})$/.exec(w);
  if (!m) throw new SelfTrainingError("a window is not HH:MM-HH:MM");
  const [h1, m1, h2, m2] = [Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])];
  if (h1 > 23 || h2 > 23 || m1 > 59 || m2 > 59) throw new SelfTrainingError("a window is not HH:MM-HH:MM");
  const start = h1 * 60 + m1, end = h2 * 60 + m2;
  if (start === end) throw new SelfTrainingError("a window has the same start and end");
  return [start, end];
}

/**
 * Whether local minute-of-day `minute` (0-1439) falls inside any configured range. A range whose end is before its
 * start wraps midnight (`22:00-07:00`). The start is inside, the end is not. An empty list means always.
 */
export function inWindows(windows: string[], minute: number): boolean {
  if (!windows.length) return true;
  for (const w of windows) {
    let s: number, e: number;
    try { [s, e] = parseWindow(w); } catch { continue; } // validated at start-up; never reached
    if ((s < e && minute >= s && minute < e) || (s > e && (minute >= s || minute < e))) return true;
  }
  return false;
}

/** True when `v` is a JSON number that is finite (not a boolean, not a string). */
function isNumber(v: unknown): v is number { return typeof v === "number" && Number.isFinite(v); }

/**
 * Lay the operator's block over the defaults.
 * @param raw the decoded `self_training` value of node.json; undefined or null when the key is absent or null.
 * @throws SelfTrainingError when `raw` is not a JSON object.
 * Unknown keys are ignored (as everywhere in node.json). A key set to `null` keeps its default, except that a `null`
 * list is an empty list; this matches what the Go node's decoder does with the same file.
 */
export function mergeSelfTraining(raw: unknown): SelfTraining {
  const out: Record<string, unknown> = { ...selfTrainingDefaults() };
  if (raw === undefined || raw === null) return out as unknown as SelfTraining;
  if (typeof raw !== "object" || Array.isArray(raw)) throw new SelfTrainingError("self_training must be an object");
  const r = raw as Record<string, unknown>;
  for (const k of Object.keys(out)) {
    // SECURITY: own keys only, so "__proto__" or an inherited name can never reach the running config (CWE-1321).
    if (!Object.prototype.hasOwnProperty.call(r, k)) continue;
    const v = r[k];
    if (v === null) { if (Array.isArray(out[k])) out[k] = []; continue; }
    out[k] = Array.isArray(v) ? [...v] : v;
  }
  return out as unknown as SelfTraining;
}

/**
 * Check a `self_training` block (every key present, see `mergeSelfTraining`).
 * @throws SelfTrainingError with a message that names the key; `config.parse` turns it into a `ConfigError`.
 * The block is checked whether or not it is enabled, so turning it on later never meets a surprise.
 * SECURITY: every range is closed at both ends and a value outside it is refused, never clamped (CWE-1287, CWE-770).
 */
export function validateSelfTraining(s: SelfTraining): void {
  const b = s as unknown as Record<string, unknown>;
  for (const k of ["enabled", "allow_gpu_with_loaded_models", "require_no_user_input", "never_on_battery"])
    // SECURITY: strict type, so the string "false" cannot switch a rule on or off (CWE-20).
    if (typeof b[k] !== "boolean") throw new SelfTrainingError(`self_training.${k} must be true or false`);
  if (!Array.isArray(s.kinds)) throw new SelfTrainingError("self_training.kinds must be a list");
  const seen = new Set<string>();
  for (const k of s.kinds as unknown[]) {
    if (typeof k !== "string" || !KINDS.includes(k) || seen.has(k)) throw new SelfTrainingError("self_training.kinds: unknown or repeated kind (eval, train)");
    seen.add(k);
  }
  if (s.enabled && !s.kinds.length) throw new SelfTrainingError("self_training.kinds must list eval or train when enabled");
  for (const [key, lo, hi] of [["idle_after_s", 60, 86400], ["max_minutes_per_day", 1, 1440], ["preempt_s", 1, 120]] as [string, number, number][]) {
    const n = b[key];
    // SECURITY: Number.isInteger is false for strings, booleans, NaN, Infinity and fractions (CWE-1287).
    if (!Number.isInteger(n) || (n as number) < lo || (n as number) > hi) throw new SelfTrainingError(`self_training.${key} must be a whole number from ${lo} to ${hi}`);
  }
  if (!Array.isArray(s.windows)) throw new SelfTrainingError("self_training.windows must be a list");
  if (s.windows.length > MAX_WINDOWS) throw new SelfTrainingError(`self_training.windows: at most ${MAX_WINDOWS} ranges`);
  for (const w of s.windows) {
    try { parseWindow(w); } catch (e) { throw new SelfTrainingError(`self_training.windows: ${(e as Error).message}`); }
  }
  for (const [key, hi] of [["max_disk_gb", MAX_MODEL_DISK_GB], ["max_gpu_util_pct", 100]] as [string, number][]) {
    const n = b[key];
    if (!isNumber(n) || n < 0 || n > hi) throw new SelfTrainingError(`self_training.${key} must be a number from 0 to ${hi}`);
  }
}

/** One set of readings the idle detector judges. Every value is the node's own measurement. */
export interface IdleProbe {
  active_jobs: number; sandbox_busy: boolean; auto_load_busy: boolean;
  /** An idle job runs right now: its own load must not look like idleness. */
  idle_work_busy: boolean;
  cpu_util_pct: number;
  /** 0 when unknown. */
  ram_util_pct: number;
  gpu_util_pct: number;
  /** False when no GPU figure is available (CPU node, or the vendor tool is missing). */
  gpu_known: boolean;
  loaded_models: number;
  /** 0 when unknown. */
  temp_c: number;
  /** "yes" | "no" | "unknown". */
  on_battery: string;
  /** Seconds since the last keyboard or mouse input. */
  user_input_age_s: number;
  /** False when the host cannot report user input. */
  user_input_known: boolean;
  /** Idle work already spent today, in minutes. */
  minutes_used: number;
  /** Idle-work files on disk. */
  disk_used_gb: number;
  /** Local minutes after midnight (time windows). */
  minute: number;
  /** Local date YYYY-MM-DD (daily budget). */
  day: string;
  /** Monotonic seconds (settling period; immune to clock changes and daylight saving). */
  mono: number;
}

/** A probe with nothing running and every reading unknown; callers overwrite what they measured. */
export function emptyProbe(): IdleProbe {
  return { active_jobs: 0, sandbox_busy: false, auto_load_busy: false, idle_work_busy: false, cpu_util_pct: 0, ram_util_pct: 0,
    gpu_util_pct: 0, gpu_known: false, loaded_models: 0, temp_c: 0, on_battery: "unknown", user_input_age_s: 0, user_input_known: false,
    minutes_used: 0, disk_used_gb: 0, minute: 0, day: "", mono: 0 };
}

/** Monotonic seconds: unaffected by a wall clock that is set or shifts for daylight saving. */
export function monoSeconds(): number { return performance.now() / 1000; }

/** Local date `YYYY-MM-DD` of `d` (the day the minute budget belongs to). */
export function localDay(d: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** The three clock fields of a probe. @param now local time (default: now). @param mono monotonic seconds (default: now). */
export function clock(now: Date = new Date(), mono: number = monoSeconds()): Pick<IdleProbe, "minute" | "day" | "mono"> {
  return { minute: now.getHours() * 60 + now.getMinutes(), day: localDay(now), mono };
}

/**
 * Why the node is not idle under `cfg` given probe `p`; an empty list means every idle condition holds now.
 * @returns fixed tokens in a fixed order (shown to the operator and sent in the heartbeat).
 * SECURITY: fails closed on unknown power state; the tokens are constants, never text from outside (CWE-117).
 */
export function idleBlockers(cfg: IdleConfig, p: IdleProbe): string[] {
  const s = cfg.self_training;
  const out: string[] = [];
  if (!s.enabled) out.push("disabled");
  if (p.active_jobs > 0) out.push("active_jobs");
  if (p.sandbox_busy) out.push("sandbox_busy");
  if (p.auto_load_busy) out.push("auto_load");
  // One idle job at a time; it also restarts the settling period, which spaces idle jobs by idle_after_s.
  if (p.idle_work_busy) out.push("idle_work");
  if (p.cpu_util_pct >= cfg.max_cpu_util_pct) out.push("cpu_util");
  // 100 turns the RAM check off, as for the admission policy (NODE-SPEC section 4).
  if (cfg.max_ram_util_pct < 100 && p.ram_util_pct >= cfg.max_ram_util_pct) out.push("ram_util");
  if (p.gpu_known) { if (p.gpu_util_pct > s.max_gpu_util_pct) out.push("gpu_util"); }
  else if (p.loaded_models > 0 && !s.allow_gpu_with_loaded_models) out.push("gpu_unknown_model_loaded");
  if (p.temp_c > 0 && cfg.max_temp_c > 0 && p.temp_c >= cfg.max_temp_c) out.push("temperature");
  if (!inWindows(s.windows, p.minute)) out.push("outside_windows");
  if (s.never_on_battery) {
    if (p.on_battery === "yes") out.push("on_battery");
    // SECURITY: fail closed; a machine whose power source cannot be read is treated as unplugged.
    else if (p.on_battery !== "no") out.push("battery_unknown");
  }
  if (s.require_no_user_input && p.user_input_known && p.user_input_age_s < s.idle_after_s) out.push("user_input");
  if (p.minutes_used >= s.max_minutes_per_day) out.push("minutes_budget");
  if ((s.max_disk_gb > 0 && p.disk_used_gb >= s.max_disk_gb) || (s.max_disk_gb === 0 && p.disk_used_gb > 0)) out.push("disk_budget");
  return out;
}

/**
 * Remembers since when every condition has held, and the minutes of idle work spent today. The node runs on one
 * event loop and no method here awaits, so every call is atomic (no lock needed).
 */
export class IdleTracker {
  private quietSince: number | null = null; // monotonic seconds; null while some condition blocks
  private day = ""; // local date of `minutes`
  private minutes = 0;
  private ready = false;
  private blockers: string[] = [];

  private rollDay(day: string) { if (day !== this.day) { this.day = day; this.minutes = 0; } }

  /**
   * Judge one probe. Returns `[ready, blockers]`; ready is true when no condition blocks and that has been so for
   * `idle_after_s`. While the conditions hold but not long enough, blockers is `["settling"]`.
   */
  observe(cfg: IdleConfig, p: IdleProbe): [boolean, string[]] {
    this.rollDay(p.day);
    p.minutes_used = this.minutes;
    let blockers = idleBlockers(cfg, p);
    let ready = false;
    if (blockers.length) this.quietSince = null;
    else {
      if (this.quietSince === null) this.quietSince = p.mono;
      ready = p.mono - this.quietSince >= cfg.self_training.idle_after_s;
      if (!ready) blockers = ["settling"];
    }
    this.ready = ready; this.blockers = blockers;
    return [ready, [...blockers]];
  }

  /** Book idle work done on local date `day` against the daily budget. */
  spend(day: string, minutes: number) { this.rollDay(day); this.minutes += minutes; }

  /** The operator-facing state of the last observation. */
  snapshot(): { ready: boolean; blockers: string[]; minutes: number } { return { ready: this.ready, blockers: [...this.blockers], minutes: this.minutes }; }
}

/**
 * The `self_training` summary of the capabilities message. The gateway sends idle work only to a node that reports
 * `enabled: true` and lists the kind (the same shape of promise as `serve_public_network`). A node that did not opt
 * in reveals nothing but `enabled: false`.
 */
export function selfTrainingCaps(cfg: { self_training: SelfTraining }): Record<string, unknown> {
  const s = cfg.self_training;
  if (!s.enabled) return { enabled: false };
  return { enabled: true, kinds: [...s.kinds], windows: [...s.windows], max_minutes_per_day: s.max_minutes_per_day,
    max_gpu_util_pct: s.max_gpu_util_pct, preempt_s: s.preempt_s };
}

/**
 * The refusal gate for idle-work commands. Returns `[isIdleWork, allowed]`.
 * SECURITY: `allowed` is false unless the operator enabled `self_training` and listed the command's kind. The node
 * calls this before any handler, so the opt-in cannot be bypassed by a gateway that ignores the capabilities report
 * (CWE-636, NIST AC-6). Own-property lookup, so a type such as "constructor" is not mistaken for idle work.
 */
export function idleWorkAllowed(cfg: { self_training: SelfTraining }, ctype: unknown): [boolean, boolean] {
  if (typeof ctype !== "string" || !Object.prototype.hasOwnProperty.call(IDLE_WORK_KINDS, ctype)) return [false, true];
  const s = cfg.self_training;
  return [true, s.enabled === true && s.kinds.includes(IDLE_WORK_KINDS[ctype]!)];
}

// ---- host readings ----
/** The sysfs power directory; tests point `linuxOnBattery` at a fixture instead. */
export const POWER_SUPPLY_ROOT = "/sys/class/power_supply";
const SMALL = 64; // bytes read from one sysfs attribute

/** The first 64 bytes of a small text file, trimmed; "" when it cannot be read (CWE-400: bounded read). */
function readSmall(file: string): string {
  let fd: number;
  try { fd = openSync(file, "r"); } catch { return ""; }
  try {
    const buf = Buffer.alloc(SMALL);
    const n = readSync(fd, buf, 0, SMALL, 0);
    return buf.subarray(0, n).toString("latin1").trim();
  } catch { return ""; } finally { closeSync(fd); }
}

/**
 * Whether a Linux machine runs on battery: `"yes"`, `"no"` or `"unknown"`.
 *
 * A supply of type `Battery` that is `Discharging` means on battery. A `Mains` or `USB` supply that is online, or no
 * battery at all (desktop, server, container), means not on battery. A battery that powers a peripheral (`scope` =
 * `Device`: a wireless mouse or keyboard) is not the machine's battery and is ignored. A directory that cannot be
 * read is unknown, which the detector treats as on battery (fail closed, CWE-636).
 */
export function linuxOnBattery(root: string = POWER_SUPPLY_ROOT): string {
  let names: string[];
  try { names = readdirSync(root); } catch { return "unknown"; }
  let hasBattery = false, discharging = false, mainsOnline = false;
  for (const name of names) {
    const d = path.join(root, name);
    const kind = readSmall(path.join(d, "type"));
    if (kind === "Battery") {
      if (readSmall(path.join(d, "scope")) === "Device") continue;
      hasBattery = true;
      if (readSmall(path.join(d, "status")) === "Discharging") discharging = true;
    } else if (kind === "Mains" || kind === "USB") {
      if (readSmall(path.join(d, "online")) === "1") mainsOnline = true;
    }
  }
  if (!hasBattery || (mainsOnline && !discharging)) return "no";
  if (discharging) return "yes";
  // A battery that is Charging, Full or Not charging while no supply reports online: treat as plugged in.
  return "no";
}

/**
 * `[on_battery, user_input_age_s, user_input_known]` for this host.
 *
 * Linux: the sysfs power supplies; user input age is not available, so the user-input rule does not apply there.
 * Windows and macOS: unknown. Node.js has no call for either reading and no tool is run to find out, so with the
 * default `never_on_battery: true` this node is never idle on those systems (fail closed); the Go and Python nodes
 * read both on Windows.
 */
export function hostIdleReadings(platform: string = process.platform): [string, number, boolean] {
  if (platform === "linux") return [linuxOnBattery(), 0, false];
  return ["unknown", 0, false];
}

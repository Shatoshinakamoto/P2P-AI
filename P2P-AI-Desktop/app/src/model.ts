/**
 * model.ts -- the Node view's logic, without any DOM (so it runs under `node --test`).
 *
 * Purpose: from the options list (deploy/volunteer/options.json) decide which controls a role shows, in which group,
 * which are switched off by another choice (`requires`), which need a second confirmation (`opens`), and build the
 * request the Rust core checks again. The Rust core is the authority: this file only makes the form helpful.
 * Trust boundary: the options list arrives from the Rust core after it passed `Catalog::from_json`; the person's
 * input is untrusted and is checked in Rust (`build_args`), never trusted here (CWE-20).
 * Security: no value is ever turned into HTML here (the view uses textContent only, CWE-79).
 */

export type Kind = "bool" | "choice" | "text" | "list" | "number" | "file" | "secret";
export type Value = boolean | number | string;

export interface Choice { value: string; label: string; hint?: string; hardware?: Need }
export interface Require { option: string; is?: Value; not?: Value }
export interface OptionDef {
  id: string; flag: string; type: Kind; group: string; default: Value; label: string; hint: string;
  choices?: Choice[]; range?: { min: number; max: number }; pattern?: string | null; roles: string[];
  experimental: boolean; opens: string | null; requires?: Require[]; needs: string[];
  /** Fixed values offered as buttons beside a text field (ADR-032 phase 1), e.g. "Use TandemForge template". */
  presets?: Preset[];
  /** Warnings shown while the option has the value `is` (ADR-032), e.g. what opting out of the master costs. */
  warns?: { is: Value; text: string }[];
  /** The value the app preselects for a new setup (the all-in-one layout); setup.sh's own default stays minimal. */
  recommended?: Value;
  /** The least hardware this option needs when switched on (docs/features/hardware-gating.md). */
  hardware?: Need;
}
export interface Preset { label: string; value: string; hint?: string }
export interface OptionsList { schema: string; groups: { id: string; label: string; select_all?: boolean }[]; patterns: Record<string, string>; options: OptionDef[]; hardware?: Need }

/** What the webview sends to the Rust commands `preview_command` and `run_setup`. */
export interface RequestDto { role: string; values: Record<string, Value>; confirmed: string[]; force: boolean; hardware_override?: boolean }

/** The role is the header switch; it is not drawn as a normal control. */
export const ROLE_ID = "role";

/** Parses the list text and refuses another schema (the Rust core checked everything else). */
export function parseList(text: string): OptionsList {
  const list = JSON.parse(text) as OptionsList;
  if (list.schema !== "p2p-volunteer-options/1") throw new Error("this app does not know this options list");
  return list;
}

/**
 * The preselected values for a new setup (2026-11-23, bundled setup): the all-in-one layout of the volunteer design
 * (Linux toolkit image, docs-only web with the Playwright browser, the Windows VM when this computer can run it).
 * They are ordinary choices: the Rust core checks them like typed ones, and an option that opens something is still
 * confirmed twice before Set up, because the value differs from setup.sh's default (NIST CM-7).
 */
export function recommendedValues(list: OptionsList): Record<string, Value> {
  const out: Record<string, Value> = {};
  for (const o of list.options) if (o.recommended !== undefined && o.recommended !== null) out[o.id] = o.recommended;
  return out;
}

/** The value in effect: the chosen one, or the default. */
export function effective(o: OptionDef, values: Record<string, Value>): Value {
  return Object.prototype.hasOwnProperty.call(values, o.id) ? values[o.id] : o.default;
}

/** True when every `requires` rule of `o` holds for the current values. */
export function enabled(list: OptionsList, o: OptionDef, values: Record<string, Value>): boolean {
  return (o.requires ?? []).every((r) => {
    const other = list.options.find((x) => x.id === r.option);
    if (!other) return false;
    const v = effective(other, values);
    return r.is !== undefined ? v === r.is : v !== r.not;
  });
}

/**
 * Where an option is shown for a role. A node-only computer has no gateway of its own, so the options of the
 * "Your own gateway" group it does get (today only the gateway id, which then names the gateway it joins) are shown
 * under "Join someone else's gateway". Found when the window was first opened on 2026-11-15.
 */
export function groupFor(o: OptionDef, role: string): string {
  return role === "node" && o.group === "gateway" ? "join" : o.group;
}

/** The groups and their controls for a role, in the list's order; empty groups are left out. */
export function layout(list: OptionsList, role: string): { id: string; label: string; select_all?: boolean; options: OptionDef[] }[] {
  return list.groups
    .map((g) => ({
      ...g,
      options: list.options.filter((o) => groupFor(o, role) === g.id && o.id !== ROLE_ID && o.roles.includes(role)),
    }))
    .filter((g) => g.options.length > 0);
}

/**
 * The checkboxes "Select all" turns on in a group marked `select_all` in the options list (Pheonix, 2026-11-17: "a
 * simple check all button"): every yes/no option of that group offered in this role. Text, number and list options
 * are left alone. Groups without the mark get no button, so a dangerous group (Advanced) can never be ticked at once.
 * Security: only ids from the list's own options come back; anything that "opens" something is still asked about
 * before Set up (needsConfirmation), so Select all skips no confirmation (NIST AC-3).
 */
export function selectAllIds(list: OptionsList, role: string, groupId: string): string[] {
  const g = list.groups.find((x) => x.id === groupId);
  if (!g || g.select_all !== true) return [];
  return list.options
    .filter((o) => o.type === "bool" && o.id !== ROLE_ID && groupFor(o, role) === groupId && o.roles.includes(role))
    .map((o) => o.id);
}

/**
 * Options the person changed that open something and are not confirmed yet (the view asks twice for each). An option
 * switched off by another choice (`requires`) is left out: toRequest drops it, so it opens nothing (ADR-037 P2: with
 * Windows jobs on this computer, a ticked Windows VM is not asked about).
 */
export function needsConfirmation(list: OptionsList, values: Record<string, Value>, confirmed: Set<string>): OptionDef[] {
  return list.options.filter((o) => o.opens && effective(o, values) !== o.default && !confirmed.has(o.id) && enabled(list, o, values));
}

/**
 * Builds the request: only options offered in the role, enabled, runnable on this computer (`hw`, when known) and
 * changed from their default. Switched-off, hidden or greyed-out options are dropped, so a stale value cannot reach
 * setup.
 */
export function toRequest(list: OptionsList, role: string, values: Record<string, Value>, confirmed: Set<string>, force: boolean, hw: Facts | null = null): RequestDto {
  const out: Record<string, Value> = {};
  for (const o of list.options) {
    if (o.id === ROLE_ID || !o.roles.includes(role) || !Object.prototype.hasOwnProperty.call(values, o.id)) continue;
    if (!enabled(list, o, values)) continue;
    const v = values[o.id];
    if (v === o.default) continue;
    // A choice this computer cannot run (greyed out on the page) is dropped like a switched-off one; the Rust shell
    // refuses it again before setup runs (hardware.rs check_request).
    if (optionShortfalls(list, o, hw, values).length > 0) continue;
    if (typeof v === "string" && choiceShortfalls(list, o, v, hw, values).length > 0) continue;
    out[o.id] = v;
  }
  return { role, values: out, confirmed: [...confirmed].filter((id) => id in out), force };
}

/** The warnings that apply to an option's current value (plain text; the Rust core checked them). */
export function warningsFor(o: OptionDef, current: Value): string[] {
  return (o.warns ?? []).filter((w) => w.is === current && typeof w.text === "string").map((w) => w.text);
}

/**
 * The preset buttons of an option: only on a text option with a pattern, and only presets whose value passes that
 * pattern (the Rust core refused the whole list otherwise, and checks the value again before setup.sh; CWE-20).
 */
export function presetsOf(list: OptionsList, o: OptionDef): Preset[] {
  if (o.type !== "text" || !o.pattern || !list.patterns[o.pattern]) return [];
  const re = new RegExp(list.patterns[o.pattern]);
  return (o.presets ?? []).slice(0, 4).filter((p) => typeof p.value === "string" && re.test(p.value) && !p.value.startsWith("-"));
}

/** Reads a form field's text as the option's type; numbers must be whole numbers, the rest stays text. */
export function fromInput(o: OptionDef, raw: string | boolean): Value {
  if (o.type === "bool") return raw === true;
  if (o.type === "number") {
    const s = String(raw).trim();
    return /^-?[0-9]{1,9}$/.test(s) ? Number(s) : s; // a non-number stays text, and the Rust core refuses it
  }
  return String(raw).trim();
}

/**
 * Reads the "Monthly tokens" box of a new API key.
 * @param raw the box's text (untrusted)
 * @returns null for empty (the gateway's default cap), a whole number from 0 up, or "bad"
 * Security: only digits pass, so no sign, exponent or fraction reaches the request; the Rust core checks the range
 * again (CWE-20).
 */
export function capFromText(raw: string): number | null | "bad" {
  const t = raw.trim();
  if (t === "") return null;
  if (!/^\d{1,13}$/.test(t)) return "bad";
  return Number(t);
}

/** "420 of 100000 tokens, 3 requests", or "... (no cap)" for keys without a monthly cap. */
export function usageText(tokens: number, requests: number, cap: number | null): string {
  const used = cap === null ? `${tokens} tokens (no cap)` : `${tokens} of ${cap} tokens`;
  return `${used}, ${requests} request${requests === 1 ? "" : "s"}`;
}

/** How many of the newest setup lines the live log shows. */
export const LIVE_LINES = 400;

/**
 * The live setup log: keeps the newest `max` lines and gives them back as one text.
 * Security: bounded, so a chatty setup cannot grow the page without limit (CWE-400); the text is shown with
 * textContent by the caller, never as HTML (CWE-79).
 */
export class LiveLog {
  private lines: string[] = [];
  private readonly max: number;
  constructor(max: number) {
    this.max = max;
  }
  /** Adds one line and returns the text to show. */
  push(line: string): string {
    this.lines.push(line);
    if (this.lines.length > this.max) this.lines.splice(0, this.lines.length - this.max);
    return this.lines.join("\n");
  }
}

/**
 * The one-line report of what this computer has, shown above the settings.
 * @param docker the container engine's version, or null when no engine is installed and running
 * @param ollama a local Ollama's version, or null when none answers on 127.0.0.1:11434
 * @param engine the engine that answered, "Docker" or "Podman" (docs/features/container-engines.md); anything else
 *   is shown as Docker, so text from the shell never reaches the page unchecked
 */
export function hostText(docker: string | null, ollama: string | null, engine?: string | null): string {
  const name = engine === "Podman" ? "Podman" : "Docker";
  const d = docker
    ? `${name} ${docker} is running.`
    : "No container engine is running: install Docker Desktop or Podman Desktop (or start it), then press Open again.";
  const o = ollama
    ? ` Ollama ${ollama} is on this computer; a node uses it first.`
    : " No Ollama answers on this computer; a node gets its own (bundled) Ollama, or install Ollama first.";
  return d + o;
}

// ---- Minimum hardware (docs/features/hardware-gating.md, 2026-12-06) --------------------------------------------
// The same rules as P2P-AI-Desktop/core/src/hardware.rs, which is the authority: the shell checks a request again
// before setup runs. Here they only grey out what this computer cannot run and say why.

/** A minimum-hardware entry of the options list (format: docs/files/volunteer-options.md, "hardware"). */
export interface Need {
  why: string; os?: string[]; cpus?: number; ram_gib?: number; ram_plus_option?: string; disk_gib?: number;
  disk_plus_option?: string; virtualization?: string[]; vram_gib?: number; gpus?: number; gpu_vendor?: string; rocm?: boolean;
}
/** What the Rust probe found (main.rs `hardware_facts`); null means "could not read", which never blocks. */
export interface Facts {
  os: string; cpus: number | null; ram_gib: number | null; disk_free_gib: number | null; virtualization: boolean | null;
  unified_memory: boolean; gpus: { vendor: string; vram_gib: number }[]; gpus_known: boolean; rocm: boolean | null;
}
/** One unmet requirement: which kind, and a plain sentence of what is needed and what this computer has. */
export interface Shortfall { what: string; text: string }

const OS_LABEL: Record<string, string> = { windows: "Windows", linux: "Linux", macos: "macOS" };
const VENDOR_LABEL: Record<string, string> = { nvidia: "NVIDIA", amd: "AMD", apple: "Apple" };

/** The largest GPU memory a model can use: three quarters of the main memory on unified memory, else the largest GPU. */
export function vramOf(f: Facts): number | null {
  if (f.unified_memory) return f.ram_gib === null ? null : Math.floor((f.ram_gib * 3) / 4);
  if (!f.gpus_known) return null;
  return f.gpus.reduce((m, g) => Math.max(m, g.vram_gib), 0);
}

/**
 * The unmet parts of `need` on this computer, in the same order and words as hardware.rs.
 * Security: only numbers and fixed words from this file reach the text; it is rendered as React text (CWE-79).
 */
export function shortfalls(need: Need, f: Facts, list: OptionsList, values: Record<string, Value>): Shortfall[] {
  const plus = (id?: string): number => {
    const o = id ? list.options.find((x) => x.id === id) : undefined;
    const v = o ? effective(o, values) : 0;
    return typeof v === "number" && v > 0 ? v : 0;
  };
  const out: Shortfall[] = [];
  if (need.os && need.os.length > 0 && !need.os.includes(f.os)) {
    out.push({ what: "os", text: `Runs on ${need.os.map((o) => OS_LABEL[o] ?? "this system").join(" or ")} only; this computer runs ${OS_LABEL[f.os] ?? "this system"}.` });
  }
  if (need.cpus !== undefined && f.cpus !== null && f.cpus < need.cpus) {
    out.push({ what: "cpus", text: `Needs ${need.cpus} or more processor threads; this computer has ${f.cpus}.` });
  }
  if (need.ram_gib !== undefined && f.ram_gib !== null) {
    const min = need.ram_gib + plus(need.ram_plus_option);
    if (f.ram_gib < min) out.push({ what: "ram", text: `Needs ${min} GB of memory or more; this computer has ${f.ram_gib} GB.` });
  }
  if (need.disk_gib !== undefined && f.disk_free_gib !== null) {
    const min = need.disk_gib + plus(need.disk_plus_option);
    if (f.disk_free_gib < min) out.push({ what: "disk", text: `Needs ${min} GB of free disk; the setup folder's drive has ${f.disk_free_gib} GB free.` });
  }
  if ((need.virtualization ?? []).includes(f.os) && f.virtualization === false) {
    out.push({ what: "virtualization", text: "Needs hardware virtualization (Intel VT-x or AMD-V), which is off or missing on this computer. It is usually a firmware (BIOS/UEFI) setting; see Turn on virtualization." });
  }
  const vram = vramOf(f);
  if (need.vram_gib !== undefined && vram !== null && vram < need.vram_gib) {
    out.push({ what: "vram", text: `Needs a GPU with ${need.vram_gib} GB of memory or more; the largest here has ${vram} GB.` });
  }
  if (need.gpus !== undefined && f.gpus_known && f.gpus.length < need.gpus) {
    out.push({ what: "gpus", text: `Needs ${need.gpus} or more GPUs; this computer has ${f.gpus.length}.` });
  }
  if (need.gpu_vendor && f.gpus_known && !f.gpus.some((g) => g.vendor === need.gpu_vendor)) {
    out.push({ what: "gpu_vendor", text: `Needs an ${VENDOR_LABEL[need.gpu_vendor] ?? "matching"} GPU; none was found on this computer.` });
  }
  if (need.rocm && f.rocm === false) out.push({ what: "rocm", text: "Needs the AMD ROCm driver (/dev/kfd is missing)." });
  return out;
}

/** What keeps the whole container setup (Docker or Podman) from running here; empty when it can, or facts are unknown. */
export function baseShortfalls(list: OptionsList, f: Facts | null, values: Record<string, Value>): Shortfall[] {
  return f && list.hardware ? shortfalls(list.hardware, f, list, values) : [];
}

/** Why option `o` cannot be switched on here (empty when it can). */
export function optionShortfalls(list: OptionsList, o: OptionDef, f: Facts | null, values: Record<string, Value>): Shortfall[] {
  return f && o.hardware ? shortfalls(o.hardware, f, list, values) : [];
}

/** Why value `value` of choice option `o` cannot be picked here (empty when it can). */
export function choiceShortfalls(list: OptionsList, o: OptionDef, value: string, f: Facts | null, values: Record<string, Value>): Shortfall[] {
  const c = (o.choices ?? []).find((x) => x.value === value);
  return f && c?.hardware ? shortfalls(c.hardware, f, list, values) : [];
}

/**
 * The values this computer cannot run, put back to their defaults: a switched-on option whose `hardware` fails, or a
 * chosen value whose choice `hardware` fails (the default never needs hardware; both checkers refuse a list where it
 * does). The page calls this when the facts arrive and tells the person what it changed.
 * @returns the ids that were reset, and the new values
 */
export function fitToHardware(list: OptionsList, f: Facts | null, values: Record<string, Value>): { reset: string[]; values: Record<string, Value> } {
  const out = { ...values };
  const reset: string[] = [];
  if (!f) return { reset, values: out };
  for (const o of list.options) {
    if (!Object.prototype.hasOwnProperty.call(out, o.id)) continue;
    const v = out[o.id];
    if (v === o.default) continue;
    const blocked = optionShortfalls(list, o, f, out).length > 0
      || (typeof v === "string" && choiceShortfalls(list, o, v, f, out).length > 0);
    if (blocked) { out[o.id] = o.default; reset.push(o.id); }
  }
  return { reset, values: out };
}

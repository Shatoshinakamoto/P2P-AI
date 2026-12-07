/**
 * components/HardwareCheck.tsx -- "This computer" on the Setup page (docs/features/hardware-gating.md, Pheonix
 * 2026-12-06): what the app found (memory, processor threads, free disk, virtualization, GPUs), a Check again button,
 * and, when this computer cannot run Docker or Podman at all, a plain explanation of which minimum fails and why.
 * The per-option explanations are drawn beside each option (HardwareNote).
 *
 * Trust boundary: facts come from the Rust probe (fixed programs, numbers and fixed vendor words); requirement texts
 * come from deploy/volunteer/options.json after the Rust core checked them (plain text). Everything is rendered as
 * React text, never as HTML (CWE-79).
 * Security: this only explains; the Rust shell refuses a setup this computer cannot run (hardware.rs check_request).
 * Dependencies: react, the app's ui components, model.ts.
 */
import type { Facts, Need, Shortfall } from "../model.ts";
import { Badge, Button, Checkbox } from "./ui/index.tsx";

const OS_LABEL: Record<string, string> = { windows: "Windows", linux: "Linux", macos: "macOS" };
const VENDOR: Record<string, string> = { nvidia: "NVIDIA", amd: "AMD", intel: "Intel", apple: "Apple", other: "other" };

/** One line of facts, e.g. "Windows · 32 threads · 64 GB memory · 500 GB free · virtualization on · GPUs: AMD 20 GB". */
export function factsText(f: Facts): string {
  const parts = [OS_LABEL[f.os] ?? "this system"];
  parts.push(f.cpus === null ? "threads unknown" : `${f.cpus} processor threads`);
  parts.push(f.ram_gib === null ? "memory unknown" : `${f.ram_gib} GB memory${f.unified_memory ? " (shared with the GPU)" : ""}`);
  parts.push(f.disk_free_gib === null ? "free disk unknown" : `${f.disk_free_gib} GB free disk`);
  parts.push(f.virtualization === null ? "virtualization unknown" : f.virtualization ? "virtualization on" : "virtualization off");
  if (!f.gpus_known) parts.push("GPUs unknown");
  else if (f.gpus.length === 0) parts.push("no GPU found");
  else parts.push("GPUs: " + f.gpus.map((g) => `${VENDOR[g.vendor] ?? "other"}${g.vram_gib > 0 ? ` ${g.vram_gib} GB` : ""}`).join(", "));
  return parts.join(" · ");
}

/** The shortfalls of one option or choice, with the list's reason why it needs that hardware. */
export function HardwareNote({ title, need, shortfalls, overridden }: { title?: string; need?: Need; shortfalls: Shortfall[]; overridden?: boolean }) {
  if (shortfalls.length === 0) return null;
  return (
    <div role="note" className="flex flex-col gap-0.5 rounded-md border border-line bg-well px-2 py-1.5 text-xs leading-snug">
      <span className="font-semibold text-warn">{title ?? (overridden ? "Below this computer's hardware (shown anyway)" : "Not available on this computer")}</span>
      {shortfalls.map((s) => <span key={s.what}>{s.text}</span>)}
      {need?.why && <span className="text-muted">Why: {need.why}</span>}
    </div>
  );
}

/**
 * The facts line, Check again, and the whole-setup explanation when Docker or Podman cannot run here.
 * @param facts the probe's result, or null while it runs
 * @param base what keeps the container setup from running (empty when it can)
 */
export function HardwareCheck({ facts, base, need, onRefresh, anyShort, override, onOverride }: {
  facts: Facts | null; base: Shortfall[]; need?: Need; onRefresh: () => void;
  /** True when anything on the page is greyed out, so Show anyway is worth offering. */
  anyShort: boolean; override: boolean; onOverride: (on: boolean) => void;
}) {
  if (!facts) return <p className="m-0 text-[13px] text-muted" aria-live="polite">Checking this computer's memory, processor, disk and GPUs...</p>;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2 text-[13px]" aria-live="polite">
        <span className="font-semibold">This computer</span>
        {base.length === 0 ? <Badge tone="ok">Meets the setup's minimum</Badge> : <Badge tone="err">Below the setup's minimum</Badge>}
        <span className="text-muted">{factsText(facts)}</span>
        <Button className="min-h-7 px-2" onClick={onRefresh} title="Read memory, disk, virtualization and GPUs again (for example after changing a firmware setting)">Check again</Button>
      </div>
      {base.length > 0 && (
        <HardwareNote
          title={override ? "Docker and Podman may not run on this computer (shown anyway)" : "Docker and Podman cannot run on this computer, so the setup choices below are greyed out"}
          need={need}
          shortfalls={base}
        />
      )}
      {(anyShort || override) && (
        <Checkbox
          label="Show anyway"
          hint="Lets you pick choices this computer looks too small for, for example when a reading is wrong. Setup may then fail or run slowly. Not saved: the app greys them out again next time."
          checked={override}
          onChange={onOverride}
        />
      )}
    </div>
  );
}

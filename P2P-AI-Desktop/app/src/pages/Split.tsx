/**
 * pages/Split.tsx -- the "Split model" panel of the Models and Gateway overview pages (split sessions,
 * docs/features/split-sessions.md "From the desktop app").
 *
 * Purpose: when the setup has a split model (the "Split a big model across my GPUs" checkbox), show which model,
 * where it is split and on which GPUs, and let the person start and stop the split helper, which runs the two
 * stages natively on this computer while the app is open. The last log lines of the helper and the two stages show
 * what it is doing (loading takes a while for a big model).
 * Trust boundary: everything comes from Rust (core split.rs), which reads the setup's own files with bounded reads
 * and cleans every string; rendered as React text only (CWE-79).
 * Security: Start and Stop call two fixed commands with no argument but the open setup folder (checked in Rust);
 * Start asks first, because it fills both GPUs (NIST AC-3: the person decides).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts, view.ts, Gateway.tsx's useRead and Stat.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { bytesText } from "../view.ts";
import { Badge, Button, Panel } from "../components/ui/index.tsx";
import { useConfirm } from "../components/ui/confirm.tsx";
import { useApp } from "../state.tsx";
import { Stat, useRead } from "./Gateway.tsx";

function Log({ title, lines }: { title: string; lines: string[] }) {
  if (lines.length === 0) return null;
  return (
    <div>
      <p className="m-0 text-xs text-muted">{title}</p>
      <pre className="m-0 max-h-40 overflow-auto rounded-md bg-well p-2 font-mono text-[11px] leading-snug">{lines.join("\n")}</pre>
    </div>
  );
}

/** A person-readable name for an engine word (already allow-listed in Rust). */
function engineName(e: string): string {
  if (e === "nexus") return "NEXUS Engine";
  if (e === "cpp") return "C++ runtime";
  return "Automatic";
}

/** The panel; renders nothing when the setup has no split model. */
export function SplitPanel() {
  const app = useApp();
  const ask = useConfirm();
  const { dir, value: x, load } = useRead(ipc.splitStatus);
  const [busy, setBusy] = useState(false);
  if (!dir || !x || !x.configured) return null;
  const act = async (start: boolean) => {
    if (start && !(await ask({ title: `Start ${x.model_name}?`, yes: "Start",
      body: `It loads the model on GPU ${x.head_gpu} and GPU ${x.tail_gpu} and keeps their memory in use until you press Stop split model or close the app. Loading a big model takes a few minutes.` }))) return;
    setBusy(true);
    const r = start ? await ipc.splitStart(dir) : await ipc.splitStop();
    setBusy(false);
    if (!r.ok) app.fail(r.error);
    await load();
  };
  return (
    <Panel title="Split model" note="One model on two GPUs of this computer. Your gateway serves it under the name below while it runs; it stops when you press Stop split model or close the app.">
      <div className="flex flex-wrap items-center gap-3">
        {x.running ? <Badge round tone="ok">running</Badge> : <Badge round tone="muted">stopped</Badge>}
        {!x.helper_found && <Badge round tone="warn">split helper missing in split-bin</Badge>}
        <Button variant="primary" disabled={busy || x.running || !x.helper_found} onClick={() => void act(true)}>Start split model</Button>
        <Button disabled={busy || !x.running} onClick={() => void act(false)}>Stop split model</Button>
        <Button disabled={busy} onClick={() => void load()}>Refresh</Button>
      </div>
      <div className="flex flex-wrap gap-3">
        <Stat label="Model" value={x.model_name} sub={`${x.arch}, ${bytesText(x.model_bytes)}`} />
        <Stat label="First GPU" value={`GPU ${x.head_gpu}`} sub={`layers 0-${x.split - 1} (${x.backend})`} />
        <Stat label="Second GPU" value={`GPU ${x.tail_gpu}`} sub={`layers ${x.split}-${x.layers - 1}`} />
        {/* ADR-038 E5: which stage engine runs the split (NEXUS Engine or the C++ runtime). */}
        <Stat label="Engine" value={engineName(x.last_engine || x.engine)}
          sub={x.last_engine ? `last start: ${x.last_engine_reason || "chosen"}` : `setting: ${x.engine}`} />
      </div>
      <Log title="Split helper" lines={x.helper_log} />
      <Log title="Second GPU (tail stage)" lines={x.tail_log} />
      <Log title="First GPU (head node)" lines={x.head_log} />
    </Panel>
  );
}

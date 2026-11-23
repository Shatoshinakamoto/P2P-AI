/**
 * components/VirtHelp.tsx -- "Turn on virtualization" (docs/features/bundled-setup.md): the steps this computer needs
 * before the Windows VM can run, each with a button when the app can do it for the person.
 *
 * Purpose: the app preselects the Windows VM "when this computer can run it" (setup.sh --windows-auto). When setup
 * leaves the VM out it prints "setup: windows-skipped: <code>"; the Setup page passes that code here.
 * Trust boundary: step texts come from the Rust core (fixed strings) and are rendered as React text, never as HTML
 * (CWE-79). Each button sends only a fixed action name, which Rust checks against its allow-list (CWE-20, CWE-78).
 * Security: actions that change the system (WSL restart, Windows feature, Linux kvm group) are confirmed first, and
 * elevation happens only in the operating system's own prompt (UAC, polkit), never in the app (NIST AC-6).
 * Dependencies: react, the app's ui components, ipc.ts.
 */
import { useEffect, useState } from "react";
import * as ipc from "../ipc.ts";
import { Badge, Button, Panel } from "./ui/index.tsx";
import { useConfirm } from "./ui/confirm.tsx";

/** setup.sh's skip codes in plain words (the same list as virt.rs reason_text). */
const REASONS: Record<string, string> = {
  "kvm-missing": "Docker has no KVM for containers.",
  "kvm-unwritable": "Docker has KVM, but containers may not use it.",
  "kvm-nocpu": "The processor does not show virtualization to Docker; it is probably off in the firmware.",
  engine: "Docker is not running Linux containers.",
  memory: "Docker has too little memory for the VM; give Docker more memory or lower the VM's memory.",
};

/** The reason code from setup's output, or null (only known codes count). */
export function skippedReason(output: string): string | null {
  let code: string | null = null;
  for (const line of output.split(/\r?\n/)) {
    const m = /^setup: windows-skipped: ([a-z-]+)\s*$/.exec(line.trim());
    if (m && m[1] in REASONS) code = m[1];
  }
  return code;
}

/** Actions that change more than one file are confirmed once before they run. */
const CONFIRM: Record<string, string> = {
  "wsl-restart": "This stops every WSL distribution, including Docker Desktop's engine and anything running in it.",
  "windows-features": "Windows asks for administrator approval to turn on Virtual Machine Platform. A restart may be needed afterwards.",
  "linux-kvm": "Your desktop asks for your password to load the kvm module and add you to the kvm group.",
};

export function VirtHelp({ reason }: { reason: string | null }) {
  const ask = useConfirm();
  const [report, setReport] = useState<ipc.VirtReport | null>(null);
  const [note, setNote] = useState("");
  const load = async () => {
    const r = await ipc.virtCheck();
    if (r.ok) setReport(r.value);
  };
  useEffect(() => { void load(); }, []);
  const run = async (action: string) => {
    const warn = CONFIRM[action];
    if (warn && !(await ask({ title: "Change this computer's settings?", body: warn, yes: "Continue" }))) return;
    setNote("Working...");
    const r = await ipc.virtFix(action);
    setNote(r.ok ? r.value : r.error);
    void load();
  };
  if (!report) return null;
  return (
    <Panel title="Windows VM: turn on virtualization" note={reason
      ? `Setup left the Windows VM out: ${REASONS[reason]} Follow the steps below, then press Set up again.`
      : "The Windows VM needs virtualization for Docker's containers (KVM). If setup leaves the VM out, these steps turn it on."}>
      <ol className="m-0 flex list-decimal flex-col gap-3 pl-5 text-[13px]">
        {report.steps.map((s) => (
          <li key={s.title} className="flex flex-col gap-1">
            <span className="flex items-center gap-2 font-semibold">
              {s.title}
              {s.done === true && <Badge tone="ok">Looks done</Badge>}
              {s.done === false && <Badge tone="warn">Needed</Badge>}
            </span>
            <span className="text-muted">{s.detail}</span>
            {s.action && <div><Button onClick={() => void run(s.action!)}>Do it for me</Button></div>}
          </li>
        ))}
      </ol>
      {note && <p className="m-0 text-[13px]" aria-live="polite">{note}</p>}
    </Panel>
  );
}

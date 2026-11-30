/**
 * components/WinJobs.tsx -- "Windows jobs on this computer" (setup.sh --windows-jobs codex-elevated; ADR-036,
 * ADR-037 P2; docs/features/desktop-config-gateway-sandbox.md section 2.3).
 *
 * Purpose: with that choice the setup's second node (<name>-winhost) sends Windows jobs to p2psandbox.exe on this
 * computer, which runs each step as Codex's offline sandbox account. This panel shows whether the programs are in
 * winbox-bin, whether Codex's one-time setup is done, and starts or stops the runner. Shown on the Setup page when
 * "Windows jobs run in" is "This computer, Codex sandbox".
 * Trust boundary: everything shown comes from the Rust core (allow-listed backends, cleaned log lines) and is rendered
 * as React text, never HTML (CWE-79). The buttons send only fixed names; Rust checks them against its allow-list
 * (CWE-20, CWE-78).
 * Security: Set up and Remove change Windows (local accounts, firewall and WFP rules), so each is confirmed first, and
 * the elevation happens only in Windows' own UAC prompt (NIST AC-6, CWE-250). The runner listens on 127.0.0.1 only.
 * Dependencies: react, the app's ui components, ipc.ts.
 */
import { useEffect, useState } from "react";
import * as ipc from "../ipc.ts";
import { Badge, Button, Panel } from "./ui/index.tsx";
import { useConfirm } from "./ui/confirm.tsx";

const SETUP_TEXT = "Windows asks for administrator approval. Setup adds two local accounts (CodexSandboxOffline and CodexSandboxOnline), Windows Firewall and WFP rules that block their network, and file permissions for the work folder. An installed OpenAI Codex CLI shares these accounts.";
const REMOVE_TEXT = "Windows asks for administrator approval. This stops the runner and removes Codex's sandbox accounts and rules from this computer, including those an installed OpenAI Codex CLI uses.";

export function WinJobs({ dir }: { dir: string }) {
  const ask = useConfirm();
  const [st, setSt] = useState<ipc.WinJobsStatus | null>(null);
  const [note, setNote] = useState("");
  const load = async (check: boolean) => {
    const r = await ipc.winjobsStatus(dir, check);
    // A refresh without the helper check (after Start/Stop runner) keeps the last check's answer, so the page does
    // not flip back to "Needed" and turn Start runner off (found in the PC click-through on 2026-11-30).
    if (r.ok) setSt((prev) => (check || !prev ? r.value : { ...r.value, check: r.value.check ?? prev.check }));
    else setNote(r.error);
  };
  useEffect(() => { void load(true); }, [dir]);
  const act = async (action: "setup" | "uninstall") => {
    const ok = await ask({
      title: action === "setup" ? "Set up the Codex sandbox?" : "Remove the Codex sandbox?",
      body: action === "setup" ? SETUP_TEXT : REMOVE_TEXT,
      yes: action === "setup" ? "Set up" : "Remove",
    });
    if (!ok) return;
    setNote(action === "setup" ? "Waiting for the administrator prompt..." : "Removing...");
    const r = await ipc.winjobsAction(dir, action);
    setNote(r.ok ? r.value : r.error);
    void load(true);
  };
  const runner = async (start: boolean) => {
    const r = start ? await ipc.winjobsStart(dir) : await ipc.winjobsStop();
    setNote(r.ok ? (start ? "The runner is starting; its log is below." : "The runner stopped.") : r.error);
    void load(false);
  };
  if (!st) return null;
  const ready = st.check?.setup_complete === true && st.check.backends.includes("codex-elevated");
  return (
    <Panel title="Windows jobs on this computer" note="The gateway's Windows jobs run on your own Windows as Codex's offline sandbox account: no network, no access to your profile. The node <name>-winhost reaches the runner through Docker Desktop on 127.0.0.1 only.">
      {!st.windows && <p className="m-0 text-[13px]">This runs only on Windows with Docker Desktop. On this computer, choose the Windows VM under Windows jobs.</p>}
      {st.windows && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0 text-[13px]">
          <li className="flex items-center gap-2">
            Programs in winbox-bin
            {st.programs_found ? <Badge tone="ok">Found</Badge> : <Badge tone="warn">Missing</Badge>}
            {!st.programs_found && <span className="text-muted">Put p2psandbox.exe, p2p-winbox-codex.exe and Codex's two programs in the setup folder's winbox-bin.</span>}
          </li>
          <li className="flex items-center gap-2">
            Codex sandbox setup
            {ready ? <Badge tone="ok">Done</Badge> : <Badge tone="warn">Needed</Badge>}
            {st.check?.codex && <span className="text-muted">Codex {st.check.codex}</span>}
          </li>
          <li className="flex items-center gap-2">
            Runner on 127.0.0.1:{st.port}
            {st.running ? <Badge tone="ok">Running</Badge> : <Badge tone="warn">Stopped</Badge>}
          </li>
        </ul>
      )}
      {st.windows && (
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => void act("setup")} disabled={!st.programs_found}>Set up (needs admin)</Button>
          {st.running
            ? <Button onClick={() => void runner(false)}>Stop runner</Button>
            : <Button variant="primary" onClick={() => void runner(true)} disabled={!st.programs_found || !ready}>Start runner</Button>}
          <Button onClick={() => void load(true)}>Check again</Button>
          <Button variant="danger" onClick={() => void act("uninstall")} disabled={!st.programs_found}>Remove</Button>
        </div>
      )}
      {st.log.length > 0 && (
        <pre className="m-0 max-h-[160px] overflow-auto whitespace-pre-wrap rounded-lg bg-well p-3 font-mono text-xs">{st.log.join("\n")}</pre>
      )}
      {note && <p className="m-0 text-[13px]" aria-live="polite">{note}</p>}
    </Panel>
  );
}

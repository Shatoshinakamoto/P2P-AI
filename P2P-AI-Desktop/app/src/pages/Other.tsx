/**
 * pages/Other.tsx -- Home, Settings and the planned pages.
 *
 * Purpose: Home shows what the first page already knew (the Docker and Ollama check and the setup's container
 * status); the summary cards and activity of the mockup need new data and come in phase R2 and later. Settings holds
 * the theme. Planned pages say what they will show, with no sample data presented as real.
 * Trust boundary: Docker output comes from Rust, masked and bounded, and is rendered as React text (CWE-79).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts.
 */
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { pageDef, runText, type PageId, type ThemePref } from "../view.ts";
import { Button, Panel } from "../components/ui/index.tsx";
import { HostLine } from "./Setup.tsx";

export function HomePage({ go }: { go: (p: PageId) => void }) {
  const app = useApp();
  const dir = app.dir.trim();
  const refresh = async () => {
    const r = await ipc.status(dir);
    if (!r.ok) return app.fail(r.error);
    app.setLog(runText(r.value));
  };
  return (
    <>
      <Panel title="This computer"><HostLine /></Panel>
      <Panel
        title="Running now"
        note={dir ? `Setup folder: ${dir}` : "Open a setup folder on the Setup page first."}
        actions={<div className="flex gap-2"><Button onClick={() => void refresh()} disabled={!dir}>Status</Button><Button onClick={() => go("setup")}>Open Setup</Button></div>}
      >
        <pre className="m-0 max-h-[280px] min-h-[100px] overflow-auto whitespace-pre-wrap rounded-lg bg-well p-3 font-mono text-xs leading-relaxed">{app.log || "Press Status to see this setup's containers."}</pre>
      </Panel>
      <Panel title="Coming next" note="Jobs, tokens, time lent, live CPU, GPU and memory against your limits, and the recent activity list come in the next phases, once the node reports them (plan, section 4)." />
    </>
  );
}

export function SettingsPage({ pref, setPref }: { pref: ThemePref; setPref: (p: ThemePref) => void }) {
  const choices: [ThemePref, string][] = [["system", "Follow the system"], ["light", "Light"], ["dark", "Dark"]];
  return (
    <Panel title="Theme">
      <div role="radiogroup" aria-label="Theme" className="flex flex-wrap gap-2">
        {choices.map(([v, label]) => (
          <Button key={v} role="radio" aria-checked={pref === v} variant={pref === v ? "primary" : "default"} onClick={() => setPref(v)}>{label}</Button>
        ))}
      </div>
    </Panel>
  );
}

export function PlannedPage({ id, go }: { id: PageId; go: (p: PageId) => void }) {
  return (
    <section className="flex max-w-[640px] flex-col gap-2.5 rounded-xl border border-dashed border-line bg-panel p-8">
      <h2 className="m-0 text-base font-semibold">Coming in a later phase</h2>
      <p className="m-0 text-sm leading-relaxed text-muted">{pageDef(id).sub}</p>
      <div><Button onClick={() => go("home")}>Back to Home</Button></div>
    </section>
  );
}

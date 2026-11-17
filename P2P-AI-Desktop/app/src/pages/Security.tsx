/**
 * pages/Security.tsx -- redesign R3, V10 "Isolation checks" and V7 "refused outgoing requests" of
 * docs/restructure/desktop-visibility-and-redesign.md (every role).
 *
 * Purpose: let the volunteer see that the setup keeps its promises, on request and in plain words:
 *  1. Isolation check: runs this setup's isolation probes again (the ones setup runs after every start) and shows,
 *     per internal network, each address it tried, what was expected and whether that held.
 *  2. Outgoing requests: every request a web tool sent out through the egress proxy, with the refused ones marked.
 *  3. On a computer with a node: the commands the node refused (from the Activity list). With a gateway: a pointer to
 *     the Audit log, which records every refused admin request.
 * Trust boundary: all rows come from Rust (core security.rs, node_local.rs), which runs fixed probe names and fixed
 * arguments and cleans every string. Hosts and details were written by containers or by a model's web tool, so they
 * are rendered as React text only (CWE-79); verdicts and outcomes map to fixed badge tones.
 * Security: the only action is "Run the isolation check", which starts short-lived probe containers with no
 * capabilities and a read-only root (compose.yml) and changes nothing; the filters are local state only; automatic
 * refresh is opt-in, 5 s apart, and stops when the page closes (CWE-400).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts, view.ts and the shared helpers of Gateway.tsx.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { bytesText, localTime, type PageId } from "../view.ts";
import { Badge, Button, Panel } from "../components/ui/index.tsx";
import { Controls, Stat, useRead } from "./Gateway.tsx";

const TD = "px-4 py-2.5";
const NO_SETUP = "Open this computer's setup folder on the Setup page first; this page checks that setup's containers.";
/** Badge tone and words per probe verdict; anything else is shown as an error (fail closed). */
const VERDICT = {
  isolated: ["ok", "isolated"],
  not_isolated: ["err", "NOT isolated"],
  error: ["warn", "could not run"],
} as const;
/** Plain words for the networks the probes name (isolation_probe.py PROBE_NAME). Unknown names are shown as they are. */
const NETWORK: Record<string, string> = {
  backend: "the node and Ollama's network",
  gw_internal: "the gateway's internal network",
  web_internal: "the web tools' network",
  relay_internal: "the relay to a remote gateway",
  win_internal: "the Windows VM's network",
};

/** The Security page. `go` opens another page (Activity, the Audit log). */
export function SecurityPage({ go }: { go: (p: PageId) => void }) {
  const app = useApp();
  if (!app.dir.trim()) return <Panel title="No setup folder open" note={NO_SETUP} />;
  return (
    <>
      <IsolationPanel />
      <EgressPanel />
      {app.role !== "gateway" && <RefusedCommands go={go} />}
      {app.role !== "node" && (
        <Panel title="Refused admin requests" note="The gateway records every admin change and every admin request it refused, with who asked and when, in its Audit log.">
          <div className="flex"><Button onClick={() => go("audit")}>Open the Audit log</Button></div>
        </Panel>
      )}
    </>
  );
}

/** Runs the isolation probes on request and shows each one's checks. */
function IsolationPanel() {
  const app = useApp();
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<ipc.ProbeResult[] | null>(null);
  const run = async () => {
    setBusy(true);
    const r = await ipc.isolationCheck(app.dir.trim());
    setBusy(false);
    if (!r.ok) { app.fail(r.error); return; }
    setResults(r.value);
  };
  const bad = results ? results.filter((p) => p.verdict !== "isolated").length : 0;
  return (
    <Panel
      title="Isolation check"
      note="Each internal network gets a short-lived probe container that tries what must stay unreachable (your LAN, your router, this computer, cloud metadata, the internet) and what must work. Setup runs the same check after every start; run it again here at any time. It changes nothing."
    >
      <div className="flex items-center gap-3">
        <Button variant="primary" disabled={busy} onClick={() => void run()}>{busy ? "Checking..." : "Run the isolation check"}</Button>
        {results && !busy && (
          results.length === 0
            ? <span className="text-[13px] text-muted">This setup has no probes to run.</span>
            : <Badge round tone={bad ? "err" : "ok"}>{bad ? `${bad} of ${results.length} networks not proven isolated` : `all ${results.length} networks isolated`}</Badge>
        )}
      </div>
      {results?.map((p) => <ProbeCard key={p.probe} p={p} />)}
    </Panel>
  );
}

/** One probe's verdict and the table of what it tried. */
function ProbeCard({ p }: { p: ipc.ProbeResult }) {
  const [tone, words] = VERDICT[p.verdict] ?? VERDICT.error;
  return (
    <section className="flex flex-col gap-2 rounded-xl border border-line p-4" aria-label={p.probe}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-xs">{p.probe}</span>
        {p.network && <span className="text-[13px] text-muted">{NETWORK[p.network] ?? p.network}</span>}
        <Badge round tone={tone}>{words}{p.failed ? `: ${p.failed} failed` : ""}</Badge>
      </div>
      {p.error && <p className="m-0 text-[13px] text-muted">{p.error}</p>}
      {p.checks.length > 0 && (
        <div className="-mx-4 overflow-x-auto">
          <table className="w-full min-w-[640px] border-collapse text-left text-[13px]" aria-label={`${p.probe} checks`}>
            <thead><tr className="text-xs text-muted">{["Tried", "Address", "Must be", "Held", "Detail"].map((h) => <th key={h} className="px-4 py-2 font-medium">{h}</th>)}</tr></thead>
            <tbody>
              {p.checks.map((c, i) => (
                <tr key={`${c.target}-${i}`} className="border-t border-line align-top">
                  <td className={`${TD} font-mono text-xs`}>{c.check}</td>
                  <td className={`${TD} font-mono text-xs break-all`}>{c.target}</td>
                  <td className={TD}>{c.expect.replace(/_/g, " ")}</td>
                  <td className={TD}><Badge round tone={c.ok ? "ok" : "err"}>{c.ok ? "yes" : "no"}</Badge></td>
                  <td className={`${TD} text-muted break-all`}>{c.detail || "-"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

/** The egress proxy's request list, refused ones marked, with a filter. */
function EgressPanel() {
  const [onlyRefused, setOnlyRefused] = useState(false);
  const { value: x, load, auto, setAuto } = useRead(ipc.egressLog);
  if (!x) return null;
  if (!x.enabled) {
    return <Panel title="Outgoing requests" note="This setup has no web tools, so the node's containers have no way out to the internet and there is nothing to list. Web tools are an option on the Setup page." />;
  }
  const rows = x.rows.filter((r) => !onlyRefused || r.refused);
  const refused = x.rows.filter((r) => r.refused).length;
  return (
    <>
      <div className="flex justify-end"><Controls auto={auto} setAuto={setAuto} load={load} /></div>
      {x.error ? <Panel title="Outgoing requests" note={x.error} /> : (
        <>
          <div className="flex flex-wrap gap-3">
            <Stat label="Requests" value={String(x.rows.length)} sub="the proxy's latest log lines" />
            <Stat label="Refused" value={String(refused)} sub="private addresses, blocked hosts, limits" />
          </div>
          <Panel title="Outgoing requests" note="Every request a web tool sent out passes the egress proxy, which refuses private and metadata addresses and anything not allowed. Only the host, the outcome and the sizes are kept, never what was sent or received.">
            <div className="flex">
              <Button onClick={() => setOnlyRefused(!onlyRefused)} aria-pressed={onlyRefused}>
                {onlyRefused ? "Show every request" : "Show only refused"}
              </Button>
            </div>
            {rows.length === 0 ? (
              <p className="m-0 text-[13px] text-muted">{x.rows.length === 0 ? "No web tool has sent anything out yet." : "Nothing was refused."}</p>
            ) : (
              <div className="-mx-5 overflow-x-auto">
                <table className="w-full min-w-[720px] border-collapse text-left text-[13px]" aria-label="Outgoing requests">
                  <thead><tr className="text-xs text-muted">{["When", "Kind", "Host", "Outcome", "Sent", "Received", "Took"].map((h) => <th key={h} className="px-4 py-2.5 font-medium">{h}</th>)}</tr></thead>
                  <tbody>
                    {rows.map((r, i) => (
                      <tr key={`${r.time}-${i}`} className="border-t border-line align-top">
                        <td className={`${TD} whitespace-nowrap text-muted`}>{localTime(Math.floor((Date.parse(r.time) || 0) / 1000))}</td>
                        <td className={`${TD} font-mono text-xs`}>{r.kind}</td>
                        <td className={`${TD} font-mono text-xs break-all`}>{r.host || "-"}</td>
                        <td className={TD}><Badge round tone={r.refused ? "warn" : r.outcome === "ok" ? "ok" : "muted"}>{r.outcome.replace(/_/g, " ").replace(":", ": ")}</Badge></td>
                        <td className={`${TD} whitespace-nowrap text-muted`}>{bytesText(r.bytes_up)}</td>
                        <td className={`${TD} whitespace-nowrap text-muted`}>{bytesText(r.bytes_down)}</td>
                        <td className={`${TD} whitespace-nowrap text-muted`}>{r.ms} ms</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Panel>
        </>
      )}
    </>
  );
}

/** How many commands this computer's node refused, with a link to the full list on Activity. */
function RefusedCommands({ go }: { go: (p: PageId) => void }) {
  const { value: x } = useRead(ipc.nodeActivity);
  if (!x) return null;
  const refused = x.rows.filter((r) => r.outcome === "refused");
  // Why each was refused, counted (policy, limits, bad input); codes are allow-listed in Rust.
  const why = new Map<string, number>();
  for (const r of refused) why.set(r.code || "no reason given", (why.get(r.code || "no reason given") ?? 0) + 1);
  return (
    <Panel title="Commands your node refused" note={x.error || "Commands from the gateway that your node turned down: outside the workspace, over a limit, or not allowed by its policy."}>
      {!x.error && (
        refused.length === 0
          ? <p className="m-0 text-[13px] text-muted">Your node has refused nothing since it started.</p>
          : (
            <div className="flex flex-wrap gap-2">
              {[...why].map(([code, n]) => <Badge key={code} round tone="warn">{code.replace(/_/g, " ")}: {n}</Badge>)}
            </div>
          )
      )}
      <div className="flex"><Button onClick={() => go("activity")}>Open Activity</Button></div>
    </Panel>
  );
}

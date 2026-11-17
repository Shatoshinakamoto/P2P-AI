/**
 * pages/Containers.tsx -- Containers and logs (redesign R2): every container of this setup with its state, health
 * and image, and the newest log lines of one container with a text filter. Also the container table Home shows.
 *
 * Trust boundary: container names, states and log lines come from Docker through Rust: names pass an allow-list
 * there, logs are masked and bounded there. Everything is rendered as React text only (CWE-79).
 * Security: read-only; nothing here starts, stops or removes a container. The filter is a plain substring test, never a
 * regex built from typed text (CWE-1333). Automatic refresh is opt-in, every 5 seconds, and stops when the page closes
 * (CWE-400). The service picked for logs is one Rust listed, and Rust checks it again (CWE-88). Follow streams new
 * lines live: one stream at a time, stopped when the switch is turned off, the container changes or the page closes
 * (and by Rust after 30 minutes); the page keeps at most FOLLOW_KEEP lines (CWE-400, CWE-404).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts and view.ts.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { containerTone, filterLines } from "../view.ts";
import { Badge, Button, Checkbox, Field, Panel, Select, TextInput } from "../components/ui/index.tsx";

/** Most log lines shown after filtering, so a huge log cannot slow the window (CWE-400). */
const SHOWN_LINES = 2000;
/** Most streamed lines kept in memory while following; older ones drop off the top (CWE-400). */
const FOLLOW_KEEP = 4000;

/** The containers of this setup as a table; `onLogs` adds a "Logs" button per row. */
export function ContainerTable({ rows, onLogs }: { rows: ipc.ContainerRow[]; onLogs?: (service: string) => void }) {
  if (rows.length === 0) return <p className="m-0 text-[13px] text-muted">Nothing of this setup exists yet. Set up, then Start.</p>;
  return (
    <div className="-mx-[18px] -mb-[18px] overflow-x-auto border-t border-line">
      <table className="w-full min-w-[620px] border-collapse text-[13px]">
        <thead>
          <tr className="bg-well text-left text-xs font-semibold text-muted">
            <th className="px-4 py-2.5">Container</th><th className="px-4 py-2.5">State</th><th className="px-4 py-2.5">Status</th>
            <th className="px-4 py-2.5">Image</th>{onLogs && <th className="px-4 py-2.5"><span className="sr-only">Action</span></th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((c) => (
            <tr key={c.service} className="border-t border-line">
              <td className="px-4 py-2.5 font-medium">{c.service}</td>
              <td className="px-4 py-2.5"><Badge round tone={containerTone(c.state, c.health)}>{c.health ? `${c.state}, ${c.health}` : c.state || "unknown"}</Badge></td>
              <td className="px-4 py-2.5 text-muted">{c.status}</td>
              <td className="max-w-[260px] truncate px-4 py-2.5 font-mono text-xs" title={c.image}>{c.image}</td>
              {onLogs && <td className="px-4 py-2.5 text-right"><Button onClick={() => onLogs(c.service)}>Logs</Button></td>}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function ContainersPage() {
  const app = useApp();
  const dir = app.dir.trim();
  const [rows, setRows] = useState<ipc.ContainerRow[] | null>(null);
  const [service, setService] = useState("");
  const [lines, setLines] = useState("200");
  const [filter, setFilter] = useState("");
  const [text, setText] = useState("");
  const [auto, setAuto] = useState(false);
  const [follow, setFollow] = useState(false);
  const [streamed, setStreamed] = useState<string[]>([]);
  const logBox = useRef<HTMLPreElement>(null);

  const list = useCallback(async () => {
    if (!dir) return;
    const r = await ipc.containers(dir);
    if (!r.ok) { app.fail(r.error); return; }
    setRows(r.value);
    // Keep the picked container if it still exists; otherwise pick the first one.
    setService((s) => (r.value.some((c) => c.service === s) ? s : r.value[0]?.service ?? ""));
  }, [dir]);

  const logs = useCallback(async (svc: string) => {
    if (!dir || !svc) return;
    const r = await ipc.containerLogs(dir, svc, Number(lines));
    if (!r.ok) { app.fail(r.error); return; }
    setText(r.value);
  }, [dir, lines]);

  useEffect(() => { void list(); }, [list]);
  useEffect(() => { if (service && !follow) void logs(service); }, [service, logs, follow]);
  // SECURITY: opt-in polling, 5 s apart, cleared when the page closes or the switch is turned off (CWE-400). While
  // following, only the container list is polled; the log arrives by the stream.
  useEffect(() => {
    if (!auto) return;
    const t = setInterval(() => { void list(); if (service && !follow) void logs(service); }, 5000);
    return () => clearInterval(t);
  }, [auto, list, logs, service, follow]);
  // Follow: start one stream for the picked container; stop it when the switch goes off, the container changes or the
  // page closes. SECURITY: the cleanup always stops the stream, so none is left running in the background (CWE-404).
  useEffect(() => {
    if (!follow || !dir || !service) return;
    let live = true;
    setStreamed([]);
    void ipc.followLogs(dir, service, (l) => {
      if (live) setStreamed((cur) => { const next = cur.length >= FOLLOW_KEEP ? cur.slice(cur.length - FOLLOW_KEEP + 1) : cur.slice(); next.push(l); return next; });
    }).then((r) => { if (!r.ok) { app.fail(r.error); setFollow(false); } });
    return () => { live = false; void ipc.stopLogs(); };
  }, [follow, dir, service]);
  // Keep the newest streamed line in view.
  useEffect(() => { if (follow && logBox.current) logBox.current.scrollTop = logBox.current.scrollHeight; }, [streamed, follow]);

  if (!dir) {
    return <Panel title="No setup folder open" note="Open a setup folder on the Setup page first; this page shows its containers." />;
  }

  const shown = filterLines(follow ? streamed.join("\n") : text, filter, SHOWN_LINES);

  return (
    <>
      <Panel
        title="Containers"
        note="Every container of this setup (Compose project p2p-volunteer). Nothing else on this computer is listed."
        actions={<div className="flex items-center gap-3"><Checkbox label="Refresh every 5 s" hint="Reads the list and the log again every 5 seconds while this page is open." checked={auto} onChange={setAuto} /><Button onClick={() => void list()}>Refresh</Button></div>}
      >
        {rows && <ContainerTable rows={rows} onLogs={setService} />}
      </Panel>

      <Panel title="Log" note="The newest lines of one container, with Docker's timestamps, or every new line live with Follow. Long hex and key-like words are masked.">
        <div className="flex flex-wrap items-end gap-2">
          <Field label="Container" className="w-[200px]">
            <Select value={service} onChange={(e) => setService(e.target.value)}>
              {(rows ?? []).map((c) => <option key={c.service} value={c.service}>{c.service}</option>)}
            </Select>
          </Field>
          <Field label="Lines" className="w-[120px]">
            <Select value={lines} disabled={follow} onChange={(e) => setLines(e.target.value)}>
              <option value="100">100</option><option value="200">200</option><option value="500">500</option><option value="2000">2000</option>
            </Select>
          </Field>
          <Field label="Filter" hint="Shows only the lines that contain this text (not case-sensitive)." className="min-w-[200px] flex-1">
            <TextInput value={filter} maxLength={200} placeholder="for example error or 429" onChange={(e) => setFilter(e.target.value)} />
          </Field>
          <Button onClick={() => void logs(service)} disabled={!service || follow}>Reload</Button>
          <Checkbox label="Follow" hint="Shows new lines as the container writes them (the newest 200 first). Stops when you turn it off, pick another container or leave this page, and after 30 minutes." checked={follow} onChange={setFollow} />
        </div>
        <span className="text-xs text-muted">{follow ? "Following live. " : ""}{shown.length} line(s){filter.trim() ? " match" : ""}</span>
        <pre ref={logBox} aria-label="Container log" className="m-0 max-h-[420px] min-h-[160px] overflow-auto whitespace-pre-wrap rounded-lg bg-well p-3 font-mono text-xs leading-relaxed">{shown.join("\n") || "No lines."}</pre>
      </Panel>
    </>
  );
}

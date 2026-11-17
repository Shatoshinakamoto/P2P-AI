/**
 * pages/Activity.tsx -- redesign R3, V2 "Activity" of docs/restructure/desktop-visibility-and-redesign.md (Node, Both).
 *
 * Purpose: every command the gateway sent this computer's node, newest first: what it was, which workspace file or
 * model it touched, how it ended (ok, refused, failed, handed to a runner) and how long it took. On a gateway-only
 * computer the same questions are answered by Live jobs and the Audit log, so the page points there.
 * Trust boundary: the rows come from Rust (core node_local.rs), which asks the node container's loopback
 * `/activity` with one fixed URL and cleans every string. The node keeps metadata only (NODE-SPEC 9.1): never a
 * prompt, an answer, file contents or a key. Paths and model names were written by a model or a gateway operator:
 * rendered as React text only (CWE-79), and the outcome is an allow-listed value mapped to a fixed badge tone.
 * Security: read-only; the filter is local state only and reaches no command; automatic refresh is opt-in, 5 s apart,
 * and stops when the page closes (CWE-400).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts, view.ts and the shared helpers of Gateway.tsx.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { localTime, type PageId } from "../view.ts";
import { Badge, Button, Panel } from "../components/ui/index.tsx";
import { Controls, NO_DIR, Stat, useRead } from "./Gateway.tsx";

const TD = "px-4 py-2.5";
/** Badge tone per outcome; anything else is "unknown" (already allow-listed in Rust). */
const TONE = { ok: "ok", refused: "warn", failed: "err", forwarded: "info", unknown: "muted" } as const;
const LABEL = { ok: "ok", refused: "refused", failed: "failed", forwarded: "handed to a runner", unknown: "unknown" } as const;

/** What the command touched, in one line: tool and path, the model, or the workspace. */
function target(r: ipc.ActivityRow): string {
  if (r.tool) return r.path ? `${r.tool} ${r.path}` : r.tool;
  return r.model || r.workspace || "";
}

/** The Activity page. `go` opens another page (the gateway pointers). */
export function ActivityPage({ go }: { go: (p: PageId) => void }) {
  const app = useApp();
  // A gateway-only computer has no node to ask, so nothing is read there at all.
  if (app.role === "gateway") {
    return (
      <Panel title="This computer runs a gateway only" note="The gateway's own activity is on two pages: Live jobs shows every job and where it ran, and the Audit log shows every admin change and every refused admin request.">
        <div className="flex gap-2">
          <Button onClick={() => go("jobs")}>Open Live jobs</Button>
          <Button onClick={() => go("audit")}>Open the Audit log</Button>
        </div>
      </Panel>
    );
  }
  return <NodeActivityView />;
}

/** The node's list, read through this setup's node container. */
function NodeActivityView() {
  const app = useApp();
  const [onlyProblems, setOnlyProblems] = useState(false);
  const { dir, value: x, load, auto, setAuto } = useRead(ipc.nodeActivity);
  if (!dir) return <Panel title="No setup folder open" note={NO_DIR} />;
  const rows = x ? x.rows.filter((r) => !onlyProblems || r.outcome === "refused" || r.outcome === "failed") : [];
  const count = (o: ipc.ActivityRow["outcome"]) => (x ? x.rows.filter((r) => r.outcome === o).length : 0);
  return (
    <>
      <div className="flex justify-end"><Controls auto={auto} setAuto={setAuto} load={load} /></div>
      {x && (x.error ? <Panel title="No activity to show" note={x.error} /> : (
        <>
          <div className="flex flex-wrap gap-3">
            <Stat label="Commands" value={String(x.total)} sub={x.total > x.rows.length ? `since the node started, the newest ${x.rows.length} shown` : "since the node started"} />
            <Stat label="Ok" value={String(count("ok"))} sub="in the list below" />
            <Stat label="Refused" value={String(count("refused"))} sub="policy, limits or bad input" />
            <Stat label="Failed" value={String(count("failed"))} sub="the node tried and could not" />
          </div>
          <Panel title="What the gateway asked of this computer" note={app.role === "both" ? "Commands this computer's node received. The gateway side is on Live jobs and the Audit log." : "Commands your node received, newest first. Only what and how it ended is kept, never prompts, answers or file contents."}>
            <div className="flex">
              <Button onClick={() => setOnlyProblems(!onlyProblems)} aria-pressed={onlyProblems}>
                {onlyProblems ? "Show every command" : "Show only refused and failed"}
              </Button>
            </div>
            {rows.length === 0 ? (
              <p className="m-0 text-[13px] text-muted">{x.rows.length === 0 ? "The gateway has sent this node nothing since it started." : "Nothing was refused or failed."}</p>
            ) : (
              <div className="-mx-5 overflow-x-auto">
                <table className="w-full min-w-[720px] border-collapse text-left text-[13px]" aria-label="Node activity">
                  <thead><tr className="text-xs text-muted">{["When", "Command", "File or model", "Outcome", "Took"].map((h) => <th key={h} className="px-4 py-2.5 font-medium">{h}</th>)}</tr></thead>
                  <tbody>
                    {rows.map((r, i) => (
                      <tr key={`${r.time}-${i}`} className="border-t border-line align-top">
                        <td className={`${TD} whitespace-nowrap text-muted`}>{localTime(r.time)}</td>
                        <td className={`${TD} font-mono text-xs`}>{r.command.replace(/_/g, " ")}</td>
                        <td className={`${TD} font-mono text-xs break-all`}>{target(r) || "-"}</td>
                        <td className={TD}>
                          <Badge round tone={TONE[r.outcome] ?? "muted"}>{LABEL[r.outcome] ?? "unknown"}{r.code ? `: ${r.code.replace(/_/g, " ")}` : ""}</Badge>
                        </td>
                        <td className={`${TD} whitespace-nowrap text-muted`}>{r.outcome === "forwarded" && r.ms === 0 ? "-" : `${Math.round(r.ms)} ms`}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Panel>
        </>
      ))}
    </>
  );
}

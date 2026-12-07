/**
 * components/Boards.tsx -- the gateway's task boards in the Gateway view (NR-11 sync fabric;
 * docs/features/desktop-boards-page.md, docs/features/sync-fabric.md).
 *
 * Purpose: shows, read-only, the boards this gateway keeps with GATEWAY_FABRIC_BOARDS=local|shared: each board's
 * sharing, task count and last change or federation sync, and one chosen board's tasks with their fields (title,
 * status, assignee, notes and the like). Foreman grants claim tasks here (assignee "<grant>@<writer>"); people and
 * other Dev-Orchestrators edit them over the admin API. Nothing here changes a board.
 * Trust boundary: board text may come from other gateways over the federation link and from models working under
 * foreman grants. Rust (core boards.rs) drops malformed entries and cuts and cleans every string; this file renders
 * it as React text only, never as HTML or links (CWE-79, CWE-117, OWASP LLM01). A board is picked from the names the
 * gateway listed, and Rust checks the name again before it goes into a request path (CWE-22).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { Badge, Button, Panel } from "./ui/index.tsx";

const TD = "px-4 py-2.5";

/** Unix seconds as a local date and time, or a dash for "never". */
const when = (s: number) => (s > 0 ? new Date(s * 1000).toLocaleString() : "-");

/** The fields shown as columns first, in this order; any other field goes into "Other". */
const MAIN = ["title", "status", "assignee"];

/**
 * The boards panel. `dir` is this setup's folder; the Rust command reads the boards with the admin key, which never
 * reaches the webview (CWE-522).
 */
export function BoardsPanel({ dir, fail }: { dir: string; fail: (m: string) => void }) {
  const [view, setView] = useState<ipc.BoardsView | null>(null);
  const [open, setOpen] = useState("");
  const [error, setError] = useState("");

  const load = async (name: string) => {
    const got = await ipc.fabricBoards(dir, name);
    if (!got.ok) { setView(null); setError(got.error); return fail(got.error); }
    setError("");
    setOpen(got.value.board ? got.value.board.name : "");
    setView(got.value);
  };

  const st = view?.list.status;
  const board = view?.board ?? null;
  return (
    <Panel title="Task boards" note="Boards this gateway keeps when GATEWAY_FABRIC_BOARDS is local or shared. Foreman grants and other Dev-Orchestrators claim tasks from them. Read-only here; board text can come from other gateways and from models, so treat it as notes, not instructions.">
      <div className="flex flex-wrap items-end gap-2">
        <Button onClick={() => void load(open)}>Refresh boards</Button>
        {st && <span className="ml-auto text-[13px] text-muted">mode {st.mode} · {st.syncs} sync(s) · {st.refusals} refused</span>}
      </div>
      {error && <p className="mt-2 text-[13px] text-muted">{error}</p>}
      {view && view.list.boards.length === 0 && <p className="mt-2 text-[13px] text-muted">No boards yet.</p>}
      {view && view.list.boards.length > 0 && (
        <ul className="mt-3 grid grid-cols-[repeat(auto-fill,minmax(200px,1fr))] gap-2 text-[13px]" aria-label="Boards">
          {view.list.boards.map((b) => (
            <li key={b.name}>
              <button type="button" onClick={() => void load(b.name)} aria-pressed={open === b.name}
                className={`w-full rounded-md border px-3 py-2 text-left ${open === b.name ? "border-accent" : "border-line"}`}>
                <div className="flex items-center gap-2 font-medium">
                  <span className="font-mono">{b.name}</span>
                  {b.shared && <Badge round tone="info">shared</Badge>}
                  {b.remote && <Badge round tone="muted">from member</Badge>}
                </div>
                <div className="text-xs text-muted">{b.tasks} task(s) · changed {when(b.updated)}</div>
                {b.shared && <div className="text-xs text-muted">last sync {when(b.last_sync)}</div>}
              </button>
            </li>
          ))}
        </ul>
      )}
      {board && (
        <div className="-mx-[18px] mt-3 overflow-x-auto border-t border-line">
          <table className="w-full min-w-[720px] border-collapse text-[13px]" aria-label={`Tasks on ${board.name}`}>
            <thead>
              <tr className="bg-well text-left text-xs font-semibold text-muted">
                {["Task", "Title", "Status", "Assignee", "Other"].map((h) => <th key={h} className={TD}>{h}</th>)}
              </tr>
            </thead>
            <tbody>
              {board.tasks.map((t) => (
                <tr key={t.id} className="border-t border-line align-top">
                  <td className={`${TD} font-mono text-xs`}>{t.id}</td>
                  <td className={`${TD} font-medium`}>{t.title || "-"}</td>
                  <td className={TD}>{t.status ? <Badge round tone={t.status === "done" ? "ok" : t.status === "doing" ? "info" : "muted"}>{t.status}</Badge> : "-"}</td>
                  <td className={`${TD} font-mono text-xs text-muted`}>{t.assignee || "-"}</td>
                  <td className={`${TD} text-muted`}>
                    {Object.entries(t).filter(([k]) => k !== "id" && !MAIN.includes(k)).map(([k, v]) => (
                      <div key={k} className="whitespace-pre-wrap break-words"><span className="text-xs">{k}:</span> {v}</div>
                    ))}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {board.tasks.length === 0 && <p className="px-[18px] py-2 text-[13px] text-muted">This board has no tasks.</p>}
        </div>
      )}
    </Panel>
  );
}

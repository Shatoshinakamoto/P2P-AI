/**
 * components/SlotBoard.tsx -- a Dev-Orchestrator's slot board in the Gateway view (ADR-039 M4,
 * docs/features/dev-orchestrator.md).
 *
 * Purpose: shows how full each capped slot pool is, the tools places per OS, every slot node with its state (held,
 * measuring, standby) and the size the hub claimed vs measured, the recent refusals and the blocked keys. The owner
 * can free a node's place (Release, asks once more first; the node then waits a 10-minute cool-down) and lift a
 * key's block (Unblock). Everything else is decided by the gateway itself (measurement, leases).
 * Trust boundary: node names, pools and reasons are claims or text from other people's nodes. Rust (core orch.rs)
 * cuts and cleans them; this file renders them as React text only, never as HTML or links (CWE-79, CWE-117). The
 * actions send only a listed peer id and one of two fixed action names; Rust checks both again (CWE-20).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { Badge, Button, Panel } from "./ui/index.tsx";

const TD = "px-4 py-2.5";

/** The pools in a fixed order, so the view never depends on key order from the answer. */
const POOLS: [string, string][] = [
  ["big_nexus", "Big, Nexus"], ["big_ollama", "Big, Ollama"], ["medium_nexus", "Medium, Nexus"],
  ["medium_ollama", "Medium, Ollama"], ["small_nexus", "Small, Nexus"], ["small_ollama", "Small, Ollama"],
  ["tools", "Tools (all OSes)"],
];

/** A size in billions of parameters, or a dash while unknown. */
const size = (b: number) => (b > 0 ? `${b >= 10 ? b.toFixed(0) : b.toFixed(1)} B` : "-");

/**
 * The slot board panel. `dir` is this setup's folder; the Rust command reads the board with the admin key, which
 * never reaches the webview (CWE-522).
 */
export function SlotBoardPanel({ dir, fail }: { dir: string; fail: (m: string) => void }) {
  const [board, setBoard] = useState<ipc.SlotBoard | null>(null);
  const [error, setError] = useState("");
  // The peer id whose Release waits for a second click (a release ends that helper's session).
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);

  const refresh = async () => {
    const got = await ipc.slotBoard(dir);
    if (!got.ok) { setBoard(null); setError(got.error); return fail(got.error); }
    setError("");
    setBoard(got.value);
  };

  const act = async (peerId: string, action: "unblock" | "release") => {
    setBusy(true);
    const got = await ipc.slotAction(dir, peerId, action);
    setBusy(false);
    setConfirm("");
    if (!got.ok) fail(got.error);
    await refresh();
  };

  // Tools places per OS come as used["tools_<os>"]; the cap per OS is caps["tools_per_os"].
  const osRows = board
    ? Object.entries(board.used).filter(([k]) => k.startsWith("tools_") && k !== "tools_per_os").map(([k, n]) => [k.slice(6), n] as const)
    : [];

  return (
    <Panel title="Dev-Orchestrator slots" note="For a Dev-Orchestrator setup only. Helpers' nodes hold places in capped pools and are measured before they get work; a node that claims more than it has is blocked until you unblock it. Release frees a node's place for one that is waiting.">
      <div className="flex flex-wrap items-end gap-2">
        <Button onClick={() => void refresh()}>Refresh</Button>
        {board && <span className="ml-auto text-[13px] text-muted">{board.nodes.length} slot node(s) · {board.blocked_keys} key(s) blocked now</span>}
      </div>
      {error && <p className="mt-2 text-[13px] text-muted">{error}</p>}
      {board && (
        <>
          <ul className="mt-3 grid grid-cols-[repeat(auto-fill,minmax(180px,1fr))] gap-2 text-[13px]" aria-label="Slot pools">
            {POOLS.map(([k, label]) => {
              const cap = board.caps[k] ?? 0;
              const used = board.used[k] ?? 0;
              return (
                <li key={k} className="rounded-md border border-line px-3 py-2">
                  <div className="text-xs text-muted">{label}</div>
                  <div className="font-medium">{used} of {cap} in use</div>
                </li>
              );
            })}
            {osRows.map(([os, n]) => (
              <li key={os} className="rounded-md border border-line px-3 py-2">
                <div className="text-xs text-muted">Tools on {os}</div>
                <div className="font-medium">{n} of {board.caps["tools_per_os"] ?? 0} in use</div>
              </li>
            ))}
          </ul>
          {board.nodes.length > 0 && (
            <div className="-mx-[18px] mt-3 overflow-x-auto border-t border-line">
              <table className="w-full min-w-[720px] border-collapse text-[13px]" aria-label="Slot nodes">
                <thead>
                  <tr className="bg-well text-left text-xs font-semibold text-muted">
                    {["Node", "State", "Place", "Claimed", "Measured", "Last work", ""].map((h) => <th key={h} className={TD}>{h}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {board.nodes.map((n) => (
                    <tr key={n.peer_id} className="border-t border-line align-top">
                      <td className={`${TD} font-medium`} title={`peer id ${n.peer_id}, place since ${n.since || "-"}`}>{n.node_name_claimed || "(no name)"}</td>
                      <td className={TD}><Badge round tone={n.state === "held" ? "ok" : n.state === "measuring" ? "info" : "muted"}>{n.state}</Badge></td>
                      <td className={`${TD} text-muted`}>{[n.pool, ...n.tools.map((t) => `tools ${t}`)].filter(Boolean).join(", ") || "waiting"}</td>
                      <td className={`${TD} text-muted`}>{[n.claimed_pool, size(n.claimed_params_b)].filter((x) => x && x !== "-").join(", ") || "-"}</td>
                      <td className={TD}>{size(n.measured_params_b)}</td>
                      <td className={`${TD} whitespace-nowrap text-muted`}>{n.last_work || "-"}</td>
                      <td className={TD}>
                        {confirm === n.peer_id
                          ? <Button disabled={busy} onClick={() => void act(n.peer_id, "release")}>Confirm release</Button>
                          : <Button disabled={busy} onClick={() => setConfirm(n.peer_id)} title="Free this node's place for a waiting node; it can come back after 10 minutes">Release</Button>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          {board.blocked.length > 0 && (
            <ul className="mt-3 space-y-1 text-[13px]" aria-label="Blocked keys">
              {board.blocked.map((b) => (
                <li key={b.peer_id} className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs" title={`peer id ${b.peer_id}`}>{b.peer_id.slice(0, 12)}</span>
                  <span>{b.reason}</span>
                  <span className="text-muted">{b.until ? `until ${b.until}` : "until you unblock it"}</span>
                  <Button disabled={busy} onClick={() => void act(b.peer_id, "unblock")}>Unblock</Button>
                </li>
              ))}
            </ul>
          )}
          {board.recent.length > 0 && (
            <ul className="mt-3 space-y-1 text-[13px]" aria-label="Recent refusals">
              {[...board.recent].reverse().map((e, i) => (
                <li key={`${e.at}-${i}`} className="flex flex-wrap gap-2">
                  <span className="whitespace-nowrap text-muted">{e.at}</span>
                  <span className="font-mono text-xs">{e.peer_id.slice(0, 12)}</span>
                  <span>{e.reason}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </Panel>
  );
}

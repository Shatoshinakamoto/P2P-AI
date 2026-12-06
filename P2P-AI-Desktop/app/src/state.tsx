/**
 * state.tsx -- the window's shared state: the setup folder, the options list, the role, the person's choices, the
 * live log and the message bar.
 *
 * Purpose: every page reads and changes the same setup through this context, as the single page did before the
 * redesign (phase R1 changes the look, not the behaviour).
 * Trust boundary: `values` hold the person's untrusted input and values read back from an existing .env by the Rust
 * core; they are only ever rendered as React text and sent to Rust, which checks them again (CWE-20, CWE-79).
 * Security: no secret is held here. The join file's token stays in Rust; only its file path comes back.
 * Dependencies: react 19.3.1.
 */
import { createContext, useContext, useMemo, useState, type ReactNode } from "react";
import type { Facts, OptionsList, Value } from "./model.ts";
import type { HostReport } from "./ipc.ts";
import type { Role } from "./view.ts";

export interface NoticeState { kind: "info" | "error"; text: string }

export interface AppState {
  dir: string; setDir: (d: string) => void;
  list: OptionsList | null; setList: (l: OptionsList | null) => void;
  role: Role; setRole: (r: Role) => void;
  values: Record<string, Value>;
  setValue: (id: string, v: Value) => void;
  replaceValues: (v: Record<string, Value>) => void;
  mergeValues: (v: Record<string, Value>) => void;
  /** Options with `opens` the person confirmed twice; a changed value must be confirmed again. */
  confirmed: Set<string>;
  confirm: (id: string) => void;
  force: boolean; setForce: (f: boolean) => void;
  log: string; setLog: (t: string) => void;
  host: HostReport | null; setHost: (h: HostReport | null) => void;
  /** This computer's hardware facts (docs/features/hardware-gating.md); null until read, or when unreadable. */
  hw: Facts | null; setHw: (f: Facts | null) => void;
  /** "Show anyway": the person confirmed they want choices this computer looks too small for (not saved). */
  hwOverride: boolean; setHwOverride: (on: boolean) => void;
  notice: NoticeState | null;
  /** Shows a result in the message bar. */
  say: (text: string) => void;
  /** Shows an error from Rust in the message bar (it names the problem, never a secret). */
  fail: (text: string) => void;
  clearNotice: () => void;
}

const Ctx = createContext<AppState | null>(null);

export function useApp(): AppState {
  const s = useContext(Ctx);
  if (!s) throw new Error("useApp outside AppProvider");
  return s;
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [dir, setDir] = useState("");
  const [list, setList] = useState<OptionsList | null>(null);
  const [role, setRole] = useState<Role>("both");
  const [values, setValues] = useState<Record<string, Value>>({});
  const [confirmed, setConfirmed] = useState<Set<string>>(() => new Set());
  const [force, setForce] = useState(false);
  const [log, setLog] = useState("");
  const [host, setHost] = useState<HostReport | null>(null);
  const [hw, setHw] = useState<Facts | null>(null);
  const [hwOverride, setHwOverride] = useState(false);
  const [notice, setNotice] = useState<NoticeState | null>(null);

  const state = useMemo<AppState>(() => ({
    dir, setDir, list, setList, role, setRole, values,
    setValue: (id, v) => {
      setValues((old) => ({ ...old, [id]: v }));
      // SECURITY: a changed value is confirmed again before it can open anything (NIST CM-7).
      setConfirmed((old) => { const n = new Set(old); n.delete(id); return n; });
    },
    replaceValues: (v) => { setValues({ ...v }); setConfirmed(new Set()); },
    mergeValues: (v) => setValues((old) => ({ ...old, ...v })),
    confirmed,
    confirm: (id) => setConfirmed((old) => new Set(old).add(id)),
    force, setForce, log, setLog, host, setHost, hw, setHw, hwOverride, setHwOverride, notice,
    say: (text) => setNotice({ kind: "info", text }),
    fail: (text) => setNotice({ kind: "error", text }),
    clearNotice: () => setNotice(null),
  }), [dir, list, role, values, confirmed, force, log, host, hw, hwOverride, notice]);

  return <Ctx.Provider value={state}>{children}</Ctx.Provider>;
}

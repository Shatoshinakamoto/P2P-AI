/**
 * components/SetupDetails.tsx -- "Sign-ins and keys" on the Setup page (Pheonix 2026-11-17: the website admin
 * e-mail and password and the other things setup makes should be visible in the app).
 *
 * Purpose: lists what setup made for this folder: the website's address and admin e-mail, the gateway's addresses
 * and id, the node's name, and every secret (website admin password, gateway admin key, enrollment token, Windows VM
 * password; the signing and data keys only as "never shown"). A secret is masked until the person presses Show, and
 * Copy puts it on the clipboard without showing it.
 * Trust boundary: everything comes from Rust (core setup_info.rs); secret values only from `reveal_secret`, by a
 * fixed id. Values are rendered as React text only (CWE-79).
 * Security: a secret value is fetched only on Show or Copy and is dropped again after 30 s, on Hide and when the
 * page closes, so it does not sit in the page (CWE-200, ASVS V8.3); nothing is logged or stored (CWE-532).
 * Dependencies: react 19.3.1, the app's ui components and ipc.ts.
 */
import { useEffect, useRef, useState } from "react";
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { Badge, Button, Panel } from "./ui/index.tsx";

/** How long a shown secret stays on screen. */
const SHOW_MS = 30_000;

/** The panel. `rev` changes after Open and after Set up, to read the folder again. */
export function SetupDetails({ rev }: { rev: number }) {
  const app = useApp();
  const dir = app.dir.trim();
  const [info, setInfo] = useState<ipc.SetupInfo | null>(null);
  const [shown, setShown] = useState<Record<string, string>>({});
  const timers = useRef<Record<string, number>>({});

  const load = async () => {
    if (!dir) return;
    const r = await ipc.setupDetails(dir);
    if (r.ok) setInfo(r.value);
  };
  useEffect(() => { void load(); }, [rev]);
  // SECURITY: forget every shown secret when the panel goes away (CWE-200).
  useEffect(() => () => { for (const t of Object.values(timers.current)) window.clearTimeout(t); }, []);

  const hide = (id: string) => {
    window.clearTimeout(timers.current[id]);
    setShown((s) => { const n = { ...s }; delete n[id]; return n; });
  };
  const show = async (id: string) => {
    const r = await ipc.revealSecret(dir, id);
    if (!r.ok) return app.fail(r.error);
    setShown((s) => ({ ...s, [id]: r.value }));
    window.clearTimeout(timers.current[id]);
    timers.current[id] = window.setTimeout(() => hide(id), SHOW_MS);
  };
  const copy = async (id: string, label: string) => {
    const r = await ipc.revealSecret(dir, id);
    if (!r.ok) return app.fail(r.error);
    try {
      await navigator.clipboard.writeText(r.value);
      app.say(`${label} copied. Paste it where you need it; it is not shown here.`);
    } catch {
      app.fail("The clipboard could not be used; press Show and copy the value by hand.");
    }
  };
  const copyPlain = async (label: string, value: string) => {
    try { await navigator.clipboard.writeText(value); app.say(`${label} copied.`); } catch { app.fail("The clipboard could not be used."); }
  };

  if (!dir || !info) return null;
  if (!info.set_up) {
    return <Panel title="Sign-ins and keys" note="After Set up, the addresses, the website admin e-mail and password, the admin key and the other keys setup makes show here." />;
  }
  return (
    <Panel title="Sign-ins and keys" note={`What setup made for this computer. Secrets stay masked until you press Show and hide again after 30 seconds. They are files in ${info.secrets_dir}: back that folder up and never share it.`}
      actions={<Button onClick={() => void load()}>Refresh</Button>}>
      <ul className="m-0 flex list-none flex-col p-0" aria-label="Sign-ins and keys">
        {info.items.map((it) => {
          const value = it.secret ? shown[it.secret] : it.value;
          return (
            <li key={it.label} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line py-2.5 first:border-t-0">
              <div className="flex min-w-[220px] flex-1 flex-col">
                <span className="text-[13px] font-medium">{it.label}</span>
                {it.note && <span className="text-xs text-muted">{it.note}</span>}
              </div>
              <span className="min-w-[200px] break-all font-mono text-xs" aria-label={`${it.label} value`}>
                {it.secret ? (!it.present ? <Badge round tone="warn">not made yet: run Set up</Badge>
                  : !it.showable ? <Badge round tone="muted">never shown</Badge>
                  : value ?? "••••••••••••••••") : value}
              </span>
              <div className="flex gap-1.5">
                {it.secret && it.present && it.showable && (
                  <>
                    {value === undefined
                      ? <Button onClick={() => void show(it.secret)} aria-label={`Show ${it.label}`}>Show</Button>
                      : <Button onClick={() => hide(it.secret)} aria-label={`Hide ${it.label}`}>Hide</Button>}
                    <Button onClick={() => void copy(it.secret, it.label)} aria-label={`Copy ${it.label}`}>Copy</Button>
                  </>
                )}
                {!it.secret && <Button onClick={() => void copyPlain(it.label, it.value)} aria-label={`Copy ${it.label}`}>Copy</Button>}
              </div>
            </li>
          );
        })}
      </ul>
    </Panel>
  );
}

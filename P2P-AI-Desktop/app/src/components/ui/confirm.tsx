/**
 * components/ui/confirm.tsx -- an in-app confirmation dialog that replaces window.confirm.
 *
 * Purpose: `const ok = await confirm({...})` for approving a node, deleting a key, and the double confirmation of
 * options that open something. It uses the native <dialog> element (modal, focus trapped, Escape cancels) instead of a
 * Radix dialog, because Radix's scroll lock injects a <style> element that the app's CSP `style-src 'self'` refuses.
 * Security: the question is rendered as text (CWE-79). Cancel is the default answer: Escape, closing the dialog or
 * unmounting all resolve to false, so nothing is approved or deleted without an explicit click (NIST AC-3, fail closed).
 * Dependencies: react 19.3.1 only.
 */
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { Button } from "./index.tsx";

export interface ConfirmRequest { title: string; body: string; yes: string; danger?: boolean }
type Ask = (r: ConfirmRequest) => Promise<boolean>;

const Ctx = createContext<Ask>(async () => false);

/** The function that asks; resolves true only when the person pressed the confirm button. */
export const useConfirm = () => useContext(Ctx);

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [req, setReq] = useState<ConfirmRequest | null>(null);
  const resolver = useRef<((ok: boolean) => void) | null>(null);
  const ref = useRef<HTMLDialogElement>(null);

  const ask = useCallback<Ask>((r) => new Promise<boolean>((resolve) => {
    resolver.current?.(false); // a pending question is answered "no" before a new one opens
    resolver.current = resolve;
    setReq(r);
  }), []);

  const answer = (ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    ref.current?.close();
    setReq(null);
  };

  useEffect(() => {
    if (req && ref.current && !ref.current.open) ref.current.showModal();
  }, [req]);
  useEffect(() => () => resolver.current?.(false), []);

  return (
    <Ctx.Provider value={ask}>
      {children}
      <dialog
        ref={ref}
        aria-labelledby="confirm-title"
        onCancel={(e) => { e.preventDefault(); answer(false); }}
        className="m-auto w-[min(460px,calc(100vw-32px))] rounded-xl border border-line bg-panel p-5 text-fg shadow-xl"
      >
        {req && (
          <div className="flex flex-col gap-3">
            <h2 id="confirm-title" className="m-0 text-base font-semibold">{req.title}</h2>
            <p className="m-0 whitespace-pre-line text-[13px] leading-relaxed text-muted">{req.body}</p>
            <div className="flex justify-end gap-2 pt-1">
              <Button autoFocus onClick={() => answer(false)}>Cancel</Button>
              <Button variant={req.danger ? "danger" : "primary"} onClick={() => answer(true)}>{req.yes}</Button>
            </div>
          </div>
        )}
      </dialog>
    </Ctx.Provider>
  );
}

"use client";
// Small shared UI primitives (Tailwind 4). React escapes all text by default (XSS, CWE-79); we never use dangerouslySetInnerHTML.
import type { ReactNode, ButtonHTMLAttributes, InputHTMLAttributes } from "react";

export function Card({ title, children, right, className = "" }: { title?: string; children: ReactNode; right?: ReactNode; className?: string }) {
  return (
    <section className={`rounded-xl border border-white/10 bg-white/[0.03] p-4 ${className}`}>
      {(title || right) && (
        <header className="mb-3 flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-slate-200">{title}</h2>
          {right}
        </header>
      )}
      {children}
    </section>
  );
}

export function Button({ variant = "primary", className = "", ...p }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "ghost" | "danger" }) {
  const v = { primary: "bg-indigo-500 hover:bg-indigo-400 text-white", ghost: "bg-white/5 hover:bg-white/10 text-slate-200", danger: "bg-red-600/80 hover:bg-red-500 text-white" }[variant];
  return <button {...p} className={`rounded-lg px-3 py-1.5 text-sm font-medium transition disabled:opacity-50 ${v} ${className}`} />;
}

export function Input(p: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...p} className={`w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm outline-none focus:border-indigo-400 ${p.className ?? ""}`} />;
}

export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: string }) {
  return (
    <label className="block space-y-1 text-sm">
      <span className="text-slate-300">{label}</span>
      {children}
      {hint && <span className="block text-xs text-slate-500">{hint}</span>}
    </label>
  );
}

export function Badge({ children, tone = "slate" }: { children: ReactNode; tone?: "slate" | "green" | "amber" | "red" | "indigo" }) {
  const t = { slate: "bg-white/10 text-slate-300", green: "bg-emerald-500/15 text-emerald-300", amber: "bg-amber-500/15 text-amber-300", red: "bg-red-500/15 text-red-300", indigo: "bg-indigo-500/15 text-indigo-300" }[tone];
  return <span className={`inline-block rounded-full px-2 py-0.5 text-xs ${t}`}>{children}</span>;
}

export const statusTone = (s: string) => (s === "online" || s === "active" || s === "ready" ? "green" : s === "busy" || s === "pending" || s === "maintenance" || s === "loading" ? "amber" : s === "offline" || s === "disabled" ? "red" : "slate") as "green" | "amber" | "red" | "slate";

export function Bar({ value, max, label }: { value: number; max: number | null; label?: string }) {
  const pct = max ? Math.min(100, (value / max) * 100) : 0;
  return (
    <div>
      {label && <div className="mb-1 flex justify-between text-xs text-slate-400"><span>{label}</span><span>{max === null ? "unlimited" : `${Math.round(pct)}%`}</span></div>}
      <div className="h-2 overflow-hidden rounded bg-white/10" role="progressbar" aria-valuenow={Math.round(pct)} aria-valuemin={0} aria-valuemax={100}>
        <div className={`h-full ${pct > 90 ? "bg-red-400" : pct > 70 ? "bg-amber-400" : "bg-indigo-400"}`} style={{ width: `${max === null ? 8 : pct}%` }} />
      </div>
    </div>
  );
}

export const ErrorText = ({ children }: { children?: ReactNode }) => (children ? <p role="alert" className="text-sm text-red-300">{children}</p> : null);

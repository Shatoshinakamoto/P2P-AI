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

/**
 * A horizontal fill drawn with SVG attributes, not a style attribute.
 * @param pct 0-100 (clamped; NaN counts as 0). @param className Tailwind fill colour, for example "fill-indigo-400".
 * Security: the page CSP has no style-src-attr 'unsafe-inline', so markup can carry no inline style at all
 * (CSS-based UI redress and attribute-selector exfiltration, CWE-79 family; ASVS V14.4.3). SVG geometry attributes are
 * not styles, so this needs no exception. The container keeps the rounded track; the SVG stretches to it.
 */
export function Fill({ pct, className }: { pct: number; className: string }) {
  const w = Number.isFinite(pct) ? Math.max(0, Math.min(100, pct)) : 0;
  return (
    <svg className="block h-full w-full" viewBox="0 0 100 1" preserveAspectRatio="none" aria-hidden="true" focusable="false">
      <rect x="0" y="0" width={w} height="1" className={className} />
    </svg>
  );
}

/**
 * Vertical bars (one per value) drawn with SVG attributes, for small charts. Heights are relative to the largest value.
 * @param values non-negative numbers; @param titles tooltip per bar (rendered as SVG <title> text, escaped by React).
 */
export function Columns({ values, titles, className }: { values: number[]; titles: string[]; className: string }) {
  const max = Math.max(1, ...values.filter((v) => Number.isFinite(v)));
  const n = Math.max(1, values.length);
  return (
    <svg className="block h-full w-full" viewBox={`0 0 ${n * 10} 100`} preserveAspectRatio="none" role="presentation">
      {values.map((v, i) => {
        const h = Number.isFinite(v) ? Math.max(0, Math.min(100, (v / max) * 100)) : 0;
        return <rect key={i} x={i * 10 + 1} y={100 - h} width="8" height={h} rx="1" className={className}><title>{titles[i] ?? ""}</title></rect>;
      })}
    </svg>
  );
}

export function Bar({ value, max, label }: { value: number; max: number | null; label?: string }) {
  const pct = max ? Math.min(100, (value / max) * 100) : 0;
  return (
    <div>
      {label && <div className="mb-1 flex justify-between text-xs text-slate-400"><span>{label}</span><span>{max === null ? "unlimited" : `${Math.round(pct)}%`}</span></div>}
      <div className="h-2 overflow-hidden rounded bg-white/10" role="progressbar" aria-valuenow={Math.round(pct)} aria-valuemin={0} aria-valuemax={100}>
        <Fill pct={max === null ? 8 : pct} className={pct > 90 ? "fill-red-400" : pct > 70 ? "fill-amber-400" : "fill-indigo-400"} />
      </div>
    </div>
  );
}

export const ErrorText = ({ children }: { children?: ReactNode }) => (children ? <p role="alert" className="text-sm text-red-300">{children}</p> : null);

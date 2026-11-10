"use client";
// Results: the signed-in user's run outputs and exports, each with a download button (platform roadmap section 4).
// The list and the bytes come from the gateway through /api/artifacts; this page only shows them. Every name is plain
// text rendered by React (no dangerouslySetInnerHTML, CWE-79). The download is a normal same-origin link: the server
// answers with `attachment` and `nosniff`, so the browser saves the file and never renders it (CWE-434).
import { Download } from "lucide-react";
import { fmtBytes, useApi } from "@/lib/client";
import { Badge, Card, ErrorText } from "@/components/ui";

type Row = { id: string; name: string; bytes: number; sha256: string; createdAt: number; state: string; source: string; jobId: string | null; expiresAt: number | null };

const sourceLabel = (s: string) => (s === "generated" ? "Run output" : s === "export" ? "Export" : s);
const when = (unix: number) => (unix > 0 ? new Date(unix * 1000).toLocaleString() : "unknown");

export default function ResultsPage() {
  const list = useApi<{ data: Row[] }>("/api/artifacts");
  const rows = list.data?.data ?? [];
  return (
    <div className="mx-auto max-w-4xl space-y-4 p-6">
      <h1 className="text-2xl font-semibold">Results</h1>
      <p className="text-sm text-slate-400">Files that sandbox runs and exports produced for you. Download them here; a file in quarantine or past its expiry cannot be downloaded.</p>
      <ErrorText>{list.error}</ErrorText>
      <Card title="Your results" right={<button className="text-xs text-indigo-300 hover:underline" onClick={() => void list.reload()}>Refresh</button>}>
        {list.data && rows.length === 0 ? <p className="text-sm text-slate-400">Nothing yet. A run that collects files, or an export, shows up here.</p> : null}
        <ul className="divide-y divide-white/5 text-sm">
          {rows.map((a) => {
            const ready = a.state === "available";
            return (
              <li key={a.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                <div className="min-w-0">
                  <div className="truncate font-medium" title={a.name}>{a.name}</div>
                  <div className="text-xs text-slate-400">
                    {fmtBytes(a.bytes)} · {when(a.createdAt)} · {sourceLabel(a.source)}
                    {a.jobId ? <> · job <span className="font-mono">{a.jobId}</span></> : null}
                    {a.expiresAt ? <> · expires {when(a.expiresAt)}</> : null}
                  </div>
                  {a.sha256 ? <div className="truncate font-mono text-[11px] text-slate-500" title="SHA-256 of the file">sha256 {a.sha256.slice(0, 16)}…</div> : null}
                </div>
                <div className="flex items-center gap-2">
                  {ready ? null : <Badge tone="amber">{a.state}</Badge>}
                  {ready ? (
                    <a href={`/api/artifacts/${a.id}/download`} download className="inline-flex items-center gap-1 rounded-md bg-indigo-500 px-3 py-1.5 text-sm font-medium text-white hover:bg-indigo-400" aria-label={`Download ${a.name}`}>
                      <Download size={14} aria-hidden="true" /> Download
                    </a>
                  ) : (
                    <span className="text-xs text-slate-500">Not available</span>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      </Card>
    </div>
  );
}

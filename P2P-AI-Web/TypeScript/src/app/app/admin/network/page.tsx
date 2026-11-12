"use client";
// Admin: the decentralized network as the configured gateway sees it (ported from the decentralized web app's Admin tab):
// own node counts, other gateways found through discovery with latency and reputation, recommendations (advice only),
// the settings an original node needs to attach, and the federation state.
// The API enforces the admin role; the redirect here is UX only (CWE-602). All text is rendered by React as text (CWE-79).
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useApi } from "@/lib/client";
import { useMe } from "@/components/session";
import { Badge, Card, ErrorText } from "@/components/ui";
import type { NetworkView } from "@/lib/network-view";

type Data = { enabled: boolean } & Partial<NetworkView>;
const sevTone = (s: string) => (s === "critical" ? "red" : s === "warning" ? "amber" : "slate") as "red" | "amber" | "slate";
const fedText = (s: string) => (s === "connected" ? "Connected to a hub" : s === "left" ? "Left the hub" : s === "disconnected" ? "Disconnected, retrying" : "Connecting");

export default function NetworkPage() {
  const { me } = useMe();
  const router = useRouter();
  useEffect(() => { if (me.user.role !== "admin") router.replace("/app"); }, [me, router]);
  const { data, error } = useApi<Data>("/api/gateway/network");
  if (me.user.role !== "admin") return null;
  return (
    <div className="mx-auto max-w-5xl space-y-4 p-4 sm:p-6">
      <h1 className="text-2xl font-semibold">Decentralized network</h1>
      <ErrorText>{error}</ErrorText>
      {data && !data.enabled && <Card><p className="text-sm text-slate-400">No gateway is configured (GATEWAY_URL is empty).</p></Card>}
      {data?.enabled && !data.available && <Card><p className="text-sm text-slate-400">The configured gateway does not offer the network view. It is available when GATEWAY_URL points to a decentralized gateway (decentralized/gateway in the project).</p></Card>}
      {data?.available && <>
        <div className="grid gap-3 sm:grid-cols-3">
          <Card><div className="text-xs text-slate-400">Nodes online</div><div className="text-xl font-semibold">{data.own?.nodes_online ?? 0}/{data.own?.nodes_total ?? 0}</div></Card>
          <Card><div className="text-xs text-slate-400">Requests running</div><div className="text-xl font-semibold">{data.own?.inflight ?? 0}</div></Card>
          <Card><div className="text-xs text-slate-400">Other gateways</div><div className="text-xl font-semibold">{data.peers?.enabled ? data.peers.list.length : "off"}</div></Card>
        </div>
        <Card title="Recommendations">
          <p className="mb-2 text-xs text-slate-400">Advice only. Nothing changes until an operator runs the steps; approve or dismiss them in the gateway&apos;s own web app.</p>
          {(data.recommendations ?? []).length === 0 ? <p className="text-sm text-slate-400">No recommendations right now.</p> :
            <ul className="space-y-3">{data.recommendations!.map((r) => <li key={r.id}>
              <div className="flex flex-wrap items-center gap-2"><strong className="text-sm">{r.title}</strong><Badge tone={sevTone(r.severity)}>{r.severity}</Badge>{r.status !== "open" && <Badge>{r.status}</Badge>}</div>
              <p className="text-sm text-slate-400">{r.why}</p>
              {r.steps.length > 0 && <ol className="ml-5 list-decimal text-sm">{r.steps.map((s, i) => <li key={i} className="break-words">{s}</li>)}</ol>}
            </li>)}</ul>}
        </Card>
        {data.attach && <Card title="Attach a node">
          <p className="mb-2 text-xs text-slate-400">Put these in the node&apos;s node.json. The enrollment token goes in its own file (enroll_token_file), never here.</p>
          <pre className="whitespace-pre-wrap break-all rounded-lg bg-black/40 p-2 text-xs">{`"gateway_url": "${data.attach.tls ? "https" : "http"}://<gateway host>:${data.attach.port}",\n"gateway_id": "${data.attach.gateway_id}",\n"gateway_public_key_hex": "${data.attach.gateway_public_key_hex}"`}</pre>
        </Card>}
        {data.federation && <Card title="Federation">
          <div className="text-sm font-medium">{fedText(data.federation.state)}</div>
          <div className="text-xs text-slate-400">{data.federation.hub_id ? `hub ${data.federation.hub_id.slice(0, 12)}… · ` : ""}{data.federation.running} hub requests running</div>
          {data.federation.last_error && <div className="break-all text-xs text-slate-400">Last problem: {data.federation.last_error}</div>}
        </Card>}
        <Card title="Other gateways">
          {!data.peers?.enabled ? <p className="text-sm text-slate-400">Peer discovery is off on this gateway (DGW_PEER_DIRECTORIES).</p> : <>
            {data.peers.errors > 0 && <p className="mb-2 text-xs text-slate-400">{data.peers.errors} directory or advert problems (see the gateway logs).</p>}
            {data.peers.list.length === 0 ? <p className="text-sm text-slate-400">No other gateways found yet.</p> :
              <ul className="space-y-3">{data.peers.list.map((p) => <li key={p.gateway_id} className="text-sm">
                <div className="flex flex-wrap items-center gap-2"><strong className="font-mono">{p.gateway_id.slice(0, 12)}…</strong>{p.label && <Badge tone={p.label === "unreliable" ? "red" : "indigo"}>{p.label}</Badge>}{p.stale && <Badge tone="amber">last known</Badge>}</div>
                <div>{p.median_ms === null ? "probe failed" : `${p.median_ms} ms`}{p.region ? ` · ${p.region}` : ""} · enrollment {p.enrollment}{p.offers_public ? " · public hub" : ""}</div>
                <div className="text-xs text-slate-400">nodes private {p.nodes.private} / trusted {p.nodes.trusted} / public {p.nodes.public} · {p.models} models · probes {p.probe_ok} ok, {p.probe_fail} failed{p.reliability !== null ? ` (${Math.round(p.reliability * 100)}% answered${p.reliability_recent !== null ? `, ${Math.round(p.reliability_recent * 100)}% of the last 20` : ""})` : ""} · first seen {new Date(p.first_seen_unix * 1000).toLocaleDateString()}</div>
              </li>)}</ul>}
          </>}
        </Card>
      </>}
    </div>
  );
}

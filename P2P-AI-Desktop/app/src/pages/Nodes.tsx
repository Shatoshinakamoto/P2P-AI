/**
 * pages/Nodes.tsx -- Gateway view: join files for volunteers and the attached nodes with Approve and Revoke, moved
 * from the first page without changing what they do (phase R1).
 *
 * Trust boundary: node names, claims and models are other people's claims, read from the gateway admin API by the
 * Rust core; they are rendered as React text only (CWE-79). The join file holds the enrollment token, so Rust writes
 * it owner-only and this page never sees the token (CWE-522).
 * Security: approving lets a node receive users' prompts, so the operator confirms who and what first (NIST AC-3);
 * Cancel is the default. The trust level is one of four fixed values, checked again in Rust (CWE-20).
 * Dependencies: react 19.3.1, the app's ui components, ipc.ts.
 */
import { useState } from "react";
import * as ipc from "../ipc.ts";
import { useApp } from "../state.tsx";
import { nodeState } from "../view.ts";
import { Badge, Button, Field, Panel, Select, TextInput } from "../components/ui/index.tsx";
import { useConfirm } from "../components/ui/confirm.tsx";

const TRUST_HINT = "private: your own machines; trusted: people you know; public: anyone. Empty uses the gateway's default.";

/** The four trust choices (empty = the gateway's default). */
export function TrustOptions() {
  return (
    <>
      <option value="">gateway default</option>
      <option value="private">private</option>
      <option value="trusted">trusted</option>
      <option value="public">public</option>
    </>
  );
}

export function NodesPage() {
  const app = useApp();
  const ask = useConfirm();
  const dir = app.dir.trim();
  const [issuePath, setIssuePath] = useState("");
  const [hours, setHours] = useState("24");
  const [trust, setTrust] = useState("");
  const [nodes, setNodes] = useState<ipc.NodeList | null>(null);

  const writeJoin = async () => {
    const got = await ipc.issueJoin(dir, Number(hours), issuePath.trim());
    if (!got.ok) return app.fail(got.error);
    const j = got.value;
    app.say(`Join file written: ${j.path}\nGateway ${j.gateway_id} at ${j.gateway_url}, valid until ${j.expires} (UTC).\n` +
      "It holds your enrollment token: send it privately (not in a public chat), and delete your copy once it is sent.");
  };

  /** Reads the node list; returns false on an error (already shown). */
  const refresh = async (report: boolean): Promise<boolean> => {
    const got = await ipc.listNodes(dir);
    if (!got.ok) { app.fail(got.error); return false; }
    setNodes(got.value);
    if (report) {
      const n = got.value.nodes;
      if (n.length === 0) app.say("No node is attached yet. Send a join file, then press Refresh.");
      else app.say(`${n.length} node(s) attached, ${n.filter((x) => x.approved === false).length} waiting for approval.`);
    }
    return true;
  };

  const setApproval = async (n: ipc.AttachedNode, approve: boolean) => {
    const c = n.claimed;
    const who = n.node_name || n.peer_id;
    // SECURITY: an approved node receives users' prompts, so the operator confirms who and what (NIST AC-3).
    if (approve && !(await ask({
      title: `Approve ${who}?`,
      body: `It will receive your users' prompts, limited to what it claims now: ${c.vram_gb} GB GPU, ${c.ram_gb} GB RAM, ${c.cpu_cores} cores.`,
      yes: "Approve",
    }))) return;
    const r = await ipc.setApproval(dir, n.peer_id, approve, trust);
    if (!r.ok) return app.fail(r.error); // the error names the problem, never the admin key
    if (await refresh(false)) app.say(`${who} ${approve ? "approved" : "revoked"}.`);
  };

  const waiting = nodes ? nodes.nodes.filter((n) => n.approved === false).length : 0;

  return (
    <>
      <Panel title="Join files for volunteers" note="After Set up and Start, write one file per volunteer and send it over a private channel. It holds your gateway's enrollment token. New nodes still wait for your approval.">
        <div className="flex flex-wrap items-end gap-2">
          <Field label="Save as" hint="Where to save the new file, for example C:\Users\you\Documents\alice.p2pjoin. It must not exist yet." className="min-w-[260px] flex-1">
            <TextInput className="font-mono" value={issuePath} onChange={(e) => setIssuePath(e.target.value)} placeholder="full path of the new join file" />
          </Field>
          <Field label="Valid for (hours)" hint="How long the file can be used to join, 1 to 720 hours. After that the volunteer needs a new file." className="w-[150px]">
            <TextInput type="number" min={1} max={720} value={hours} onChange={(e) => setHours(e.target.value)} />
          </Field>
          <Button variant="primary" onClick={() => void writeJoin()}>Write join file</Button>
        </div>
      </Panel>

      <Panel title="Nodes" note="A new node gets no work until you approve it. Approving lets it receive your users' prompts, with the hardware it claims now as its limits. Revoke stops it at once.">
        <div className="flex flex-wrap items-end gap-2">
          <Field label="Trust level for approvals" hint={TRUST_HINT} className="w-[260px]">
            <Select value={trust} onChange={(e) => setTrust(e.target.value)}><TrustOptions /></Select>
          </Field>
          <Button onClick={() => void refresh(true)}>Refresh</Button>
          {nodes && <span className="ml-auto text-[13px] text-muted">{nodes.nodes.length} attached · {waiting} waiting for you</span>}
        </div>
        {nodes && nodes.nodes.length > 0 && (
          <div className="-mx-[18px] -mb-[18px] overflow-x-auto border-t border-line">
            <table className="w-full min-w-[680px] border-collapse text-[13px]">
              <thead>
                <tr className="bg-well text-left text-xs font-semibold text-muted">
                  <th className="px-4 py-2.5">Node</th><th className="px-4 py-2.5">Claims</th><th className="px-4 py-2.5">Models</th>
                  <th className="px-4 py-2.5">State</th><th className="px-4 py-2.5"><span className="sr-only">Action</span></th>
                </tr>
              </thead>
              <tbody>
                {nodes.nodes.map((n) => (
                  <tr key={n.peer_id} className="border-t border-line">
                    <td className="px-4 py-2.5 font-medium" title={`peer id ${n.peer_id}, last seen ${n.last_seen_s} s ago`}>{n.node_name || "(no name)"}</td>
                    <td className="px-4 py-2.5 text-muted">{n.claimed.vram_gb} GB GPU, {n.claimed.ram_gb} GB RAM, {n.claimed.cpu_cores} cores</td>
                    <td className="px-4 py-2.5 font-mono text-xs">{n.models.join(", ") || "none loaded"}</td>
                    <td className="px-4 py-2.5"><Badge round tone={n.approved === false ? "warn" : n.approved ? "ok" : "muted"}>{nodeState(n.approved, n.routed)}</Badge></td>
                    <td className="px-4 py-2.5 text-right">
                      {n.approved !== null && (
                        <Button variant={n.approved ? "danger" : "primary"} onClick={() => void setApproval(n, !n.approved)}>
                          {n.approved ? "Revoke" : "Approve"}
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </>
  );
}

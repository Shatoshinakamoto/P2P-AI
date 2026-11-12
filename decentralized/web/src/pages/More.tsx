// File: decentralized/web/src/pages/More.tsx
// Purpose: the "More" tab: the P2P-Web pages that fit a key-based public site, in one place on a phone: Getting started (a
//   checklist with live progress), Usage (this key's tokens this month), Connect an app (OpenAI- and Ollama-compatible
//   endpoints, like P2P-Web's Keys page), Account (email sign-ins only: password and two-step sign-in, like P2P-Web's Security page), Lend your computer (P2P-Web's Join page) and About and support (P2P-Web's Support page).
// Inputs: the signed-in Api. Outputs: rendered text only.
// Security controls: every value is rendered by React as text (CWE-79); the API key itself is never shown or put in an example,
//   examples use a placeholder (CWE-200, CWE-532); progress comes from the same authorised API calls the other tabs use, and
//   the server enforces every role (CWE-602).
import { useEffect, useState } from "react";
import { Api, type Usage } from "../api";
import { Account } from "./Account";

type Section = "start" | "account" | "usage" | "connect" | "join" | "about";

/**
 * Getting-started steps and whether each is done, from facts the gateway already returns.
 * @param f usage, project count and, for admins, node and key counts (undefined while unknown).
 * @returns ordered steps; pure, so it is unit tested.
 */
export function startSteps(f: { tokens?: number; projects?: number; admin: boolean; nodes?: number; keys?: number }): { label: string; done: boolean | undefined }[] {
  const steps: { label: string; done: boolean | undefined }[] = [
    { label: "Sign in with your API key", done: true },
    { label: "Send a first chat message (Chat tab)", done: f.tokens === undefined ? undefined : f.tokens > 0 },
    { label: "Create a project with instructions, files or notes (Projects tab)", done: f.projects === undefined ? undefined : f.projects > 0 },
    { label: "Connect an app or agent with the endpoints under \"Connect an app\"", done: undefined },
  ];
  if (f.admin) steps.push(
    { label: "Attach a node so the gateway has a model to run (Admin > Attach a node)", done: f.nodes === undefined ? undefined : f.nodes > 0 },
    { label: "Create a user key for each person or app (Admin > API keys)", done: f.keys === undefined ? undefined : f.keys > 1 },
  );
  return steps;
}

/** Formats a token count for people: 1234567 -> "1,234,567". */
const n = (x: number) => x.toLocaleString("en-US");

export function More({ api, admin, account = false }: { api: Api; admin: boolean; account?: boolean }) {
  const [sec, setSec] = useState<Section>("start");
  const [usage, setUsage] = useState<Usage | null>(null);
  const [projects, setProjects] = useState<number | undefined>(undefined);
  const [nodes, setNodes] = useState<number | undefined>(undefined); const [keys, setKeys] = useState<number | undefined>(undefined);
  useEffect(() => {
    // Each fact loads on its own; a failure leaves that step "unknown" instead of hiding the page.
    api.usage().then(setUsage).catch(() => setUsage(null));
    api.projects().then((p) => setProjects(p.length)).catch(() => undefined);
    if (admin) { api.overview().then((o) => setNodes(o.own.nodes_total)).catch(() => undefined); api.keys().then((k) => setKeys(k.length)).catch(() => undefined); }
  }, [api, admin]);
  const origin = typeof window !== "undefined" ? window.location.origin : "https://your-gateway.example.org";
  const tabs: [Section, string][] = [["start", "Getting started"], ...(account ? [["account", "Account"] as [Section, string]] : []), ["usage", "Usage"], ["connect", "Connect an app"], ["join", "Lend your computer"], ["about", "About"]];
  return (
    <section>
      <h2>More</h2>
      <div className="chips" role="tablist" aria-label="More sections">
        {tabs.map(([s, l]) => <button key={s} role="tab" aria-selected={sec === s} className={sec === s ? "chip on" : "chip"} onClick={() => setSec(s)}>{l}</button>)}
      </div>

      {sec === "start" && <ul className="cards">{startSteps({ tokens: usage?.total_tokens, projects, admin, nodes, keys }).map((s) =>
        <li key={s.label} className="card"><span>{s.done === true ? "✓ " : s.done === false ? "○ " : "· "}{s.label}</span></li>)}</ul>}

      {sec === "account" && account && <Account api={api} />}

      {sec === "usage" && (usage ? <div className="card">
        <strong>{n(usage.total_tokens)} tokens this month ({usage.period})</strong>
        <span className="muted">{n(usage.prompt_tokens)} in, {n(usage.completion_tokens)} out, {n(usage.requests)} requests</span>
        <span className="muted">{usage.monthly_cap === null ? "No monthly cap on this key." : `Monthly cap ${n(usage.monthly_cap)}; ${n(usage.remaining ?? 0)} left.`}</span>
        <span className="muted">Key "{usage.name}" ({usage.role})</span>
      </div> : <p className="muted">Usage is not available.</p>)}

      {sec === "connect" && <div className="card">
        <span>Any OpenAI- or Ollama-compatible app or agent can use this gateway with your API key as the Bearer token.</span>
        <code className="wrap">{`Base URL: ${origin}/v1
POST ${origin}/v1/chat/completions   (OpenAI chat, streaming)
GET  ${origin}/v1/models
POST ${origin}/api/chat              (Ollama chat)
POST ${origin}/api/generate          (Ollama generate)
GET  ${origin}/api/tags              (Ollama model list)
Header: Authorization: Bearer <your API key>`}</code>
        <span className="muted">Use a project from the Projects tab by adding "project": "&lt;project id&gt;" to a /v1/chat/completions request: its instructions and the best-matching file passages are added for you.</span>
        <code className="wrap">{`curl ${origin}/v1/chat/completions \\
  -H "Authorization: Bearer $P2P_API_KEY" -H "Content-Type: application/json" \\
  -d '{"model":"qwen2.5:3b","messages":[{"role":"user","content":"Hello"}]}'`}</code>
        <span className="muted">Keep the key in an environment variable or a secrets store, never in code or a shared file. Tools are run by your app, not by the gateway.</span>
      </div>}

      {sec === "join" && <div className="card">
        <strong>Lend your computer to the network</strong>
        <span>A node is a small program that lets this gateway run models on your computer with Ollama. You choose which models, and the node only runs signed requests from the one gateway it is set up for.</span>
        <ol>
          <li>Install Ollama and pull a model that fits your memory (for example qwen2.5:3b).</li>
          <li>Ask this gateway's operator for an enrollment token and the node settings (gateway id and public key; operators find them under Admin &gt; Attach a node).</li>
          <li>Get a node: a signed release, or one of the five node programs from the project (Python, Go, TypeScript, Rust, C++).</li>
          <li>Put the settings in node.json, the token in its own file, and start the node. It shows up as online within seconds.</li>
        </ol>
        <span className="muted">What runs on your machine: the node and Ollama, as your normal user. The node checks every command's signature, does only what its settings allow (models, tools, disk use) and can be stopped at any time. Prompts from this gateway's users reach your Ollama, so only lend a computer you are happy to use this way.</span>
        <span className="muted">Step-by-step guide in the project: docs/tutorials/decentralized-quickstart.md, step 3.</span>
      </div>}

      {sec === "about" && <div className="card">
        <strong>About this network</strong>
        <span>P2P AI connects people who have spare computers with people who want to use AI models, without one company in the middle. This gateway is run by its operator; other gateways can find each other through signed adverts. Your requests are answered by this gateway and its nodes.</span>
        <span className="muted">Ways to help: lend a computer (see "Lend your computer"), run a gateway or a discovery directory, report problems to the operator, or improve the open-source project (Apache 2.0).</span>
        <span className="muted">Your key or sign-in is kept in this browser tab only, unless you chose "Remember on this device". Sign out clears it.</span>
      </div>}
    </section>
  );
}

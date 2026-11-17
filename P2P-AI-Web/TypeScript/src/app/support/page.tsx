// Public "Support the network" page (R-036): how to contribute compute, what runs on a contributor's machine and how
// it is protected, other ways to help, and a listing of the project's parts. No sign-in needed.
// Docs: docs/features/support-page.md.
//
// Inputs: the cluster table (names, descriptions, minimum hardware; public catalog data, no peer or user data), the
// server mode (gateway or built-in) and the operator's SUPPORT_CONTACT link (validated in config.ts).
// Trust boundary: anyone on the internet can load this page.
// Security controls:
//   - Shows no counts, peer names, addresses, users or usage (no reconnaissance data for an unauthenticated visitor,
//     CWE-200, OWASP API3:2023). Live network totals stay behind sign-in (/app/join).
//   - All text is rendered by React (escaped, CWE-79); the only operator-set href is https:/mailto: only.
//   - No inline scripts; the page gets the per-request nonce CSP from src/proxy.ts.
import type { Metadata } from "next";
import Link from "next/link";
import { config } from "@/lib/config";
import { hardwareLine, listClusters } from "@/lib/network";

export const metadata: Metadata = {
  title: "Support the network · P2P AI Network",
  description: "How to contribute compute to the P2P AI Network, what runs on your machine, and how it is protected.",
};

/** The parts of the project, for the listing at the end of the page (fixed text, kept in sync with docs/README.md). */
const PARTS: { name: string; what: string }[] = [
  { name: "Web app", what: "This site: chat, projects with instructions, API keys, usage caps, and OpenAI- and Ollama-compatible APIs." },
  { name: "Gateways (Go, Python, TypeScript, Rust)", what: "Receive requests, check keys and caps, sign each job, and route it to a node that serves the model. Go is the reference gateway." },
  { name: "Nodes (Go, Python, TypeScript, Rust, C++)", what: "Run on contributors' machines next to Ollama and answer the signed jobs the gateway sends them." },
  { name: "Desktop app", what: "Sets up and watches a node, a gateway or both on your computer: status, start and stop, settings, and activity. It replaces the older Node Manager tray app." },
  { name: "Distributed runtime (C++)", what: "Splits one large model across several machines, layer by layer. In development; whole-model routing comes first." },
];

const card = "rounded-xl border border-white/10 bg-white/[0.03] p-4";

/** The operator's contact as a link when SUPPORT_CONTACT is set (already scheme-checked), plain text otherwise. */
function Contact({ href, children }: { href: string; children: React.ReactNode }) {
  return href ? <a href={href} rel="noopener noreferrer" className="text-indigo-300 underline">{children}</a> : <>{children}</>;
}

export default function SupportPage() {
  const clusters = listClusters();
  const gatewayMode = !!config.gatewayUrl;
  const contact = config.supportContact;

  return (
    <main className="mx-auto max-w-4xl space-y-10 px-4 py-16">
      <header className="space-y-3">
        <p className="text-sm"><Link href="/" className="text-indigo-300 hover:underline">P2P AI Network</Link></p>
        <h1 className="text-3xl font-bold">Support the network</h1>
        <p className="text-slate-300">
          Every answer on this network is computed by a machine that someone shares. If you have a computer that sits idle,
          with or without a graphics card, it can serve open models to other people.
        </p>
      </header>

      <section aria-labelledby="hardware" className="space-y-3">
        <h2 id="hardware" className="text-xl font-semibold">What your machine needs</h2>
        <p className="text-sm text-slate-400">
          The gateway puts each machine in the cluster that fits its hardware. A computer that can run Docker and has an
          internet connection can take part; more memory means bigger models.
        </p>
        <div className="grid gap-3 sm:grid-cols-2" data-testid="support-clusters">
          {clusters.map((c) => (
            <div key={c.id} className={card}>
              <h3 className="font-medium">{c.name}</h3>
              <p className="text-xs text-slate-400">{hardwareLine(c)}</p>
              <p className="mt-1 text-sm text-slate-400">{c.description}</p>
            </div>
          ))}
        </div>
      </section>

      <section aria-labelledby="join" className="space-y-3">
        <h2 id="join" className="text-xl font-semibold">How to join</h2>
        {gatewayMode ? (
          <ol className="list-decimal space-y-2 pl-6 text-slate-300" data-testid="join-steps-gateway">
            <li>Install Docker (Docker Desktop on Windows and macOS, Docker Engine on Linux) and get the P2P-AI source, which has the <code>deploy/peer-node</code> folder.</li>
            <li>
              Ask <Contact href={contact}>the network operator</Contact> for four things: the gateway&apos;s node address (it starts
              with <code>https://</code>), the gateway id, the gateway&apos;s public key file, and an enrollment token. The token
              is a secret: keep it in a file only you can read, and never paste it into a chat or an issue.
            </li>
            <li>
              In <code>deploy/peer-node</code>, copy <code>.env.example</code> to <code>.env</code> and fill it in. Put the key
              file at <code>gateway/gateway_public_key_hex</code> and the token at <code>secrets/enroll_token</code>.
            </li>
            <li>
              Download the model once, then start the node:
              <pre className="mt-2 overflow-x-auto rounded-lg bg-black/40 p-3 text-xs">{"docker compose --profile init run --rm model-init\ndocker compose up -d --build"}</pre>
            </li>
            <li>The operator approves your node, and can limit how much of its hardware the gateway counts on. From then on it gets work. Stop it at any time with <code>docker compose down</code>.</li>
          </ol>
        ) : (
          <ol className="list-decimal space-y-2 pl-6 text-slate-300" data-testid="join-steps-builtin">
            <li><Link href="/login" className="text-indigo-300 underline">Create an account or sign in</Link>.</li>
            <li>Open <Link href="/app/join" className="text-indigo-300 underline">Join the network</Link> and name your machine. You get a one-time command; the token in it is shown once.</li>
            <li>Install Node.js and Ollama on the machine and run the command.</li>
            <li>An admin approves your machine, and it starts serving.</li>
          </ol>
        )}
        {contact ? (
          <p className="text-sm text-slate-400">Questions? <Contact href={contact}>Contact the operator</Contact>.</p>
        ) : null}
      </section>

      <section aria-labelledby="safety" className="space-y-3">
        <h2 id="safety" className="text-xl font-semibold">What runs on your machine, and how it is protected</h2>
        <ul className="list-disc space-y-2 pl-6 text-sm text-slate-300">
          <li>Your node connects out to the gateway over HTTPS. No port is opened on your machine.</li>
          <li>Every job is signed by the gateway, and your node checks the signature before it does any work.</li>
          <li>Your node only runs the models you list, and it never downloads a model by itself.</li>
          <li>Requests never run code or tools on your machine. When a model asks for a tool, the request goes back to the person who sent it.</li>
          <li>The containers run without administrator rights, with every Linux capability dropped and read-only file systems. Ollama has no internet access and no port on your machine.</li>
          <li>You can cap how much CPU the node uses, and you can stop it whenever you want.</li>
        </ul>
        <div className={card}>
          <h3 className="font-medium">Good to know</h3>
          <p className="mt-1 text-sm text-slate-400">
            To answer a request, your machine has to see its text. Prompts pass through contributors&apos; machines, so
            people using the network should not send secrets or personal data, and you should only contribute a machine
            you control.
          </p>
        </div>
      </section>

      <section aria-labelledby="other" className="space-y-3">
        <h2 id="other" className="text-xl font-semibold">Other ways to help</h2>
        <ul className="list-disc space-y-2 pl-6 text-sm text-slate-300">
          <li><Link href="/login" className="text-indigo-300 underline">Use the network</Link> and tell the operator what breaks or is confusing.</li>
          <li>Review the code and the security notes. Each part documents its threat model and controls.</li>
          <li>Contribute code. The gateways and nodes come in several languages, so pick the one you know.</li>
        </ul>
      </section>

      <section aria-labelledby="parts" className="space-y-3">
        <h2 id="parts" className="text-xl font-semibold">What the project is made of</h2>
        <ul className="grid gap-3 sm:grid-cols-2" data-testid="support-parts">
          {PARTS.map((p) => (
            <li key={p.name} className={card}><h3 className="font-medium">{p.name}</h3><p className="mt-1 text-sm text-slate-400">{p.what}</p></li>
          ))}
        </ul>
        <p className="text-xs text-slate-500">P2P-AI is open source under the Apache License 2.0.</p>
      </section>
    </main>
  );
}

import Link from "next/link";

const tiers = [
  ["Cluster 1 · Apex GPU", "Large-VRAM rigs (≥ 24 GB) host the biggest models."],
  ["Cluster 2 · Standard GPU", "Consumer GPUs (8–24 GB) host mid-size models."],
  ["Cluster 3 · CPU / Edge", "Laptops and small servers host fast, tiny models."],
  ["Cluster 4 · Distributed", "Frontier models are sharded across many peers."],
];

export default function Landing() {
  return (
    <main className="mx-auto max-w-4xl space-y-10 px-4 py-16">
      <header className="space-y-4 text-center">
        <h1 className="text-4xl font-bold">P2P AI Network</h1>
        <p className="text-slate-300">Chat with open models served by a community-powered network. Contribute spare compute and help it grow.</p>
        <div className="flex justify-center gap-3">
          <Link href="/login" className="rounded-lg bg-indigo-500 px-4 py-2 font-medium hover:bg-indigo-400">Start chatting</Link>
          <Link href="/login" className="rounded-lg bg-white/10 px-4 py-2 font-medium hover:bg-white/20">Join the network</Link>
        </div>
      </header>
      <section aria-labelledby="clusters">
        <h2 id="clusters" className="mb-3 text-xl font-semibold">Four clusters, one network</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          {tiers.map(([t, d]) => (
            <div key={t} className="rounded-xl border border-white/10 bg-white/[0.03] p-4"><h3 className="font-medium">{t}</h3><p className="text-sm text-slate-400">{d}</p></div>
          ))}
        </div>
        <p className="mt-3 text-sm text-slate-400">Requests travel compressed (zstd) between gateway and peers, climb the ladder only as far as needed, and every peer serves at most two models.</p>
      </section>
      <section>
        <h2 className="mb-2 text-xl font-semibold">Join in three steps</h2>
        <ol className="list-decimal space-y-1 pl-6 text-slate-300">
          <li>Create an account and open <em>Join the network</em>.</li>
          <li>Copy the one-line command and run it on your machine.</li>
          <li>An admin approves your peer and it starts serving.</li>
        </ol>
      </section>
    </main>
  );
}

// API route for chat (distributed inference)
import { NextResponse } from "next/server";

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const { model, prompt, attachments = [], conversationId } = body;
    if (!model || !prompt) {
      return NextResponse.json({ error: "Model and prompt are required" }, { status: 400 });
    }

    // Stream response as SSE
    const encoder = new TextEncoder();
    const stream = new ReadableStream({
      async start(controller) {
        const send = (data: any) => controller.enqueue(encoder.encode(`data: ${JSON.stringify(data)}\n\n`));

        send({ type: "job", jobId: `job_${Date.now()}` });
        send({ type: "status", stage: "validate", progress: 5, message: "Validating request", logs: [`// request ${conversationId || "new"}`] });
        await new Promise((r) => setTimeout(r, 300));

        send({ type: "status", stage: "route", progress: 15, message: "Routing to clusters", logs: [`// route: Standard GPU Cluster ×2 (~160 tok/s) · CPU Offload Cluster ×1 (~45 tok/s)`] });
        await new Promise((r) => setTimeout(r, 400));

        send({ type: "status", stage: "shard", progress: 25, message: "Sharding context across clusters", logs: [`// shard 1 → gpu-node-1 [Standard GPU Cluster]`, `// shard 2 → gpu-node-2 [Standard GPU Cluster]`, `// shard 3 → cpu-node-1 [CPU Offload Cluster]`] });
        await new Promise((r) => setTimeout(r, 600));

        send({ type: "status", stage: "dispatch", progress: 50, message: "Dispatching shards to peers", logs: [`✓ shard 1 done on gpu-node-1 · 3 notes`, `✓ shard 2 done on gpu-node-2 · 4 notes`, `✓ shard 3 done on cpu-node-1 · 2 notes`] });
        await new Promise((r) => setTimeout(r, 500));

        send({ type: "status", stage: "aggregate", progress: 75, message: "Compressing shard responses", logs: [`// aggregate: 3 payloads · format w/c/p/n json`, `// synthesizer: apex-node-1 · ~85 tok/s`] });
        await new Promise((r) => setTimeout(r, 300));

        send({ type: "status", stage: "compose", progress: 85, message: "Synthesizing final answer", logs: [`// compose: streaming from llama3.1:70b`] });

        // Simulate token streaming
        const words = ["The", " distributed", " inference", " network", " successfully", " processed", " your", " request", " across", " multiple", " GPU", " clusters.", " Results", " have", " been", " synthesized", " by", " the", " apex", " cluster."];
        for (let i = 0; i < words.length; i++) {
          send({ type: "token", text: words[i] + (i < words.length - 1 ? " " : "") });
          await new Promise((r) => setTimeout(r, 50));
        }

        send({ type: "status", stage: "compose", progress: 98, message: "Finalizing", logs: [`// compose complete`] });
        send({ type: "done", progress: 100, stats: { jobId: `job_${Date.now()}`, model, mode: "simulated", durationMs: 2100, tokens: 45, tokensPerSec: 21, shards: 3, clusters: ["Standard GPU Cluster", "CPU Offload Cluster"], peers: 3, rawKb: 2.5, compressedKb: 0.6 }, stageLatencies: { validate: { start: 0, end: 300, duration: 300 }, route: { start: 300, end: 700, duration: 400 }, shard: { start: 700, end: 1300, duration: 600 }, dispatch: { start: 1300, end: 1800, duration: 500 }, aggregate: { start: 1800, end: 2100, duration: 300 }, compose: { start: 2100, end: 2600, duration: 500 } }, totalStageLatency: 2600, bandwidthSavingsPct: 74 });
        controller.close();
      },
    });

    return new Response(stream, {
      headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache", "Connection": "keep-alive" },
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

// API routes for the web frontend
import { NextResponse } from "next/server";
import { db } from "@/db";
import { peers } from "@/db/schema";
import { eq } from "drizzle-orm";

export async function GET() {
  try {
    const allPeers = await db.select().from(peers);
    return NextResponse.json({ peers: allPeers });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [newPeer] = await db.insert(peers).values({
      name: body.name,
      region: body.region || "us-east",
      kind: body.kind || "gpu",
      gpuName: body.gpuName || "",
      vramGb: body.vramGb || 0,
      cpuName: body.cpuName || "",
      cpuCores: body.cpuCores || 0,
      ramGb: body.ramGb || 0,
      os: body.os || "ubuntu-24.04",
      bandwidthMbps: body.bandwidthMbps || 1000,
      adminStatus: "active",
      status: "online",
      loadPct: 0,
      temperatureC: 35,
      activeJobs: 0,
      lastHeartbeatAt: new Date(),
      isSimulated: true,
    }).returning();
    return NextResponse.json({ peer: newPeer, token: `p2p_${newPeer.id}_${Date.now().toString(36)}` });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

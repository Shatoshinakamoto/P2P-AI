// API route for supply compute - regular users offering GPU/CPU resources
import { NextResponse } from "next/server";
import { db } from "@/db";
import { peers, users } from "@/db/schema";
import { eq } from "drizzle-orm";

export async function GET(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");

    // Get supply info for a user
    if (userId) {
      const userPeers = await db.select().from(peers).where(eq(peers.id, parseInt(userId))); // userId maps to peer id in demo
      return NextResponse.json({
        canSupply: userPeers.length > 0,
        currentPeers: userPeers.length,
        maxPeers: 10,
        suppliesCompute: userPeers.length > 0,
        hardwareTypes: [...new Set(userPeers.map((p) => p.kind))],
        minVramGb: Math.min(...userPeers.map((p) => p.vramGb), 0),
        minRamGb: Math.min(...userPeers.map((p) => p.ramGb), 0),
      });
    }

    // Get network-wide supply info
    const allPeers = await db.select().from(peers);
    const gpuPeers = allPeers.filter((p) => p.kind === "gpu");
    const cpuPeers = allPeers.filter((p) => p.kind === "cpu");

    return NextResponse.json({
      canSupply: true,
      currentPeers: allPeers.length,
      maxPeers: 1000,
      suppliesCompute: true,
      hardwareTypes: ["gpu", "cpu", "hybrid"],
      minVramGb: gpuPeers.length > 0 ? Math.min(...gpuPeers.map((p) => p.vramGb)) : 0,
      minRamGb: cpuPeers.length > 0 ? Math.min(...cpuPeers.map((p) => p.ramGb)) : 0,
      totalVramGb: allPeers.reduce((s, p) => s + p.vramGb, 0),
      totalRamGb: allPeers.reduce((s, p) => s + p.ramGb, 0),
      onlinePeers: allPeers.filter((p) => p.status === "online").length,
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const { userId, nodeName, region, kind, gpuName, vramGb, cpuName, cpuCores, ramGb, os, bandwidthMbps } = body;

    if (!userId || !nodeName || !kind) {
      return NextResponse.json({ error: "userId, nodeName, and kind are required" }, { status: 400 });
    }

    // Check if user already has a peer registered
    const existing = await db.select().from(peers).where(eq(peers.name, nodeName)).limit(1);
    if (existing.length > 0) {
      return NextResponse.json({ error: "A peer with this name already exists" }, { status: 409 });
    }

    // Enroll new peer
    const [newPeer] = await db.insert(peers).values({
      name: nodeName,
      region: region || "us-east",
      kind: kind as "gpu" | "cpu" | "hybrid",
      gpuName: gpuName || "",
      vramGb: kind === "gpu" ? (vramGb || 0) : 0,
      cpuName: cpuName || "",
      cpuCores: cpuCores || 0,
      ramGb: ramGb || 0,
      os: os || "ubuntu-24.04",
      bandwidthMbps: bandwidthMbps || 1000,
      adminStatus: "active",
      status: "online",
      loadPct: 0,
      temperatureC: 35,
      activeJobs: 0,
      lastHeartbeatAt: new Date(),
      isSimulated: true,
      createdAt: new Date(),
    }).returning();

    return NextResponse.json({
      peer: newPeer,
      token: `p2p_peer_${newPeer.id}_${Date.now().toString(36)}`,
      message: "Peer enrolled successfully. You can now supply compute power to the network.",
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

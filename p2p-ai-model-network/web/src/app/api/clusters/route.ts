// API route for cluster management
import { NextResponse } from "next/server";
import { db } from "@/db";
import { clusters } from "@/db/schema";
import { eq } from "drizzle-orm";

export async function GET() {
  try {
    const allClusters = await db.select().from(clusters);
    return NextResponse.json({ clusters: allClusters });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [newCluster] = await db.insert(clusters).values({
      name: body.name,
      description: body.description || "",
      kind: body.kind || "gpu",
      minVramGb: body.minVramGb || 0,
      minRamGb: body.minRamGb || 0,
      maxPeers: body.maxPeers || 0,
      color: body.color || "indigo",
    }).returning();
    return NextResponse.json({ cluster: newCluster });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

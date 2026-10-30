// API route for settings
import { NextResponse } from "next/server";
import { db } from "@/db";
import { settings } from "@/db/schema";

export async function GET() {
  try {
    const [row] = await db.select().from(settings).limit(1);
    if (!row) {
      const [newRow] = await db.insert(settings).values({ maxClustersPerRequest: 3, heavyClusterMinVramGb: 64, heartbeatTimeoutSec: 90 }).returning();
      return NextResponse.json({ settings: newRow });
    }
    return NextResponse.json({ settings: row });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function PATCH(req: Request) {
  try {
    const body = await req.json();
    const [row] = await db.update(settings).set({
      maxClustersPerRequest: body.maxClustersPerRequest,
      heavyClusterMinVramGb: body.heavyClusterMinVramGb,
    }).where(eq(settings.id, 1)).returning();
    return NextResponse.json({ settings: row });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

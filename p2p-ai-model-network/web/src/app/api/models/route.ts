// API route for models
import { NextResponse } from "next/server";
import { db } from "@/db";
import { models } from "@/db/schema";

export async function GET() {
  try {
    const allModels = await db.select().from(models);
    return NextResponse.json({ models: allModels });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [newModel] = await db.insert(models).values({
      tag: body.tag,
      name: body.name || body.tag,
      family: body.family || "llama",
      paramsB: body.paramsB || 7,
      quantization: body.quantization || "Q4_K_M",
      vramGb: body.vramGb || 6,
      ramGb: body.ramGb || 8,
      contextK: body.contextK || 128,
      description: body.description || "",
      tier: body.tier || "standard",
    }).returning();
    return NextResponse.json({ model: newModel });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

// API route for conversations
import { NextResponse } from "next/server";
import { db } from "@/db";
import { conversations } from "@/db/schema";

export async function GET() {
  try {
    const allConversations = await db.select().from(conversations);
    return NextResponse.json({ conversations: allConversations });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [conversation] = await db.insert(conversations).values({
      title: body.title || "New chat",
      userId: body.userId,
      model: body.model,
    }).returning();
    return NextResponse.json({ conversation });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

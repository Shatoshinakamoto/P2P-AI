// API route for messages
import { NextResponse } from "next/server";
import { db } from "@/db";
import { messages } from "@/db/schema";

export async function GET() {
  try {
    const allMessages = await db.select().from(messages);
    return NextResponse.json({ messages: allMessages });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [message] = await db.insert(messages).values({
      conversationId: body.conversationId,
      role: body.role,
      content: body.content,
      attachments: body.attachments || [],
      stats: body.stats || null,
    }).returning();
    return NextResponse.json({ message });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

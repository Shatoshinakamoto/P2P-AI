// API route for gateway heartbeat
import { NextResponse } from "next/server";

export async function POST() {
  try {
    return NextResponse.json({ status: "healthy", timestamp: new Date().toISOString() });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

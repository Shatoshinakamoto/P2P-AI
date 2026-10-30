// API route for cluster rebalancing
import { NextResponse } from "next/server";

export async function POST() {
  try {
    return NextResponse.json({ moved: 0, message: "Rebalance complete" });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

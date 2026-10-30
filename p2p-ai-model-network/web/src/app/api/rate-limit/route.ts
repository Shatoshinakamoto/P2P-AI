// API route for rate limit checking and management
import { NextResponse } from "next/server";
import { db } from "@/db";
import { rateLimits, users } from "@/db/schema";
import { eq, sum, and, gte } from "drizzle-orm";

export async function GET(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");

    if (!userId) {
      return NextResponse.json({ error: "userId required" }, { status: 400 });
    }

    const now = new Date();
    const windowStart = new Date(now.getFullYear(), now.getMonth(), now.getDate(), now.getHours(), 0, 0); // Hourly window
    const windowEnd = new Date(windowStart.getTime() + 60 * 60 * 1000);

    // Get current rate limit window usage
    const [current] = await db
      .select({ requestsCount: sum(rateLimits.requestsCount), tokensCount: sum(rateLimits.tokensCount), blockedCount: sum(rateLimits.blockedCount) })
      .from(rateLimits)
      .where(and(eq(rateLimits.userId, parseInt(userId)), gte(rateLimits.windowStart, windowStart)));

    // Get user settings for rate limits
    const [user] = await db.select().from(users).where(eq(users.id, parseInt(userId)));
    const maxRequests = user?.role === "admin" ? 10000 : 60; // Admins get higher limits
    const maxTokens = user?.role === "admin" ? null : 100000;

    const currentRequests = Number(current?.requestsCount || 0);
    const currentTokens = Number(current?.tokensCount || 0);

    return NextResponse.json({
      allowed: currentRequests < maxRequests && (maxTokens === null || currentTokens < maxTokens),
      remaining: maxRequests - currentRequests,
      resetAt: windowEnd.toISOString(),
      limit: maxRequests,
      current: currentRequests,
      tokensRemaining: maxTokens !== null ? Math.max(0, maxTokens - currentTokens) : null,
      tokensLimit: maxTokens,
      tokensCurrent: currentTokens,
      blockedCount: Number(current?.blockedCount || 0),
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const { userId, tokens, blocked } = body;

    if (!userId) {
      return NextResponse.json({ error: "userId required" }, { status: 400 });
    }

    const now = new Date();
    const windowStart = new Date(now.getFullYear(), now.getMonth(), now.getDate(), now.getHours(), 0, 0);
    const windowEnd = new Date(windowStart.getTime() + 60 * 60 * 1000);

    // Upsert rate limit record
    const [existing] = await db
      .select()
      .from(rateLimits)
      .where(and(eq(rateLimits.userId, parseInt(userId)), gte(rateLimits.windowStart, windowStart)))
      .limit(1);

    if (existing) {
      await db.update(rateLimits)
        .set({
          requestsCount: existing.requestsCount + 1,
          tokensCount: existing.tokensCount + (tokens || 0),
          blockedCount: existing.blockedCount + (blocked ? 1 : 0),
        })
        .where(eq(rateLimits.id, existing.id));
    } else {
      await db.insert(rateLimits).values({
        userId: parseInt(userId),
        windowStart,
        windowEnd,
        requestsCount: 1,
        tokensCount: tokens || 0,
        blockedCount: blocked ? 1 : 0,
      });
    }

    return NextResponse.json({ success: true });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

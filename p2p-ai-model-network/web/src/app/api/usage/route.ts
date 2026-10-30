// API route for usage tracking and limits
import { NextResponse } from "next/server";
import { db } from "@/db";
import { usageStats, users, projects, jobs, conversations } from "@/db/schema";
import { eq, sum, count, and, gte, lte, desc } from "drizzle-orm";

export async function GET(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");
    const projectId = searchParams.get("projectId");
    const period = searchParams.get("period") || "month"; // month, week, day

    // Get user usage summary
    if (userId) {
      const now = new Date();
      const monthStart = new Date(now.getFullYear(), now.getMonth(), 1);
      const weekStart = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 7);
      const dayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);

      // Get user settings
      const [user] = await db.select().from(users).where(eq(users.id, parseInt(userId)));
      if (!user) {
        return NextResponse.json({ error: "User not found" }, { status: 404 });
      }

      // Get current month usage
      const monthUsage = await db
        .select({ tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
        .from(usageStats)
        .where(and(eq(usageStats.userId, parseInt(userId)), gte(usageStats.date, monthStart)));

      // Get current week usage
      const weekUsage = await db
        .select({ tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
        .from(usageStats)
        .where(and(eq(usageStats.userId, parseInt(userId)), gte(usageStats.date, weekStart)));

      // Get today usage
      const dayUsage = await db
        .select({ tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
        .from(usageStats)
        .where(and(eq(usageStats.userId, parseInt(userId)), gte(usageStats.date, dayStart)));

      // Get rate limit info (simplified - would normally check a rate limit store)
      const rateLimitInfo = {
        allowed: true,
        remaining: 100,
        resetAt: new Date(Date.now() + 60000).toISOString(),
        limit: 100,
        current: 0,
      };

      return NextResponse.json({
        userId,
        userName: user.name,
        totalTokensOut: Number(monthUsage[0]?.tokensOut || 0),
        totalRequests: Number(monthUsage[0]?.requestsCount || 0),
        totalDurationMs: 0,
        tokensThisMonth: Number(monthUsage[0]?.tokensOut || 0),
        requestsThisMonth: Number(monthUsage[0]?.requestsCount || 0),
        maxTokensPerMonth: null, // Would come from user settings/project
        maxRequestsPerMonth: null,
        tokensRemaining: null,
        requestsRemaining: null,
        isRateLimited: false,
        rateLimitWindow: {
          start: new Date().toISOString(),
          end: new Date(Date.now() + 60000).toISOString(),
          requestsCount: 0,
          tokensCount: 0,
          maxRequests: 100,
          maxTokens: null,
        },
        weeklyUsage: {
          tokensOut: Number(weekUsage[0]?.tokensOut || 0),
          requestsCount: Number(weekUsage[0]?.requestsCount || 0),
        },
        dailyUsage: {
          tokensOut: Number(dayUsage[0]?.tokensOut || 0),
          requestsCount: Number(dayUsage[0]?.requestsCount || 0),
        },
      });
    }

    // Admin: get all usage stats
    const allUsage = await db.select().from(usageStats).orderBy(desc(usageStats.date)).limit(100);
    return NextResponse.json({ usage: allUsage });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [usage] = await db.insert(usageStats).values({
      userId: body.userId,
      projectId: body.projectId || null,
      tokensIn: body.tokensIn || 0,
      tokensOut: body.tokensOut || 0,
      requestsCount: body.requestsCount || 1,
      durationMs: body.durationMs || 0,
    }).returning();

    return NextResponse.json({ usage });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

// Check if user can make a request (rate limiting + usage caps)
export async function CHECK(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");
    const projectId = searchParams.get("projectId");
    const estimatedTokens = parseInt(searchParams.get("estimatedTokens") || "0");

    if (!userId) {
      return NextResponse.json({ error: "userId required" }, { status: 400 });
    }

    const [user] = await db.select().from(users).where(eq(users.id, parseInt(userId)));
    if (!user) {
      return NextResponse.json({ error: "User not found" }, { status: 404 });
    }

    // Admins have unrestricted access
    if (user.role === "admin") {
      return NextResponse.json({
        allowed: true,
        reason: "admin_unrestricted",
        remaining: null,
        resetAt: null,
      });
    }

    // Check monthly usage caps
    const now = new Date();
    const monthStart = new Date(now.getFullYear(), now.getMonth(), 1);

    // Get user's projects to find applicable limits
    const userProjects = await db
      .select({ projectId: projects.id, maxTokensPerMonth: projects.maxTokensPerMonth, maxRequestsPerMonth: projects.maxRequestsPerMonth })
      .from(projects)
      .innerJoin(/* projectMembers */ users, eq(users.id, parseInt(userId)))
      .where(eq(users.id, parseInt(userId)));

    // Get current month usage
    const monthUsage = await db
      .select({ tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
      .from(usageStats)
      .where(and(eq(usageStats.userId, parseInt(userId)), gte(usageStats.date, monthStart)));

    const tokensUsed = Number(monthUsage[0]?.tokensOut || 0);
    const requestsUsed = Number(monthUsage[0]?.requestsCount || 0);

    // Determine limits from project or user defaults
    // For simplicity, use the most restrictive project limit
    let maxTokens = null;
    let maxRequests = null;

    // In a real implementation, we'd check the specific project the user is requesting for
    // For now, check if user has any project with limits
    const projectLimits = await db
      .select({ maxTokensPerMonth: projects.maxTokensPerMonth, maxRequestsPerMonth: projects.maxRequestsPerMonth })
      .from(projects)
      .innerJoin(/* projectMembers */ users, eq(users.id, parseInt(userId)))
      .where(eq(users.id, parseInt(userId)));

    if (projectLimits.length > 0) {
      const tokenLimits = projectLimits.filter((p) => p.maxTokensPerMonth !== null).map((p) => p.maxTokensPerMonth!);
      const requestLimits = projectLimits.filter((p) => p.maxRequestsPerMonth !== null).map((p) => p.maxRequestsPerMonth!);
      if (tokenLimits.length > 0) maxTokens = Math.min(...tokenLimits);
      if (requestLimits.length > 0) maxRequests = Math.min(...requestLimits);
    }

    // Check if user would exceed limits
    let allowed = true;
    let reason = null;

    if (maxTokens !== null && tokensUsed + estimatedTokens > maxTokens) {
      allowed = false;
      reason = "monthly_token_limit_exceeded";
    }

    if (maxRequests !== null && requestsUsed + 1 > maxRequests) {
      allowed = false;
      reason = "monthly_request_limit_exceeded";
    }

    return NextResponse.json({
      allowed,
      reason,
      remaining: maxTokens !== null ? Math.max(0, maxTokens - tokensUsed - estimatedTokens) : null,
      requestsRemaining: maxRequests !== null ? Math.max(0, maxRequests - requestsUsed - 1) : null,
      resetAt: new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString(),
      currentUsage: {
        tokensOut: tokensUsed,
        requestsCount: requestsUsed,
      },
      limits: {
        maxTokensPerMonth: maxTokens,
        maxRequestsPerMonth: maxRequests,
      },
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

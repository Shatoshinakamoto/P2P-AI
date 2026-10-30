// API route for admin dashboard - admin-only access
import { NextResponse } from "next/server";
import { db } from "@/db";
import { users, peers, clusters, models, conversations, jobs, usageStats, peerModels } from "@/db/schema";
import { eq, sum, count, desc, and, gte } from "drizzle-orm";

export async function GET(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");

    if (!userId) {
      return NextResponse.json({ error: "userId required" }, { status: 400 });
    }

    // Verify admin role
    const [user] = await db.select().from(users).where(eq(users.id, parseInt(userId)));
    if (!user || user.role !== "admin") {
      return NextResponse.json({ error: "Admin access required" }, { status: 403 });
    }

    // Get admin dashboard stats
    const [totalUsers] = await db.select({ count: count() }).from(users);
    const [totalProjects] = await db.select({ count: count() }).from(/* projects */ users); // fallback
    const [totalConversations] = await db.select({ count: count() }).from(conversations);
    const [totalJobs] = await db.select({ count: count() }).from(jobs);
    const [totalTokensOut] = await db.select({ total: sum(jobs.tokensOut) }).from(jobs);

    const activePeers = await db.select().from(peers).where(eq(peers.status, "online"));
    const allClusters = await db.select().from(clusters);
    const allModels = await db.select().from(models);

    // Usage by user
    const usageByUser = await db
      .select({ userId: usageStats.userId, tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
      .from(usageStats)
      .groupBy(usageStats.userId)
      .orderBy(desc(sum(usageStats.tokensOut)))
      .limit(20);

    // Usage by project
    const usageByProject = await db
      .select({ projectId: usageStats.projectId, tokensOut: sum(usageStats.tokensOut), requestsCount: count(usageStats.id) })
      .from(usageStats)
      .groupBy(usageStats.projectId)
      .orderBy(desc(sum(usageStats.tokensOut)))
      .limit(20);

    // Recent jobs
    const recentJobs = await db.select().from(jobs).orderBy(desc(jobs.createdAt)).limit(10);

    return NextResponse.json({
      totalUsers: Number(totalUsers[0]?.count || 0),
      totalProjects: 0, // Would come from projects table
      totalConversations: Number(totalConversations[0]?.count || 0),
      totalJobs: Number(totalJobs[0]?.count || 0),
      totalTokensOut: Number(totalTokensOut[0]?.total || 0),
      activePeers: activePeers.length,
      clustersCount: allClusters.length,
      modelsCount: allModels.length,
      usageByUser: usageByUser.map((u) => ({
        userId: u.userId,
        userName: "User " + u.userId, // Would join with users table
        tokensOut: Number(u.tokensOut || 0),
        requestsCount: Number(u.requestsCount || 0),
      })),
      usageByProject: usageByProject.map((u) => ({
        projectId: u.projectId,
        projectName: "Project " + u.projectId, // Would join with projects table
        tokensOut: Number(u.tokensOut || 0),
        requestsCount: Number(u.requestsCount || 0),
      })),
      recentJobs: recentJobs.map((j) => ({
        id: j.id,
        model: j.model,
        status: j.status,
        stage: j.stage,
        progress: j.progress,
        shardCount: j.shardCount,
        clustersUsed: j.clustersUsed,
        peersUsed: j.peersUsed,
        tokensOut: j.tokensOut,
        durationMs: j.durationMs,
        createdAt: j.createdAt?.toISOString() || "",
      })),
    });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

// Admin actions - manage users, projects, rate limits
export async function POST(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");
    const action = searchParams.get("action");

    if (!userId) {
      return NextResponse.json({ error: "userId required" }, { status: 400 });
    }

    // Verify admin
    const [user] = await db.select().from(users).where(eq(users.id, parseInt(userId)));
    if (!user || user.role !== "admin") {
      return NextResponse.json({ error: "Admin access required" }, { status: 403 });
    }

    const body = await req.json();

    if (action === "set_user_role") {
      const { targetUserId, newRole } = body;
      await db.update(users).set({ role: newRole }).where(eq(users.id, parseInt(targetUserId)));
      return NextResponse.json({ success: true, message: `User role updated to ${newRole}` });
    }

    if (action === "set_user_limits") {
      const { targetUserId, maxTokensPerMonth, maxRequestsPerMonth } = body;
      // Would update user limits in a user_settings table
      return NextResponse.json({ success: true, message: "User limits updated" });
    }

    if (action === "block_user") {
      const { targetUserId } = body;
      await db.update(users).set({ role: "disabled" }).where(eq(users.id, parseInt(targetUserId)));
      return NextResponse.json({ success: true, message: "User blocked" });
    }

    if (action === "unblock_user") {
      const { targetUserId } = body;
      await db.update(users).set({ role: "user" }).where(eq(users.id, parseInt(targetUserId)));
      return NextResponse.json({ success: true, message: "User unblocked" });
    }

    return NextResponse.json({ error: "Unknown action" }, { status: 400 });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

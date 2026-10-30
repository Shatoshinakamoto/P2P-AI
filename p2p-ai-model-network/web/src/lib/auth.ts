// Authentication helpers for the P2P Network GPU web frontend
import { cookies } from "next/headers";

export async function getCurrentUser(): Promise<{ id: string; email: string; name: string; role: string } | null> {
  try {
    const cookieStore = await cookies();
    const session = cookieStore.get("p2p-session");
    if (!session) return null;
    return JSON.parse(session.value);
  } catch {
    return null;
  }
}

export async function isAdmin(userId: string): Promise<boolean> {
  const user = await getCurrentUser();
  return user?.role === "admin";
}

export async function getUserUsageLimits(userId: string) {
  // In production, this would fetch from the database
  // For demo, return default limits
  return {
    maxTokensPerMonth: null, // null = unlimited
    maxRequestsPerMonth: null,
    maxConcurrentRequests: 5,
    tokensUsed: 0,
    requestsUsed: 0,
    tokensRemaining: null,
    requestsRemaining: null,
    isRateLimited: false,
  };
}

export async function checkRateLimit(userId: string, estimatedTokens: number = 0) {
  try {
    const res = await fetch(`/api/rate-limit?userId=${userId}&estimatedTokens=${estimatedTokens}`);
    if (!res.ok) return { allowed: false, reason: "rate_limit_check_failed" };
    return await res.json();
  } catch {
    return { allowed: true, reason: "rate_limit_unavailable" }; // Fail open
  }
}

export async function recordUsage(userId: string, projectId: string | null, tokensIn: number, tokensOut: number, durationMs: number) {
  try {
    await fetch("/api/usage", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ userId, projectId, tokensIn, tokensOut, requestsCount: 1, durationMs }),
    });
  } catch {
    // Usage tracking failure should not block the user
  }
}

export async function checkUsageLimits(userId: string, projectId: string | null, estimatedTokens: number = 0) {
  try {
    const res = await fetch(`/api/usage/check?userId=${userId}&projectId=${projectId || ""}&estimatedTokens=${estimatedTokens}`);
    if (!res.ok) return { allowed: true, reason: "limit_check_unavailable" }; // Fail open
    return await res.json();
  } catch {
    return { allowed: true, reason: "limit_check_unavailable" };
  }
}

export async function getSupplyInfo(userId: string) {
  try {
    const res = await fetch(`/api/supply?userId=${userId}`);
    if (!res.ok) return { canSupply: false, currentPeers: 0, maxPeers: 0, suppliesCompute: false };
    return await res.json();
  } catch {
    return { canSupply: false, currentPeers: 0, maxPeers: 0, suppliesCompute: false };
  }
}

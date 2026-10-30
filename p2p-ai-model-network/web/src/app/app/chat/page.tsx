"use client";

import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/auth";
import { getConversation, getConversationSummaries, getModelViews } from "@/lib/queries";
import { ChatClient } from "@/components/chat-client";
import type { ProjectRow } from "@/lib/types";

export const dynamic = "force-dynamic";

export default async function ChatPage({ searchParams }: { searchParams: Promise<{ id?: string; model?: string }> }) {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  const { id, model } = await searchParams;

  const [summaries, modelViews, active] = await Promise.all([
    getConversationSummaries(user.id),
    getModelViews(),
    id ? getConversation(user.id, id) : Promise.resolve(null),
  ]);
  const available = modelViews.filter((m) => m.availablePeers > 0);
  const preferred = [model, active?.conversation.model].find((tag) => tag && available.some((m) => m.tag === tag));

  // Get user's projects (demo data)
  const projects: ProjectRow[] = [
    { id: "proj_1", name: "Default Project", description: "Default project for general inquiries", ownerId: user.id, ownerName: user.name, isPublic: true, maxTokensPerMonth: null, maxRequestsPerMonth: null, maxConcurrentRequests: 5, allowedModels: null, createdAt: new Date().toISOString(), updatedAt: new Date().toISOString(), memberCount: 1 },
    { id: "proj_2", name: "Research Project", description: "Research and development project", ownerId: user.id, ownerName: user.name, isPublic: false, maxTokensPerMonth: 1000000, maxRequestsPerMonth: 10000, maxConcurrentRequests: 10, allowedModels: ["llama3.1:8b", "llama3.1:70b", "qwen2.5:32b"], createdAt: new Date().toISOString(), updatedAt: new Date().toISOString(), memberCount: 1 },
  ];

  return (
    <ChatClient
      key={active?.conversation.id ?? "new"}
      conversations={summaries}
      models={available}
      initialModel={preferred ?? available[0]?.tag ?? ""}
      active={active}
      user={user}
      projects={projects}
    />
  );
}

"use client";
import { useApi } from "@/lib/client";
import type { LimitsView } from "@/lib/types";

export type UsageData = {
  limits: LimitsView;
  totals: { requests: number; prompt: number; completion: number; weighted: number };
  daily: { day: string; weighted: number; requests: number }[];
  byModel: { model: string; weighted: number; requests: number }[];
};

export const useUsage = (scope: "me" | "all" = "me") => useApi<UsageData>(`/api/usage?scope=${scope}`);

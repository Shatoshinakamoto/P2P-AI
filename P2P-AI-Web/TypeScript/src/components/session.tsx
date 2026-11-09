"use client";
import { createContext, useContext } from "react";
import type { Me } from "@/lib/client";

export const MeContext = createContext<{ me: Me; refresh: () => Promise<void> } | null>(null);
export function useMe() {
  const c = useContext(MeContext);
  if (!c) throw new Error("useMe outside shell");
  return c;
}

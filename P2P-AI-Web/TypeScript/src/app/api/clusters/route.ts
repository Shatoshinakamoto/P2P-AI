import { authed, json } from "@/lib/http";
import { listClusters } from "@/lib/network";

export const GET = authed(async () => json({ clusters: listClusters() }), { role: "admin" });

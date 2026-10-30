import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/auth";
import { getSettings } from "@/lib/network";
import { getClusterViews, getPeerViews } from "@/lib/queries";
import { ClustersManager } from "@/components/clusters-manager";

export const dynamic = "force-dynamic";

export default async function ClustersPage() {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  if (user.role !== "admin") redirect("/dashboard");

  const [clusters, peers, settings] = await Promise.all([getClusterViews(), getPeerViews(), getSettings()]);
  const unassigned = peers.filter((p) => !p.clusterId && p.adminStatus === "active").map((p) => p.name);

  return <ClustersManager clusters={clusters} settings={settings} unassigned={unassigned} />;
}

import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/auth";
import { getSettings } from "@/lib/network";
import { getModelViews, getPeerViews } from "@/lib/queries";
import { PeersManager } from "@/components/peers-manager";

export const dynamic = "force-dynamic";

export default async function PeersPage() {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  if (user.role !== "admin") redirect("/dashboard");

  const [peers, models, settings] = await Promise.all([getPeerViews(), getModelViews(), getSettings()]);
  return <PeersManager peers={peers} models={models} heavyMin={settings.heavyClusterMinVramGb} />;
}

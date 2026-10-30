import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/auth";
import { getModelViews } from "@/lib/queries";
import { ModelsManager } from "@/components/models-manager";

export const dynamic = "force-dynamic";

export default async function ModelsPage() {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  const models = await getModelViews();
  return <ModelsManager models={models} isAdmin={user.role === "admin"} />;
}

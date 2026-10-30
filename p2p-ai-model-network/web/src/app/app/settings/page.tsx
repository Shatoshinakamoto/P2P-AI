import { redirect } from "next/navigation";
import { getCurrentUser } from "@/lib/auth";
import { getApiKeyViews } from "@/lib/queries";
import { SettingsManager } from "@/components/settings-manager";

export const dynamic = "force-dynamic";

export default async function SettingsPage() {
  const user = await getCurrentUser();
  if (!user) redirect("/login");
  const keys = await getApiKeyViews(user.id);
  return <SettingsManager user={user} keys={keys} />;
}

// GET /api/auth/account - whether "Sign in with a P2P-AI account" is offered here, and the account service's host
// for the button text (ADR-030 A3, src/lib/universal-accounts.ts).
// SECURITY: public and read-only; it names only the configured host, never a key or a path (CWE-200).
import { json, open } from "@/lib/http";
import { accountsConfig, accountsEnabled } from "@/lib/universal-accounts";

export const GET = open(async () => {
  const cfg = accountsEnabled() ? accountsConfig() : null;
  return json({ enabled: cfg !== null, host: cfg ? new URL(cfg.home).host : null });
});

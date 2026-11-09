// File: decentralized/gateway/src/config.ts
// Purpose: settings of the decentralized layer (DGW_*), kept apart from the base gateway's GATEWAY_* settings so the
//   base gateway's config and the conformance suite are not touched. Everything here is off by default.
// Inputs: environment (operator). Output: a validated DecentralizedConfig. Fails closed: any bad value is a ConfigError.
// Security controls: allow-listed values (CWE-20), https-only public URLs checked with the protocol library's endpoint
//   rules (CWE-918), directory count cap, secrets only in files (CWE-526).
import { validateEndpoint } from "p2p-decentralized-protocol";
import { AllowList } from "./allow.js";

export class DConfigError extends Error {}

export interface DecentralizedConfig {
  /** DGW_DISCOVERY_ADVERTISE: off (default) or on. */
  advertise: boolean;
  directories: string[];
  keyFile: string;
  publicUrl: string;
  attachUrl: string;
  region: string;
  termsUrl: string;
  contact: string;
  intervalSec: number;
  /** DGW_PROJECTS_DIR: data folder for projects, files and memory. Empty = projects off (404). Independent of discovery. */
  projectsDir: string;
  /** DGW_PEER_DIRECTORIES: directories read for the admin overview of other gateways. Empty = no peer view. */
  peerDirectories: string[];
  /** DGW_WEB_DIR: folder with the built web app (decentralized/web/dist). Empty = the gateway serves no web pages. */
  webDir: string;
  /** DGW_ADMIN_ALLOW: extra IPs/CIDRs (besides loopback) that may reach the operator routes of this layer. */
  adminAllow: string[];
}

export const defaultDConfig = (): DecentralizedConfig => ({ advertise: false, directories: [], keyFile: "", publicUrl: "", attachUrl: "",
  region: "", termsUrl: "", contact: "", intervalSec: 600, projectsDir: "", peerDirectories: [], webDir: "", adminAllow: [] });

/** Reads DGW_* from env. @throws DConfigError. `allowPrivate` is for tests only and never comes from the environment. */
export function dConfigFromEnv(env: Record<string, string | undefined> = process.env, allowPrivate = false): DecentralizedConfig {
  const g = (k: string): string => (env["DGW_" + k] ?? "").trim();
  const c = defaultDConfig();
  const mode = (g("DISCOVERY_ADVERTISE") || "off").toLowerCase();
  if (mode !== "off" && mode !== "on") throw new DConfigError("DGW_DISCOVERY_ADVERTISE must be off or on");
  c.advertise = mode === "on";
  c.projectsDir = g("PROJECTS_DIR"); c.webDir = g("WEB_DIR");
  c.adminAllow = g("ADMIN_ALLOW").split(",").map((x) => x.trim()).filter(Boolean);
  try { new AllowList(c.adminAllow); } catch (e) { throw new DConfigError((e as Error).message); }
  c.peerDirectories = g("PEER_DIRECTORIES").split(",").map((x) => x.trim()).filter(Boolean);
  if (c.peerDirectories.length > 8) throw new DConfigError("DGW_PEER_DIRECTORIES must list at most 8 https URLs");
  for (const d of c.peerDirectories) if (validateEndpoint(d, allowPrivate) === null) throw new DConfigError("DGW_PEER_DIRECTORIES entries must be public https URLs");
  if (!c.advertise) return c;
  c.directories = g("DISCOVERY_DIRECTORIES").split(",").map((s) => s.trim()).filter(Boolean);
  if (c.directories.length < 1 || c.directories.length > 8) throw new DConfigError("DGW_DISCOVERY_DIRECTORIES must list 1-8 https URLs");
  for (const d of c.directories) if (validateEndpoint(d, allowPrivate) === null) throw new DConfigError("DGW_DISCOVERY_DIRECTORIES entries must be public https URLs");
  c.keyFile = g("DISCOVERY_KEY_FILE");
  if (!c.keyFile) throw new DConfigError("DGW_DISCOVERY_KEY_FILE is required (created owner-only on first start)");
  c.publicUrl = g("DISCOVERY_PUBLIC_URL"); c.attachUrl = g("DISCOVERY_ATTACH_URL") || c.publicUrl;
  for (const [n, u] of [["DGW_DISCOVERY_PUBLIC_URL", c.publicUrl], ["DGW_DISCOVERY_ATTACH_URL", c.attachUrl]] as const)
    if (validateEndpoint(u, allowPrivate) === null) throw new DConfigError(n + " must be a public https URL");
  c.region = g("DISCOVERY_REGION"); c.termsUrl = g("DISCOVERY_TERMS_URL"); c.contact = g("DISCOVERY_CONTACT");
  if (g("DISCOVERY_ENROLLMENT") && g("DISCOVERY_ENROLLMENT") !== "closed") throw new DConfigError("this gateway enrolls nodes with a token only: DGW_DISCOVERY_ENROLLMENT must be closed");
  const n = Number(g("DISCOVERY_INTERVAL_SEC") || 600);
  if (!Number.isInteger(n) || n < 60 || n > 1800) throw new DConfigError("DGW_DISCOVERY_INTERVAL_SEC must be 60-1800");
  c.intervalSec = n;
  return c;
}

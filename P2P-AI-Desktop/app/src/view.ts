/**
 * view.ts -- the React shell's pure logic (no DOM, no React), so it runs under `node --test` like model.ts.
 *
 * Purpose: which pages the sidebar offers for each role, which page is shown after a role change, how the theme
 * preference is read and resolved, and how a setup or Docker result is turned into one line of text.
 * Trust boundary: the stored theme preference comes from the webview's localStorage, which another page cannot write
 * (the app loads no remote content), but it is still read through an allow-list so a damaged value cannot reach the
 * DOM as anything but "light", "dark" or "system" (CWE-20).
 * Security: nothing here builds HTML; the views render every value as React text (CWE-79, ASVS V5.3.3).
 */

/** What this computer does: the sidebar switch, the same values as setup.sh --role. */
export type Role = "node" | "both" | "gateway";
export const ROLES: readonly Role[] = ["node", "both", "gateway"];

/** Every page in the sidebar. `built` is false for pages the plan adds in phase R2 and later. */
export type PageId =
  | "home" | "activity" | "files" | "models" | "nodes" | "keys" | "network" | "security" | "containers" | "setup" | "settings";

export interface PageDef {
  id: PageId;
  label: string;
  /** Shown only where a gateway runs (roles both and gateway). */
  gatewayOnly: boolean;
  /** In the sidebar's bottom group (Setup, Settings). */
  bottom: boolean;
  /** False: a planned page, shown with what it will hold (docs/restructure/desktop-visibility-and-redesign.md). */
  built: boolean;
  /** One sentence under the page title. */
  sub: string;
}

export const PAGES: readonly PageDef[] = [
  { id: "home", label: "Home", gatewayOnly: false, bottom: false, built: true, sub: "This computer, Docker and Ollama, and what is running now." },
  { id: "activity", label: "Activity", gatewayOnly: false, bottom: false, built: false, sub: "Everything the gateway asked of this computer, or every job and admin event, newest first." },
  { id: "files", label: "Files and history", gatewayOnly: false, bottom: false, built: false, sub: "A git-style timeline of every file created, changed, moved or deleted in each project, with diffs." },
  { id: "models", label: "Models", gatewayOnly: false, bottom: false, built: false, sub: "Models loaded, size against your disk limit, pulls in progress and digest checks." },
  { id: "nodes", label: "Nodes and join files", gatewayOnly: true, bottom: false, built: true, sub: "Invite volunteers, then approve or revoke the nodes that attach." },
  { id: "keys", label: "API keys for people", gatewayOnly: true, bottom: false, built: true, sub: "Keys for the people who send prompts to your gateway." },
  { id: "network", label: "Network", gatewayOnly: false, bottom: false, built: false, sub: "The gateway this computer is joined to, the federation map, and later the direct or relay path of each node." },
  { id: "security", label: "Security", gatewayOnly: false, bottom: false, built: false, sub: "Isolation checks, refused outgoing requests, the audit log and security events." },
  { id: "containers", label: "Containers and logs", gatewayOnly: false, bottom: false, built: false, sub: "Every container of this setup with its state, health and image digest, and searchable logs." },
  { id: "setup", label: "Setup", gatewayOnly: false, bottom: true, built: true, sub: "Folder, join file, choices, Set up, Start, Stop, Status and the live log." },
  { id: "settings", label: "Settings", gatewayOnly: false, bottom: true, built: true, sub: "How the app looks." },
];

/** The pages the sidebar shows for a role, in order. */
export function pagesFor(role: Role): PageDef[] {
  return PAGES.filter((p) => role !== "node" || !p.gatewayOnly);
}

/** The page to show after a role change: the same page when the role still has it, otherwise Home. */
export function resolvePage(role: Role, page: PageId): PageId {
  return pagesFor(role).some((p) => p.id === page) ? page : "home";
}

/** The page's definition (every PageId has one). */
export function pageDef(id: PageId): PageDef {
  return PAGES.find((p) => p.id === id) ?? PAGES[0];
}

/** Theme preference: follow the system, or fixed light or dark. */
export type ThemePref = "system" | "light" | "dark";
export const THEME_KEY = "p2p-ai.theme";

/**
 * Reads the stored theme preference.
 * @param raw the stored text, or null when nothing is stored or storage is unavailable
 * @returns the preference; anything outside the allow-list is "system"
 * Security: allow-list only (CWE-20); the value only ever picks one of three CSS attribute values.
 */
export function readThemePref(raw: string | null): ThemePref {
  return raw === "light" || raw === "dark" || raw === "system" ? raw : "system";
}

/** The theme in effect for a preference and the system's current setting. */
export function resolveTheme(pref: ThemePref, systemDark: boolean): "light" | "dark" {
  return pref === "system" ? (systemDark ? "dark" : "light") : pref;
}

/** What the Rust commands run_setup, compose and status return. */
export interface RunResult { code: number | null; output: string }

/**
 * The text shown for a setup or Docker result, as the first view showed it.
 * An empty `docker compose ps` with exit 0 means nothing of this setup exists yet; say so instead of a bare exit code.
 */
export function runText(r: RunResult): string {
  const text = r.output.trim() === "" && r.code === 0 ? "Nothing of this setup is running yet." : r.output;
  return `${text}\n(exit code ${r.code ?? "none"})`;
}

/** The state text of one attached node, as the first view showed it. */
export function nodeState(approved: boolean | null, routed: boolean): string {
  if (approved === null) return "approval off";
  if (!approved) return "waiting for you";
  return routed ? "approved, working" : "approved";
}

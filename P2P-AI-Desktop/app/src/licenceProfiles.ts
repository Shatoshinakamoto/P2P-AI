/**
 * licenceProfiles.ts -- the desktop's per-project licence store (LIC plan §9, "desktop per-project licence store").
 *
 * Purpose: remember, per project (a named profile), the licences the person accepts AND the licence detected
 * from that project's files, so reopening the project's profile shows both and the panel can list every saved
 * project to switch between. Used by components/LicencePanel.tsx; pure functions over a Storage-like object so
 * they are unit-tested without a browser (tests/licence-profiles.test.ts).
 *
 * Inputs / trust boundary: values read back from the webview's localStorage, which any script in the same
 * origin (or a person with the profile folder) can change, so every read is treated as untrusted and
 * re-validated; profile names typed by the person.
 * Outputs: validated StoredProfile records and a sorted, bounded list of profile names.
 *
 * Security:
 *   - CWE-20: only registry ids / flags / uses from the compiled-in mirror (licence.ts) survive a read; the
 *     project licence must be a registry id or "unknown"; evidence lines are bounded in count and length and
 *     stripped of control characters (CWE-117 / CWE-116 when shown).
 *   - CWE-200 / CWE-922 / NIST SC-28: nothing secret is stored: choices, a licence id and "file: declared -> id"
 *     evidence lines that name files only (licenceDetect.ts keeps no paths).
 *   - CWE-400 / CWE-770: at most MAX_PROFILES names are listed, 32 entries per list, 8 evidence lines.
 *   - Fail closed: an unreadable or corrupt record reads as "no record" and the panel falls back to its defaults.
 *   - The gateway stays the enforcer (NIST AC-3); this store never grants access.
 * Dependencies: none (licence.ts mirror only).
 */
import { LICENCE_FLAGS, LICENCE_USES, LICENCES, type UnknownPolicy } from "./licence.ts";

/** localStorage key prefix of one profile record. */
export const STORE_PREFIX = "p2p-ai.licence-profile.";
/** Most profile names listed (CWE-770). */
export const MAX_PROFILES = 64;
/** Most evidence lines kept with a detected project licence, and their longest length. */
export const MAX_EVIDENCE = 8;
export const MAX_EVIDENCE_CHARS = 200;

/** The project's detected licence as stored with its profile. */
export interface StoredProjectLicence {
  /** Registry id or "unknown". */
  id: string;
  /** Two sources disagreed. */
  conflict: boolean;
  /** "file: declared -> id" lines (file names only). */
  evidence: string[];
  /** When it was detected (Unix ms). */
  at: number;
}

/** Shape persisted per profile (choices and the detected project licence; no secrets). */
export interface StoredProfile {
  accepted: string[];
  required: string[];
  deny_use: string[];
  unknown: UnknownPolicy;
  on_unresolved: UnknownPolicy;
  project_licence?: StoredProjectLicence;
}

/** The parts of the Storage interface this module uses (localStorage, or a test double). */
export interface StorageLike {
  readonly length: number;
  key(index: number): string | null;
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/**
 * Normalises a typed profile name into a safe key segment.
 * @param name - the person's text (any).
 * @returns 1..64 characters of [a-z0-9._-]; "default" when nothing is left.
 * Security (CWE-20/CWE-116): no control characters, separators or path-like content reach the key.
 */
export function safeKey(name: string): string {
  const k = name.trim().toLowerCase().replace(/[^a-z0-9._-]+/g, "-").slice(0, 64);
  return k || "default";
}

const knownIds = () => new Set(LICENCES.filter((l) => !l.sentinel).map((l) => l.id));

function pick(arr: unknown, known: Set<string>): string[] {
  return Array.isArray(arr)
    ? Array.from(new Set(arr.filter((x): x is string => typeof x === "string" && known.has(x)))).slice(0, 32)
    : [];
}

function policy(x: unknown): UnknownPolicy {
  return x === "ask" || x === "stop" || x === "allow-this-request" ? x : "ask";
}

/** Validates a stored project licence; undefined when absent or malformed (CWE-20). */
function parseProjectLicence(x: unknown): StoredProjectLicence | undefined {
  if (!x || typeof x !== "object") return undefined;
  const v = x as Record<string, unknown>;
  const id = typeof v.id === "string" ? v.id : "";
  if (id !== "unknown" && !knownIds().has(id)) return undefined;
  const at = typeof v.at === "number" && Number.isFinite(v.at) && v.at > 0 ? v.at : 0;
  const evidence = Array.isArray(v.evidence)
    ? v.evidence
        .filter((e): e is string => typeof e === "string")
        .slice(0, MAX_EVIDENCE)
        // SECURITY (CWE-117/CWE-116): control characters removed, length bounded before display.
        .map((e) => e.replace(/[\u0000-\u001f\u007f]/g, " ").slice(0, MAX_EVIDENCE_CHARS))
    : [];
  return { id, conflict: v.conflict === true, evidence, at };
}

/**
 * Parses one stored profile record.
 * @param raw - the stored JSON text, or null.
 * @returns the validated record, or null when there is none or it cannot be read (fail closed to defaults).
 */
export function parseStoredProfile(raw: string | null): StoredProfile | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as Record<string, unknown>;
    if (!v || typeof v !== "object" || Array.isArray(v)) return null;
    const out: StoredProfile = {
      accepted: pick(v.accepted, knownIds()),
      required: pick(v.required, new Set(LICENCE_FLAGS as readonly string[])),
      deny_use: pick(v.deny_use, new Set(LICENCE_USES as readonly string[])),
      unknown: policy(v.unknown),
      on_unresolved: policy(v.on_unresolved),
    };
    const pl = parseProjectLicence(v.project_licence);
    if (pl) out.project_licence = pl;
    return out;
  } catch {
    return null;
  }
}

/** Reads a profile by its (already safe) key; null when missing, corrupt or storage is unavailable. */
export function readProfile(store: StorageLike, key: string): StoredProfile | null {
  try {
    return parseStoredProfile(store.getItem(STORE_PREFIX + key));
  } catch {
    return null;
  }
}

/** Writes a profile; storage errors (full, disabled) are ignored: the panel still works without persistence. */
export function writeProfile(store: StorageLike, key: string, p: StoredProfile): void {
  try {
    store.setItem(STORE_PREFIX + key, JSON.stringify(p));
  } catch {
    /* not persisted */
  }
}

/**
 * Lists the saved profile names (projects), sorted, at most MAX_PROFILES.
 * Security: only names that are already safe keys are returned, so a planted key cannot inject markup or
 * separators into the picker (CWE-20/CWE-116); the scan is bounded (CWE-400).
 */
export function listProfiles(store: StorageLike): string[] {
  const out = new Set<string>();
  try {
    const n = Math.min(store.length, 4096);
    for (let i = 0; i < n && out.size < MAX_PROFILES; i++) {
      const k = store.key(i);
      if (!k || !k.startsWith(STORE_PREFIX)) continue;
      const name = k.slice(STORE_PREFIX.length);
      if (name && safeKey(name) === name) out.add(name);
    }
  } catch {
    /* storage unavailable: no list */
  }
  return [...out].sort();
}

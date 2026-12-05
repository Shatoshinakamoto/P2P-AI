/**
 * components/LicencePanel.tsx -- checkbox-style licence acceptance panel (ADR-046/047, brainstorm page 12).
 *
 * Purpose: let an operator choose which model licences they accept, by property (checkboxes), and produce
 * the flow-file `licence` block the gateway enforces. This is the PRODUCER; the Go gateway is the ENFORCER
 * (fail-closed, narrow-only, NIST AC-3/AC-6/CM-7).
 *
 * Trust boundary: rendered in the desktop webview. The only output is a JSON `licence` block copied by the
 * operator (or handed to a caller). No secret, no command, no path is built from user text. The selected ids
 * come from the compiled-in registry mirror (licence.ts), never from free-form input (CWE-20).
 * Security:
 *   - CWE-863 / NIST AC-3: this panel cannot grant access; the gateway re-validates and applies the block
 *     as a server-side filter (licence_denied/conflict/unknown/no_licence_compatible).
 *   - NIST CM-7: only known registry ids/flags/uses are selectable; unknown is a deliberate opt-in.
 *   - CWE-209: the panel shows only the static registry descriptions and the operator's own selection.
 *   - CWE-922 / NIST SC-28 (local): the optional per-project store keeps ONLY the operator's
 *     licence-selection choices (no secrets, no tokens, no paths beyond the caller-supplied key)
 *     in localStorage, so the selection survives a reload. The gateway remains the enforcement point.
 *   - Project detection (LIC-8, licenceDetect.ts): the operator may pick their project's LICENSE /
 *     package.json / Cargo.toml / pyproject.toml; the files are read in the webview only (never
 *     uploaded, 256 KiB cap), and the suggested ids are shown for review before they replace the
 *     accepted set. An unknown or conflicting project licence suggests nothing (CWE-20).
 *   - No dependency added.
 */
import { useEffect, useMemo, useState } from "react";
import { Button, Panel } from "./ui/index.tsx";
import {
  buildLicenceBlock,
  formatLicenceBlock,
  LICENCE_FLAGS,
  LICENCE_USES,
  LICENCES,
  type LicenceBlock,
  type UnknownPolicy,
} from "../licence.ts";
import { detectProjectLicence, readPickedFiles, type ProjectLicence } from "../licenceDetect.ts";

function toggle(list: string[], v: string): string[] {
  return list.includes(v) ? list.filter((x) => x !== v) : [...list, v];
}

/** A small checkbox row with a plain-language label. */
function Row({
  checked,
  onChange,
  label,
  hint,
  tone,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
  hint: string;
  tone?: "ok" | "warn" | "muted";
}) {
  return (
    <label className="flex cursor-pointer items-start gap-2 py-1 text-[13px]">
      <input type="checkbox" className="mt-0.5" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span>
        <span className={tone === "warn" ? "text-amber-700 dark:text-amber-300" : tone === "muted" ? "text-muted" : "text-fg"}>
          {label}
        </span>
        <span className="ml-1 text-xs text-muted">— {hint}</span>
      </span>
    </label>
  );
}

const UNKNOWN_OPTIONS: { value: UnknownPolicy; label: string; hint: string }[] = [
  { value: "ask", label: "Ask / stop (recommended)", hint: "fail closed: unresolved licence is refused until you decide" },
  { value: "stop", label: "Stop", hint: "always refuse an unresolved licence" },
  {
    value: "allow-this-request",
    label: "Allow this request only",
    hint: "narrow, explicit exception (recorded) — not for projects that require a named licence",
  },
];

/** Shape persisted per profile (operator choices only; no secrets). */
type StoredProfile = {
  accepted: string[];
  required: string[];
  deny_use: string[];
  unknown: UnknownPolicy;
  on_unresolved: UnknownPolicy;
};

const STORE_PREFIX = "p2p-ai.licence-profile.";
const DEFAULT_ACCEPTED = ["apache-2.0", "mit", "bsd-3-clause", "cc0-1.0", "cc-by-4.0"];
const DEFAULT_REQUIRED = ["commercial-allowed"];

function safeKey(name: string): string {
  // SECURITY (CWE-20/CWE-116): bound and normalise the profile name so it becomes a
  // harmless localStorage key segment (no control chars, no path-like content, no secrets).
  const k = name.trim().toLowerCase().replace(/[^a-z0-9._-]+/g, "-").slice(0, 64);
  return k || "default";
}

function readProfile(key: string): StoredProfile | null {
  try {
    const raw = localStorage.getItem(STORE_PREFIX + key);
    if (!raw) return null;
    const v = JSON.parse(raw) as Partial<StoredProfile>;
    // SECURITY (CWE-20): accept only known-shaped values; unknown/missing fields fall back.
    const knownIds = new Set(LICENCES.filter((l) => !l.sentinel).map((l) => l.id));
    const knownFlags = new Set(LICENCE_FLAGS as readonly string[]);
    const knownUses = new Set(LICENCE_USES as readonly string[]);
    const pick = (arr: unknown, known: Set<string>) =>
      Array.isArray(arr) ? Array.from(new Set(arr.filter((x): x is string => typeof x === "string" && known.has(x)))).slice(0, 32) : [];
    const pol = (x: unknown): UnknownPolicy =>
      x === "ask" || x === "stop" || x === "allow-this-request" ? x : "ask";
    return {
      accepted: pick(v.accepted, knownIds),
      required: pick(v.required, knownFlags),
      deny_use: pick(v.deny_use, knownUses),
      unknown: pol(v.unknown),
      on_unresolved: pol(v.on_unresolved),
    };
  } catch {
    // SECURITY (CWE-20): corrupted/unreadable storage is ignored (fail closed to defaults).
    return null;
  }
}

function writeProfile(key: string, p: StoredProfile): void {
  try {
    localStorage.setItem(STORE_PREFIX + key, JSON.stringify(p));
  } catch {
    // Storage may be unavailable/full; the panel still works, it just does not persist.
  }
}

export interface LicencePanelProps {
  /** Initial profile/project name (local per-project store key). Defaults to "default". */
  profile?: string;
  /** Called whenever the produced block changes, so a host page can wire it into a flow. */
  onBlockChange?: (block: LicenceBlock, json: string) => void;
}

/** Build the licence acceptance block. The block is JSON the gateway's licence validator accepts. */
export function LicencePanel({ profile = "default", onBlockChange }: LicencePanelProps) {
  // Default: accept common permissive licences; require commercial-allowed; unknown = ask (fail-closed).
  const [profileName, setProfileName] = useState<string>(profile);
  const [accepted, setAccepted] = useState<string[]>(DEFAULT_ACCEPTED);
  const [required, setRequired] = useState<string[]>(DEFAULT_REQUIRED);
  const [denyUse, setDenyUse] = useState<string[]>([]);
  const [unknown, setUnknown] = useState<UnknownPolicy>("ask");
  const [onUnresolved, setOnUnresolved] = useState<UnknownPolicy>("ask");
  const [copied, setCopied] = useState(false);
  const [stored, setStored] = useState(false);
  const [detected, setDetected] = useState<ProjectLicence | null>(null);

  async function detectFrom(files: FileList | null) {
    if (!files || files.length === 0) return;
    // SECURITY (CWE-400/CWE-20): bounded client-side read; only registry ids come out.
    setDetected(detectProjectLicence(await readPickedFiles(files)));
  }

  // Load the named per-project profile when the key changes (fail-closed to defaults on missing/corrupt).
  useEffect(() => {
    const p = readProfile(safeKey(profileName));
    setAccepted(p?.accepted ?? DEFAULT_ACCEPTED);
    setRequired(p?.required ?? DEFAULT_REQUIRED);
    setDenyUse(p?.deny_use ?? []);
    setUnknown(p?.unknown ?? "ask");
    setOnUnresolved(p?.on_unresolved ?? "ask");
  }, [profileName]);

  const block = useMemo(
    () => buildLicenceBlock({ required, accepted, unknown, denyUse, onUnresolved }),
    [required, accepted, unknown, denyUse, onUnresolved],
  );
  const json = useMemo(() => formatLicenceBlock(block), [block]);

  // Persist the operator's choices per profile so a reload keeps the same policy. Only the
  // selection is stored (no secret, no credential); the gateway still re-validates every block.
  useEffect(() => {
    writeProfile(safeKey(profileName), { accepted, required, deny_use: denyUse, unknown, on_unresolved: onUnresolved });
    setStored(true);
  }, [accepted, required, denyUse, unknown, onUnresolved, profileName]);

  // Publish the block to a host page (e.g. a flow/route editor) when it changes.
  useEffect(() => {
    onBlockChange?.(block, json);
  }, [block, json, onBlockChange]);

  async function copy() {
    try {
      await navigator.clipboard.writeText(json);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard may be unavailable; the text is still selectable below.
      setCopied(false);
    }
  }

  const selectable = LICENCES.filter((l) => !l.sentinel);

  return (
    <Panel
      title="Licence acceptance (produces the flow `licence` block)"
      note="Pick the licences you accept by property. This only produces the licence block; the gateway enforces it (fail-closed). A model whose licence is unknown or outside this set is refused before routing. 'Unknown' is never treated as permissive."
      actions={<Button onClick={() => void copy()}>{copied ? "Copied" : "Copy JSON"}</Button>}
    >
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-xs text-muted">
          <span className="font-semibold">Profile / project name (stored locally)</span>
          <input
            className="w-56 rounded border border-line bg-bg px-2 py-1.5 font-mono text-[13px] text-fg"
            value={profileName}
            onChange={(e) => setProfileName(e.target.value)}
            maxLength={64}
            aria-label="Licence profile name"
            placeholder="default"
          />
        </label>
        <p className="m-0 text-xs text-muted">
          {stored ? "Saved locally for this profile (choices only; no secrets). " : ""}
          The gateway validates and enforces the block; this panel never grants access.
        </p>
      </div>
      <div className="rounded border border-line p-2 text-xs text-muted">
        <label className="flex flex-col gap-1">
          <span className="font-semibold">Detect from your project (LICENSE, package.json, Cargo.toml, pyproject.toml)</span>
          <input
            type="file"
            multiple
            aria-label="Pick project licence files"
            onChange={(e) => void detectFrom(e.target.files)}
          />
        </label>
        {detected && (
          <div className="mt-2">
            <p className="m-0">
              Project licence: <strong className="text-fg">{detected.id}</strong>
              {detected.conflict ? " (files disagree, nothing suggested; choose below)" : ""}
              {detected.id === "unknown" && !detected.conflict ? " (not recognised, nothing suggested; choose below)" : ""}
            </p>
            {detected.evidence.map((e) => (
              <p key={e} className="m-0 font-mono">{e}</p>
            ))}
            {detected.suggested.length > 0 && (
              <div className="mt-1 flex items-center gap-2">
                <span>Suggested: {detected.suggested.join(", ")}</span>
                <Button onClick={() => setAccepted(detected.suggested)}>Use suggestion</Button>
              </div>
            )}
          </div>
        )}
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        <div>
          <p className="m-0 mb-1 text-xs font-semibold text-muted">Accepted licences (the model's licence must be one of these)</p>
          <div className="max-h-72 overflow-y-auto rounded border border-line p-2">
            {selectable.map((l) => (
              <Row
                key={l.id}
                checked={accepted.includes(l.id)}
                onChange={() => setAccepted((v) => toggle(v, l.id))}
                label={`${l.id} (${l.spdx})`}
                hint={l.plain}
              />
            ))}
          </div>
          <p className="m-0 mt-2 text-xs text-muted">
            No selection means "no accepted-id filter" (the required properties still apply). The gateway still refuses an unknown licence unless you allow it explicitly below.
          </p>
        </div>
        <div className="flex flex-col gap-3">
          <div>
            <p className="m-0 mb-1 text-xs font-semibold text-muted">Required properties (every routed model must have these)</p>
            <div className="rounded border border-line p-2">
              {LICENCE_FLAGS.filter((f) => f !== "unknown" && f !== "non-commercial").map((f) => (
                <Row
                  key={f}
                  checked={required.includes(f)}
                  onChange={() => setRequired((v) => toggle(v, f))}
                  label={f}
                  hint={
                    f === "commercial-allowed"
                      ? "allow commercial use"
                      : f === "permissive"
                        ? "permissive terms"
                        : f === "attribution"
                          ? "attribution required is acceptable"
                          : f === "copyleft"
                            ? "copyleft is acceptable"
                            : f === "share-alike"
                              ? "share-alike is acceptable"
                              : f === "use-restrictions"
                                ? "use-restrictions (e.g. RAIL) are acceptable"
                                : f === "rail"
                                  ? "Responsible-AI licence terms are acceptable"
                                  : f
                  }
                />
              ))}
            </div>
          </div>
          <div>
            <p className="m-0 mb-1 text-xs font-semibold text-muted">Deny these uses</p>
            <div className="rounded border border-line p-2">
              {LICENCE_USES.map((u) => (
                <Row
                  key={u}
                  checked={denyUse.includes(u)}
                  onChange={() => setDenyUse((v) => toggle(v, u))}
                  label={u}
                  hint={
                    u === "train"
                      ? "do not route to models you may not use for training"
                      : u === "redistribute"
                        ? "do not route to models whose terms block redistribution"
                        : "do not route to models whose terms block copying outputs"
                  }
                />
              ))}
            </div>
          </div>
          <div>
            <p className="m-0 mb-1 text-xs font-semibold text-muted">When a model's licence is unknown</p>
            <select className="w-full rounded border border-line bg-bg p-2 text-[13px]" value={unknown} onChange={(e) => setUnknown(e.target.value as UnknownPolicy)}>
              {UNKNOWN_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
            <p className="m-0 mt-1 text-xs text-muted">{UNKNOWN_OPTIONS.find((o) => o.value === unknown)?.hint}</p>
          </div>
          <div>
            <p className="m-0 mb-1 text-xs font-semibold text-muted">When resolution is unresolved (no evidence)</p>
            <select className="w-full rounded border border-line bg-bg p-2 text-[13px]" value={onUnresolved} onChange={(e) => setOnUnresolved(e.target.value as UnknownPolicy)}>
              {UNKNOWN_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </div>
        </div>
      </div>
      <div>
        <p className="m-0 mb-1 text-xs font-semibold text-muted">Produced `licence` block (flow file / routing_profile.licence)</p>
        <pre className="m-0 max-h-56 overflow-auto rounded border border-line bg-well p-3 font-mono text-xs" aria-label="Licence block JSON">
          {json}
        </pre>
        <p className="m-0 mt-1 text-xs text-muted">
          Paste this as the <code className="font-mono">licence</code> key in a flow file or as{" "}
          <code className="font-mono">routing_profile.licence</code>. The gateway validates it against the 17-licence registry and
          enforces it fail-closed (narrow-only). A request may narrow this further but never widen it.
        </p>
      </div>
    </Panel>
  );
}

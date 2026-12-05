// Unit tests for project licence detection (src/lib/licence-detect.ts, LIC-8): fail-closed unknown and
// conflict (CWE-20), base names only (CWE-200), size cap (CWE-400), and a suggestion table that never
// pre-ticks use-restricted or non-commercial model terms for a permissive project.
import { describe, expect, it } from "vitest";
import { LICENCES } from "@/lib/licence";
import { detectProjectLicence, identifyLicenceText, LICENCE_FINGERPRINTS, MAX_TEXT_BYTES, suggestAcceptedFor } from "@/lib/licence-detect";

const assert = {
  equal: (a: unknown, b: unknown) => expect(a).toEqual(b),
  deepEqual: (a: unknown, b: unknown) => expect(a).toEqual(b),
  ok: (v: unknown, _m?: string) => expect(Boolean(v)).toBe(true),
};
const test = it;

describe("project licence detection", () => {
const MIT = "MIT License\n\nPermission is hereby granted, free of charge, to any person";
const APACHE = "Apache License\n   Version 2.0, January 2004";

test("licence texts are identified by stable phrases, fail closed otherwise", () => {
  assert.equal(identifyLicenceText(MIT), "mit");
  assert.equal(identifyLicenceText(APACHE), "apache-2.0");
  assert.equal(identifyLicenceText("GNU AFFERO GENERAL PUBLIC LICENSE Version 3 ... GNU General Public License"), "agpl-3.0");
  assert.equal(identifyLicenceText("GNU General Public License version 2"), "");
  assert.equal(identifyLicenceText(MIT + APACHE), "");
});

test("every registry id has a fingerprint", () => {
  const ids = new Set(LICENCE_FINGERPRINTS.map((f) => f.id));
  for (const l of LICENCES) if (!l.sentinel) assert.ok(ids.has(l.id), `no fingerprint for ${l.id}`);
});

test("manifests resolve through the registry; expressions stay unknown", () => {
  assert.equal(detectProjectLicence([{ name: "package.json", text: '{"license":"MIT"}' }]).id, "mit");
  assert.equal(detectProjectLicence([{ name: "Cargo.toml", text: '[package]\nlicense = "Apache-2.0"\n' }]).id, "apache-2.0");
  const gpl = detectProjectLicence([{ name: "pyproject.toml", text: '[project]\nlicense = { text = "GPL-3.0-or-later" }\n' }]);
  assert.equal(gpl.id, "gpl-3.0");
  assert.deepEqual(gpl.suggested.slice(-1), ["gpl-3.0"]);
  const dual = detectProjectLicence([{ name: "Cargo.toml", text: '[package]\nlicense = "MIT OR Apache-2.0"\n' }]);
  assert.equal(dual.id, "unknown");
  assert.deepEqual(dual.suggested, []);
});

test("disagreeing files are a conflict and suggest nothing", () => {
  const r = detectProjectLicence([
    { name: "package.json", text: '{"license":"MIT"}' },
    { name: "LICENSE", text: APACHE },
  ]);
  assert.equal(r.id, "unknown");
  assert.equal(r.conflict, true);
  assert.deepEqual(r.suggested, []);
});

test("paths are reduced to base names and unrelated files are ignored", () => {
  const r = detectProjectLicence([
    { name: "C:\\Users\\someone\\proj\\LICENSE", text: MIT },
    { name: "notes.txt", text: APACHE },
  ]);
  assert.equal(r.id, "mit");
  assert.ok(r.evidence.every((e) => e.startsWith("LICENSE:")));
});

test("suggestions never pre-tick use-restricted or NC terms for a permissive project", () => {
  const s = suggestAcceptedFor("mit");
  for (const bad of ["llama3.2", "gemma", "openrail++", "cc-by-nc-4.0", "flux-1-dev-non-commercial-license"]) assert.ok(!s.includes(bad));
  assert.deepEqual(suggestAcceptedFor("unknown"), []);
  assert.ok(suggestAcceptedFor("cc-by-nc-sa-4.0").includes("cc-by-nc-4.0"));
});

test("oversized text is truncated, not parsed whole", () => {
  const big = " ".repeat(MAX_TEXT_BYTES + 10) + MIT;
  assert.equal(identifyLicenceText(big), "");
});
});

/**
 * licence-profiles.test.ts -- tests for src/licenceProfiles.ts (desktop per-project licence store).
 * Run: node --test tests/licence-profiles.test.ts (Node 22.18+ strips the types).
 * Security exercised: corrupt or planted records fail closed (CWE-20), unknown ids/flags/uses and bad project
 * licences are dropped, evidence is bounded and control characters removed (CWE-116/CWE-117/CWE-400), the
 * profile list holds only safe names and is bounded (CWE-770).
 */
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  listProfiles,
  MAX_EVIDENCE,
  MAX_PROFILES,
  parseStoredProfile,
  readProfile,
  safeKey,
  STORE_PREFIX,
  writeProfile,
  type StorageLike,
} from "../src/licenceProfiles.ts";

/** In-memory Storage double. */
function mem(): StorageLike & { m: Map<string, string> } {
  const m = new Map<string, string>();
  return {
    m,
    get length() {
      return m.size;
    },
    key: (i: number) => [...m.keys()][i] ?? null,
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
  };
}

test("safe keys", () => {
  // ".." stays: the key is a localStorage name segment, never a path.
  assert.equal(safeKey("  My Project/../x  "), "my-project-..-x");
  assert.equal(safeKey(""), "default");
  assert.equal(safeKey("a".repeat(100)).length, 64);
  assert.equal(safeKey("<script>"), "-script-");
});

test("a profile round-trips with its detected project licence", () => {
  const s = mem();
  writeProfile(s, "proj", {
    accepted: ["mit", "apache-2.0"],
    required: ["commercial-allowed"],
    deny_use: [],
    unknown: "stop",
    on_unresolved: "ask",
    project_licence: { id: "mit", conflict: false, evidence: ["LICENSE: MIT License -> mit"], at: 1700000000000 },
  });
  const p = readProfile(s, "proj");
  assert.deepEqual(p?.accepted, ["mit", "apache-2.0"]);
  assert.equal(p?.unknown, "stop");
  assert.deepEqual(p?.project_licence, { id: "mit", conflict: false, evidence: ["LICENSE: MIT License -> mit"], at: 1700000000000 });
});

test("corrupt and planted records fail closed", () => {
  for (const raw of [null, "", "{", "[]", "null", "42"]) assert.equal(parseStoredProfile(raw), null, String(raw));
  const p = parseStoredProfile(
    JSON.stringify({
      accepted: ["mit", "not-a-licence", 7, "mit"],
      required: ["commercial-allowed", "root"],
      deny_use: ["train", "x"],
      unknown: "allow-everything",
      project_licence: { id: "evil", evidence: ["x"] },
    }),
  );
  assert.deepEqual(p?.accepted, ["mit"]);
  assert.deepEqual(p?.required, ["commercial-allowed"]);
  assert.deepEqual(p?.deny_use, ["train"]);
  assert.equal(p?.unknown, "ask");
  assert.equal(p?.project_licence, undefined);
});

test("evidence is bounded and cleaned", () => {
  const p = parseStoredProfile(
    JSON.stringify({ project_licence: { id: "unknown", conflict: true, evidence: Array(20).fill("a\u0000b\nc".padEnd(500, "z")), at: -1 } }),
  );
  assert.equal(p?.project_licence?.evidence.length, MAX_EVIDENCE);
  assert.ok(p?.project_licence?.evidence.every((e) => e.length <= 200 && !/[\u0000-\u001f]/.test(e)));
  assert.equal(p?.project_licence?.conflict, true);
  assert.equal(p?.project_licence?.at, 0);
});

test("profile list holds only safe names, sorted and bounded", () => {
  const s = mem();
  s.setItem("other.key", "x");
  s.setItem(STORE_PREFIX + "beta", "{}");
  s.setItem(STORE_PREFIX + "alpha", "{}");
  s.setItem(STORE_PREFIX + "<img src=x>", "{}");
  s.setItem(STORE_PREFIX + "Upper", "{}");
  assert.deepEqual(listProfiles(s), ["alpha", "beta"]);
  for (let i = 0; i < MAX_PROFILES + 10; i++) s.setItem(STORE_PREFIX + `p${String(i).padStart(3, "0")}`, "{}");
  assert.equal(listProfiles(s).length, MAX_PROFILES);
});

test("storage errors never throw", () => {
  const broken: StorageLike = {
    length: 1,
    key: () => {
      throw new Error("x");
    },
    getItem: () => {
      throw new Error("x");
    },
    setItem: () => {
      throw new Error("quota");
    },
  };
  assert.equal(readProfile(broken, "a"), null);
  assert.deepEqual(listProfiles(broken), []);
  writeProfile(broken, "a", { accepted: [], required: [], deny_use: [], unknown: "ask", on_unresolved: "ask" });
});

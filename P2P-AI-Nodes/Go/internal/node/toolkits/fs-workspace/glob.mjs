// glob.mjs - file name patterns for the find_files tool of the fs-workspace toolkit (version
// 1.1.0, MASTER-TODO section 4, slice H2; guide docs/features/text-extraction-and-search.md).
//
// Purpose: match workspace-relative paths against a small glob language: "*" (any characters
// within one name), "?" (one character), and "**" as a whole path segment (any number of
// folders). A pattern without "/" matches the file name in any folder; a pattern with "/"
// matches the whole path below the searched folder.
//
// Inputs / trust boundaries: the pattern is untrusted (written by a model).
//
// SECURITY controls:
//   - No regular expressions are built from the pattern: matching is a two-pointer wildcard
//     algorithm, at most proportional to pattern length times path length, so a hostile
//     pattern cannot cause catastrophic backtracking (CWE-1333, CWE-400).
//   - Allow-listed pattern syntax: at most 256 characters, no control characters, no "\",
//     no leading "/", no empty, "." or ".." segments, "**" only as a whole segment (CWE-20).
//   - Patterns only select among entries the walk already reached inside the workspace; they
//     never name a path to open (CWE-22).
//
// Dependencies: none.

import { ToolError } from "./paths.mjs";

export const MAX_PATTERN_CHARS = 256;

/**
 * compileGlob checks a pattern and returns a matcher.
 *
 * @param {string} pattern untrusted glob pattern
 * @param {boolean} caseSensitive match letter case
 * @returns {(rel: string) => boolean} matcher for a path relative to the searched folder
 * @throws {ToolError} invalid_argument for a pattern outside the allowed syntax
 */
export function compileGlob(pattern, caseSensitive) {
  const bad = () => new ToolError("invalid_argument", "invalid argument pattern");
  if (typeof pattern !== "string" || pattern.length === 0 || pattern.length > MAX_PATTERN_CHARS) throw bad();
  // SECURITY: allow-list the syntax (CWE-20).
  if (/[\u0000-\u001f\u007f\\]/.test(pattern) || pattern.startsWith("/")) throw bad();
  const norm = (s) => (caseSensitive ? s : s.toLowerCase());
  const segs = norm(pattern).split("/");
  for (const s of segs) {
    if (s === "" || s === "." || s === "..") throw bad();
    if (s.includes("**") && s !== "**") throw bad();
  }
  const anyFolder = segs.length === 1;
  const pat = segs.map((s) => Array.from(s));
  return (rel) => {
    const path = norm(rel).split("/");
    if (anyFolder) return matchName(pat[0], Array.from(path[path.length - 1]));
    return matchPath(pat, path.map((p) => Array.from(p)));
  };
}

/**
 * matchName matches one name against one pattern segment ("*" and "?"), by code points.
 * Greedy with a single backtrack point: O(len(p) * len(s)) in the worst case.
 */
export function matchName(p, s) {
  let pi = 0;
  let si = 0;
  let star = -1;
  let mark = 0;
  while (si < s.length) {
    if (pi < p.length && (p[pi] === "?" || (p[pi] !== "*" && p[pi] === s[si]))) {
      pi++;
      si++;
    } else if (pi < p.length && p[pi] === "*") {
      star = pi++;
      mark = si;
    } else if (star >= 0) {
      pi = star + 1;
      si = ++mark;
    } else {
      return false;
    }
  }
  while (pi < p.length && p[pi] === "*") pi++;
  return pi === p.length;
}

/** matchPath is the same algorithm one level up: "**" segments stand for any run of folders. */
function matchPath(pat, path) {
  let pi = 0;
  let si = 0;
  let star = -1;
  let mark = 0;
  const isStar = (seg) => seg.length === 2 && seg[0] === "*" && seg[1] === "*";
  while (si < path.length) {
    if (pi < pat.length && !isStar(pat[pi]) && matchName(pat[pi], path[si])) {
      pi++;
      si++;
    } else if (pi < pat.length && isStar(pat[pi])) {
      star = pi++;
      mark = si;
    } else if (star >= 0) {
      pi = star + 1;
      si = ++mark;
    } else {
      return false;
    }
  }
  while (pi < pat.length && isStar(pat[pi])) pi++;
  return pi === pat.length;
}

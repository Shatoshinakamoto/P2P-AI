// diff.mjs - line diffs for workspace_diff (fs-workspace 1.4.0; guide docs/features/workspace-snapshots.md).
//
// Purpose: show a model what changed in a file since a snapshot, as a unified diff (the format of `diff -u` and
// `git diff`, which the gateway's apply_patch also reads). Only the hunk lines are produced here; snapshots.mjs adds
// the file headers and decides which files are compared.
//
// How it works: the common first and last lines are cut off, then Myers' O(ND) algorithm finds a shortest edit
// script for the middle. Its work is bounded by a step budget shared by every file of one call; when the budget or
// the edit limit is used up, the middle is shown as one block of removed and added lines. That is still a correct
// diff (applying it gives the new text), only not the shortest one.
//
// Inputs / trust boundary: both texts are workspace content (untrusted, written by a model or a stranger). They are
// compared as strings only, never interpreted.
//
// SECURITY controls:
//   - Bounded CPU and memory: at most MAX_EDITS edits per file, a step budget per call, and the caller caps the text
//     sizes; the trace kept for the backtrack grows with the square of the edits, at most about 4 MiB (CWE-400,
//     CWE-407, CWE-770).
//   - No regular expressions on the content (no ReDoS, CWE-1333).
//   - Output is plain text lines prefixed with " ", "-" or "+"; snapshots.mjs caps its size and the gateway marks it
//     untrusted (CWE-117 is handled where it is shown).
//
// Dependencies: none (plain JavaScript).

/** Lines of context around each change, as `diff -u`. */
export const DIFF_CONTEXT = 3;
/** Most edits (removed plus added lines) searched for one file before falling back to one block. */
export const MAX_EDITS = 1000;
/** Default step budget of one call, shared by every file it compares. */
export const DEFAULT_STEP_BUDGET = 20_000_000;
/** Marks a last line that has no line break (texts given to unifiedHunks hold no NUL). */
const NO_EOL = "\u0000";

/**
 * splitLines splits a text into lines without their line breaks.
 * @param {string} text
 * @returns {{lines: string[], finalNewline: boolean}} finalNewline is false when the last line has no line break
 */
export function splitLines(text) {
  if (text === "") return { lines: [], finalNewline: true };
  const lines = text.split("\n");
  const finalNewline = lines[lines.length - 1] === "";
  if (finalNewline) lines.pop();
  return { lines, finalNewline };
}

/**
 * editScript returns the operations that turn a into b: "=" (keep a line), "-" (remove a line of a), "+" (add a
 * line of b), in order.
 * @param {string[]} a old lines
 * @param {string[]} b new lines
 * @param {{steps: number, max: number}} budget shared step budget; steps grows by the work done
 * @returns {string[]} one operation per line
 */
export function editScript(a, b, budget) {
  // Common prefix and suffix: most edits touch a few lines, so the middle is small.
  let pre = 0;
  while (pre < a.length && pre < b.length && a[pre] === b[pre]) pre++;
  let suf = 0;
  while (suf < a.length - pre && suf < b.length - pre && a[a.length - 1 - suf] === b[b.length - 1 - suf]) suf++;
  const am = a.slice(pre, a.length - suf);
  const bm = b.slice(pre, b.length - suf);
  budget.steps += pre + suf;
  let mid = myers(am, bm, budget);
  if (mid === null) {
    // SECURITY: over the edit limit or the budget: one block, bounded work (CWE-400).
    mid = [...am.map(() => "-"), ...bm.map(() => "+")];
  }
  return [...Array(pre).fill("="), ...mid, ...Array(suf).fill("=")];
}

/**
 * myers finds a shortest edit script with Myers' algorithm (E. Myers, "An O(ND) Difference Algorithm and Its
 * Variations", 1986), keeping one diagonal array per round for the backtrack.
 * @returns {string[] | null} the operations, or null when more than MAX_EDITS edits are needed or the budget ran out
 */
function myers(a, b, budget) {
  const n = a.length;
  const m = b.length;
  if (n === 0 || m === 0) return [...a.map(() => "-"), ...b.map(() => "+")];
  const limit = Math.min(n + m, MAX_EDITS);
  // v[k] is the furthest x on diagonal k = x - y; trace[d] is v as it was when round d started, for k in
  // [-(d+1), d+1] (stored at index k + d + 1).
  const off = limit + 1;
  const v = new Int32Array(2 * limit + 3);
  const trace = [];
  for (let d = 0; d <= limit; d++) {
    trace.push(v.slice(off - d - 1, off + d + 2));
    for (let k = -d; k <= d; k += 2) {
      let x = k === -d || (k !== d && v[off + k - 1] < v[off + k + 1]) ? v[off + k + 1] : v[off + k - 1] + 1;
      let y = x - k;
      const x0 = x;
      while (x < n && y < m && a[x] === b[y]) {
        x++;
        y++;
      }
      budget.steps += 1 + (x - x0);
      v[off + k] = x;
      if (x >= n && y >= m) return backtrack(trace, n, m);
    }
    if (budget.steps > budget.max) return null;
  }
  return null;
}

/** backtrack walks the trace from (n, m) back to (0, 0) and returns the operations in order. */
function backtrack(trace, n, m) {
  const ops = [];
  let x = n;
  let y = m;
  for (let d = trace.length - 1; d >= 0; d--) {
    const v = trace[d];
    const at = (k) => v[k + d + 1];
    const k = x - y;
    const prevK = k === -d || (k !== d && at(k - 1) < at(k + 1)) ? k + 1 : k - 1;
    const prevX = d === 0 ? 0 : at(prevK);
    const prevY = d === 0 ? 0 : prevX - prevK;
    while (x > prevX && y > prevY) {
      ops.push("=");
      x--;
      y--;
    }
    if (d > 0) {
      ops.push(x === prevX ? "+" : "-");
    }
    x = prevX;
    y = prevY;
  }
  return ops.reverse();
}

/**
 * unifiedHunks formats the change from oldText to newText as unified diff hunks ("@@ -a,b +c,d @@" and the lines),
 * without file headers. Precondition: neither text holds a NUL character.
 * @param {string} oldText
 * @param {string} newText
 * @param {{steps: number, max: number}} budget shared step budget
 * @returns {{text: string, added: number, removed: number}} text is "" when the texts are equal
 */
export function unifiedHunks(oldText, newText, budget) {
  const o = splitLines(oldText);
  const n = splitLines(newText);
  // A last line without a line break is a different line from the same text with one (as in `diff -u`): it is
  // marked with a NUL, which the texts cannot hold (snapshots.mjs shows no diff for files with NUL bytes).
  for (const side of [o, n]) {
    if (!side.finalNewline && side.lines.length > 0) side.lines[side.lines.length - 1] += NO_EOL;
  }
  const ops = editScript(o.lines, n.lines, budget);
  // Positions: for each op, the old and new line index it refers to.
  const rows = [];
  let i = 0;
  let j = 0;
  let added = 0;
  let removed = 0;
  for (const op of ops) {
    rows.push({ op, i, j });
    if (op === "=") {
      i++;
      j++;
    } else if (op === "-") {
      i++;
      removed++;
    } else {
      j++;
      added++;
    }
  }
  const changes = rows.map((r, idx) => (r.op === "=" ? -1 : idx)).filter((x) => x >= 0);
  if (changes.length === 0) return { text: "", added: 0, removed: 0 };
  const out = [];
  let h = 0;
  while (h < changes.length) {
    // A hunk runs from DIFF_CONTEXT lines before its first change to DIFF_CONTEXT after its last; changes closer
    // than twice the context share a hunk.
    let end = h;
    while (end + 1 < changes.length && changes[end + 1] - changes[end] <= 2 * DIFF_CONTEXT + 1) end++;
    const from = Math.max(0, changes[h] - DIFF_CONTEXT);
    const to = Math.min(rows.length - 1, changes[end] + DIFF_CONTEXT);
    let oldCount = 0;
    let newCount = 0;
    const body = [];
    const line = (prefix, text) => {
      if (text.endsWith(NO_EOL)) body.push(prefix + text.slice(0, -1), "\\ No newline at end of file");
      else body.push(prefix + text);
    };
    for (let r = from; r <= to; r++) {
      const row = rows[r];
      if (row.op === "=") {
        line(" ", o.lines[row.i]);
        oldCount++;
        newCount++;
      } else if (row.op === "-") {
        line("-", o.lines[row.i]);
        oldCount++;
      } else {
        line("+", n.lines[row.j]);
        newCount++;
      }
    }
    const first = rows[from];
    const oldStart = oldCount === 0 ? first.i : first.i + 1;
    const newStart = newCount === 0 ? first.j : first.j + 1;
    out.push(`@@ -${oldStart},${oldCount} +${newStart},${newCount} @@`, ...body);
    h = end + 1;
  }
  return { text: out.join("\n") + "\n", added, removed };
}

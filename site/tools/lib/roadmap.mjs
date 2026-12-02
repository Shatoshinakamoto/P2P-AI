/**
 * File: site/tools/lib/roadmap.mjs
 * Purpose: Parse P2P-AI's canonical planning and status documents at build time:
 *            - `NEXT_TODO.md` (`P0`–`P4` phases, sub-phases, checkboxes `[x]`/`[~]`/`[ ]`, and G0–G9 release gates)
 *            - `STATUS.md` (dated verification headlines)
 *            - `docs/MASTER-TODO.md` (section-level completed/partial/open task census)
 *            - `P2P-AI-Distributed/CPP/docs/ROADMAP.md` (`M0`–`M8` distributed runtime milestones)
 *          Produces structured status counts and CSP-safe HTML generators
 *          (`roadmap-summary`, `roadmap-phases`) for the public Roadmap section.
 *
 * Inputs:  `NEXT_TODO.md`, `STATUS.md`, `docs/MASTER-TODO.md`,
 *          `P2P-AI-Distributed/CPP/docs/ROADMAP.md` (read only).
 * Outputs: `{ phases, masterSections, cppMilestones, statusUpdates, gates, totals }`
 *          plus `STATUS` vocabulary and `roadmapGenerators(ctx)`.
 *
 * Trust boundary: repository markdown files may include developer notes or local
 *          references; every string emitted to HTML passes through `scrubText()`.
 *
 * Security controls:
 *   - CWE-22: reads only four fixed repository-relative Markdown paths.
 *   - CWE-79 / CSP (`style-src 'self'`): all text escaped with `esc`/`escAttr`;
 *     stacked progress bars use SVG attributes and CSS classes, zero inline styles.
 *   - CWE-200: `scrubText()` applied to all extracted headings, items, and notes.
 *   - Truth rule: preserves `[x]` (done/verified), `[~]` (partial), and `[ ]` (planned)
 *     faithfully as written in the repository without inflating status.
 *
 * Dependencies: Node standard library (`fs`, `path`), `./md.mjs`, `./scrub.mjs`.
 */

import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { esc, escAttr } from './md.mjs';
import { scrubText } from './scrub.mjs';

/** Status keys in display order matching `assets/site.css` `.status-*` & `.bar-*` classes. */
export const STATUS = [
  { key: 'verified', label: 'done / verified', help: 'Checked [x] in the canonical plan with recorded test evidence.' },
  { key: 'tested', label: 'implemented, tests pass', help: 'Implemented with passing component/local tests; higher acceptance gate open.' },
  { key: 'partial', label: 'partial [~]', help: 'Partially built or tested; remaining acceptance criteria listed in the item.' },
  { key: 'planned', label: 'open / planned [ ]', help: 'Open item not yet completed or verified.' },
  { key: 'blocked', label: 'blocked', help: 'Waiting on dedicated hardware, multi-host runner, or maintainer decision.' },
  { key: 'untested', label: 'not yet run', help: 'Code or documentation written; runtime test evidence still pending.' },
];

/** Read a fixed repo-relative file with LF normalization and scrubbing, or '' if missing. */
function readScrubbed(repo, rel) {
  const abs = join(repo, rel);
  if (!existsSync(abs)) return '';
  return scrubText(readFileSync(abs, 'utf8').replace(/\r\n/g, '\n'));
}

/** Map a Markdown checkbox symbol (`x`, `~`, ` `) to a site status key. */
function boxStatus(mark) {
  if (mark === 'x' || mark === 'X') return 'verified';
  if (mark === '~') return 'partial';
  return 'planned';
}

/** Parse `NEXT_TODO.md` into `P0`–`P4` phases (plus Section 0 architecture gates) and G0–G9 gates. */
function parseNextTodo(text) {
  const phases = [];
  const gates = [];
  let curPhase = null;
  let curSub = '';

  for (const line of text.split('\n')) {
    // Match `## 2. P0 — ...`, `## 3. P1 — ...`, `## 4. P2 — ...`, `## 5. P3 — ...`, `## 6. P4 — ...`
    const pm = /^##\s+(?:\d+\.\s+)?(P[0-4])\s+[—–-]\s+(.+)$/.exec(line);
    if (pm) {
      curPhase = { id: pm[1], title: pm[2].trim(), items: [], counts: { verified: 0, partial: 0, planned: 0 } };
      phases.push(curPhase);
      curSub = '';
      continue;
    }
    // Stop collecting phase checkboxes once we reach Section 7+ (gates / profiles).
    if (/^##\s+[7-9]\./.test(line)) {
      curPhase = null;
      curSub = '';
    }
    if (curPhase) {
      const sm = /^###\s+(.+)$/.exec(line);
      if (sm) { curSub = sm[1].trim(); continue; }
      const bm = /^-\s+\[([ xX~])\]\s+(.+)$/.exec(line);
      if (bm) {
        const status = boxStatus(bm[1]);
        curPhase.counts[status] += 1;
        curPhase.items.push({
          sub: curSub,
          status,
          mark: bm[1],
          text: bm[2].trim(),
        });
      }
    }

    // Parse G0..G9 release gate table rows: `| G0 | Static/unit | ... | Yes |`
    const gm = /^\|\s*(G\d)\s*\|\s*([^|]+)\|\s*([^|]+)\|\s*([^|]+)\|/.exec(line);
    if (gm) {
      gates.push({ id: gm[1].trim(), level: gm[2].trim(), proof: gm[3].trim(), blocks: gm[4].trim() });
    }
  }

  return { phases, gates };
}

/** Parse `docs/MASTER-TODO.md` numbered sections (`## 1. ...`..`## 15. ...`) and checkbox counts. */
function parseMasterTodo(text) {
  const sections = [];
  let cur = null;
  for (const line of text.split('\n')) {
    const hm = /^##\s+(\d+)\.\s+(.+)$/.exec(line);
    if (hm) {
      cur = { num: Number(hm[1]), title: hm[2].trim(), verified: 0, partial: 0, planned: 0, total: 0 };
      sections.push(cur);
      continue;
    }
    if (!cur) continue;
    const bm = /^-\s+\[([ xX~])\]\s+/.exec(line);
    if (bm) {
      const s = boxStatus(bm[1]);
      cur[s] += 1;
      cur.total += 1;
    }
  }
  return sections;
}

/** Parse `P2P-AI-Distributed/CPP/docs/ROADMAP.md` (`M0`–`M8` milestones). */
function parseCppRoadmap(text) {
  const milestones = [];
  let cur = null;
  for (const line of text.split('\n')) {
    const hm = /^##\s+(M\d+)\s+[—–-]\s+(.+)$/.exec(line);
    if (hm) {
      cur = { id: hm[1], title: hm[2].trim(), goal: '', deliverables: [] };
      milestones.push(cur);
      continue;
    }
    if (/^##\s+/.test(line)) { cur = null; continue; }
    if (!cur) continue;
    const gm = /^Goal:\s*(.+)$/.exec(line.trim());
    if (gm) { cur.goal = gm[1].trim(); continue; }
    const dm = /^-\s+(.+)$/.exec(line.trim());
    if (dm) cur.deliverables.push(dm[1].trim());
  }
  return milestones;
}

/** Parse dated milestone headlines from `STATUS.md`. */
function parseStatusHeadlines(text) {
  const out = [];
  for (const line of text.split('\n')) {
    const m = /^##\s+(\d{4}-\d{2}-\d{2})\s+(.+)$/.exec(line);
    if (m) out.push({ date: m[1], title: m[2].trim() });
  }
  return out.slice(0, 10);
}

/**
 * Load all P2P-AI roadmap data from the repository.
 * @param {string} repo absolute repository root
 */
export function loadRoadmap(repo) {
  const { phases, gates } = parseNextTodo(readScrubbed(repo, 'NEXT_TODO.md'));
  const masterSections = parseMasterTodo(readScrubbed(repo, 'docs/MASTER-TODO.md'));
  const cppMilestones = parseCppRoadmap(readScrubbed(repo, 'P2P-AI-Distributed/CPP/docs/ROADMAP.md'));
  const statusUpdates = parseStatusHeadlines(readScrubbed(repo, 'STATUS.md'));

  const totals = { verified: 0, partial: 0, planned: 0, total: 0 };
  for (const p of phases) {
    totals.verified += p.counts.verified;
    totals.partial += p.counts.partial;
    totals.planned += p.counts.planned;
    totals.total += p.items.length;
  }

  const masterTotals = { verified: 0, partial: 0, planned: 0, total: 0 };
  for (const s of masterSections) {
    masterTotals.verified += s.verified;
    masterTotals.partial += s.partial;
    masterTotals.planned += s.planned;
    masterTotals.total += s.total;
  }

  return {
    phases,
    gates,
    masterSections,
    cppMilestones,
    statusUpdates,
    totals,
    masterTotals,
  };
}

/** Render a CSP-safe stacked SVG progress bar (zero inline styles). */
function phaseBar(counts, label) {
  const keys = ['verified', 'partial', 'planned'];
  const total = keys.reduce((n, k) => n + (counts[k] || 0), 0) || 1;
  let x = 0;
  let rects = '';
  for (const k of keys) {
    const v = counts[k] || 0;
    const w = (v / total) * 100;
    if (!w) continue;
    const st = STATUS.find((s) => s.key === k);
    rects += `<rect class="bar-${k}" x="${x.toFixed(3)}" y="0" width="${w.toFixed(3)}" height="10"><title>${esc(st ? st.label : k)}: ${v}</title></rect>`;
    x += w;
  }
  const legend = keys.filter((k) => counts[k]).map((k) => {
    const st = STATUS.find((s) => s.key === k);
    return `<span class="bar-key"><span class="dot dot-${k}"></span>${counts[k]} ${esc(st ? st.label : k)}</span>`;
  }).join('');
  return `<div class="status-bar"><svg viewBox="0 0 100 10" preserveAspectRatio="none" role="img" aria-label="${escAttr(label)}">${rects}</svg><p class="bar-legend">${legend}</p></div>\n`;
}

/** Status badge helper matching `site.css`. */
function badge(key) {
  const s = STATUS.find((x) => x.key === key);
  return s ? `<span class="status status-${s.key}" title="${escAttr(s.help)}">${esc(s.label)}</span>` : '';
}

/** Build-time HTML generators for the Roadmap section (`roadmap-summary`, `roadmap-phases`). */
export function roadmapGenerators(ctx) {
  const rm = ctx.roadmap;

  return {
    'roadmap-summary': () => {
      const m = rm.masterTotals;
      const p = rm.totals;
      let html = `<div class="stats">` +
        `<span class="stat"><b>${rm.phases.length}</b> engineering phases (P0–P4) in <code>NEXT_TODO.md</code></span>` +
        `<span class="stat"><b>${m.verified}</b> done <code>[x]</code> in <code>docs/MASTER-TODO.md</code></span>` +
        `<span class="stat"><b>${m.partial}</b> partial <code>[~]</code> in <code>docs/MASTER-TODO.md</code></span>` +
        `<span class="stat"><b>${m.planned}</b> open <code>[ ]</code> in <code>docs/MASTER-TODO.md</code></span>` +
        `<span class="stat"><b>${rm.cppMilestones.length}</b> C++ distributed milestones (M0–M8)</span>` +
        `</div>\n`;

      html += phaseBar(m, `Master TODO progress across ${m.total} tracked goals`);

      // P0..P4 summary table
      const phaseRows = rm.phases.map((ph) => (
        `<tr><td><a href="#phase-${escAttr(ph.id.toLowerCase())}"><strong>${esc(ph.id)}</strong></a></td>` +
        `<td>${esc(ph.title)}</td><td class="num">${ph.items.length}</td>` +
        `<td class="num${ph.counts.verified ? '' : ' zero'}">${ph.counts.verified}</td>` +
        `<td class="num${ph.counts.partial ? '' : ' zero'}">${ph.counts.partial}</td>` +
        `<td class="num${ph.counts.planned ? '' : ' zero'}">${ph.counts.planned}</td></tr>`
      )).join('');
      html += `<div class="table-wrap"><table class="fields status-table"><thead><tr>` +
        `<th>Phase</th><th>Engineering Goal (<code>NEXT_TODO.md</code>)</th><th>Items</th><th>Done <code>[x]</code></th><th>Partial <code>[~]</code></th><th>Open <code>[ ]</code></th>` +
        `</tr></thead><tbody>${phaseRows}` +
        `<tr class="total"><td colspan="2"><strong>All P0–P4 checklist items</strong></td><td class="num">${p.total}</td><td class="num">${p.verified}</td><td class="num">${p.partial}</td><td class="num">${p.planned}</td></tr>` +
        `</tbody></table></div>\n`;

      if (rm.masterSections.length) {
        const msRows = rm.masterSections.map((s) => (
          `<tr><td><strong>${s.num}.</strong> ${esc(s.title)}</td><td class="num">${s.total}</td>` +
          `<td class="num${s.verified ? '' : ' zero'}">${s.verified}</td>` +
          `<td class="num${s.partial ? '' : ' zero'}">${s.partial}</td>` +
          `<td class="num${s.planned ? '' : ' zero'}">${s.planned}</td></tr>`
        )).join('');
        html += `<h3>Repository Master-TODO Census (<code>docs/MASTER-TODO.md</code>)</h3>\n` +
          `<div class="table-wrap"><table class="fields status-table"><thead><tr>` +
          `<th>Workstream Section</th><th>Goals</th><th>Done <code>[x]</code></th><th>Partial <code>[~]</code></th><th>Open <code>[ ]</code></th>` +
          `</tr></thead><tbody>${msRows}` +
          `<tr class="total"><td><strong>Total across ${rm.masterSections.length} workstreams</strong></td><td class="num">${m.total}</td><td class="num">${m.verified}</td><td class="num">${m.partial}</td><td class="num">${m.planned}</td></tr>` +
          `</tbody></table></div>\n`;
      }

      if (rm.statusUpdates.length) {
        const sRows = rm.statusUpdates.map((u) => `<tr><td><code>${esc(u.date)}</code></td><td>${esc(u.title)}</td></tr>`).join('');
        html += `<h3>Recent Status Milestones (<code>STATUS.md</code>)</h3>\n` +
          `<div class="table-wrap"><table class="fields"><thead><tr><th>Date</th><th>Recorded Handoff Milestone</th></tr></thead><tbody>${sRows}</tbody></table></div>\n`;
      }

      return html;
    },

    'roadmap-phases': () => {
      let html = `<div class="filter-bar" data-filter-table>` +
        `<button class="btn is-on" type="button" data-filter="all">All (${rm.totals.total})</button>` +
        `<button class="btn" type="button" data-filter="verified">Done [x] (${rm.totals.verified})</button>` +
        `<button class="btn" type="button" data-filter="partial">Partial [~] (${rm.totals.partial})</button>` +
        `<button class="btn" type="button" data-filter="planned">Open [ ] (${rm.totals.planned})</button>` +
        `<span class="muted" data-filter-count></span></div>\n`;

      for (const ph of rm.phases) {
        html += `<h2 id="phase-${escAttr(ph.id.toLowerCase())}">${esc(ph.id)}: ${esc(ph.title)} <span class="count">${ph.items.length}</span></h2>\n`;
        html += phaseBar(ph.counts, `${ph.id} progress`);
        const rows = ph.items.map((it) => (
          `<tr data-status="${escAttr(it.status)}">` +
          `<td>${badge(it.status)}</td>` +
          `<td>${it.sub ? `<code>${esc(it.sub.split(' ')[0])}</code>` : `<code>${esc(ph.id)}</code>`}</td>` +
          `<td>${esc(it.text)}</td></tr>`
        )).join('');
        html += `<div class="table-wrap"><table class="fields tasks"><thead><tr>` +
          `<th>Status</th><th>Track</th><th>Checklist Item (from <code>NEXT_TODO.md</code>)</th>` +
          `</tr></thead><tbody>${rows}</tbody></table></div>\n`;
      }

      if (rm.gates.length) {
        const gRows = rm.gates.map((g) => (
          `<tr><td><code>${esc(g.id)}</code></td><td>${esc(g.level)}</td><td>${esc(g.proof)}</td><td>${esc(g.blocks)}</td></tr>`
        )).join('');
        html += `<h2 id="release-gates">Ordered Test Ladder &amp; Release Gates (G0–G9)</h2>\n` +
          `<div class="table-wrap"><table class="fields"><thead><tr>` +
          `<th>Gate</th><th>Test Level</th><th>Required Proof</th><th>Blocks Next Gate?</th>` +
          `</tr></thead><tbody>${gRows}</tbody></table></div>\n`;
      }

      if (rm.cppMilestones.length) {
        const cRows = rm.cppMilestones.map((m) => (
          `<tr><td><code>${esc(m.id)}</code></td><td><strong>${esc(m.title)}</strong></td>` +
          `<td>${esc(m.goal)}</td><td>${esc(m.deliverables.join(' · '))}</td></tr>`
        )).join('');
        html += `<h2 id="distributed-cpp-milestones">C++20 Distributed Runtime Milestones (M0–M8)</h2>\n` +
          `<div class="table-wrap"><table class="fields"><thead><tr>` +
          `<th>Milestone</th><th>Title</th><th>Goal</th><th>Deliverables (<code>P2P-AI-Distributed/CPP/docs/ROADMAP.md</code>)</th>` +
          `</tr></thead><tbody>${cRows}</tbody></table></div>\n`;
      }

      return html;
    },
  };
}

/**
 * File: site/tools/lib/envscan.mjs
 * Purpose: Scan P2P-AI Go, TypeScript, Python, Rust, C/C++, shell, and Docker
 *          Compose source files for environment variable NAMES only (`GATEWAY_*`,
 *          `P2P_*`, `NODE_*`, `OLLAMA_*`, `FEDERATION_*`, `STUN_*`, `WINBOX_*`,
 *          `NEXUS_*`) so the site's environment-variable index is complete by
 *          construction and cannot drift from source code.
 *
 * Inputs:  source files under fixed repository directories (read only).
 * Outputs: `Map<string, { files: Array<{file:string,line:number}>, testOnly: boolean, doc: string }>`.
 *
 * Trust boundary: repository files are scanned as UTF-8 text; only variable
 *          NAMES and scrubbed leading comments are collected — never values or
 *          runtime process environments.
 *
 * Security controls:
 *   - CWE-200 / CWE-532: only variable NAMES are extracted (never values or `.env`
 *     secrets); extracted comments pass through `scrubText()`.
 *   - CWE-22: walks only fixed repository roots, skipping build/vendor/git/site dirs.
 *   - CWE-1333 (ReDoS): single-pass linear regular expressions per line.
 *   - CWE-400: skips files larger than 4 MiB.
 *
 * Dependencies: Node standard library (`fs`, `path`), `./scrub.mjs`.
 */

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, posix } from 'node:path';
import { scrubText } from './scrub.mjs';

const SKIP = new Set([
  'node_modules', 'target', 'dist', 'build', '.git', 'coverage', '.venv', 'venv',
  '__pycache__', 'gen', 'vendor', 'HistoryTest', 'site', '.next', 'out',
]);

const ROOTS = [
  'P2P-AI-Gateways',
  'P2P-AI-Nodes',
  'P2P-AI-Distributed',
  'P2P-AI-Clients',
  'P2P-AI-Web',
  'P2P-AI-Desktop',
  'decentralized',
  'deploy',
  'scripts',
];

const TOP_FILES = ['docker-compose.yml', 'docker-compose.direct.yml'];

const EXT = /\.(go|ts|tsx|js|mjs|cjs|py|rs|cpp|cc|cxx|h|hpp|yml|yaml|sh|ps1)$/;
const PREFIX_HINT = /(?:GATEWAY_|P2P_|NODE_|OLLAMA_|FEDERATION_|STUN_|WINBOX_|NEXUS_)/;
// SECURITY: captures environment variable NAMES only, never assigned values (CWE-200).
const NAME_RE = /(?:["'`]|\$\{?|\b)((?:GATEWAY|P2P|NODE|OLLAMA|FEDERATION|STUN|WINBOX|NEXUS)_[A-Z0-9_]{2,})(?:["'`]|\}|\s*[:=]|(?![A-Z0-9_]))/g;

/** Ignore noisy third-party Node.js/compiler symbols that are not P2P-AI config vars. */
const IGNORE_NAMES = new Set([
  'NODE_ENV',
  'NODE_OPTIONS',
  'NODE_PATH',
  'NODE_EXTRA_CA_CERTS',
  'NODE_TLS_REJECT_UNAUTHORIZED',
  'NODE_VERSION',
]);

function walk(repo, dir, out) {
  const abs = join(repo, dir);
  if (!existsSync(abs)) return;
  for (const name of readdirSync(abs).sort()) {
    if (SKIP.has(name)) continue;
    const rel = posix.join(dir, name);
    const st = statSync(join(repo, rel));
    if (st.isDirectory()) walk(repo, rel, out);
    else if (EXT.test(name) && st.size < 4_000_000) out.push(rel);
  }
}

/**
 * Scan the P2P-AI repository for environment variable names.
 * @param {string} repo absolute repository root
 * @returns {Map<string, { files: Array<{file:string,line:number}>, testOnly: boolean, doc: string }>}
 */
export function scanEnv(repo) {
  const files = [];
  for (const f of TOP_FILES) if (existsSync(join(repo, f))) files.push(f);
  for (const r of ROOTS) walk(repo, r, files);

  const out = new Map();
  for (const file of files) {
    const text = readFileSync(join(repo, file), 'utf8').replace(/\r\n/g, '\n');
    if (!PREFIX_HINT.test(text)) continue;
    const lines = text.split('\n');
    const isTestFile = /(^|\/)tests?\//.test(file) || /_test\.(go|rs|py)$/.test(file)
      || /\.test\.[a-z]+$/.test(file) || /\.spec\.[a-z]+$/.test(file) || /\/test_[^/]+\.py$/.test(file);

    for (let i = 0; i < lines.length; i += 1) {
      const line = lines[i];
      if (!PREFIX_HINT.test(line)) continue;
      NAME_RE.lastIndex = 0;
      let m;
      while ((m = NAME_RE.exec(line)) !== null) {
        const name = m[1];
        if (IGNORE_NAMES.has(name)) continue;
        // Skip C/C++ header guards like `P2P_AI_FOO_H` or `NEXUS_FOO_HPP`.
        if (/_H(?:PP)?$/.test(name) && /\.(h|hpp)$/.test(file)) continue;
        if (!out.has(name)) out.set(name, { files: [], testOnly: true, doc: '' });
        const entry = out.get(name);
        if (entry.files.length < 6 && !entry.files.some((f) => f.file === file)) {
          entry.files.push({ file, line: i + 1 });
        }
        if (!isTestFile) entry.testOnly = false;
        if (!entry.doc && !isTestFile) {
          const docLines = [];
          for (let j = i - 1; j >= 0 && j >= i - 5; j -= 1) {
            const c = /^\s*(?:\/\/\/?|#)\s?(.*)$/.exec(lines[j]);
            if (!c) break;
            docLines.unshift(c[1]);
          }
          const joined = scrubText(docLines.join(' ').trim());
          if (joined.length > 10) entry.doc = joined.length > 360 ? `${joined.slice(0, 357)}…` : joined;
        }
      }
    }
  }
  return new Map([...out].sort((a, b) => a[0].localeCompare(b[0])));
}

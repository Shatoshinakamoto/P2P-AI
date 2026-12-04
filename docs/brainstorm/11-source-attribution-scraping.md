# 11 · Source attribution and AI scraping: where the answer came from, and who may be asked

<!--
  Purpose: design how a result carries its sources — repositories, files, pages, papers, authors and licences —
  and how P2P-AI asks permission to look at them. The owner's rules: default to using AI to scrape, make local
  scraping optional, check multiple sources (GitHub, GitKraken and other GitHub alternatives), and attribute
  what was used. The part that is easy to get wrong is not the fetching; it is the record, the licence check
  and the person who can say no.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): the volunteer's or the gateway's egress (the node-net design's egress
  proxy, built), the public web and a user's private account token, a source's terms and robots, the project's
  private code, the credit ledger, and the person who supplied a source.
  Status: brainstorm 2026-12-03, proposed. Nothing here is built. The fetching half exists and is off by
  default (web_fetch and web_search, docs/features/web-fetch.md and web-search.md); the record, the policy and
  the attribution are new.
-->

## 1. What exists today

| Piece | What it does | The gap |
|---|---|---|
| `web_fetch` (gateway tool, toolkit `web` 0.1.0) | GET one page through the egress proxy: GET only, 2 MB, 20 s, text/HTML, no cookies, private addresses refused, operator allow-list, approval of a new host, off by default | Returns text. It does not record where the text came from, who may be asked again, or what the source's terms allow |
| `web_search` and `docs_lookup` (2026-11-17) | Search with an operator-chosen provider (or SearXNG) and read docs | Same: a list of URLs, no record, no policy |
| Egress proxy (built 2026-11-11) | Resolves names itself, refuses private ranges, logs host/status/bytes | No notion of "this source is a person's code and must be attributed" |
| `contributor-credits.md` | Credits **nodes** that served tokens (contribution ledger, 7-day hold, strikes) | Not source attribution: it pays the machine, not the author or the repo |
| `docs/features/tool-capability-plan.md` | Assessment of web tools, with the SSRF and prompt-injection reasons they sit on the gateway, not the node | Nothing about attribution or source policy |
| MCP adapters and git tools | `git_show`, `git_blame`, `git_grep` in the sandbox; adapters for GitHub-style services | No "which commit or page did this come from" record on a chat answer |

So fetching is solved carefully and locally. What is missing is the **two things the owner asked for that are not
fetching**: (a) a source record that travels with an answer, and (b) a policy that decides, per source, whether
the AI may go get it at all.

## 2. D27: one answer, one source list

Every answer that used outside material carries a **source block**, whether it came from the web, from a repo the
volunteer or the user supplied, or from a model's own knowledge (which is not a source and must not be dressed up
as one).

```mermaid
flowchart LR
  Q[question / task] --> R1[fetch: web, repo, docs<br/>through the egress path]
  R1 --> S1[source record<br/>id, url or commit, date, licence,<br/>who fetched, what it contained]
  S1 --> P[passage into the answer<br/>quoted or summarised, marked]
  P --> A[answer with the source block]
  A --> U[user: accept, correct,<br/>remove a source, ask again]
  U --> R2[learn: next time this source<br/>is allowed / blocked / preferred]
```

### 2.1 The source record

One record per source use, kept with the run and the answer:

| Field | Why |
|---|---|
| `source_id` | stable, so the same page or commit can be reused and counted once |
| `kind` | `web-page`, `repo-file`, `repo-commit`, `docs`, `paper`, `user-file`, `model-knowledge` |
| `location` | URL, or `owner/repo@commit:path` — a commit, not a branch, so the record does not rot |
| `fetched_at` and `fetched_by` | when and through which gateway/node (the egress log already has host, status, bytes) |
| `author_or_owner` | the person or organisation that should be credited, from the page/repo metadata, not guessed from the URL |
| `licence` | the licence or terms in force at that commit/date, and whether it permits the use (see 2.3) |
| `terms` | robots/ToS state at fetch time (`allowed`, `disallowed`, `unknown`) — **unknown is a decision to ask, not to assume** |
| `what_was_used` | the passage or the function, short enough to check |
| `attribution_text` | the exact credit line the answer should show |
| `consent` | `public`, `user-supplied`, `asked-and-allowed`, `denied` |

Two rules sit behind the table:

* **A commit, not a branch.** A repo record points at a commit sha, so the record stays true when the repo moves.
* **Unknown terms are not permission.** If the terms or robots say nothing, the default is to ask the operator
  (or the person who supplied the source), not to fetch again.

### 2.2 How an answer uses it

* **Quoted or summarised, always marked.** The answer says which sentences came from which source, in the same
  style as a footnote, with the source block at the end. No unattributed lift.
* **Model knowledge is labelled.** If the model answered from its own weights, the source block says
  `model-knowledge` and the answer is marked "from the model, not checked here". That distinction is the whole
  point of the feature: it stops a plausible-sounding answer from looking sourced.
* **The source block is part of the artifact.** It is saved with the run and shown in the develop tab (page 10)
  and in any export, so the record survives the conversation.

## 3. D28: the scraping policy — default AI, local optional, many sources

The owner's rules, turned into a policy engine with three layers.

### 3.1 The three layers

1. **What the AI may do by default.** AI-driven scraping is the default: the assistant plans the fetches, follows
   links, tries mirrors and alternates, and chooses sources. A human does not click each page.
2. **Local scraping is optional, not default.** The same policy can run on the volunteer's machine with local
   tools (a local HTML-to-text, a local index, an offline copy) so nothing leaves the machine. This is the
   "optional local" switch, per source and per project.
3. **Many sources, not one.** A question that needs evidence asks more than one source and records each: the
   primary repo, a mirror, the docs, the issue tracker, the paper. Conflicting records are shown, not silently
   resolved.

```mermaid
flowchart TD
  S[source to fetch] --> T{terms and robots}
  T -->|allowed| A[AI fetch: assistant plans,<br/>mirrors, alternates]
  T -->|disallowed| B[ask the operator<br/>or use a supplied copy]
  T -->|unknown| C[ask: allow once, allow for this<br/>project, or use local only]
  A --> R[source record]
  B --> R
  C -->|local| L[local scrape: stays on the machine]
  C -->|denied| N[no fetch; answer from<br/>supplied files or model-knowledge]
  L --> R
  R --> M[many sources for the same claim]
  M --> F[final answer with source block]
```

### 3.2 Sources and what "many" means

| Source | What it is good for | What to record | Notes |
|---|---|---|---|
| GitHub (and the public alternatives: GitLab, Codeberg, Gitea, sourceforge-style mirrors) | code, issues, releases, licences | `owner/repo@commit:path`, licence file, the repo's terms | The licence file is the authority, not the repo description |
| GitKraken and similar | a view of the same repos (and private ones the user is signed into) | the same record, plus the account that was used | It is a window on the same source; do not count it as a second independent source |
| Docs sites and package registries | current API behaviour | URL + version + fetch date | Prefer version-pinned docs |
| Papers and preprints | methods and results | DOI/arXiv id + version | Check the version the claim matches |
| A user's private repo or folder | their own code | `user-supplied`, who supplied it | Never fetched from the network; it is already local |
| The model's own knowledge | a starting point | `model-knowledge`, marked | Not a source for a fact that needs checking |

**Independence matters.** Two mirrors of the same page are one source. A repo and its fork are one source. The
policy counts distinct *origins*, not requests, when it says "three sources".

### 3.3 Who decides, and how a person says no

* **Per project, per source class.** A project can say "fetch public docs, ask before code sites, never my
  private repos, prefer the local index".
* **The person who supplied a source approves its use.** If a user pastes a repo, the record says
  `user-supplied` and the source is theirs; the network does not scrape it further without asking.
* **One-word answers.** `allow once`, `allow this project`, `allow this source forever`, `local only`, `deny` —
  remembered per source, shown in the develop tab's source list, and reversible.
* **The volunteer's machine has a say.** On a node, the egress policy from `node-net-compose-desktop-design.md`
  (operator allow-list, no private ranges, GET only, caps) still applies. A source the node may not reach is a
  `denied` record, not a silent retry.

## 4. Licences and terms: the part that can hurt

Fetching is not the same as reusing. A page can be fetched and still not be copied, redistributed or used to
train. The record carries the licence and a plain reading of what it allows; the policy does not give legal
advice, it makes the question visible.

| Use | What to check | Default when unknown |
|---|---|---|
| Read and summarise for the project | the page's terms and robots; the repo's licence if code is copied | record `unknown`, ask |
| Copy code into a project | the repo's licence file and its terms; attribution where required | do not copy; ask |
| Redistribute (a bundle, a model, a package) | the licence's redistribution terms; the NOTICE/attribution rules | do not redistribute without a human check |
| Use to train or improve a model | the terms and the licence; many sources forbid it | do not; ask |
| Private or private-account sources | who is allowed to see them, and the account's terms | only the owner's own copy |

The practical rule for P2P-AI: **the network fetches; the person who will ship the result approves the use.**
The gateway can automate the first and must never automate the second.

## 5. Security and abuse

| Threat | Control | Reference |
|---|---|---|
| A malicious page injects instructions into the answer | fetched text is untrusted data, framed as such; it cannot grant a source or change the policy | OWASP LLM01, LLM02; CWE-94 |
| SSRF through a source URL | the egress proxy resolves names itself and refuses private ranges, loopback and link-local; the gateway does not fetch directly | CWE-918; the built egress proxy |
| A source that is really the volunteer's private data | private sources are `user-supplied` only; the node policy blocks private ranges; no crawler over a LAN | CWE-359, NIST AC-4 |
| Scraping overload or abuse of a volunteer's IP | GET only, caps per run and per host, rate limits, the volunteer's own log, the ability to block a source | CWE-400, CWE-770; NIST SC-5 |
| A source record becomes a leak of private content | the record stores a short `what_was_used`, not the whole page; full text stays where it came from and is not exported by default | CWE-200, CWE-532 |
| Attribution is wrong or missing | the record is generated at fetch time by the fetcher, not by the model; the model can summarise but not invent a source id | CWE-345 |
| Someone uses the AI scraper to harass or to bypass a paywall | paywalls and logins are not scraped; the policy has a "no bypassing access controls" rule | OWASP ASVS V5, the site's terms; NIST CM-7 |

## 6. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | One question with 3 real sources: answer with the source block; a second person checks each quote against the record | Every quote matches its record; 100 % of claims have a source or a `model-knowledge` label | No private sources; off by default until approved |
| 2 | Terms `allowed` / `disallowed` / `unknown` on 10 pages: does the policy ask where it should? | Asks on `unknown`, refuses on `disallowed`, never fetches on `denied` | Operator allow-list; egress log |
| 3 | AI scrape vs local-only scrape on the same page, one volunteer machine | Same answer quality, no data left the machine in local-only mode | Local-only is a per-source choice, not a silent default |

## 7. What this changes in code

* The gateway's `web_fetch`/`web_search` path gains a **source record** written on every fetch (id, commit/url,
  date, terms state, what was used, attribution text) and returned with the result.
* The egress proxy keeps its existing policy; the new policy sits above it (which sources, who may ask), not
  inside it (how the request is made).
* The answer/artifact path carries the source block: the chat UI, the IDE artifact pane and the develop tab all
  show the same record.
* The credit ledger (`contributor-credits.md`) stays about nodes. A separate **source ledger** credits authors
  and repos; the two are deliberately different numbers.
* Docs: `docs/features/source-attribution.md` when built, with the record schema, the policy table and the
  command page; this page is the brainstorm.
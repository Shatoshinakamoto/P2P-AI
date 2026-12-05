// Renders Auto Improve proposals as Markdown for download (Experimental page).
//
// Inputs: proposals as the gateway returned them (model-written text, untrusted). Output: a Markdown string.
// Security: the text is only written into a file the user downloads; nothing here is executed or fetched. Markdown
// control characters at line starts and link syntax are neutralised, and sources are listed as inline code, never as
// links, so a hostile proposal cannot smuggle a clickable link or HTML into the user's notes (CWE-79, CWE-1021).
export type ProposalLike = { title: string; kind: string; effort: string; state: string; rationale: string; steps: string[]; sources: string[] };

const clean = (s: string) => s.replace(/[\u0000-\u001f\u007f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]+/g, " ").replace(/[<>`\[\]]/g, (c) => `\\${c}`).trim();

/** Markdown for the given proposals; `onlyAccepted` keeps the ones a person accepted. */
export function proposalsToMarkdown(items: ProposalLike[], onlyAccepted = false): string {
  const list = onlyAccepted ? items.filter((p) => p.state === "accepted") : items;
  const out = ["# Auto Improve proposals", "", "_Written by a model. Check every claim and source before relying on it._", ""];
  for (const p of list) {
    out.push(`## ${clean(p.title)}`, "", `- Kind: ${clean(p.kind)} · Effort: ${clean(p.effort)} · State: ${clean(p.state)}`, "", clean(p.rationale), "");
    p.steps.forEach((s, i) => out.push(`${i + 1}. ${clean(s)}`));
    if (p.steps.length) out.push("");
    if (p.sources.length) out.push(`Sources (not fetched): ${p.sources.map((u) => "`" + u.replace(/[`\s]/g, "") + "`").join(" ")}`, "");
  }
  if (list.length === 0) out.push("_No proposals._", "");
  return out.join("\n");
}

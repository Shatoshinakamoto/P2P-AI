// Tests for the proposals Markdown export: hostile model text cannot become links, HTML or code fences.
import { describe, expect, it } from "vitest";
import { proposalsToMarkdown } from "@/lib/proposals-md";

const p = (over: Partial<Parameters<typeof proposalsToMarkdown>[0][number]> = {}) => ({ title: "Add a CLI", kind: "feature", effort: "small", state: "accepted", rationale: "Because.", steps: ["write docs"], sources: ["https://example.com/a"], ...over });

describe("proposalsToMarkdown", () => {
  it("renders title, steps and sources as inline code", () => {
    const md = proposalsToMarkdown([p()]);
    expect(md).toContain("## Add a CLI");
    expect(md).toContain("1. write docs");
    expect(md).toContain("`https://example.com/a`");
  });
  it("can keep only accepted proposals", () => {
    const md = proposalsToMarkdown([p(), p({ title: "Other", state: "dismissed" })], true);
    expect(md).toContain("Add a CLI");
    expect(md).not.toContain("Other");
  });
  it("neutralises links, HTML, control characters and fences", () => {
    const md = proposalsToMarkdown([p({ title: "[x](javascript:alert(1)) <img src=x onerror=1>", rationale: "```\nrm -rf\n```\u202e", sources: ["https://e.com/`a b`"] })]);
    expect(md.includes("[x](")).toBe(false); // brackets are escaped, so no link
    expect(md).not.toMatch(/(^|[^\\])</); // every "<" is backslash-escaped, so no HTML
    expect(md).not.toContain("```");
    expect(md).not.toContain("\u202e");
    expect(md).toContain("`https://e.com/ab`");
  });
  it("says so when there is nothing", () => {
    expect(proposalsToMarkdown([])).toContain("_No proposals._");
  });
});

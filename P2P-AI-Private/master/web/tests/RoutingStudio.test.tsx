// File: master/web/tests/RoutingStudio.test.tsx
// Purpose: the routing studio page: the comparison table shows calculations.md's numbers, presets change lanes,
//   a hostile pasted profile is refused without being rendered as HTML (CWE-79) and over-long pastes are refused
//   before parsing (CWE-400), and the page makes no network calls.
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { RoutingStudio, clampP, compareStrategies } from "../src/pages/RoutingStudio";
import { DEFAULT_MODEL, defaultProfile } from "../src/routing";

afterEach(cleanup);

describe("RoutingStudio", () => {
  it("compareStrategies: climb is about 1/6 of top-only (10.24 / 64)", () => {
    const rows = compareStrategies(defaultProfile(), DEFAULT_MODEL);
    const climb = rows.find((r) => r.strategy === "climb")!;
    expect(climb.vsTop).toBeCloseTo(0.16, 2);
    expect(rows).toHaveLength(8);
  });
  it("renders the table and the rounds calculator without fetching", () => {
    const spy = vi.spyOn(globalThis, "fetch");
    render(<RoutingStudio />);
    const table = screen.getByRole("table", { name: "Strategy comparison" });
    expect(within(table).getByText("climb").closest("tr")!.textContent).toContain("10.24");
    expect(screen.getByTestId("rounds").textContent).toBe("9");
    expect(spy).not.toHaveBeenCalled();
    spy.mockRestore();
  });
  it("a preset sets the lanes in the JSON", () => {
    render(<RoutingStudio />);
    fireEvent.change(screen.getByLabelText("Engine preset"), { target: { value: "ollama" } });
    const json = JSON.parse(screen.getByTestId("profile-json").textContent!);
    expect(json.engines.planner).toEqual(["ollama"]);
  });
  it("unchecking every lane of a role shows a fixed problem text instead of numbers", () => {
    render(<RoutingStudio />);
    fireEvent.change(screen.getByLabelText("Engine preset"), { target: { value: "ollama" } });
    const verifier = screen.getByText("verifier").closest("fieldset")!;
    fireEvent.click(within(verifier).getByLabelText("tools-node"));
    expect(screen.getByRole("alert").textContent).toContain("engines.verifier");
    expect(screen.queryByRole("table")).toBeNull();
  });
  it("a hostile pasted profile is refused and stays text", () => {
    render(<RoutingStudio />);
    fireEvent.change(screen.getByLabelText("Paste a profile"), { target: { value: JSON.stringify({ ...defaultProfile(), name: "<img src=x onerror=alert(1)>" }) } });
    fireEvent.click(screen.getByText("Load"));
    expect(screen.getByRole("status").textContent).toContain("Refused");
    expect(document.querySelector("img")).toBeNull();
    fireEvent.change(screen.getByLabelText("Paste a profile"), { target: { value: "x".repeat(20000) } });
    fireEvent.click(screen.getByText("Load"));
    expect(screen.getByRole("status").textContent).toContain("Too long");
  });
  it("a valid pasted profile loads", () => {
    render(<RoutingStudio />);
    fireEvent.change(screen.getByLabelText("Paste a profile"), { target: { value: JSON.stringify({ ...defaultProfile(), strategy: "council" }) } });
    fireEvent.click(screen.getByText("Load"));
    expect(screen.getByRole("status").textContent).toBe("Loaded.");
    expect((screen.getByLabelText("Strategy") as HTMLSelectElement).value).toBe("council");
  });
  it("clampP keeps typed probabilities in [0, 1]", () => {
    expect(clampP("2")).toBe(1); expect(clampP("-1")).toBe(0); expect(clampP("abc")).toBe(0); expect(clampP("0.4")).toBe(0.4);
  });
});

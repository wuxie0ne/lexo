import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { shell } from "../api/lexo";
import { Guide } from "./Guide";

vi.mock("../api/lexo", () => ({ shell: vi.fn() }));
vi.mock("@wailsio/runtime", () => ({ Events: { On: () => () => {} } }));
afterEach(() => { vi.resetAllMocks(); vi.unstubAllGlobals(); });

it("renders a misspelled word without history and reports the diagnostic frame", async () => {
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) => { fn(); return 1; });
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  const api = vi.mocked(shell);
  api.mockResolvedValueOnce({
    TestID: 3, English: "", Source: "",
    Hints: { Left: "confim", Right: "", Lines: [], Words: [
      { Text: "confirm", Base: "confirm", Meaning: "确认", IPA: "", Phones: "" },
    ] },
  });
  const view = render(<Guide />);
  expect(await screen.findByText("本地联想 · 测试")).toBeInTheDocument();
  expect(view.container.querySelector(".hint button")).toHaveTextContent("confirm");
  expect(view.container.querySelector(".repair")).toHaveTextContent("r");
  await waitFor(() => expect(api).toHaveBeenCalledWith("GuidePainted", 3));
  await act(async () => fireEvent.click(screen.getByLabelText("关闭悬浮窗")));
  expect(api).toHaveBeenCalledWith("DismissGuide");
});

it("keeps three suggestions for an exact match with a pinned sentence", async () => {
  vi.mocked(shell).mockResolvedValueOnce({
    English: "Please confirm.", Source: "请确认。",
    Hints: { Left: "confirm", Right: "", Lines: [], Words:
      ["confirm", "confirmation", "confirmed"].map(Text => ({
        Text, Base: Text, Meaning: "", IPA: "", Phones: "",
      })),
    },
  });
  const view = render(<Guide />);
  await screen.findByText("目标句");
  expect(Array.from(view.container.querySelectorAll(".hint button"), b => b.textContent))
    .toEqual(["confirm", "confirmation", "confirmed"]);
});

it("acknowledges real input separately from a preview", async () => {
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) => { fn(); return 1; });
  vi.stubGlobal("cancelAnimationFrame", vi.fn());
  const api = vi.mocked(shell);
  api.mockResolvedValueOnce({
    LiveID: 4, English: "", Source: "",
    Hints: { Left: "conf", Right: "", Lines: [], Words: [
      { Text: "confirm", Base: "confirm", Meaning: "", IPA: "", Phones: "" },
    ] },
  });
  render(<Guide />);
  await screen.findByText("本地联想");
  await waitFor(() => expect(api).toHaveBeenCalledWith("GuideLivePainted", 4));
  expect(api).not.toHaveBeenCalledWith("GuidePainted", 4);
});

it("sizes the native guide to its contents and releases the observer on close", async () => {
  let measure!: () => void;
  const disconnect = vi.fn();
  vi.stubGlobal("ResizeObserver", class {
    constructor(callback: () => void) { measure = callback; }
    observe() {}
    disconnect = disconnect;
  });
  const api = vi.mocked(shell);
  api.mockResolvedValueOnce({
    English: "Please confirm.", Source: "请确认。",
    Hints: { Left: "", Right: "", Lines: [], Words: [] },
  });
  const view = render(<Guide />);
  const panel = await screen.findByRole("main");
  await waitFor(() => expect(measure).toBeTypeOf("function"));
  const bounds = vi.spyOn(panel, "getBoundingClientRect");
  for (const height of [72.3, 72.3, 131, 0, 72]) {
    bounds.mockReturnValue({ height } as DOMRect);
    measure();
  }
  expect(api.mock.calls.filter(([name]) => name === "ResizeGuide")).toEqual([
    ["ResizeGuide", 73], ["ResizeGuide", 131], ["ResizeGuide", 72],
  ]);
  view.unmount();
  expect(disconnect).toHaveBeenCalled();
});

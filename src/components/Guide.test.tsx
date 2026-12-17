import { act, fireEvent, render, screen } from "@testing-library/react";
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
  expect(api).toHaveBeenCalledWith("GuidePainted", 3);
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
  expect(api).toHaveBeenCalledWith("GuideLivePainted", 4);
  expect(api).not.toHaveBeenCalledWith("GuidePainted", 4);
});

import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { AppApi } from "../api/app";
import type { ComposeCandidate } from "../types/models";
import { ComposeBar } from "./ComposeBar";

const CANDIDATES: ComposeCandidate[] = [
  { tone: "casual", label: "地道口语/日常", text: "Let's wrap this up." },
  {
    tone: "professional",
    label: "简洁书面/专业",
    text: "Let's finalize this task.",
  },
  {
    tone: "technical",
    label: "技术/终端注释",
    text: "Complete remaining task items.",
  },
];

function makeApi(overrides: Partial<AppApi> = {}): AppApi {
  return {
    getSettings: vi.fn(),
    saveSettings: vi.fn(),
    testLlmConnection: vi.fn(),
    updateHotkey: vi.fn(),
    translatePopup: vi.fn(),
    generateCompose: vi.fn().mockResolvedValue(CANDIDATES),
    confirmComposeSelection: vi.fn().mockResolvedValue({
      id: 1,
      mode: "compose",
      entry_type: "sentence",
      source_text: "收尾这个任务",
      target_text: "Let's finalize this task.",
      tone: "professional",
      source_app: null,
      query_count: 1,
      analysis_json: null,
      created_at: 100,
      updated_at: 100,
    }),
    dismissCompose: vi.fn().mockResolvedValue(undefined),
    listHistory: vi.fn(),
    getHistoryDetail: vi.fn(),
    analyzeHistoryEntry: vi.fn(),
    toggleVocabStatus: vi.fn(),
    speakText: vi.fn(),
    listTtsVoices: vi.fn(),
    listTtsVoicePacks: vi.fn(),
    hidePopup: vi.fn(),
    openMainDetail: vi.fn(),
    openMainSettings: vi.fn(),
    ...overrides,
  };
}

describe("ComposeBar", () => {
  it("opens empty and auto-focused without debounce auto-generation", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<ComposeBar api={api} />);

    const input = screen.getByLabelText("Compose intent input");
    expect(input).toHaveValue("");
    expect(document.activeElement).toBe(input);

    await user.type(input, "收尾这个任务");
    await new Promise((r) => setTimeout(r, 50));
    expect(api.generateCompose).not.toHaveBeenCalled();
  });

  it("defers Enter, 1-3, and Escape to Chinese IME during composition", async () => {
    const api = makeApi();
    render(<ComposeBar api={api} />);

    const input = screen.getByLabelText("Compose intent input");
    fireEvent.change(input, { target: { value: "shouwei" } });
    fireEvent.compositionStart(input);
    fireEvent.keyDown(input, { key: "1" });
    fireEvent.keyDown(input, { key: "Enter" });
    fireEvent.keyDown(input, { key: "Escape" });
    fireEvent.compositionEnd(input);

    expect(api.generateCompose).not.toHaveBeenCalled();
    expect(api.dismissCompose).not.toHaveBeenCalled();
    expect(api.confirmComposeSelection).not.toHaveBeenCalled();
  });

  it("moves focus to candidates on Enter, supports Arrow/digit selection, and invalidates on edit", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<ComposeBar api={api} />);

    const input = screen.getByLabelText("Compose intent input");
    await user.type(input, "收尾这个任务{Enter}");

    const options = await screen.findAllByRole("option");
    expect(options).toHaveLength(3);
    expect(options[0]).toHaveAttribute("data-active", "true");

    // ArrowDown moves highlight to #2, digit 2 confirms #2
    const listbox = screen.getByRole("listbox");
    fireEvent.keyDown(listbox, { key: "ArrowDown" });
    expect(options[1]).toHaveAttribute("data-active", "true");

    fireEvent.keyDown(listbox, { key: "2" });
    await waitFor(() => {
      expect(api.confirmComposeSelection).toHaveBeenCalledWith(
        "收尾这个任务",
        "Let's finalize this task.",
        "professional",
      );
    });

    // Generate again, then edit input -> candidates immediately cleared
    await user.type(input, "再来一次{Enter}");
    expect(await screen.findAllByRole("option")).toHaveLength(3);
    await user.type(input, "修改");
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
  });

  it("drops stale response when input is edited while request is in flight", async () => {
    let resolveFirst!: (val: ComposeCandidate[]) => void;
    const firstPromise = new Promise<ComposeCandidate[]>((res) => {
      resolveFirst = res;
    });
    const api = makeApi({
      generateCompose: vi.fn().mockReturnValueOnce(firstPromise),
    });

    const user = userEvent.setup();
    render(<ComposeBar api={api} />);
    const input = screen.getByLabelText("Compose intent input");

    await user.type(input, "旧输入{Enter}");
    expect(api.generateCompose).toHaveBeenCalledWith("旧输入");

    // User edits input before firstPromise resolves
    await user.type(input, "新输入");
    resolveFirst(CANDIDATES);

    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
  });
});

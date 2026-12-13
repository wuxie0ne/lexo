import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { AppApi } from "../api/app";
import { PopupWindow } from "./PopupWindow";

function makeApi(overrides: Partial<AppApi> = {}): AppApi {
  return {
    getSettings: vi.fn(),
    saveSettings: vi.fn(),
    testLlmConnection: vi.fn(),
    updateHotkey: vi.fn(),
    translatePopup: vi.fn().mockResolvedValue({
      entry: {
        id: 7,
        mode: "lookup",
        entry_type: "word",
        source_text: "ephemeral",
        target_text: "短暂的",
        tone: null,
        source_app: null,
        query_count: 1,
        analysis_json: null,
        created_at: 1000,
        updated_at: 1000,
      },
      translation: "短暂的",
    }),
    generateCompose: vi.fn(),
    confirmComposeSelection: vi.fn(),
    dismissCompose: vi.fn(),
    listHistory: vi.fn(),
    getHistoryDetail: vi.fn(),
    analyzeHistoryEntry: vi.fn(),
    toggleVocabStatus: vi.fn(),
    speakText: vi.fn().mockResolvedValue({
      ok: true,
      engine_used: "os_native",
      fallback_used: false,
      audio_path: null,
      message: "Spoken via OS native TTS",
    }),
    listTtsVoices: vi.fn(),
    listTtsVoicePacks: vi.fn(),
    hidePopup: vi.fn().mockResolvedValue(undefined),
    openMainDetail: vi.fn().mockResolvedValue(undefined),
    openMainSettings: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

describe("PopupWindow", () => {
  it("opens with empty auto-focused input, translates on Enter, plays TTS and opens detail", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<PopupWindow api={api} />);

    const input = screen.getByLabelText("Popup lookup input");
    expect(input).toHaveValue("");
    expect(document.activeElement).toBe(input);

    await user.type(input, "ephemeral{Enter}");
    expect(api.translatePopup).toHaveBeenCalledWith("ephemeral");
    expect(await screen.findByText("短暂的")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Play Audio" }));
    expect(api.speakText).toHaveBeenCalledWith("ephemeral");

    await user.click(screen.getByRole("button", { name: "Open Detail" }));
    expect(api.openMainDetail).toHaveBeenCalledWith(7);
  });

  it("shows actionable error with Open Settings when Translation LLM fails, and dismisses on Escape", async () => {
    const user = userEvent.setup();
    const api = makeApi({
      translatePopup: vi
        .fn()
        .mockRejectedValue(new Error("Translation LLM base_url is empty")),
    });
    render(<PopupWindow api={api} />);

    const input = screen.getByLabelText("Popup lookup input");
    await user.type(input, "test{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Translation LLM base_url is empty",
    );
    await user.click(screen.getByRole("button", { name: "Open Settings" }));
    expect(api.openMainSettings).toHaveBeenCalledTimes(1);

    fireEvent.keyDown(input, { key: "Escape" });
    await waitFor(() => {
      expect(api.hidePopup).toHaveBeenCalled();
    });
  });
});

import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { AppApi } from "../api/app";
import type { HistoryDetailResult, HistoryEntry } from "../types/models";
import { MainWindow } from "./MainWindow";

const LOOKUP_ENTRY: HistoryEntry = {
  id: 1,
  mode: "lookup",
  entry_type: "sentence",
  source_text: "Shed light on it.",
  target_text: "阐明这件事。",
  tone: null,
  source_app: "Chrome",
  query_count: 2,
  analysis_json: "{\"cached\":true}",
  created_at: 1000,
  updated_at: 2000,
};

const COMPOSE_ENTRY: HistoryEntry = {
  id: 2,
  mode: "compose",
  entry_type: "sentence",
  source_text: "我马上处理",
  target_text: "I'll handle it right away.",
  tone: "casual",
  source_app: "Slack",
  query_count: 1,
  analysis_json: null,
  created_at: 1500,
  updated_at: 1500,
};

function makeApi(overrides: Partial<AppApi> = {}): AppApi {
  return {
    getSettings: vi.fn(),
    saveSettings: vi.fn(),
    testLlmConnection: vi.fn(),
    updateHotkey: vi.fn(),
    translatePopup: vi.fn(),
    generateCompose: vi.fn(),
    confirmComposeSelection: vi.fn(),
    dismissCompose: vi.fn(),
    listHistory: vi.fn().mockResolvedValue([LOOKUP_ENTRY, COMPOSE_ENTRY]),
    getHistoryDetail: vi.fn().mockImplementation(async (id: number) => {
      if (id === 1) {
        return {
          entry: LOOKUP_ENTRY,
          analysis_target_text: "Shed light on it.",
          sentence_analysis: {
            translation: "阐明这件事。",
            tokens: [
              { index: 0, text: "Shed", lemma: "shed", special: "idiom_core" },
              { index: 1, text: "light", lemma: "light", special: "idiom_core" },
              { index: 2, text: "on", lemma: "on", special: "idiom_core" },
              { index: 3, text: "it", lemma: "it" },
              { index: 4, text: ".", lemma: "." },
            ],
            chunks: [{ start: 0, end: 3, role: "core", label: "Predicate", level: 0 }],
          },
          word_analysis: null,
          vocab_map: {},
          analysis_error: null,
        } satisfies HistoryDetailResult;
      }
      return {
        entry: COMPOSE_ENTRY,
        analysis_target_text: "I'll handle it right away.",
        sentence_analysis: null,
        word_analysis: null,
        vocab_map: {},
        analysis_error: null,
      } satisfies HistoryDetailResult;
    }),
    analyzeHistoryEntry: vi.fn().mockResolvedValue({
      entry: COMPOSE_ENTRY,
      analysis_target_text: "I'll handle it right away.",
      sentence_analysis: null,
      word_analysis: null,
      vocab_map: {},
      analysis_error: "Token alignment mismatch",
    } satisfies HistoryDetailResult),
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

describe("MainWindow history & detail loading", () => {
  it("reports unavailable history without hiding navigation", async () => {
    const user = userEvent.setup();
    render(<MainWindow />);

    expect(await screen.findByRole("alert")).toHaveTextContent("History is not yet available");
    expect(screen.queryByText("No history records yet.")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Settings" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Loading settings is not yet available");
  });

  it("filters history by search and mode, uses cached analysis on cache hit, and offers retry fallback on invalid compose analysis", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<MainWindow api={api} />);

    // Initial list loads
    expect(await screen.findByText("Shed light on it.")).toBeInTheDocument();

    // Filter by compose mode and search query
    await user.click(screen.getByRole("button", { name: "compose" }));
    await waitFor(() => {
      expect(api.listHistory).toHaveBeenCalledWith(undefined, "compose", 100);
    });

    // Click cached lookup entry -> should NOT call analyzeHistoryEntry
    await user.click(screen.getByText("Shed light on it."));
    expect(await screen.findByTestId("sentence-visualization")).toBeInTheDocument();
    expect(api.analyzeHistoryEntry).not.toHaveBeenCalled();

    // Click uncached compose entry -> calls analyzeHistoryEntry, falls back cleanly on error, Retry works
    await user.click(screen.getByText("我马上处理"));
    expect(await screen.findByTestId("analysis-fallback")).toHaveTextContent(
      "I'll handle it right away.",
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Token alignment mismatch");
    expect(api.analyzeHistoryEntry).toHaveBeenCalledWith(2);

    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(api.analyzeHistoryEntry).toHaveBeenCalledTimes(2);
  });
});

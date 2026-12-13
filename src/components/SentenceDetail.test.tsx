import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { SentenceAnalysis, VocabStatus } from "../types/models";
import { SentenceDetail } from "./SentenceDetail";

const SAMPLE_ANALYSIS: SentenceAnalysis = {
  translation: "我偶然拿起的那本书阐明了这件事。",
  tokens: [
    { index: 0, text: "The", lemma: "the", special: null },
    { index: 1, text: "book", lemma: "book", special: null },
    { index: 2, text: "that", lemma: "that", special: null },
    { index: 3, text: "I", lemma: "I", special: null },
    {
      index: 4,
      text: "picked",
      lemma: "pick",
      special: "idiom_core",
      note: "pick up: 偶然拿起",
    },
    {
      index: 5,
      text: "up",
      lemma: "up",
      special: "idiom_core",
      note: "pick up: 偶然拿起",
    },
    { index: 6, text: "sheds", lemma: "shed", special: null },
    { index: 7, text: "light", lemma: "light", special: null },
    { index: 8, text: ".", lemma: "." },
  ],
  chunks: [
    { start: 0, end: 1, role: "core", label: "Subject", level: 0 },
    { start: 2, end: 5, role: "modifier", label: "Attributive Clause", level: 0 },
    { start: 3, end: 5, role: "nested", label: "Subordinate Clause", level: 1 },
    { start: 6, end: 7, role: "core", label: "Predicate", level: 0 },
  ],
};

describe("SentenceDetail", () => {
  it("renders restrained underlines, 3-category color precedence, and familiarity toggling", async () => {
    const user = userEvent.setup();
    const onToggleVocab = vi.fn();
    const onSpeak = vi.fn();
    const vocabMap: Record<string, VocabStatus> = {
      shed: "unknown",
      book: "review",
      pick: "mastered", // idiom_core should still show secondary accent
    };

    const { container } = render(
      <SentenceDetail
        analysis={SAMPLE_ANALYSIS}
        vocabMap={vocabMap}
        onToggleVocab={onToggleVocab}
        onSpeak={onSpeak}
      />,
    );

    expect(container.querySelectorAll('[data-chunk-role="core"]')).toHaveLength(2);
    expect(container.querySelectorAll('[data-chunk-role="modifier"]')).toHaveLength(1);
    expect(container.querySelectorAll('[data-chunk-role="nested"]')).toHaveLength(1);

    expect(screen.getByRole("button", { name: "sheds" })).toHaveClass("vocab-unknown");
    expect(screen.getByRole("button", { name: "picked" })).toHaveClass("vocab-idiom");
    expect(screen.getByRole("button", { name: "book" })).toHaveClass("vocab-review");
    expect(screen.getByRole("button", { name: "The" })).toHaveClass("vocab-default");

    await user.click(screen.getByRole("button", { name: "sheds" }));
    const popover = screen.getByTestId("vocab-popover");
    expect(popover).toHaveTextContent("sheds");

    await user.click(screen.getByRole("button", { name: "mastered" }));
    expect(onToggleVocab).toHaveBeenCalledWith("shed", "mastered");

    await user.click(screen.getByRole("button", { name: "Play Audio" }));
    expect(onSpeak).toHaveBeenCalledTimes(1);
  });
});

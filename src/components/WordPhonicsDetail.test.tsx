import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { WordPhonicsAnalysis } from "../types/models";
import { WordPhonicsDetail } from "./WordPhonicsDetail";

const KNIGHT_ANALYSIS: WordPhonicsAnalysis = {
  word: "knight",
  ipa: "/naɪt/",
  syllables: ["knight"],
  phonics: [
    { letters: "k", sound: "", kind: "silent" },
    { letters: "n", sound: "/n/", kind: "consonant" },
    { letters: "igh", sound: "/aɪ/", kind: "vowel" },
    { letters: "t", sound: "/t/", kind: "consonant" },
  ],
  meanings: [{ pos: "n.", zh: "骑士" }],
  examples: [{ en: "A brave knight.", zh: "一位勇敢的骑士。" }],
};

describe("WordPhonicsDetail", () => {
  it("renders multi-chunk phonics colors, IPA, syllables, and local TTS button", async () => {
    const user = userEvent.setup();
    const onToggleVocab = vi.fn();
    const onSpeak = vi.fn();

    const { container } = render(
      <WordPhonicsDetail
        analysis={KNIGHT_ANALYSIS}
        status="unknown"
        onToggleVocab={onToggleVocab}
        onSpeak={onSpeak}
      />,
    );

    expect(container.querySelectorAll('[data-phonics-kind="silent"]')).toHaveLength(1);
    expect(container.querySelectorAll('[data-phonics-kind="consonant"]')).toHaveLength(2);
    expect(container.querySelectorAll('[data-phonics-kind="vowel"]')).toHaveLength(1);

    expect(screen.getByText("/naɪt/")).toBeInTheDocument();
    expect(screen.getByText(/Syllables: knight/)).toBeInTheDocument();
    expect(screen.getByText("骑士")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Play Audio" }));
    expect(onSpeak).toHaveBeenCalledTimes(1);

    await user.click(screen.getByRole("button", { name: "review" }));
    expect(onToggleVocab).toHaveBeenCalledWith("knight", "review");
  });
});

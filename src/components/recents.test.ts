import { expect, it } from "vitest";
import { filterRecent, recentTexts } from "./recents";

it("keeps interrupted input intact and ignores empty sessions", () => {
  const saved = recentTexts([], "一\n  two");
  expect(recentTexts(saved, "  ")).toEqual(["一\n  two"]);
});

it("keeps the selected output ahead of its source, capped at 20 texts", () => {
  const old = Array.from({ length: 20 }, (_, i) => String(i));
  expect(recentTexts(old, "原文", "English")).toEqual(["English", "原文", ...old.slice(0, 18)]);
});

it("filters locally without reranking", () => {
  const texts = ["Check 文件", "检查文件", "recheck"];
  expect(filterRecent(texts, "CHECK")).toEqual([texts[0], texts[2]]);
  expect(filterRecent(texts, "文件")).toEqual(texts.slice(0, 2));
  expect(filterRecent(texts, "")).toEqual(texts);
});

it("shows a repeated draft only once at its newest position", () => {
  expect(filterRecent(["Check", "Check it", "Check"], "check")).toEqual(["Check", "Check it"]);
});

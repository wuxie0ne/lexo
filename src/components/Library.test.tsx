import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Study } from "./Study";
import { Workspace } from "./Library";
import { shell } from "../api/lexo";

vi.mock("../api/lexo", () => ({ shell: vi.fn() }));
vi.mock("@wailsio/runtime", () => ({ Events: { On: () => () => {} } }));
const api = vi.mocked(shell);
afterEach(() => { api.mockReset(); vi.unstubAllGlobals(); });

it("loads a passage without prefetching, drills down and restores context and scroll", async () => {
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) => fn());
  api.mockResolvedValueOnce({ kind: "passage", meaning: "段落", parts: [{ en: "Find out.", zh: "查明。" }] })
    .mockResolvedValueOnce({ kind: "sentence", meaning: "查清", parts: [{ en: "Find out.", zh: "查明。" }],
      chunks: [{ start: 0, end: 1, level: 0, role: "core", label: "主干" }],
      expressions: [{ en: "find out", zh: "弄清" }] })
    .mockResolvedValueOnce({ kind: "expression", meaning: "find out + 宾语", examples: [{ en: "Find out why.", zh: "查明原因。" }] })
    .mockResolvedValueOnce({ kind: "word", meaning: "v. 查明", ipa: "/faɪnd/", syllables: ["find"], phonics: [{ letters: "find", kind: "consonant" }] });
  const view = render(<Study english="Find out. Try it." />);
  await screen.findByText("段落");
  expect(api).toHaveBeenCalledTimes(1);
  view.container.scrollTop = 66;
  fireEvent.click(screen.getByText("Find out."));
  fireEvent.click(await screen.findByText("句法结构"));
  expect(view.container.querySelector(".chunk-core")).toHaveTextContent("Find out.");
  fireEvent.click(screen.getByText("find out"));
  expect(await screen.findByText("find out + 宾语")).toBeInTheDocument();
  expect(screen.getByText("Find out why.")).toBeInTheDocument();
  fireEvent.click(screen.getByText("← 返回"));
  fireEvent.click(screen.getByText("Find"));
  await screen.findByText("/faɪnd/");
  expect(api).toHaveBeenLastCalledWith("Analyze", expect.objectContaining({ context: "Find out.", english: "Find" }));
  fireEvent.click(screen.getByText("← 返回"));
  fireEvent.click(screen.getByText("← 返回"));
  expect(view.container.scrollTop).toBe(66);
  expect(api).toHaveBeenCalledTimes(4);
});

it("retains plain text, retries failed analysis and plays the selected group", async () => {
  api.mockRejectedValueOnce(new Error()).mockResolvedValueOnce({ kind: "sentence", parts: [{ en: "Check it", zh: "检查" }] }).mockResolvedValue(undefined);
  render(<Study english="Check it." translation="检查它。" />);
  await screen.findByText("解析失败，重试");
  expect(screen.getByText("检查它。")).toBeVisible();
  fireEvent.click(screen.getByText("解析失败，重试"));
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(await screen.findByLabelText("朗读 Check it"));
  expect(api).toHaveBeenLastCalledWith("Speak", "Check it", true);
  fireEvent.click(screen.getByText("停止"));
  expect(api).toHaveBeenLastCalledWith("StopSpeech");
});

it("searches and navigates both ways without auto-enrolment, then learns and deletes a record", async () => {
  vi.stubGlobal("confirm", () => true);
  const entry = { event: "x", english: "Please check.", source: "请检查。", result: "Please check.", kind: "output", created: 1 };
  const term = { term: "check", kind: "word", events: ["x"], status: "", suggested: true };
  api.mockImplementation(async name => name === "Library" ? { records: [entry], terms: [term] } : undefined);
  render(<Workspace />);
  await screen.findByText("请检查。");
  const search = screen.getByRole("searchbox");
  fireEvent.change(search, { target: { value: "nonexistent" } });
  expect(screen.queryByText("请检查。")).toBeNull();
  fireEvent.change(search, { target: { value: "请" } });
  fireEvent.click(screen.getByText("请检查。"));
  fireEvent.click(screen.getByText("check"));
  expect(api.mock.calls.every(([method]) => method === "Library")).toBe(true);
  await act(async () => fireEvent.click(screen.getByText("加入学习")));
  expect(api).toHaveBeenCalledWith("Learn", "word", "check", "review");
  fireEvent.click(screen.getByText("Please check."));
  fireEvent.click(screen.getByText("删除记录"));
  await waitFor(() => expect(api).toHaveBeenCalledWith("DeleteRecord", "x"));
});

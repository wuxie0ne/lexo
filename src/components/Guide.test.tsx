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

it("keeps three suggestions for an exact match below the first matching sentence", async () => {
  vi.mocked(shell).mockResolvedValueOnce({
    Hints: { Left: "confirm", Right: "", Lines: ["Please confirm."], Words:
      ["confirm", "confirmation", "confirmed"].map(Text => ({
        Text, Base: Text, Meaning: "", IPA: "", Phones: "",
      })),
    },
  });
  const view = render(<Guide />);
  await screen.findByText("本地联想");
  await waitFor(() => expect(view.container.querySelector(".example")).toHaveTextContent("Please confirm."));
  expect(view.container.querySelector(".guide-results > .example:first-child")).toBeTruthy();
  expect(screen.queryByText("目标句")).toBeNull();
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

it("keeps the full sentence accessible without requesting a native resize", async () => {
  const text = "Please confirm the meeting time and send us the revised agenda.";
  vi.mocked(shell).mockResolvedValueOnce({
    Hints: {Left:"",Right:"",Lines:[text],Words:[]},
  });
  render(<Guide />);
  expect(await screen.findByTitle(text)).toHaveTextContent(text);
  fireEvent.click(screen.getByText("解析"));
  expect(shell).toHaveBeenCalledWith("Inspect", expect.objectContaining({text,analyze:true}));
  expect(shell).not.toHaveBeenCalledWith("ResizeGuide", expect.anything());
});

it("shows a sentence and two words first and retains overflow candidates", async () => {
  vi.mocked(shell).mockResolvedValueOnce({
    Hints: {Left:"con",Right:"",Lines:["Confirm it.","Confirm the time.","Confirm receipt."],
      Words:["confirm","confirmation","confirmed"].map(Text => ({Text,Base:Text,Meaning:"确认",IPA:"x",Phones:""}))},
  });
  render(<Guide />);
  const list = await screen.findByLabelText("联想候选");
  expect(Array.from(list.children, row => row.className)).toEqual(
    ["example","hint","hint","example","example","hint"]);
  expect(list.children[1]).toHaveTextContent("/x/");
});

it("toggles the local guide pin independently of the insight window", async () => {
  const api = vi.mocked(shell);
  api.mockResolvedValueOnce({Pinned:true, Hints:{Left:"",Right:"",Lines:["Please confirm."],Words:[]}});
  render(<Guide />);
  const pin = await screen.findByRole("button", {name:"固定本地联想"});
  expect(pin).toHaveAttribute("aria-pressed", "true");
  fireEvent.click(pin);
  expect(api).toHaveBeenCalledWith("PinGuide", false);
});

it("pauses idle dismissal on hover and links only words clicked in a sentence", async () => {
  vi.mocked(shell).mockResolvedValueOnce({Hints:{Left:"con",Right:"",Lines:["Please confirm."],
    Words:[{Text:"confirm",Base:"confirm",Meaning:"确认；证实",IPA:"x",Phones:""}]}});
  const view = render(<Guide />);
  const main = await screen.findByRole("main");
  fireEvent.mouseEnter(main);
  expect(shell).toHaveBeenCalledWith("HoverGuide", true);
  expect(view.container.querySelector(".gloss")?.textContent).toBe("确认");
  expect(view.container.querySelector(".hint")?.getAttribute("title")).toContain("确认；证实");
  fireEvent.click(view.container.querySelector(".example-text button")!);
  expect(shell).toHaveBeenCalledWith("Inspect",expect.objectContaining({text:"Please",sentence:"Please confirm."}));
  fireEvent.click(view.container.querySelector(".hint button")!);
  expect(shell).toHaveBeenCalledWith("Inspect",expect.objectContaining({text:"confirm",sentence:""}));
  fireEvent.mouseLeave(main);
  expect(shell).toHaveBeenCalledWith("HoverGuide", false);
});

it("shows the dictionary capitalization while matching lowercase input", async () => {
  vi.mocked(shell).mockResolvedValueOnce({Hints:{Left:"chin",Right:"",Lines:[],
    Words:["China","Chinese"].map(Spelling => ({Spelling,Text:Spelling.toLowerCase(),
      Base:Spelling.toLowerCase(),Meaning:"中国",IPA:"",Phones:""}))}});
  render(<Guide />);
  const list = await screen.findByLabelText("联想候选");
  expect(Array.from(list.querySelectorAll(".spelling"), el => el.textContent)).toEqual(["China","Chinese"]);
  fireEvent.click(list.querySelector(".hint button")!);
  expect(shell).toHaveBeenCalledWith("Inspect",expect.objectContaining({text:"China"}));
});

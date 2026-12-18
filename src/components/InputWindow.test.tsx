import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it, vi } from "vitest";
import { InputWindow } from "./InputWindow";

function setup() {
  const api = {
    recent: ["Check code", "recheck", "检查\n文件"],
    generate: vi.fn(async (_text: string) => "First"),
    inspect: vi.fn(), close: vi.fn(),
  };
  render(<InputWindow {...api} />);
  const input = screen.getByRole<HTMLTextAreaElement>("textbox");
  return { ...api, input, key: (key: string) => fireEvent.keyDown(input, { key }),
    edit: (value: string) => fireEvent.change(input, { target: { value } }) };
}

it("opens with only an empty focused editor and unselected recents; collapses when empty", () => {
  const { input, edit, generate } = setup();
  expect(input).toHaveFocus();
  expect(input).toHaveValue("");
  expect(screen.getAllByRole("option", { selected: false })).toHaveLength(3);
  expect(input.parentElement?.children).toHaveLength(2);
  edit("xyz");
  expect(input.parentElement?.children).toHaveLength(1);
  expect(generate).not.toHaveBeenCalled();
});

it("browses a stable snapshot, restores the filter and refilters on edit", () => {
  const { input, edit, key } = setup();
  edit("check");
  key("ArrowDown");
  expect(input).toHaveValue("Check code");
  key("ArrowDown");
  expect(input).toHaveValue("recheck");
  key("ArrowUp");
  key("ArrowUp");
  expect(input).toHaveValue("check");
  key("ArrowDown");
  edit("code");
  expect(screen.getAllByRole("option")).toHaveLength(1);
});

it("leaves selection and copy to the editor and does not save mere browsing", async () => {
  const user = userEvent.setup();
  const { input, key, close } = setup();
  key("ArrowDown");
  expect(input).toHaveFocus();
  await user.keyboard("{Control>}a{/Control}");
  expect((await user.copy())?.getData("text/plain")).toBe("Check code");
  key("Escape");
  expect(close).toHaveBeenCalledWith("");
});

it("preserves native multiline navigation, Shift+Enter and IME confirmation", () => {
  const { edit, input, key, generate, close } = setup();
  edit("检查\n文件");
  input.setSelectionRange(1, 1);
  expect(key("ArrowDown")).toBe(true);
  expect(fireEvent.keyDown(input, { key: "Enter", shiftKey: true })).toBe(true);
  fireEvent.compositionStart(input);
  key("Enter"); key("Escape");
  fireEvent.compositionEnd(input);
  fireEvent.keyDown(input, { key: "Enter", keyCode: 229 });
  expect(generate).not.toHaveBeenCalled();
  expect(close).not.toHaveBeenCalled();
});

it("queries the original then presents one result without a second Enter",async()=>{
  const {edit,input,key,inspect,close}=setup();
  edit("中文");
  fireEvent.keyDown(input,{key:"Enter",ctrlKey:true});
  expect(inspect).toHaveBeenCalledWith("中文");
  await act(async()=>{key("Enter");key("Enter")});
  expect(close).toHaveBeenCalledExactlyOnceWith("中文","First");
});

it("ignores early confirmation and late responses after editing or dismissal", async () => {
  const { edit, key, input, generate, close } = setup();
  for (const cancel of [() => edit("改写"), () => key("Escape")]) {
    edit("原文");
    key("Enter"); key("Enter");
    cancel();
    await act(async () => {});
    expect(screen.queryByText("First")).not.toBeInTheDocument();
  }
  expect(input).toHaveValue("");
  expect(generate).toHaveBeenCalledTimes(2);
  expect(close).toHaveBeenCalledExactlyOnceWith("原文");
});

it("keeps the original on failure and lets the user retry", async () => {
  const { edit, input, generate, key,close } = setup();
  generate.mockRejectedValueOnce(new Error());
  edit("原文"); key("Enter");
  await screen.findByRole("alert");
  expect(input).toHaveValue("原文");
  key("Enter");
  await act(async()=>{});expect(close).toHaveBeenCalledWith("原文","First");
  expect(screen.queryByRole("alert")).toBeNull();
});

it("keeps keyboard selection when the pointer rests on a different row", () => {
  const { input, key } = setup();
  key("ArrowDown");
  const rows = screen.getAllByRole("option");
  fireEvent.mouseOver(rows[1]);
  expect(screen.getByRole("option", {selected:true})).toBe(rows[0]);
  expect(input).toHaveValue("Check code");
  fireEvent.click(rows[1]);
  expect(input).toHaveValue("recheck");
  expect(document.querySelector(".lexo-input footer")).toBeNull();
});

it("waits for Chinese IME confirmation and clears stale suggestions on edit", async () => {
  const suggest = vi.fn(async () => [{Text:"confirm", Base:"confirm", IPA:"", Phones:"", Meaning:"确认"}]);
  render(<InputWindow recent={[]} generate={vi.fn()} inspect={vi.fn()} close={vi.fn()} suggest={suggest}/>);
  const editor = screen.getByRole("textbox");
  fireEvent.compositionStart(editor);
  fireEvent.change(editor, {target:{value:"queren"}});
  await act(async () => { await new Promise(done => setTimeout(done, 120)); });
  expect(suggest).not.toHaveBeenCalled();
  fireEvent.change(editor, {target:{value:"确认"}});
  fireEvent.compositionEnd(editor);
  await screen.findByText("confirm");
  expect(suggest).toHaveBeenCalledExactlyOnceWith("确认");
  fireEvent.change(editor, {target:{value:"新"}});
  expect(screen.queryByText("confirm")).toBeNull();
});

it("merges translated sentences with drafts once and preserves the browsing snapshot", async () => {
  const line = "Please confirm the meeting time.";
  const sentences = vi.fn(async () => [line, "Please contact us."]);
  render(<InputWindow recent={[line.toLowerCase(), "Please continue"]} generate={vi.fn()}
    inspect={vi.fn()} close={vi.fn()} sentences={sentences} />);
  const editor = screen.getByRole("textbox");
  fireEvent.compositionStart(editor);
  fireEvent.change(editor, {target: {value: "please co"}});
  await new Promise(resolve => setTimeout(resolve, 130));
  expect(sentences).not.toHaveBeenCalled();
  fireEvent.compositionEnd(editor);
  await screen.findByText("Please contact us.");
  expect(screen.getAllByRole("option")).toHaveLength(3);
  fireEvent.keyDown(editor, {key:"ArrowDown"});
  expect(editor).toHaveValue(line);
  fireEvent.keyDown(editor, {key:"ArrowUp"});
  expect(editor).toHaveValue("please co");
});

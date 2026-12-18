import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { DesktopInput, Insight, Workspace } from "./Desktop";

const { call, events } = vi.hoisted(() => ({
  call: vi.fn(), events: new Map<string, () => void>(),
}));
vi.mock("@wailsio/runtime", () => ({
  Call: { ByName: call },
  Events: { On(name: string, fn: () => void) {
    events.set(name, fn);
    return () => events.delete(name);
  } },
}));

afterEach(() => { vi.unstubAllGlobals(); call.mockReset(); events.clear(); });

it("flushes the final draft before hiding and cleans up window events", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  call.mockImplementation(async (name: string) => name.endsWith("Recent") ? ["last"] : undefined);
  const view = render(<DesktopInput />);
  await screen.findByText("last");
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "new" } });
  await act(async () => events.get("input:close")!());
  const calls = call.mock.calls.map(([name]) => name);
  expect(call).toHaveBeenCalledWith("main.ShellService.SaveDraft", expect.any(String), "new");
  expect(calls.indexOf("main.ShellService.HideInput")).toBeGreaterThan(calls.indexOf("main.ShellService.SaveDraft"));
  expect(screen.getByRole("textbox")).toHaveValue("");
  view.unmount();
  expect(events.size).toBe(0);
});

it("ignores held Enter repeats without triggering analysis",async()=>{
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  call.mockImplementation(async(name:string)=>name.endsWith("Generate")?"Output":[]);
  render(<DesktopInput/>);
  const editor=screen.getByRole("textbox");
  fireEvent.change(editor,{target:{value:"原文"}});
  fireEvent.keyDown(editor,{key:"Enter"});
  fireEvent.keyDown(editor,{key:"Enter", repeat:true});
  await waitFor(()=>expect(call).toHaveBeenCalledWith("main.ShellService.ShowTranslation",expect.any(String),"原文","Output"));
  expect(call.mock.calls.some(([name]) => name.endsWith(".Inspect"))).toBe(false);
  expect(call).not.toHaveBeenCalledWith("main.ShellService.Insert",expect.anything());
  expect(screen.getByRole("textbox")).toHaveValue("");
});

it("preserves the latest insight when an earlier response arrives late", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  let resolve!: (value: string) => void;
  call.mockResolvedValueOnce({records: [], terms: []}).mockResolvedValueOnce({ id: "1", text: "old" })
    .mockImplementationOnce(() => Object.assign(new Promise<string>(done => { resolve = done; }), { cancel: vi.fn() }))
    .mockResolvedValueOnce({ id: "2", text: "new" }).mockResolvedValueOnce("最新");
  const view = render(<Insight />);
  await screen.findByText("old");
  await act(async () => events.get("insight:query")!());
  await act(async () => resolve("过期"));
  expect(screen.getByText("最新")).toBeInTheDocument();
  expect(screen.queryByText("过期")).toBeNull();
  view.unmount();
  expect(events.size).toBe(0);
});

it("keeps Input and Insight independent for explicit lookup", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  let query = {};
  call.mockImplementation(async (method: string, arg: unknown) => {
    switch (method) {
      case "main.ShellService.Recent": return [];
      case "main.ShellService.Library": return {records: [], terms: []};
      case "main.ShellService.Generate": return "First";
      case "main.ShellService.CurrentQuery": return query;
      case "main.ShellService.Inspect": query = arg!; events.get("insight:query")!(); return;
      case "main.ShellService.Lookup": return "翻译结果";
      case "main.ShellService.Analyze": return {kind:"sentence", meaning:"表达解析"};
    }
  });
  const input = render(<DesktopInput />);
  const insight = render(<Insight />);
  const editor = screen.getByRole("textbox");
  fireEvent.change(editor, {target:{value:"Original"}});
  fireEvent.keyDown(editor,{key:"Enter",ctrlKey:true});
  await screen.findByText("翻译结果");
  expect(query).toMatchObject({lookup:true,text:"Original"});
  fireEvent.click(screen.getByLabelText("关闭"));
  expect(call).toHaveBeenCalledWith("main.ShellService.HideInsight");
  expect(editor).toHaveValue("Original");
  expect(call.mock.calls.some(([name])=>name.endsWith(".Analyze"))).toBe(false);
  input.unmount();
  expect(screen.getByText("翻译结果")).toBeVisible();
  insight.unmount();
  expect(events.size).toBe(0);
});

it("does not forward a saved key to a different endpoint", async () => {
  call.mockResolvedValueOnce({records: [], terms: []}).mockResolvedValueOnce("Alt+L").mockResolvedValueOnce([]).mockResolvedValueOnce({ baseURL: "http://localhost", key: "example", model: "a", translation: "", analysis: "" });
  render(<Workspace />);
  fireEvent.click(screen.getByText("设置"));
  fireEvent.change(await screen.findByLabelText(/API 地址/), { target: { value: "http://localhost:1234" } });
  fireEvent.click(screen.getByText("测试连接"));
  await waitFor(() => expect(call).toHaveBeenLastCalledWith("main.ShellService.TestSettings", expect.objectContaining({ key: "" })));
});

it("resizes the current insight and pins it only until it is closed", async () => {
  const initial = () => {};
  let resize = initial;
  vi.stubGlobal("ResizeObserver", class {
    constructor(fn: () => void) { resize = fn; }
    observe() {} disconnect() {}
  });
  call.mockImplementation(async (name: string) => {
    if (name.endsWith("CurrentQuery")) return {id:"sample",text:"Hi",lookup:true};
    if (name.endsWith("Lookup")) return "你好";
    if (name.endsWith("PinInsight")) return true;
    if (name.endsWith("Analyze")) return {kind:"expression",meaning:"你好"};
  });
  render(<Insight />);
  await screen.findByText("你好");
  await waitFor(() => expect(resize).not.toBe(initial));
  resize();
  expect(call).toHaveBeenCalledWith("main.ShellService.ResizeInsight","sample",expect.any(Number));
  const pin = screen.getByLabelText("固定窗口");
  expect(pin).toHaveAttribute("aria-pressed","false");
  await act(async () => fireEvent.click(pin));
  expect(pin).toHaveAttribute("aria-pressed","true");
  expect(call).toHaveBeenCalledWith("main.ShellService.PinInsight","sample",true);
  fireEvent.keyDown(window,{key:"Escape"});
  expect(call).toHaveBeenCalledWith("main.ShellService.HideInsight");
  act(() => events.get("insight:closed")!());
  expect(pin).toHaveAttribute("aria-pressed","false");
  expect(screen.queryByText("你好")).toBeNull();
});

it("cancels pending native generation on edit, Escape and hotkey close", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  const cancel = vi.fn();
  call.mockImplementation((name: string) => {
    if (!name.endsWith(".Generate")) return Promise.resolve([]);
    let reject!: () => void;
    const promise = new Promise((_, fail) => { reject = fail; });
    return Object.assign(promise, { cancel: () => { cancel(); reject(); } });
  });
  render(<DesktopInput />);
  for (const action of ["edit", "escape", "close"]) {
    const editor = screen.getByRole("textbox");
    fireEvent.change(editor, {target:{value:"原文"}});
    fireEvent.keyDown(editor, {key:"Enter"});
    expect(screen.getByText("正在生成…")).toBeVisible();
    await act(async () => {
      if (action === "edit") fireEvent.change(editor, {target:{value:"修订"}});
      if (action === "escape") fireEvent.keyDown(editor, {key:"Escape"});
      if (action === "close") events.get("input:close")!();
    });
    expect(screen.queryByRole("alert")).toBeNull();
    expect([...events.keys()].some(k => k.startsWith("write:"))).toBe(false);
  }
  expect(cancel).toHaveBeenCalledTimes(3);
});

it("keeps Chinese input focused and defers native resizing until selection, including after reopen", async () => {
  let measure!: () => void;
  vi.stubGlobal("ResizeObserver", class {
    constructor(callback: () => void) { measure = callback; }
    observe() {}
    disconnect() {}
  });
  let loaded!: (rows: string[]) => void;
  call.mockImplementation((name: string) => name.endsWith(".Recent")
    ? new Promise<string[]>(resolve => { loaded = resolve; })
    : Promise.resolve([]));
  render(<DesktopInput />);
  const sizes = () => call.mock.calls.filter(([name]) => name.endsWith(".ResizeInput"));
  for (const [pinyin, text] of [["chuangqian", "床前"], ["mingyueguang", "明月光"]]) {
    const editor = screen.getByRole("textbox");
    const bounds = vi.spyOn(editor.closest(".lexo-native")!, "getBoundingClientRect");
    bounds.mockReturnValue({ height: 180 } as DOMRect);
    measure();
    const before = sizes().length;
    act(() => events.get("input:focus")!());
    expect(editor).toHaveFocus();
    fireEvent.compositionStart(editor);
    fireEvent.change(editor, { target: { value: pinyin } });
    await act(async () => loaded([pinyin]));
    bounds.mockReturnValue({ height: 58 } as DOMRect);
    measure();
    fireEvent.keyDown(editor, { key: "Enter" });
    expect(sizes()).toHaveLength(before);
    expect(editor).toHaveFocus();
    expect(editor).toHaveValue(pinyin);
    expect(call.mock.calls.some(([name]) => name.endsWith(".Generate"))).toBe(false);
    fireEvent.change(editor, { target: { value: text } });
    fireEvent.compositionEnd(editor, {data: text});
    measure();
    expect(editor).toHaveValue(text);
    expect(sizes().slice(before)).toEqual([["main.ShellService.ResizeInput", 58]]);
    bounds.mockRestore();
    await act(async () => events.get("input:close")!());
    expect(call).toHaveBeenCalledWith("main.ShellService.SaveDraft", expect.any(String), text);
  }
});

it("analyzes an explicit guide sentence without translating it a second time", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  call.mockImplementation(async (method: string) => {
    if (method.endsWith(".Library")) return { records: [], terms: [] };
    if (method.endsWith(".CurrentQuery")) return { id:"guide", session:"history", text:"Please confirm.", analyze:true };
    if (method.endsWith(".Analyze")) return { kind:"sentence", meaning:"请确认。", parts:[{en:"Please confirm.",zh:"请确认。"}] };
  });
  render(<Insight />);
  await screen.findByText("意群拆解");
  expect(call).toHaveBeenCalledWith("main.ShellService.Analyze", expect.objectContaining({event:"history",english:"Please confirm."}));
  expect(call.mock.calls.some(([name]) => name.endsWith(".Lookup"))).toBe(false);
});

it("accepts a second Enter during a slow translation and analyzes the result only once", async () => {
  vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
  let finish!: (value:string) => void;
  call.mockImplementation((method:string) => method.endsWith(".Generate")
    ? new Promise<string>(resolve => { finish = resolve; }) : Promise.resolve([]));
  render(<DesktopInput />);
  const editor = screen.getByRole("textbox");
  fireEvent.change(editor, {target: {value:"请确认"}});
  fireEvent.keyDown(editor, {key:"Enter"});
  fireEvent.keyDown(editor, {key:"Enter"});
  expect(call.mock.calls.some(([name]) => name.endsWith(".Inspect"))).toBe(false);
  await act(async () => finish("Please confirm."));
  const names = call.mock.calls.map(([name]) => name.split(".").pop());
  expect(names.filter(name => ["Generate","ShowTranslation","HideInput","Inspect"].includes(name)))
    .toEqual(["Generate","ShowTranslation","HideInput","Inspect"]);
  expect(call).toHaveBeenCalledWith("main.ShellService.Inspect", expect.objectContaining({text:"Please confirm.",analyze:true}));
});

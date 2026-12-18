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
  expect(screen.queryByRole("checkbox")).toBeNull();
  const play=await screen.findByLabelText("朗读 Check it");
  await act(async()=>fireEvent.click(play));
  expect(api).toHaveBeenLastCalledWith("Speak", "Check it", false);
  expect(screen.queryByText("停止")).toBeNull();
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
  expect(screen.getByRole("status")).toHaveTextContent("没有匹配的结果");
  fireEvent.click(screen.getByRole("button", { name: "表达" }));
  expect(screen.getByRole("status")).toHaveTextContent("暂无表达");
  expect(search).toHaveValue("");
  fireEvent.click(screen.getByRole("button", { name: "历史" }));
  fireEvent.change(search, { target: { value: "请" } });
  fireEvent.click(screen.getByText("请检查。"));
  fireEvent.click(screen.getByText("check"));
  expect(api.mock.calls.every(([method]) => method === "Library" || method === "Shortcut")).toBe(true);
  await act(async () => fireEvent.click(screen.getByText("加入学习")));
  expect(api).toHaveBeenCalledWith("Learn", "word", "check", "review");
  fireEvent.click(screen.getByText("Please check."));
  fireEvent.click(screen.getByText("删除记录"));
  await waitFor(() => expect(api).toHaveBeenCalledWith("DeleteRecord", "x"));
});

it("keeps settings drafts across tabs and separates testing from saving", async () => {
  api.mockImplementation(async method => {
    if (method === "Settings") return { baseURL: "https://old.example/v1", model: "test", key: "fake", hotkey: "CmdOrCtrl+Shift+L", rate: 1 };
    if (method === "Library") return { records: [], terms: [] };
    return undefined;
  });
  render(<Workspace />);
  fireEvent.click(screen.getByText("设置"));
  const address = await screen.findByLabelText("API 地址");
  fireEvent.change(address, {target: {value:" https://new.example/v1 "}});
  expect(screen.getByLabelText("API 密钥")).toHaveValue("");
  fireEvent.click(screen.getByText("历史"));
  expect(screen.queryByRole("button", {name:"保存设置"})).toBeNull();
  fireEvent.click(screen.getByRole("button", {name:"设置"}));
  fireEvent.click(screen.getByText("测试连接"));
  await screen.findByText("连接成功");
  expect(api).toHaveBeenCalledWith("TestSettings", expect.objectContaining({baseURL:"https://new.example/v1", key:""}));
  expect(api.mock.calls.some(([m])=>m==="SaveSettings")).toBe(false);
  fireEvent.click(screen.getByText("保存设置"));
  await screen.findByText("已保存");
  expect(screen.getByLabelText("API 地址")).toHaveValue("https://new.example/v1");
});

it("records a shortcut, cancels invalid input, reports conflicts and resets", async () => {
  api.mockImplementation(async method => {
    if (method === "Settings") return {hotkey:"CmdOrCtrl+Shift+L",rate:1};
    if (method === "Library") return {records:[],terms:[]};
    if (method === "SaveSettings") throw new Error("快捷键无效或被占用");
  });
  render(<Workspace />);
  fireEvent.click(screen.getByText("设置"));
  const key = await screen.findByRole("button",{name:"全局快捷键"});
  fireEvent.click(key);
  fireEvent.keyDown(key,{key:"j",code:"KeyJ"});
  expect(key).toHaveAttribute("aria-pressed","true");
  fireEvent.keyDown(key,{key:"Escape"});
  expect(key).toHaveTextContent("Ctrl+Shift+L");
  fireEvent.click(key);
  // A WebKit mouse click can leave focus outside the button.
  expect(key).toHaveFocus();
  fireEvent.keyDown(document.activeElement!,{key:"J",code:"KeyJ",ctrlKey:true,shiftKey:true});
  expect(key).toHaveTextContent("Ctrl+Shift+J");
  fireEvent.click(screen.getByText("保存设置"));
  expect(await screen.findByRole("alert")).toHaveTextContent("被占用");
  expect(api).toHaveBeenCalledWith("SaveSettings",expect.objectContaining({hotkey:"CmdOrCtrl+Shift+J"}));
  fireEvent.click(screen.getByText("恢复默认"));
  expect(key).toHaveTextContent("Ctrl+Shift+L");
});

it("previews MiMo with its own key and saves without configuring translation", async () => {
  api.mockImplementation(async name => {
    if (name === "Library") return {records:[],terms:[]};
    if (name === "Settings") return {rate:1,voice:""};
  });
  render(<Workspace />);
  fireEvent.click(screen.getByText("设置"));
  fireEvent.change(await screen.findByLabelText("语音服务"), {target:{value:"mimo"}});
  fireEvent.click(screen.getByText("试听"));
  expect(await screen.findByRole("alert")).toHaveTextContent("MiMo 语音密钥");
  fireEvent.change(screen.getByLabelText("MiMo 语音密钥"), {target:{value:" fake "}});
  await act(async()=>fireEvent.click(screen.getByText("试听")));
  expect(api).toHaveBeenCalledWith("PreviewVoice",expect.objectContaining({ttsProvider:"mimo",ttsVoice:"Chloe",ttsKey:"fake",key:""}));
  await act(async()=>fireEvent.click(screen.getByText("保存设置")));
  expect(api).toHaveBeenCalledWith("SaveSettings",expect.objectContaining({ttsKey:"fake",key:""}));
});

it("selects both built-in providers and saves a regex without clearing external credentials",async()=>{
 api.mockImplementation(async name=>{
  if(name==="Library")return {records:[],terms:[]};
  if(name==="Settings")return {rate:1,voice:"",azureKey:"keep"};
  if(name==="OfflineStatus")return {Installed:true,Busy:false,Message:""};
 });
 render(<Workspace/>);
 fireEvent.click(screen.getByText("设置"));
 fireEvent.click(await screen.findByText("同时选用内置翻译和朗读"));
 expect(screen.getByLabelText("跟随范围")).toHaveValue("all");
 const pattern=String.raw`^mail\.exe$`;
 fireEvent.change(screen.getByLabelText(/排除应用/),{target:{value:pattern}});
 await act(async()=>fireEvent.click(screen.getByText("保存设置")));
 expect(api).toHaveBeenCalledWith("SaveSettings",expect.objectContaining({builtinTranslation:true,ttsProvider:"builtin",followExclude:pattern,azureKey:"keep"}));
});

it("installs on demand and lets the user cancel a running download", async()=>{
  let busy=false;
  api.mockImplementation(async method=>{
    if(method==="Library")return {records:[],terms:[]};
    if(method==="Settings")return {rate:1,followMode:"list",follow:"old.exe"};
    if(method==="InstallOffline")busy=true;
    if(method==="CancelOffline")busy=false;
    if(method==="OfflineStatus")return {Installed:false,Busy:busy,Message:""};
  });
  render(<Workspace/>);
  fireEvent.click(screen.getByText("设置"));
  const start=await screen.findByText("安装离线服务");
  await waitFor(()=>expect(start).toBeEnabled());
  expect(screen.getByLabelText("跟随范围")).toHaveValue("list");
  expect(api).not.toHaveBeenCalledWith("InstallOffline",expect.anything());
  const source=screen.getByLabelText("安装下载源");
  expect(source).toHaveValue("auto");
  fireEvent.change(source,{target:{value:"mirror"}});
  fireEvent.click(start);
  const cancel=await screen.findByText("取消安装");
  expect(source).toBeDisabled();
  expect(api).toHaveBeenCalledWith("InstallOffline","mirror");
  fireEvent.click(cancel);
  window.localStorage?.removeItem("offline-source");
  await screen.findByText("安装离线服务");
  expect(api).toHaveBeenCalledWith("CancelOffline");
});

it("keeps the failing self-test visible and offers the log path if opening fails", async()=>{
  api.mockImplementation(async method=>{
    if(method==="Library")return {records:[],terms:[]};
    if(method==="Settings")return {rate:1};
    if(method==="OfflineStatus")return {Installed:false,Busy:false,Message:"英语朗读自检失败，ImportError",LogPath:"/Lexo/offline-v1/install-error.txt"};
    if(method==="OpenOfflineLog")throw new Error("no handler");
  });
  render(<Workspace/>);
  fireEvent.click(screen.getByText("设置"));
  fireEvent.click(await screen.findByText("打开上次安装错误日志"));
  expect(api).toHaveBeenCalledWith("OpenOfflineLog");
  expect(await screen.findByText(/install-error.txt/)).toBeInTheDocument();
  expect(screen.getByText(/英语朗读自检失败，ImportError/)).toBeInTheDocument();
});

it("tests the guide without changing settings or requiring the translation service",async()=>{
  api.mockImplementation(async method=>{
    if(method==="Library")return {records:[],terms:[]};
    if(method==="Settings")return {rate:1};
    if(method==="GuideTestStatus")return "测试词已渲染 · 未找到焦点控件";
  });
  render(<Workspace/>);
  fireEvent.click(screen.getByText("设置"));
  fireEvent.click(await screen.findByText("测试联想"));
  expect(await screen.findByText(/测试词已渲染/)).toBeInTheDocument();
  expect(api).toHaveBeenCalledWith("TestGuide");
  expect(api).not.toHaveBeenCalledWith("SaveSettings",expect.anything());
});

it("shows missing Mac access on startup and rechecks after returning from system settings", async () => {
  vi.stubGlobal("navigator", { platform: "MacIntel" });
  let reason = "尚未获得辅助功能权限";
  api.mockImplementation(async method => {
    if (method === "Library") return {records: [], terms: []};
    if (method === "GuidePermission") return reason;
  });
  render(<Workspace />);
  const open = await screen.findByText("打开辅助功能设置");
  fireEvent.click(open);
  expect(api).toHaveBeenCalledWith("OpenGuidePermissions");
  reason = "";
  fireEvent.focus(window);
  await waitFor(() => expect(open).not.toBeInTheDocument());
});

it("lets a dictionary user mark a word and revisit its definition without analysis", async () => {
  const entry = {event:"q", english:"Confirm", source:"Confirm", result:"确认", created:1, kind:"lookup"};
  const term = {term:"confirm", kind:"word", status:"", events:["q"], suggested:false};
  api.mockImplementation(async name => name === "Library" ? {records:[entry], terms:[term]} : undefined);
  render(<Workspace />);
  fireEvent.click(await screen.findByText("确认"));
  const select = screen.getByLabelText("Confirm 熟悉度");
  await act(async () => fireEvent.change(select, {target:{value:"review"}}));
  expect(api).toHaveBeenCalledWith("Learn", "word", "Confirm", "review");
  fireEvent.click(screen.getByRole("button", {name:"词汇"}));
  fireEvent.click(screen.getByText("confirm"));
  expect(screen.getByText("确认")).toBeVisible();
  expect(screen.getByText("复制英文")).toBeVisible();
  expect(api.mock.calls.some(([name]) => name === "Analyze")).toBe(false);
});

it("displays the bound shortcut and opens input without loading credentials", async () => {
  api.mockImplementation(async method => {
    if (method === "Library") return { records: [], terms: [] };
    if (method === "Shortcut") return "Alt+L";
  });
  render(<Workspace />);
  fireEvent.click(await screen.findByRole("button", { name: /打开输入框.*Alt\+L/ }));
  expect(api).toHaveBeenCalledWith("OpenInput");
  expect(api).not.toHaveBeenCalledWith("Settings");
  fireEvent.click(screen.getByRole("button", { name: "退出 Lexo" }));
  expect(api).toHaveBeenCalledWith("QuitApp");
});

it("groups identical translations and keeps sentence lookups searchable and navigable", async () => {
  const root = {event:"new",english:"Talk about it.",source:"谈谈它。",result:"Talk about it.",kind:"translation",created:2};
  const word = {event:"w",parent:"old",english:"about",source:"about",result:"关于",kind:"lookup",created:3};
  api.mockImplementation(async name => name === "Library" ?
    {records:[word,root,{...root,event:"old",created:1}],terms:[]} : undefined);
  const view = render(<Workspace />);
  fireEvent.click(await screen.findByText("×2"));
  expect(view.container.querySelectorAll("aside button")).toHaveLength(1);
  expect(screen.getByLabelText("翻译记录")).toHaveValue("new");
  fireEvent.change(screen.getByRole("searchbox"), {target:{value:"关于"}});
  fireEvent.click(screen.getByText("×2"));
  expect(screen.getByText("关于")).toBeVisible();
  fireEvent.click(screen.getByText("← 返回原句"));
  expect(screen.getByLabelText("翻译记录")).toHaveValue("old");
});

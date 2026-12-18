import { CopyButton } from "./CopyButton";
import { Events, Window as NativeWindow } from "@wailsio/runtime";
import { useEffect, useMemo, useRef, useState } from "react";
import { cancellable, shell } from "../api/lexo";
import { GuidePermissionNotice, Preferences } from "./Preferences";
import { Familiarity, Play, Study, type Term } from "./Study";

interface Query { analyze?: boolean; pinned?: boolean; id: string; session: string; text: string; lookup: boolean }
interface Entry { parent?: string; event: string; english: string; kind: string; source: string; result: string; created: number }
interface LibraryData { records: Entry[]; terms: Term[] }

const isChinese = (text: string) => /\p{Script=Han}/u.test(text);
function useLibrary() {
  const [data, setData] = useState<LibraryData>({ records: [], terms: [] });
  const [error, setError] = useState(false);
  const sequence = useRef(0);
  async function refresh() {
    const id = ++sequence.current;
    try {
      const result = await shell<LibraryData>("Library");
      if (id === sequence.current && result) { setData(result); setError(false); }
    } catch { if (id === sequence.current) setError(true); }
  }
  useEffect(() => {
    void refresh();
    window.addEventListener("focus", refresh);
    return () => { sequence.current++; window.removeEventListener("focus", refresh); };
  }, []);
  return { ...data, error, refresh };
}

function InsightGrip() {
  const drag = useRef<{id: number; offsetX: number; offsetY: number; frame: number} | null>(null);
  function move(e: React.PointerEvent<HTMLDivElement>) {
    const state = drag.current;
    if (!state || state.id !== e.pointerId) return;
    const x = Math.round(e.screenX - state.offsetX);
    const y = Math.round(e.screenY - state.offsetY);
    cancelAnimationFrame(state.frame);
    if (e.type === "pointerup") {
      drag.current = null;
      void shell("SaveInsightPosition", x, y);
    } else {
      state.frame = requestAnimationFrame(() => void NativeWindow.SetPosition(x, y));
    }
  }
  return <div className="insight-grip" title="拖动窗口"
    onPointerDown={e => {
      if (e.button !== 0 || !e.isPrimary) return;
      e.currentTarget.setPointerCapture(e.pointerId);
      drag.current = {id:e.pointerId, offsetX:e.screenX - window.screenX, offsetY:e.screenY - window.screenY, frame:0};
    }}
    onPointerMove={move} onPointerUp={move}
    onLostPointerCapture={() => {
      if (drag.current) cancelAnimationFrame(drag.current.frame);
      drag.current = null;
    }}>
    <svg viewBox="0 0 16 16" aria-hidden="true">{[4,8,12].flatMap(x=>[6,10].map(y=>
      <circle key={x+"-"+y} cx={x} cy={y} r="1.1"/>))}</svg>
    翻译与解析
  </div>;
}

export function Insight() {
  const { terms, refresh } = useLibrary();
  const [query, setQuery] = useState<Query>();
  const [answer, setAnswer] = useState("");
  const [failed, setFailed] = useState(false);
  const latest = useRef("");
  const content = useRef<HTMLDivElement>(null);
  const header = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!query || !content.current || !header.current) return;
    const body = content.current, bar = header.current;
    body.parentElement!.scrollTop = 0;
    const resize = new ResizeObserver(() => {
      const height = Math.ceil(body.getBoundingClientRect().height + bar.getBoundingClientRect().height);
      void shell("ResizeInsight", query.id, height);
    });
    resize.observe(body);
    resize.observe(bar);
    return () => resize.disconnect();
  }, [query?.id]);
  async function pin() {
    if (!query) return;
    const pinned = !query.pinned;
    if (await shell<boolean>("PinInsight", query.id, pinned)) {
      setQuery(prev => prev?.id === query.id ? {...prev, pinned} : prev);
    }
  }
  const lookup = useRef<AbortController | null>(null);
  async function load(q: Query) {
    lookup.current?.abort();
    const controller = new AbortController();
    lookup.current = controller;
    latest.current = q.id;
    setQuery(q); setAnswer(""); setFailed(false);
    if (q.analyze) return;
    try {
      const result = await cancellable<string>(controller.signal, "Lookup", q);
      if (latest.current === q.id) {
        setAnswer(result);
        if (q.lookup) void refresh();
      }
    } catch {
      if (latest.current === q.id) setFailed(true);
    }
  }
  useEffect(() => {
    let generation = 0;
    const refresh = async () => {
      const id = ++generation;
      const q = await shell<Query>("CurrentQuery");
      if (generation === id && q.id && q.id !== latest.current) void load(q);
    };
    const off = Events.On("insight:query", () => void refresh());
    const closed = Events.On("insight:closed", () => {
      lookup.current?.abort();
      generation++; latest.current = ""; setQuery(undefined); setAnswer(""); setFailed(false);
    });
    const escape = (e: KeyboardEvent) => { if (e.key === "Escape") void shell("HideInsight"); };
    window.addEventListener("keydown", escape);
    void refresh();
    return () => { lookup.current?.abort(); generation++; off(); closed(); window.removeEventListener("keydown", escape); };
  }, []);
  return <main className="lexo-panel insight">
    <header className="insight-title" ref={header}>
      <InsightGrip />
      <button className="insight-pin" aria-label="固定窗口" aria-pressed={!!query?.pinned}
        title={query?.pinned ? "取消固定" : "固定在最上层"} onClick={() => void pin()}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 3h8M9 3v6l-4 4v2h14v-2l-4-4V3M12 15v6"/></svg>
      </button>
      <button aria-label="关闭" title="关闭" onClick={() => void shell("HideInsight")}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg>
      </button>
    </header>
    <div className="insight-scroll"><div className="insight-content" ref={content}>
    {query && !query.analyze && !answer && <h2>{query.text}</h2>}
    {query?.analyze ?
      <Study key={query.id} event={query.session} english={query.text} terms={terms} refresh={refresh} auto />
      : failed && query ? <button onClick={() => void load(query)}>查询失败，重试</button> : query && answer ?
      <Study key={query.id} event={query.lookup ? query.id : query.session} preview={!query.lookup}
        english={isChinese(query.text) ? answer : query.text}
        translation={isChinese(query.text) ? query.text : answer}
        terms={terms} refresh={refresh} auto={false} /> : <p role="status">正在翻译…</p>}
    </div></div>
  </main>;
}


const tabs = { history: "历史", word: "词汇", expression: "表达", settings: "设置" };
const icons = {
  history: "M3 4v6h6 M3 10a9 9 0 1 1 2 8 M12 7v5l3 2",
  word: "M12 6Q8 3 3 5v14q5-2 9 1 4-3 9-1V5q-5-2-9 1v14",
  expression: "M5 4h14q2 0 2 2v10q0 2-2 2H9l-5 3v-3q-1 0-1-2V6q0-2 2-2 M7 9h10M7 13h6",
  settings: "M3 7h4m4 0h10M3 17h10m4 0h4M7 7a2 2 0 1 0 4 0 2 2 0 0 0-4 0M13 17a2 2 0 1 0 4 0 2 2 0 0 0-4 0",
};
type Tab = keyof typeof tabs;

// Records are newest first. Keep each event available for analysis and deletion.
function groupHistory(records: Entry[]) {
  type Group = { root: Entry; versions: Entry[]; words: Entry[] };
  const groups = new Map<string, Group>();
  const parents = new Map<string, Group>();
  for (const r of records) {
    if (r.parent) continue;
    const key = r.kind === "translation"
      ? JSON.stringify([r.kind, r.source.trim(), r.result.trim()]) : r.event;
    const group: Group = groups.get(key) ?? { root: r, versions: [], words: [] };
    group.versions.push(r);
    groups.set(key, group);
    parents.set(r.event, group);
  }
  for (const r of records) {
    if (!r.parent) continue;
    const group = parents.get(r.parent);
    if (group) group.words.push(r);
    else groups.set(r.event, {root:r, versions:[r], words:[]});
  }
  return [...groups.values()];
}

export function Workspace() {
  const { terms, records, refresh, error } = useLibrary();
  const [tab, setTab] = useState<Tab>("history");
  const [openedSettings, setOpenedSettings] = useState(false);
  const [filter, setFilter] = useState("");
  const [id, setId] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => Events.On("hotkey:error", () => setMessage("快捷键注册失败，请在设置中更改。")), []);
  const [shortcut, setShortcut] = useState("");
  useEffect(() => {
    if (tab !== "history") return;
    let active = true;
    void shell<string>("Shortcut").then(key => {
      if (active && key) setShortcut(key.replace("CmdOrCtrl", navigator.platform.includes("Mac") ? "⌘" : "Ctrl"));
    }).catch(() => {});
    return () => { active = false; };
  }, [tab]);
  const matches = (text: string) => text.toLowerCase().includes(filter.toLowerCase().trim());
  const groups = useMemo(() => groupHistory(records), [records]);
  const hit = (r: Entry) => matches(r.source + " " + r.result);
  const history = groups.filter(g => hit(g.root) || g.words.some(hit));
  const list = terms.filter(t => t.kind === tab && matches(t.term));
  const hasResults = (tab === "history" ? history : list).length > 0;
  function emptyHint() {
    if (hasResults) return "选择左侧内容";
    if (filter.trim()) return "没有匹配的结果，请尝试其他关键词。";
    if (tab === "word") return "暂无词汇。查询英文单词后，可以在这里复习。";
    if (tab === "expression") return "暂无表达。解析英文后，相关表达会显示在这里。";
    return "打开快捷输入框，输入英文单词，按 Ctrl 或 Cmd 加回车即可离线查词。";
  }
  const group = tab === "history" && id ? history.find(g =>
    g.versions.some(r => r.event === id) || g.words.some(r => r.event === id)) : undefined;
  const entry = group && records.find(r => r.event === id);
  const item = list.find(t => t.term === id);
  const contexts = item ? records.filter(r => item.events.includes(r.event)) : [];
  const lookup = contexts.find(r => r.kind === "lookup" && r.english.trim().toLowerCase() === item?.term);
  function select(next: Tab, selected = "") {
    if (next === "settings") setOpenedSettings(true);
    setTab(next); setId(selected); setFilter(""); setMessage("");
  }
  async function remove(event: string) {
    try {
      await shell("DeleteRecord", event);
      setId(""); await refresh();
    } catch { setMessage("删除失败"); }
  }
  return <div className="workspace">
    <nav>
      {(Object.keys(tabs) as Tab[]).map(t => <button key={t} aria-pressed={tab === t}
        onClick={() => select(t)}><svg aria-hidden="true" viewBox="0 0 24 24"><path d={icons[t]}/></svg>{tabs[t]}</button>)}
      <button className="quit-app" onClick={() => void shell("QuitApp")}><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M12 3v9M7 6a9 9 0 1 0 10 0"/></svg>退出 Lexo</button>
    </nav>
    {openedSettings && <Preferences hidden={tab !== "settings"} />}
    {tab !== "settings" && <>
      <aside>
        <div className="list-title">{tabs[tab]}<span>{tab === "history" ? history.length : list.length}</span></div>
        <input type="search" aria-label="搜索" placeholder={`搜索${tabs[tab]}…`} value={filter} onChange={e => setFilter(e.target.value)} />
        {tab === "history" ? history.map(g => {
          const r = g.root;
          return <button key={r.event} aria-pressed={group === g}
          onClick={() => setId(hit(r) ? r.event : g.words.find(hit)!.event)}>
          {g.versions.length > 1 && <span className="history-count">×{g.versions.length}</span>}
          {r.english}<small>{g.words.length > 0 && ("查词 " + g.words.length + " · ")}{r.english === r.source ? r.result : r.source}</small></button>})
          : list.map(t => <button key={t.term} aria-pressed={item === t} onClick={() => setId(t.term)}>
            {t.term}<small>{t.events.length} 条语境 {t.suggested ? "· 建议学习" : ""}</small></button>)}
      </aside>
      <main className="lexo-panel">
        <GuidePermissionNotice />
        {(error || message) && <p role="alert">{message || "加载失败"}</p>}
        {entry ? <>
          <small>{entry.kind === "lookup" ? "查询" : entry.kind==="translation"?"翻译":"输出"} · {new Date(entry.created * 1000).toLocaleString()}</small>
          {group && <div className="history-links">
            {entry.parent && <button onClick={() => setId(entry.parent!)}>← 返回原句</button>}
            {group.versions.length > 1 && <select aria-label="翻译记录" value={entry.parent || entry.event}
              onChange={e => setId(e.target.value)}>
              {group.versions.map((v, i) => <option key={v.event} value={v.event}>
                第 {group.versions.length - i} 次 · {new Date(v.created * 1000).toLocaleString()}
              </option>)}
            </select>}
            {group.words.length > 0 && <details open={!!filter.trim() || !!entry.parent}>
              <summary>句中查词 · {group.words.length}</summary>
              {group.words.map(w => <button key={w.event} title={w.result} aria-pressed={w === entry}
                onClick={() => setId(w.event)}>{w.english}</button>)}
            </details>}
          </div>}
          <Study key={entry.event} event={entry.event} english={entry.english}
            translation={entry.english === entry.source ? entry.result : entry.source} terms={terms} refresh={refresh} auto={false} />
          <section>{terms.filter(t => t.events.includes(entry.event)).map(t =>
            <button key={t.kind+t.term} onClick={() => select(t.kind,t.term)}>{t.term}</button>)}</section>
          <button onClick={() => { if (window.confirm("删除这条记录？")) void remove(entry.event); }}>删除记录</button>
        </> : item ? <>
          <div className="study">
            <h2>{item.term}</h2>
            {lookup && <p>{isChinese(lookup.source) ? lookup.source : lookup.result}</p>}
            <div className="study-actions">
              <Play key={item.term} text={item.term} />
              <CopyButton text={item.term} label="复制英文" />
            </div>
          </div>
          <Familiarity kind={item.kind} word={item.term} status={item.status} refresh={refresh} />
          {item.suggested && <button onClick={() => void shell("Learn",item.kind,item.term,"review").then(refresh).catch(() => setMessage("添加失败"))}>加入学习</button>}
          <h3>我的语境</h3>
          {contexts.map(r =>
            <button className="context-row" key={r.event} onClick={() => select("history",r.event)}>{r.english}</button>)}
        </> : !error && (tab === "history" && !filter.trim() ?
          <section className="welcome">
            <h2>快捷输入</h2>
            <p role="status">{hasResults ? "选择左侧记录回顾，或在任何应用中打开输入框。" : emptyHint()}</p>
            <button className="launch" onClick={() => void shell("OpenInput")}>打开输入框 {shortcut && <kbd>{shortcut}</kbd>}</button>
            <dl>{[["生成英文","Enter"],["生成并解析","双击 Enter"],["查词与翻译",navigator.platform.includes("Mac") ? "⌘ + Enter" : "Ctrl + Enter"],["换行","Shift + Enter"],["返回原窗口","Esc"]].map(([action,key]) =>
              <div key={action}><dt>{action}</dt><dd><kbd>{key}</kbd></dd></div>)}</dl>
          </section> : <p role="status">{emptyHint()}</p>)}
      </main>
    </>}
  </div>;
}

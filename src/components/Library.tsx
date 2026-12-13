import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import { shell } from "../api/lexo";
import { Preferences } from "./Preferences";
import { Familiarity, Study, type Term } from "./Study";

interface Query { id: string; session: string; text: string; lookup: boolean }
interface Entry { event: string; english: string; kind: string; source: string; result: string; created: number }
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

export function Insight() {
  const { terms, refresh } = useLibrary();
  const [query, setQuery] = useState<Query>();
  const [answer, setAnswer] = useState("");
  const [failed, setFailed] = useState(false);
  const latest = useRef("");
  async function load(q: Query) {
    latest.current = q.id;
    setQuery(q); setAnswer(""); setFailed(false);
    try {
      const result = await shell<string>("Lookup", q);
      if (latest.current === q.id) setAnswer(result);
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
    void refresh();
    return () => { generation++; off(); };
  }, []);
  return <main className="lexo-panel insight">
    <button className="lexo-close" aria-label="关闭" onClick={() => void shell("HideInsight")}>×</button>
    {query && !answer && <h2>{query.text}</h2>}
    {failed && query ? <button onClick={() => void load(query)}>查询失败，重试</button> : query && answer ?
      <Study key={query.id} event={query.lookup ? query.id : query.session} preview={!query.lookup}
        english={isChinese(query.text) ? answer : query.text}
        translation={isChinese(query.text) ? query.text : answer}
        terms={terms} refresh={refresh} /> : <p>…</p>}
  </main>;
}


const tabs = { history: "历史", word: "词汇", expression: "表达", settings: "设置" };
type Tab = keyof typeof tabs;

export function Workspace() {
  const { terms, records, refresh, error } = useLibrary();
  const [tab, setTab] = useState<Tab>("history");
  const [filter, setFilter] = useState("");
  const [id, setId] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => Events.On("hotkey:error", () => setMessage("快捷键注册失败，请在设置中更改。")), []);
  const matches = (text: string) => text.toLowerCase().includes(filter.toLowerCase().trim());
  const history = records.filter(r => matches(r.source + " " + r.result));
  const list = terms.filter(t => t.kind === tab && matches(t.term));
  const entry = tab === "history" ? history.find(r => r.event === id) : undefined;
  const item = list.find(t => t.term === id);
  function select(next: Tab, selected = "") {
    setTab(next); setId(selected); setFilter(""); setMessage("");
  }
  async function remove(event: string) {
    try {
      await shell("DeleteRecord", event);
      setId(""); await refresh();
    } catch { setMessage("删除失败"); }
  }
  return <div className="workspace">
    <nav><strong>Lexo</strong>
      {(Object.keys(tabs) as Tab[]).map(t => <button key={t} aria-pressed={tab === t}
        onClick={() => select(t)}>{tabs[t]}</button>)}
    </nav>
    {tab === "settings" ? <Preferences /> : <>
      <aside>
        <input type="search" aria-label="搜索" placeholder="搜索" value={filter} onChange={e => setFilter(e.target.value)} />
        {tab === "history" ? history.map(r => <button key={r.event} aria-pressed={entry === r}
          onClick={() => setId(r.event)}>{r.english}<small>{r.english === r.source ? r.result : r.source}</small></button>)
          : list.map(t => <button key={t.term} aria-pressed={item === t} onClick={() => setId(t.term)}>
            {t.term}<small>{t.events.length} 条语境 {t.suggested ? "· 建议学习" : ""}</small></button>)}
      </aside>
      <main className="lexo-panel">
        {(error || message) && <p role="alert">{message || "加载失败"}</p>}
        {entry ? <>
          <small>{entry.kind === "lookup" ? "查询" : "输出"} · {new Date(entry.created * 1000).toLocaleString()}</small>
          <Study key={entry.event} event={entry.event} english={entry.english}
            translation={entry.english === entry.source ? entry.result : entry.source} terms={terms} refresh={refresh} auto={false} />
          <section>{terms.filter(t => t.events.includes(entry.event)).map(t =>
            <button key={t.kind+t.term} onClick={() => select(t.kind,t.term)}>{t.term}</button>)}</section>
          <button onClick={() => { if (window.confirm("删除这条记录？")) void remove(entry.event); }}>删除记录</button>
        </> : item ? <>
          <h2>{item.term}</h2>
          <Familiarity kind={item.kind} word={item.term} status={item.status} refresh={refresh} />
          {item.suggested && <button onClick={() => void shell("Learn",item.kind,item.term,"review").then(refresh).catch(() => setMessage("添加失败"))}>加入学习</button>}
          <h3>我的语境</h3>
          {records.filter(r => item.events.includes(r.event)).map(r =>
            <button className="context-row" key={r.event} onClick={() => select("history",r.event)}>{r.english}</button>)}
        </> : <p>{records.length || terms.length ? "选择左侧内容" : "在设置中配置模型，完成查询或输出后，这里将显示你的语料。"}</p>}
      </main>
    </>}
  </div>;
}

import { createContext, useContext, useEffect, useRef, useState } from "react";
import { shell } from "../api/lexo";
import type { PhonicsSegment, SentenceChunk, VocabStatus } from "../types/models";
import { SentenceDetail } from "./SentenceDetail";
import { Phonics } from "./WordPhonicsDetail";

export interface Term {
  kind: "word" | "expression";
  term: string;
  events: string[];
  status: VocabStatus | "";
  suggested: boolean;
}
interface Pair { en: string; zh: string }
export interface Analysis {
  kind: Term["kind"] | "sentence" | "passage";
  meaning: string;
  parts: Pair[];
  words: Pair[];
  expressions: Pair[];
  examples: Pair[];
  ipa: string;
  syllables: string[];
  phonics: PhonicsSegment[];
  chunks: SentenceChunk[];
}
interface Page { text: string; context: string; analysis?: Analysis; failed?: boolean; scroll?: number }
interface Props {
  english: string;
  translation?: string;
  event?: string;
  preview?: boolean;
  terms?: Term[];
  refresh?: () => void;
  auto?: boolean;
}

const Repeat = createContext(false);

function Play({ text }: {text: string}) {
  const [error, setError] = useState(false);
  const repeat = useContext(Repeat);
  return <button className="speak" aria-label={`朗读 ${text}`} onClick={() => {
    setError(false);
    void shell("Speak", text, !!repeat).catch(() => setError(true));
  }}>{error ? "朗读失败" : "▶"}</button>;
}

export function Familiarity({ kind, word, status, refresh }: {
  kind: Term["kind"]; word: string; status?: string; refresh?: () => void;
}) {
  const [error, setError] = useState(false);
  return <><select aria-label={`${word} 熟悉度`} value={status || ""} onChange={e => {
    setError(false);
    void shell("Learn", kind, word, e.target.value).then(refresh).catch(() => setError(true));
  }}>
    <option value="">未加入</option><option value="unknown">生词</option>
    <option value="review">待复习</option><option value="mastered">已掌握</option>
  </select>{error && "未能保存"}</>;
}

export function Study({ english, translation, event = "", preview = false, terms = [], refresh, auto = true }: Props) {
  const [stack, setStack] = useState<Page[]>([{ text: english, context: "" }]);
  const [repeat, setRepeat] = useState(false);
  const [grammar, setGrammar] = useState(false);
  const [loading, setLoading] = useState(false);
  const article = useRef<HTMLElement>(null);
  const generation = useRef(0);
  const page = stack[stack.length - 1];
  const a = page.analysis;
  const statuses = Object.fromEntries(terms.filter(t => t.status).map(t => [t.term, t.status])) as Record<string, VocabStatus>;

  async function analyze(target: Page) {
    const id = ++generation.current;
    setLoading(true);
    try {
      const data = await shell<Analysis>("Analyze", { event, english: target.text, context: target.context, root: english, preview });
      if (id !== generation.current) return;
      setStack(prev => [...prev.slice(0, -1), { ...target, analysis: data, failed: false }]);
      refresh?.();
    } catch {
      if (id === generation.current) setStack(prev => [...prev.slice(0, -1), { ...target, failed: true }]);
    } finally {
      if (id === generation.current) setLoading(false);
    }
  }
  useEffect(() => {
    // The parent keys Study by record; don't refetch on a library refresh.
    const timer = window.setTimeout(() => { if (auto) void analyze(page); }, 0);
    return () => { clearTimeout(timer); generation.current++; };
  }, []);

  function explore(value: string) {
    const text = value.trim();
    if (!text || text === page.text) return;
    const next = { text, context: page.text };
    const host = article.current!.parentElement!;
    setStack([...stack.slice(0, -1), { ...page, scroll: host.scrollTop }, next]);
    host.scrollTop = 0;
    setGrammar(false);
    void analyze(next);
  }
  function back() {
    generation.current++;
    setLoading(false);
    setGrammar(false);
    setStack(stack.slice(0, -1));
    requestAnimationFrame(() => {
      if (article.current) article.current.parentElement!.scrollTop = stack[stack.length - 2].scroll ?? 0;
    });
  }
  const visual = a?.kind === "sentence" && grammar;
  return <Repeat.Provider value={repeat}><article ref={article} className="study">
    <div className="study-actions">
      {stack.length > 1 && <button onClick={back}>← 返回</button>}
      <Play text={page.text} />
      <label><input type="checkbox" checked={repeat} onChange={e => setRepeat(e.target.checked)} /> 循环</label>
      <button onClick={() => void shell("StopSpeech")}>停止</button>
    </div>
    {visual ? <SentenceDetail analysis={{ translation: "", chunks: a.chunks,
      tokens: page.text.split(/\s+/).map((text, index) => ({ text, index, lemma: text })) }}
      vocabMap={statuses} onToggleVocab={() => {}} onSpeak={() => {}} explore={explore} />
      : <h2>{page.text}</h2>}
    {stack.length === 1 && translation && <p>{translation}</p>}
    {loading ? <p role="status">解析中…</p> : !a && <button onClick={() => void analyze(page)}>{page.failed ? "解析失败，重试" : "查看解析"}</button>}
    {a && <>
      {a.kind === "word" && <Phonics analysis={a} />}
      {(stack.length > 1 || a.meaning !== translation) && <p>{a.meaning}</p>}
      {(a.kind === "word" || a.kind === "expression") && <Familiarity kind={a.kind} word={page.text} status={statuses[page.text.toLowerCase()]} refresh={refresh} />}
      {a.kind === "sentence" && !!a.chunks?.length && <button onClick={() => setGrammar(!grammar)}>{grammar ? "查看意群" : "句法结构"}</button>}
      {!grammar && a.parts?.map((part, i) => <section key={i}>
        {a.kind === "passage" ? <button className="term" onClick={() => explore(part.en)}>{part.en}</button> :
          part.en.split(/(\s+)/).map((w, j) => w.trim() ? <button className="term" key={j} onClick={() => explore(w.replace(/^[^\w]+|[^\w]+$/g, ""))}>{w}</button> : w)}
        <Play text={part.en} /><p>{part.zh}</p>
      </section>)}
      {([a.expressions, a.words, a.examples] as const).map((group, i) => !!group?.length && <section key={i}>
        <h3>{["表达与搭配", "语境词义", "例句"][i]}</h3>
        {group.map((pair, j) => <div key={j}>
          <button className="term" onClick={() => explore(pair.en)}>{pair.en}</button><Play text={pair.en} />
          <p>{pair.zh}</p>
        </div>)}
      </section>)}
    </>}
  </article></Repeat.Provider>;
}

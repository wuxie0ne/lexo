import { CopyButton } from "./CopyButton";
import { useEffect, useRef, useState } from "react";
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
interface Page { text: string; context: string; analysis?: Analysis; failed?: string; scroll?: number }
interface Props {
  english: string;
  translation?: string;
  event?: string;
  preview?: boolean;
  terms?: Term[];
  refresh?: () => void;
  auto?: boolean;
}


export function Play({ text }: {text: string}) {
  const [error, setError] = useState(false);
  const [playing, setPlaying] = useState(false);
  return <button className="speak" aria-pressed={playing} aria-label={`朗读 ${text}`} onClick={() => {
    setError(false);
    if (playing) { void shell("StopSpeech"); return; }
    setPlaying(true);
    void shell("Speak", text, false).catch(() => setError(true)).finally(() => setPlaying(false));
  }}>{error ? "朗读失败" : playing ? "■" : <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 9h4l5-4v14l-5-4H3zM16 9q3 3 0 6M19 6q6 6 0 12"/></svg>}</button>;
}

function LineActions({ text }: { text: string }) {
  return <span className="line-actions">
    <Play text={text} />
    <CopyButton text={text} label={`复制 ${text}`} compact />
  </span>;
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
      setStack(prev => [...prev.slice(0, -1), { ...target, analysis: data, failed: undefined }]);
      refresh?.();
    } catch (error) {
      const message = String(error);
      const failed = message.includes("API 地址") ? "请先在设置中填写 API 地址和默认模型。"
        : message.includes("解析与原文不符") ? "模型返回的解析与原文不匹配。"
        : message.includes("超时") ? "连接失败或超时，请检查模型服务。"
        : message.match(/模型服务返回 HTTP [0-9]{3}/)?.[0] ?? "请检查解析模型配置或稍后重试。";
      if (id === generation.current) setStack(prev => [...prev.slice(0, -1), { ...target, failed }]);
    } finally {
      if (id === generation.current) setLoading(false);
    }
  }
  useEffect(() => {
    // The parent keys Study by record; don't refetch on a library refresh.
    const timer = window.setTimeout(() => { if (auto) void analyze(page); }, 0);
    return () => { clearTimeout(timer); generation.current++; };
  }, []);

  function scrollHost() {
    return article.current!.closest<HTMLElement>(".insight-scroll") ?? article.current!.parentElement!;
  }
  function explore(value: string) {
    const text = value.trim();
    if (!text || text === page.text) return;
    const next = { text, context: page.text };
    const host = scrollHost();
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
      if (article.current) scrollHost().scrollTop = stack[stack.length - 2].scroll ?? 0;
    });
  }
  const normalized = page.text.trim().toLowerCase().replace(/\s+/g, " ");
  const localTerm = terms.find(t => t.term === normalized && t.events.includes(event));
  const kind = a?.kind ?? localTerm?.kind;
  const secondary = stack.length === 1 && translation && translation !== page.text ? translation : a?.meaning;
  const visual = a?.kind === "sentence" && grammar;
  return <article ref={article} className="study">
    {stack.length > 1 && <button className="study-back" onClick={back}>← 返回</button>}
    <div className="study-lead">
      {visual ? <SentenceDetail analysis={{ translation: "", chunks: a.chunks,
        tokens: page.text.split(/\s+/).map((text, index) => ({ text, index, lemma: text })) }}
        vocabMap={statuses} onToggleVocab={() => {}} onSpeak={() => {}} explore={explore} />
        : <h2>{page.text}</h2>}
      {stack.length === 1 && translation && translation !== page.text && <p>{translation}</p>}
      <div className="study-actions">
        <Play key={page.text} text={page.text} />
        <CopyButton text={page.text} label="复制英文" />
        {secondary && secondary !== page.text && <CopyButton text={secondary} label="复制中文" />}
      </div>
    </div>
    {!loading && page.failed && <p role="alert">{page.failed}</p>}
    {loading ? <p role="status">解析中…</p> : !a && <button onClick={() => void analyze(page)}>{page.failed ? "解析失败，重试" : "查看解析"}</button>}
    {(kind === "word" || kind === "expression") && <Familiarity kind={kind} word={page.text} status={statuses[normalized]} refresh={refresh} />}
    {a && <>
      {a.kind === "word" && <Phonics analysis={a} />}
      {(stack.length > 1 || a.meaning !== translation) && <p className="study-meaning">{a.meaning}</p>}
      {a.kind === "sentence" && !!a.chunks?.length && <button onClick={() => setGrammar(!grammar)}>{grammar ? "查看意群" : "句法结构"}</button>}
      {!grammar && !!a.parts?.length && <section className="sense-list">
        <h3>{a.kind === "passage" ? "分句阅读" : "意群拆解"}</h3>
        {a.parts.map((part, i) => <div key={i}><div>
        {a.kind === "passage" ? <button className="term" onClick={() => explore(part.en)}>{part.en}</button> :
          part.en.split(/(\s+)/).map((w, j) => w.trim() ? <button className="term" key={j} onClick={() => explore(w.replace(/^[^\w]+|[^\w]+$/g, ""))}>{w}</button> : w)}
        </div><LineActions text={part.en} /><p>{part.zh}</p>
      </div>)}</section>}
      {([a.expressions, a.words, a.examples] as const).map((group, i) => !!group?.length && <section key={i}>
        <h3>{["表达与搭配", "语境词义", "例句"][i]}</h3>
        {group.map((pair, j) => <div key={j}>
          <button className="term" onClick={() => explore(pair.en)}>{pair.en}</button><LineActions text={pair.en} />
          <p>{pair.zh}</p>
        </div>)}
      </section>)}
    </>}
  </article>;
}

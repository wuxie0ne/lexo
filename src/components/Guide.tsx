import { CopyButton } from "./CopyButton";
import { Events } from "@wailsio/runtime";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { shell } from "../api/lexo";
import { Play } from "./Study";
import { letters, matches } from "./align";
import "./guide.css";

export type Word = {
  Text: string;
  Meaning: string;
  IPA: string;
  Phones: string;
  Base: string;
};
type GuideView = {
  Pinned?: boolean;
  TestID?: number;
  LiveID?: number;
  Hints: {
    Left: string;
    Right: string;
    Lines: string[] | null;
    Words: Word[] | null;
  };
};

// Keep spelling groups explicit. Phoneme boundaries alone do not define letter offsets.
const groups: Record<string, string> = {
  confirm: "con firm",
  confirmation: "con fir ma tion",
  delivery: "de liv er y",
  configure: "con fig ure",
  configuration: "con fig u ra tion",
  confident: "con fi dent",
  confidence: "con fi dence",
  different: "dif fer ent",
  language: "lan guage",
  message: "mes sage",
  important: "im por tant",
  understand: "un der stand",
  issue: "is sue",
  resolve: "re solve",
  unbelievable: "un be liev a ble",
  example: "ex am ple",
  because: "be cause",
};
function Reading({
  word,
  left,
  right,
}: {
  word: Word;
  left: string;
  right: string;
}) {
  const current = (
    (left.match(/[a-z]+$/i)?.[0] ?? "") + (right.match(/^[a-z]+/i)?.[0] ?? "")
  ).toLowerCase();
  const parts = groups[word.Text]?.split(" ");
  const beats = word.Phones.match(/[012]/g);
  const state = letters(current, word.Text);
  let at = 0;
  return (
    <small>
      {parts?.map((p, i) => {
        const typed = state
          .slice(at, at + p.length)
          .every((v) => v === "typed");
        at += p.length;
        return (
          <span key={i}>
            {i > 0 ? " · " : ""}
            <span
              className={typed ? "typed" : ""}
              style={{
                fontWeight:
                  beats?.length === parts.length && beats[i] === "1"
                    ? 700
                    : 400,
              }}
            >
              {p}
            </span>
          </span>
        );
      })}{" "}
      {word.IPA && <>/{word.IPA}/ </>}
      {word.Base !== word.Text && <>原形 {word.Base} </>}
    </small>
  );
}
function Line({
  text,
  left,
  right,
}: {
  text: string;
  left: string;
  right: string;
}) {
  const states = matches(text, left, right);
  let index = 0;
  return (
    <>
      {text.split(/([a-z]+)/i).map((part, i) => {
        if (!(i % 2)) return part;
        const s = states[index++];
        return (
          <button
            key={i}
            className={Array.isArray(s) ? "active" : s}
            onClick={() =>
              void shell("Inspect", {
                id: crypto.randomUUID(),
                text: part,
                lookup: true,
              })
            }
          >
            {Array.isArray(s)
              ? part.split("").map((c, k) => (
                  <span key={k} className={s[k]}>
                    {c}
                  </span>
                ))
              : part}
          </button>
        );
      })}
    </>
  );
}
export function Guide() {
  const results = useRef<HTMLDivElement>(null);
  const [view, setView] = useState<GuideView>();
  useEffect(() => {
    let version = 0;
    function sync() {
      const v = ++version;
      void shell<GuideView>("CurrentGuide").then((data) => {
        if (version === v) setView(data);
      });
    }
    const stop = Events.On("guide:changed", sync);
    sync();
    return () => {
      version++;
      stop();
    };
  }, []);
  useEffect(() => {
    const id = view?.TestID || view?.LiveID;
    if (!id) return;
    const frame = requestAnimationFrame(() => {
      if (document.visibilityState === "visible") {
        void shell(view?.LiveID ? "GuideLivePainted" : "GuidePainted", id);
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [view?.TestID, view?.LiveID]);
  const { Left = "", Right = "", Words, Lines } = view?.Hints ?? {};
  useLayoutEffect(() => {
    const list = results.current;
    if (!list) return;
    list.scrollTop = 0;
    for (const text of list.querySelectorAll<HTMLElement>(".example-text")) {
      const active = text.querySelector<HTMLElement>(".active");
      // Move only when the highlighted word leaves the visible range.
      if (!active || active.offsetLeft < text.scrollLeft) text.scrollLeft = 0;
      if (active && active.offsetLeft + active.offsetWidth > text.scrollLeft + text.clientWidth)
        text.scrollLeft = Math.max(0, active.offsetLeft - text.clientWidth / 3);
    }
  }, [Left, Right, Lines?.[0], Words?.[0]?.Text]);
  if (!view || (!Words?.length && !Lines?.length)) return null;
  const line = (text: string) => <Line text={text} left={Left} right={Right} />;
  const examples = (Lines ?? []).map(t => (
    <div className="example" key={`sentence:${t}`}>
      <span className="example-text" title={t}>{line(t)}</span>
      <button className="analyze-line" title="使用解析模型分析这条英文"
        onClick={() => void shell("Inspect", {id: crypto.randomUUID(), text: t, analyze: true})}>
        解析
      </button>
      <Play text={t} />
      <CopyButton text={t} label="复制例句" compact />
    </div>
  ));
  const words = (Words ?? []).map(w => (
    <div className="hint" key={`word:${w.Text}`}>
      <span className="spelling" title={w.Text}>{line(w.Text)}</span>
      <Reading word={w} left={Left} right={Right} />
      <small className="gloss" title={w.Meaning}>{w.Meaning}</small>
    </div>
  ));
  return (
    <main className="guide">
      <header>
        <span style={{ "--wails-draggable": "drag" } as React.CSSProperties}>
          {view.TestID ? "本地联想 · 测试" : "本地联想"}
        </span>
        {!view.TestID && <button className="guide-pin" aria-pressed={!!view.Pinned}
          aria-label="固定本地联想" title={view.Pinned ? "取消固定" : "固定在最上层"}
          onClick={() => void shell("PinGuide", !view.Pinned)}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 3h8M9 3v6l-4 4v2h14v-2l-4-4V3M12 15v6"/></svg>
        </button>}
        <button
          aria-label="关闭悬浮窗"
          onClick={() => void shell("DismissGuide")}
        >
          ×
        </button>
      </header>
      <div className="guide-results" ref={results} aria-label="联想候选">
        {examples[0]}
        {words.slice(0, 2)}
        {examples.slice(1)}
        {words.slice(2)}
      </div>
    </main>
  );
}

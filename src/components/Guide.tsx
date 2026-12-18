import { CopyButton } from "./CopyButton";
import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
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
  TestID?: number;
  LiveID?: number;
  English: string;
  Source: string;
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
  const panel = useRef<HTMLElement>(null);
  const [view, setView] = useState<GuideView>();
  const [examples, setExamples] = useState<string[]>([]);
  const [detail, setDetail] = useState(0);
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
  useEffect(() => {
    setDetail(0);
    const a = setTimeout(() => setDetail(1), 800),
      b = setTimeout(() => setDetail(2), 2000);
    return () => {
      clearTimeout(a);
      clearTimeout(b);
    };
  }, [view]);
  useEffect(() => {
    const lines = view?.Hints.Lines;
    if (lines?.length || !view?.Hints.Left) {
      setExamples(lines ?? []);
      return;
    }
    const timer = setTimeout(() => setExamples([]), 500);
    return () => clearTimeout(timer);
  }, [view]);
  const visible = !!(view?.English || view?.Hints.Words?.length || view?.Hints.Lines?.length);
  useEffect(() => {
    if (!visible || !panel.current || typeof ResizeObserver === "undefined") return;
    const el = panel.current;
    let last = 0;
    const observer = new ResizeObserver(() => {
      const height = Math.ceil(el.getBoundingClientRect().height);
      if (height > 0 && height !== last) {
        last = height;
        void shell("ResizeGuide", height);
      }
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, [visible]);
  if (!view || !visible) return null;
  const {
    English,
    Source,
    Hints: { Left, Right, Words },
  } = view;
  const line = (text: string) => <Line text={text} left={Left} right={Right} />;
  return (
    <main className="guide" ref={panel}>
      <header>
        <span style={{ "--wails-draggable": "drag" } as React.CSSProperties}>
          {view.TestID ? "本地联想 · 测试" : English ? "目标句" : "本地联想"}
        </span>
        {English && (
          <>
            <Play key={English} text={English} />
            <CopyButton text={English} label="复制英文" />
          </>
        )}
        <button
          aria-label="关闭悬浮窗"
          onClick={() => void shell("DismissGuide")}
        >
          ×
        </button>
      </header>
      {English && (
        <>
          <section>{line(English)}</section>
          <small>{Source}</small>
        </>
      )}
      {Words?.map((w) => (
        <div className="hint" key={w.Text}>
          <span className="spelling">{line(w.Text)}</span>
          {detail > 0 && <Reading word={w} left={Left} right={Right} />}
          {(!English || detail > 1) && <small className="gloss" title={w.Meaning}>{w.Meaning}</small>}
        </div>
      ))}
      {examples.map((t) => (
        <div className="example" key={t}>
          <span>{line(t)}</span>
          <CopyButton text={t} label="复制例句" compact />
        </div>
      ))}
    </main>
  );
}

import type { Word } from "./Guide";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { filterRecent } from "./recents";
import "./input.css";

export interface InputProps {
  recent: string[];
  generate(text: string, progress: (v: string) => void, signal: AbortSignal): Promise<string>;
  inspect(text: string, candidate?: boolean): void;
  onDraft?(text: string): void;
  sentences?(text: string): Promise<string[]>;
  suggest?(text: string): Promise<Word[]>;
  desktop?: boolean;
  close(draft: string, output?: string, analyze?: boolean): void | Promise<void>;
}

export function InputWindow({
  recent,
  desktop = false,
  generate,
  inspect,
  suggest,
  sentences,
  close,
  onDraft,
}: InputProps) {
  const editor = useRef<HTMLTextAreaElement>(null);
  const selected = useRef<HTMLLIElement>(null);
  const composing = useRef(false);
  const secondEnter = useRef<(() => void) | null>(null);
  const request = useRef<AbortController | null>(null);
  useEffect(
    () => () => {
      request.current?.abort();
    },
    [],
  );
  // Browsing changes the displayed value, not the filter or the saved draft.
  const [draft, setDraft] = useState("");
  const [browse, setBrowse] = useState(-1);
  const [partial, setPartial] = useState("");
  const [busy, setBusy] = useState<"generating" | "saving" | null>(null);
  const [error, setError] = useState("");
  // Keep the rows under the editor stable while the IME owns the caret.
  const [ime, setIme] = useState<string[] | null>(null);
  const [lines, setLines] = useState<string[]>([]);
  const seen = new Set(lines.map(line => line.toLowerCase()));
  const matches = ime ?? [...lines, ...filterRecent(recent, draft).filter(row => !seen.has(row.toLowerCase()))];
  const label = lines.length ? "英文例句与最近输入" : "最近输入";
  const text = matches[browse] ?? draft;
  const items = busy ? [] : matches;
  const active = browse;

  useLayoutEffect(() => {
    if (ime) return;
    const node = editor.current!;
    node.style.height = "auto";
    node.style.height = `${node.scrollHeight}px`;
    selected.current?.scrollIntoView?.({ block: "nearest" });
  }, [text, active, partial, ime]);

  useEffect(() => {
    if (!sentences || ime || busy || browse >= 0 || !/[a-z]{2}/i.test(draft)) return;
    let active = true;
    const timer = setTimeout(() => {
      void sentences(draft).then(rows => {
        if (active && !composing.current) setLines(rows ?? []);
      }).catch(() => {});
    }, 100);
    return () => { active = false; clearTimeout(timer); };
  }, [sentences, draft, ime, busy, browse]);

  const [words, setWords] = useState<Word[]>([]);
  useEffect(() => {
    if (ime) return;
    if (!suggest || !draft.trim() || busy || browse >= 0) {
      setWords([]);
      return;
    }
    let active = true;
    const t = setTimeout(
      () =>
        void suggest(draft)
          .then((v) => {
            if (active) setWords(v ?? []);
          })
          .catch(() => {
            if (active) setWords([]);
          }),
      80,
    );
    return () => {
      active = false;
      clearTimeout(t);
    };
  }, [draft, busy, browse, suggest, ime]);

  function reset(value: string) {
    request.current?.abort();
    if (!composing.current) { setWords([]); setLines([]); }
    setDraft(value);
    setBrowse(-1);
    setPartial("");
    setBusy(null);
    setError("");
  }

  async function submit() {
    if (busy || (request.current && !request.current.signal.aborted) || !text.trim()) return;
    const controller = new AbortController();
    request.current = controller;
    const { signal } = controller;
    setError("");
    // Start translating now, but keep Enter in this WebView until the
    // second press or the deadline, even with an instant local result.
    const action = desktop ? new Promise<boolean>(resolve => {
      function finish(analyze: boolean) {
        clearTimeout(timer);
        signal.removeEventListener("abort", cancel);
        secondEnter.current = null;
        resolve(analyze);
      }
      const cancel = () => finish(false);
      const timer = setTimeout(cancel, 400);
      secondEnter.current = () => finish(true);
      signal.addEventListener("abort", cancel, {once:true});
    }) : Promise.resolve(false);
    setBusy("generating");
    setPartial("");
    try {
      const result = await generate(text, (v) => {
        if (!signal.aborted) setPartial(v);
      }, signal);
      if (signal.aborted) return;
      if (!result?.trim()) throw Error();
      const analyze = await action;
      if (signal.aborted) return;
      setBusy("saving");
      if (analyze) await close(text, result, true);
      else await close(text, result);
    } catch (e) {
      if (!signal.aborted)
        setError(
          String(e).includes("API 地址")
            ? "请在设置中配置翻译服务"
            : "生成失败，请重试",
        );
    } finally {
      if (secondEnter.current && request.current === controller) controller.abort();
      if (request.current === controller) {
        request.current = null;
        setBusy(null);
      }
    }
  }

  function keyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (
      composing.current ||
      e.nativeEvent.isComposing ||
      e.nativeEvent.keyCode === 229 ||
      busy === "saving"
    )
      return;
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (text.trim() && !e.repeat) inspect(text);
      return;
    }
    if (e.shiftKey || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "Escape") {
      e.preventDefault();
      request.current?.abort();
      setBusy(null);
      setPartial("");
      const closing = close(draft);
      if (!closing) reset("");
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (e.repeat) return;
      if (secondEnter.current) secondEnter.current();
      else void submit();
    } else if (items.length && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      const down = e.key === "ArrowDown";
      const { selectionStart, selectionEnd } = e.currentTarget;
      if (
        browse < 0 &&
        (selectionStart !== selectionEnd ||
          (down
            ? text.slice(selectionEnd)
            : text.slice(0, selectionStart)
          ).includes("\n"))
      )
        return;
      e.preventDefault();
      const next = Math.min(items.length - 1, active + (down ? 1 : -1));
      setBrowse(Math.max(-1, next));
    }
  }

  return (
    <section className="lexo-input">
      <textarea
        ref={editor}
        autoFocus={!desktop}
        rows={1}
        placeholder="输入中文或英文…"
        spellCheck={false}
        aria-label="Lexo 输入"
        value={text}
        readOnly={busy === "saving"}
        onKeyDown={keyDown}
        aria-controls={items.length ? "input-options" : undefined}
        aria-activedescendant={items[active] ? `option-${active}` : undefined}
        onCompositionStart={() => {
          composing.current = true;
          setIme(matches);
        }}
        onCompositionEnd={(e) => {
          composing.current = false;
          setIme(null);
          reset(e.currentTarget.value);
          onDraft?.(e.currentTarget.value);
        }}
        onChange={(e) => {
          reset(e.target.value);
          if (!composing.current) onDraft?.(e.target.value);
        }}
      />
      {busy === "generating" && (
        <div role="status">{partial || "正在生成…"}</div>
      )}
      {words.map((w) => (
        <div
          className="local-word"
          key={w.Text}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => inspect(w.Spelling || w.Text)}
        >
          <b>{w.Spelling || w.Text}</b> {w.IPA}　{w.Meaning.slice(0, 38)}
        </div>
      ))}
      {error && <div role="alert">{error}</div>}
      {items.length > 0 && (
        <div>
          <div className="choice-label">{label}</div>
          <ul id="input-options" role="listbox" aria-label={label}>
            {items.map((item, i) => (
              <li
                key={i}
                className={i < lines.length ? "sentence-match" : undefined}
                id={`option-${i}`}
                role="option"
                aria-selected={active === i}
                ref={active === i ? selected : null}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  if (!busy && !composing.current) setBrowse(i);
                  editor.current?.focus();
                }}
              >
                {item}
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

import { useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { filterRecent } from "./recents";
import "./input.css";

export interface InputProps {
  recent: string[];
  generate(text: string): Promise<string[]>;
  inspect(text: string, candidate?: boolean): void;
  onDraft?(text: string): void;
  insert(text: string): Promise<void>;
  close(draft: string, output?: string): void | Promise<void>;
}

export function InputWindow({ recent, generate, inspect, insert, close, onDraft }: InputProps) {
  const editor = useRef<HTMLTextAreaElement>(null);
  const selected = useRef<HTMLLIElement>(null);
  const composing = useRef(false);
  const request = useRef(0);
  // Browsing changes the displayed value, not the filter or the saved draft.
  const [draft, setDraft] = useState("");
  const [browse, setBrowse] = useState(-1);
  const [choices, setChoices] = useState<string[]>([]);
  const [choice, setChoice] = useState(0);
  const [busy, setBusy] = useState<"generating" | "inserting" | null>(null);
  const [error, setError] = useState("");
  const matches = filterRecent(recent, draft);
  const text = matches[browse] ?? draft;
  const picking = choices.length > 0;
  const items = picking ? choices : busy ? [] : matches;
  const active = picking ? choice : browse;

  useLayoutEffect(() => {
    const node = editor.current!;
    node.style.height = "auto";
    node.style.height = `${node.scrollHeight}px`;
    selected.current?.scrollIntoView?.({ block: "nearest" });
  }, [text, active, picking]);

  function reset(value: string) {
    request.current++;
    setDraft(value);
    setBrowse(-1);
    setChoices([]);
    setBusy(null);
    setError("");
  }

  async function submit() {
    if (busy || !text.trim()) return;
    const id = ++request.current;
    setError("");
    setBusy(picking ? "inserting" : "generating");
    try {
      if (picking) {
        await insert(choices[choice]);
        await close(text, choices[choice]);
        reset("");
      } else {
        const results = await generate(text);
        if (request.current !== id) return;
        if (!results.length) throw new Error();
        setChoices(results);
        setChoice(0);
      }
    } catch {
      if (request.current !== id) return;
      if (picking) {
        reset(choices[choice]);
        setError("未能插入，请手动复制");
      } else {
        setError("生成失败，请重试");
      }
    } finally {
      if (request.current === id) setBusy(null);
    }
  }

  function keyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (composing.current || e.nativeEvent.isComposing || e.nativeEvent.keyCode === 229 || busy === "inserting") return;
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      if (text.trim() && !e.repeat) inspect(text);
      return;
    }
    if (e.shiftKey || e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "Escape") {
      e.preventDefault();
      const closing = close(draft);
      if (!closing) reset("");
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (!e.repeat) void submit();
    } else if (e.key === "Tab" && picking) {
      e.preventDefault();
      inspect(choices[choice], true);
    } else if (items.length && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      const down = e.key === "ArrowDown";
      const { selectionStart, selectionEnd } = e.currentTarget;
      if (!picking && browse < 0 && (selectionStart !== selectionEnd ||
        (down ? text.slice(selectionEnd) : text.slice(0, selectionStart)).includes("\n"))) return;
      e.preventDefault();
      const next = Math.min(items.length - 1, active + (down ? 1 : -1));
      if (picking) setChoice(Math.max(0, next));
      else setBrowse(Math.max(-1, next));
    }
  }

  return (
    <section className="lexo-input">
      <textarea ref={editor} autoFocus rows={1} placeholder="输入中文或英文…" spellCheck={false} aria-label="Lexo 输入"
        value={text} readOnly={busy === "inserting"} onKeyDown={keyDown}
        aria-controls={items.length ? "input-options" : undefined}
        aria-activedescendant={items[active] ? `option-${active}` : undefined}
        onCompositionStart={() => { composing.current = true; }}
        onCompositionEnd={e => {
          composing.current = false;
          onDraft?.(e.currentTarget.value);
        }}
        onChange={e => {
          reset(e.target.value);
          if (!composing.current) onDraft?.(e.target.value);
        }} />
      {busy === "generating" && <div role="status">正在生成…</div>}
      {error && <div role="alert">{error}</div>}
      {items.length > 0 && (
        <div>
          <div className="choice-label">{picking ? "英文候选" : "最近输入"}</div>
          <ul id="input-options" role="listbox" aria-label={picking ? "英文候选" : "最近输入"}>
            {items.map((item, i) => (
              <li key={i} id={`option-${i}`} role="option" aria-selected={active === i}
                ref={active === i ? selected : null}
                onMouseDown={e => e.preventDefault()}
                onClick={() => {
                  if (!busy && !composing.current) (picking ? setChoice : setBrowse)(i);
                  editor.current?.focus();
                }}>{item}</li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

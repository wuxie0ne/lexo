import type { Word } from "./Guide";
import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import { InputWindow } from "./InputWindow";
import "./desktop.css";
import { cancellable, shell } from "../api/lexo";
export { Insight, Workspace } from "./Library";

export function DesktopInput() {
  const root = useRef<HTMLDivElement>(null);
  const [recent, setRecent] = useState<string[]>([]);
  const [session, setSession] = useState(() => crypto.randomUUID());
  const [error, setError] = useState("");
  const draft = useRef("");
  const timer = useRef<number>(undefined);
  const pending = useRef(Promise.resolve());
  const closing = useRef(false);

  function save() {
    const text = draft.current;
    pending.current = pending.current
      .catch(() => {})
      .then(() => shell("SaveDraft", session, text));
    return pending.current;
  }

  async function close(source = "", output?: string) {
    if (closing.current) return;
    closing.current = true;
    window.clearTimeout(timer.current);
    try {
      await save();
      if (output) await shell("ShowTranslation", session, source, output);
      await shell("HideInput");
      draft.current = "";
      setSession(crypto.randomUUID());
      setError("");
    } catch {
      setError("未能保存，请重试");
    } finally {
      closing.current = false;
    }
  }

  useEffect(() => {
    const el = root.current!;
    // Never move or resize the WebView while an IME owns the composition.
    let composing = false;
    let lastHeight = 0;
    const resizeWindow = () => {
      if (composing) return;
      const height = Math.ceil(el.getBoundingClientRect().height);
      if (height > 0 && height !== lastHeight) {
        lastHeight = height;
        void shell("ResizeInput", height);
      }
    };
    const start = () => { composing = true; };
    const end = () => {
      composing = false;
      resizeWindow();
    };
    el.addEventListener("compositionstart", start);
    el.addEventListener("compositionend", end);
    const resize = new ResizeObserver(resizeWindow);
    resize.observe(el);
    let version = 0;
    const loadRecent = () => {
      const current = ++version;
      void shell<string[]>("Recent", session)
        .then(rows => { if (version === current) setRecent(rows); })
        .catch(() => { if (version === current) setError("无法读取最近输入"); });
    };
    const focus = () => {
      if (!composing) el.querySelector("textarea")?.focus({ preventScroll: true });
    };
    const offFocus = Events.On("input:focus", focus);
    const offClose = Events.On("input:close", () => void close());
    loadRecent();
    resizeWindow();
    focus();
    return () => {
      version++;
      offFocus();
      offClose();
      el.removeEventListener("compositionstart", start);
      el.removeEventListener("compositionend", end);
      resize.disconnect();
      window.clearTimeout(timer.current);
    };
  }, [session]);

  return (
    <div ref={root} className="lexo-native">
      <InputWindow
        key={session}
        recent={recent}
        onDraft={(text) => {
          draft.current = text;
          window.clearTimeout(timer.current);
          timer.current = window.setTimeout(() => {
            void save().catch(() => setError("暂时无法保存输入"));
          }, 300);
        }}
        generate={async (text, progress, signal) => {
          const id = crypto.randomUUID();
          const off = Events.On("write:" + id, (e) => progress(e.data));
          try {
            return await cancellable<string>(signal, "Generate", text, id);
          } finally {
            off();
          }
        }}
        inspect={(text, candidate) =>
          void shell("Inspect", {
            id: crypto.randomUUID(),
            text,
            lookup: !candidate,
            session,
          }).catch(() => setError("无法打开解析"))
        }
        suggest={(q) => shell<Word[]>("Suggestions", q)}
        close={close}
      />
      {error && <div role="alert">{error}</div>}
    </div>
  );
}

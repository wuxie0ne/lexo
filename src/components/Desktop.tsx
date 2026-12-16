import type { Word } from "./Guide";
import { Events } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import { InputWindow } from "./InputWindow";
import "./desktop.css";
import { shell } from "../api/lexo";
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
    const resizeWindow = () =>
      void shell("ResizeInput", Math.ceil(el.getBoundingClientRect().height));
    const resize = new ResizeObserver(resizeWindow);
    resize.observe(el);
    const focus = () => {
      resizeWindow();
      el.querySelector("textarea")?.focus();
      void shell<string[]>("Recent", session)
        .then(setRecent)
        .catch(() => setError("无法读取最近输入"));
    };
    const offFocus = Events.On("input:focus", focus);
    const offClose = Events.On("input:close", () => void close());
    focus();
    return () => {
      offFocus();
      offClose();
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
        generate={async (text, progress) => {
          const id = crypto.randomUUID();
          const off = Events.On("write:" + id, (e) => progress(e.data));
          try {
            return await shell<string>("Generate", text, id);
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

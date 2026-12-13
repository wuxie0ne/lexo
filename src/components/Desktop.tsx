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
    pending.current = pending.current.catch(() => {}).then(() => shell("SaveDraft", session, text));
    return pending.current;
  }

  const delivered = useRef<{source: string; output: string} | null>(null);

  async function close(source = "", output?: string) {
    if (output) delivered.current = {source, output};
    if (closing.current) return;
    closing.current = true;
    window.clearTimeout(timer.current);
    try {
      if (delivered.current) {
        await pending.current.catch(() => {});
        await shell("SaveOutput", session, delivered.current.source, delivered.current.output);
      } else await save();
      await shell("HideInput");
      delivered.current = null;
      draft.current = "";
      setSession(crypto.randomUUID());
      setError("");
    } catch {
      setError(delivered.current ? "已插入，保存失败。按 Esc 重试保存" : "未能保存输入，请先复制文本再重试");
    } finally {
      closing.current = false;
    }
  }

  useEffect(() => {
    const el = root.current!;
    const resizeWindow = () => void shell("ResizeInput", Math.ceil(el.getBoundingClientRect().height));
    const resize = new ResizeObserver(resizeWindow);
    resize.observe(el);
    const focus = () => {
      resizeWindow();
      el.querySelector("textarea")?.focus();
      void shell<string[]>("Recent", session).then(setRecent).catch(() => setError("无法读取最近输入"));
    };
    const offFocus = Events.On("input:focus", focus);
    const offClose = Events.On("input:close", () => void close());
    focus();
    return () => {
      offFocus(); offClose(); resize.disconnect();
      window.clearTimeout(timer.current);
    };
  }, [session]);

  return <div ref={root} className="lexo-native">
    <InputWindow key={session} recent={recent}
      onDraft={text => {
        draft.current = text;
        window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => {
          void save().catch(() => setError("暂时无法保存输入"));
        }, 300);
      }}
      generate={text => shell<string[]>("Generate", text)}
      inspect={(text, candidate) => void shell("Inspect", {
        id: crypto.randomUUID(), text, lookup: !candidate, session,
      }).catch(() => setError("无法打开解析"))}
      insert={async text => {
        window.clearTimeout(timer.current);
        await shell("Insert", text);
      }}
      close={close} />
    {error && <div role="alert">{error}</div>}
  </div>;
}

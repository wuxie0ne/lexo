import { Clipboard } from "@wailsio/runtime";
import { useEffect, useRef, useState } from "react";
import "./copy.css";

interface Props {
  text: string;
  label: string;
  compact?: boolean;
}

export function CopyButton(props: Props) {
  return props.text.trim() ? <CopyAction key={props.text} {...props} /> : null;
}

function CopyAction({ text, label, compact }: Props) {
  const [feedback, setFeedback] = useState("");
  const timer = useRef<number>(undefined);
  const attempt = useRef(0);
  useEffect(() => () => {
    attempt.current++;
    window.clearTimeout(timer.current);
  }, []);

  async function copy() {
    const id = ++attempt.current;
    window.clearTimeout(timer.current);
    try {
      await Clipboard.SetText(text);
      if (id === attempt.current) setFeedback("已复制");
    } catch {
      if (id === attempt.current) setFeedback("复制失败");
    }
    if (id === attempt.current)
      timer.current = window.setTimeout(() => setFeedback(""), 1500);
  }

  return <button type="button" className="copy-action" title={feedback || label}
    aria-label={feedback || label} aria-live="polite" data-feedback={feedback || undefined}
    onMouseDown={e => e.preventDefault()} onClick={copy}>
    {compact && feedback !== "复制失败" ? (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        {feedback ? <path d="m4 12 5 5L20 6" /> : <>
          <rect x="8" y="8" width="12" height="13" rx="2" />
          <path d="M15 5V4a1 1 0 0 0-1-1H5a2 2 0 0 0-2 2v10a1 1 0 0 0 1 1h1" />
        </>}
      </svg>
    ) : feedback || label}
  </button>;
}

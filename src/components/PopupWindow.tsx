import { useEffect, useRef, useState } from "react";
import { appApi, errorMessage, listenWindowEvent, type AppApi } from "../api/app";
import type { PopupTranslateResult } from "../types/models";

interface PopupWindowProps {
  api?: AppApi;
}

export function PopupWindow({ api = appApi }: PopupWindowProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const isComposingRef = useRef(false);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<PopupTranslateResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [ttsMessage, setTtsMessage] = useState<string | null>(null);

  useEffect(() => {
    inputRef.current?.focus();
    const unlisten = listenWindowEvent("popup:focus-input", () => {
      setQuery("");
      setResult(null);
      setError(null);
      setTtsMessage(null);
      inputRef.current?.focus();
    });

    const onWindowBlur = () => {
      void api.hidePopup().catch((err) => setError(errorMessage(err)));
    };
    window.addEventListener("blur", onWindowBlur);
    return () => {
      window.removeEventListener("blur", onWindowBlur);
      unlisten();
    };
  }, [api]);

  const submitLookup = async () => {
    const trimmed = query.trim();
    if (!trimmed) return;
    setLoading(true);
    setError(null);
    setTtsMessage(null);
    try {
      const res = await api.translatePopup(trimmed);
      setResult(res);
    } catch (err) {
      setResult(null);
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  };

  const handlePlayTts = async () => {
    const text = result?.entry.source_text ?? query.trim();
    if (!text) return;
    try {
      const res = await api.speakText(text);
      setTtsMessage(res.message);
    } catch (err) {
      setTtsMessage(errorMessage(err));
    }
  };

  return (
    <div className="floating-shell" data-testid="popup-window">
      <div className="floating-header">
        <input
          ref={inputRef}
          aria-label="Popup lookup input"
          className="text-input"
          placeholder="Type or paste English word or sentence, then press Enter..."
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onCompositionStart={() => {
            isComposingRef.current = true;
          }}
          onCompositionEnd={() => {
            isComposingRef.current = false;
          }}
          onKeyDown={(e) => {
            if (isComposingRef.current || e.nativeEvent.isComposing) return;
            if (e.key === "Enter") {
              e.preventDefault();
              void submitLookup();
            } else if (e.key === "Escape") {
              e.preventDefault();
              void api.hidePopup().catch((err) => setError(errorMessage(err)));
            }
          }}
        />
        <button
          type="button"
          className="btn btn-primary"
          disabled={loading || !query.trim()}
          onClick={() => void submitLookup()}
        >
          {loading ? "..." : "Translate"}
        </button>
      </div>

      {error && (
        <div className="error-box" role="alert">
          <span>{error}</span>
          <button
            type="button"
            className="btn"
            onClick={() => void api.openMainSettings().catch((err) => setError(errorMessage(err)))}
          >
            Open Settings
          </button>
        </div>
      )}

      {result && (
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            gap: 10,
            padding: "6px 2px",
          }}
        >
          <div style={{ fontSize: 15, lineHeight: 1.5, color: "#1f2937" }}>
            {result.translation}
          </div>
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <button type="button" className="btn" onClick={() => void handlePlayTts()}>
              Play Audio
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => void api.openMainDetail(result.entry.id).catch((err) => setError(errorMessage(err)))}
            >
              Open Detail
            </button>
            <span className="badge">
              {result.entry.entry_type} · #{result.entry.query_count}
            </span>
          </div>
          {ttsMessage && (
            <div style={{ fontSize: 12, color: "#64748b" }}>{ttsMessage}</div>
          )}
        </div>
      )}
    </div>
  );
}

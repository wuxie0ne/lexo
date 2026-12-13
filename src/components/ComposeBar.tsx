import { useEffect, useRef, useState } from "react";
import { appApi, errorMessage, listenWindowEvent, type AppApi } from "../api/app";
import type { ComposeCandidate } from "../types/models";

interface ComposeBarProps {
  api?: AppApi;
}

type ComposePhase = "input" | "candidate";

export function ComposeBar({ api = appApi }: ComposeBarProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const candidateListRef = useRef<HTMLDivElement>(null);
  const isComposingRef = useRef(false);
  const requestIdRef = useRef(0);

  const [intent, setIntent] = useState("");
  const [phase, setPhase] = useState<ComposePhase>("input");
  const [loading, setLoading] = useState(false);
  const [candidates, setCandidates] = useState<ComposeCandidate[]>([]);
  const [activeIndex, setActiveIndex] = useState(0);
  const [error, setError] = useState<string | null>(null);

  const resetForFreshOpen = () => {
    requestIdRef.current += 1;
    setIntent("");
    setPhase("input");
    setLoading(false);
    setCandidates([]);
    setActiveIndex(0);
    setError(null);
    inputRef.current?.focus();
  };

  useEffect(() => {
    inputRef.current?.focus();
    return listenWindowEvent("compose:focus-input", resetForFreshOpen);
  }, []);

  const invalidateCandidates = () => {
    requestIdRef.current += 1;
    setLoading(false);
    setCandidates([]);
    setActiveIndex(0);
    setPhase("input");
  };

  const handleSubmit = async () => {
    const trimmed = intent.trim();
    if (!trimmed) return;
    const reqId = ++requestIdRef.current;
    setLoading(true);
    setError(null);
    setCandidates([]);
    try {
      const list = await api.generateCompose(trimmed);
      if (reqId !== requestIdRef.current) {
        return; // Discard stale response
      }
      setCandidates(list);
      setActiveIndex(0);
      setLoading(false);
      if (list.length > 0) {
        setPhase("candidate");
        queueMicrotask(() => {
          candidateListRef.current?.focus();
        });
      }
    } catch (err) {
      if (reqId !== requestIdRef.current) {
        return;
      }
      setLoading(false);
      setPhase("input");
      setError(errorMessage(err));
    }
  };

  const confirmCandidate = async (candidate: ComposeCandidate) => {
    try {
      await api.confirmComposeSelection(intent.trim(), candidate.text, candidate.tone);
      resetForFreshOpen();
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  const dismiss = async () => {
    try {
      await api.dismissCompose();
      resetForFreshOpen();
    } catch (err) {
      setError(errorMessage(err));
    }
  };

  return (
    <div className="floating-shell" data-testid="compose-bar">
      <div className="floating-header">
        <input
          ref={inputRef}
          aria-label="Compose intent input"
          className="text-input"
          placeholder="输入中文表达意图，按 Enter 生成英文候选..."
          value={intent}
          onFocus={() => {
            if (phase === "candidate") {
              invalidateCandidates();
            }
          }}
          onChange={(e) => {
            setIntent(e.target.value);
            invalidateCandidates();
          }}
          onCompositionStart={() => {
            isComposingRef.current = true;
          }}
          onCompositionEnd={() => {
            isComposingRef.current = false;
          }}
          onKeyDown={(e) => {
            if (isComposingRef.current || e.nativeEvent.isComposing) {
              return;
            }
            if (e.key === "Enter") {
              e.preventDefault();
              void handleSubmit();
            } else if (e.key === "Escape") {
              e.preventDefault();
              void dismiss();
            }
          }}
        />
        <span className="badge">{phase === "candidate" ? "Select 1-3" : "Input"}</span>
      </div>

      {loading && (
        <div style={{ fontSize: 12, color: "#64748b" }}>Generating candidates...</div>
      )}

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

      {candidates.length > 0 && (
        <div
          ref={candidateListRef}
          tabIndex={0}
          role="listbox"
          aria-label="English compose candidates"
          className="candidate-list"
          onKeyDown={(e) => {
            if (isComposingRef.current || e.nativeEvent.isComposing) {
              return;
            }
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setActiveIndex((prev) => (prev + 1) % candidates.length);
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setActiveIndex((prev) => (prev - 1 + candidates.length) % candidates.length);
            } else if (e.key === "Enter") {
              e.preventDefault();
              const chosen = candidates[activeIndex];
              if (chosen) void confirmCandidate(chosen);
            } else if (e.key === "1" || e.key === "2" || e.key === "3") {
              const idx = Number(e.key) - 1;
              const chosen = candidates[idx];
              if (chosen) {
                e.preventDefault();
                void confirmCandidate(chosen);
              }
            } else if (e.key === "Escape") {
              e.preventDefault();
              void dismiss();
            }
          }}
        >
          {candidates.map((cand, idx) => (
            <button
              key={`${cand.tone}-${idx}`}
              type="button"
              role="option"
              aria-selected={idx === activeIndex}
              data-active={idx === activeIndex ? "true" : "false"}
              className="candidate-row"
              onClick={() => void confirmCandidate(cand)}
            >
              <div className="candidate-meta">
                <span>
                  {idx + 1}. {cand.label}
                </span>
                <span>{cand.tone}</span>
              </div>
              <div className="candidate-text">{cand.text}</div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

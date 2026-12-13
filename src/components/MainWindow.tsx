import { useCallback, useEffect, useState } from "react";
import { appApi, errorMessage, listenWindowEvent, type AppApi } from "../api/app";
import type {
  HistoryDetailResult,
  HistoryEntry,
  VocabStatus,
} from "../types/models";
import { SentenceDetail } from "./SentenceDetail";
import { SettingsView } from "./SettingsView";
import { WordPhonicsDetail } from "./WordPhonicsDetail";

interface MainWindowProps {
  api?: AppApi;
}

type ModeFilter = "all" | "lookup" | "compose";
type MainTab = "history" | "settings";

export function MainWindow({ api = appApi }: MainWindowProps) {
  const [tab, setTab] = useState<MainTab>("history");
  const [query, setQuery] = useState("");
  const [modeFilter, setModeFilter] = useState<ModeFilter>("all");
  const [entries, setEntries] = useState<HistoryEntry[]>([]);
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [detail, setDetail] = useState<HistoryDetailResult | null>(null);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [historyError, setHistoryError] = useState<string | null>(null);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [historyRefresh, setHistoryRefresh] = useState(0);

  useEffect(() => {
    let active = true;
    async function loadHistory() {
      try {
        const items = await api.listHistory(
          query.trim() || undefined,
          modeFilter === "all" ? undefined : modeFilter,
          100,
        );
        if (!active) return;
        setEntries(items);
        setHistoryError(null);
      } catch (err) {
        if (active) setHistoryError(errorMessage(err));
      }
    }
    void loadHistory();
    return () => {
      active = false;
    };
  }, [api, query, modeFilter, historyRefresh]);

  const openEntryDetail = useCallback(
    async (id: number) => {
      setTab("history");
      setSelectedId(id);
      setDetail(null);
      setDetailError(null);
      setLoadingDetail(true);
      try {
        const initial = await api.getHistoryDetail(id);
        setDetail(initial);
        if (!initial.sentence_analysis && !initial.word_analysis) {
          const analyzed = await api.analyzeHistoryEntry(id);
          setDetail(analyzed);
        }
      } catch (err) {
        setDetailError(errorMessage(err));
      } finally {
        setLoadingDetail(false);
      }
    },
    [api],
  );

  useEffect(() => {
    const unlistenDetail = listenWindowEvent("main:open-detail", (entryId) => {
      if (typeof entryId === "number") {
        setHistoryRefresh((version) => version + 1);
        void openEntryDetail(entryId);
      }
    });
    const unlistenSettings = listenWindowEvent("main:open-settings", () => setTab("settings"));
    return () => {
      unlistenDetail();
      unlistenSettings();
    };
  }, [openEntryDetail]);

  const handleRetryAnalysis = async () => {
    if (!detail) return;
    setDetailError(null);
    setLoadingDetail(true);
    try {
      const retried = await api.analyzeHistoryEntry(detail.entry.id);
      setDetail(retried);
    } catch (err) {
      setDetailError(errorMessage(err));
    } finally {
      setLoadingDetail(false);
    }
  };

  const handleToggleVocab = async (word: string, status: VocabStatus) => {
    setDetailError(null);
    try {
      await api.toggleVocabStatus(word, status);
      setDetail((prev) =>
        prev
          ? { ...prev, vocab_map: { ...prev.vocab_map, [word.toLowerCase()]: status } }
          : prev,
      );
    } catch (err) {
      setDetailError(errorMessage(err));
    }
  };

  const handleSpeak = async () => {
    if (!detail) return;
    setDetailError(null);
    try {
      await api.speakText(detail.analysis_target_text);
    } catch (err) {
      setDetailError(errorMessage(err));
    }
  };

  const fallbackTranslation = detail
    ? detail.entry.mode === "lookup"
      ? detail.entry.target_text
      : detail.entry.source_text
    : "";

  return (
    <div className="main-window">
      <header className="main-header">
        <h1 className="main-title">English Learner</h1>
        <nav className="main-nav">
          <button
            type="button"
            className={tab === "history" ? "btn btn-primary" : "btn"}
            onClick={() => setTab("history")}
          >
            History &amp; Review
          </button>
          <button
            type="button"
            className={tab === "settings" ? "btn btn-primary" : "btn"}
            onClick={() => setTab("settings")}
          >
            Settings
          </button>
        </nav>
      </header>

      {tab === "settings" ? (
        <main className="detail-pane">
          <SettingsView api={api} onBack={() => setTab("history")} />
        </main>
      ) : (
        <div className="main-body">
          <aside className="history-sidebar">
            <div className="sidebar-controls">
              <input
                aria-label="Search history"
                className="search-input"
                placeholder="Search English or Chinese..."
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <div className="mode-tabs" role="group" aria-label="History mode filter">
                {(["all", "lookup", "compose"] as ModeFilter[]).map((mode) => (
                  <button
                    key={mode}
                    type="button"
                    className="mode-tab"
                    aria-pressed={modeFilter === mode}
                    onClick={() => setModeFilter(mode)}
                  >
                    {mode}
                  </button>
                ))}
              </div>
            </div>

            <ul className="history-list" aria-label="History entries">
              {historyError ? (
                <li className="error-box" role="alert">{historyError}</li>
              ) : entries.length === 0 ? (
                <li style={{ padding: 14, fontSize: 13, color: "#64748b" }}>
                  No history records yet.
                </li>
              ) : (
                entries.map((entry) => (
                  <li key={entry.id}>
                    <button
                      type="button"
                      className="history-item"
                      aria-current={selectedId === entry.id ? "true" : undefined}
                      onClick={() => void openEntryDetail(entry.id)}
                    >
                      <div className="history-item-primary">{entry.source_text}</div>
                      <div className="history-item-secondary">{entry.target_text}</div>
                      <div className="history-item-meta">
                        <span className="badge">{entry.mode}</span>
                        <span className="badge">{entry.entry_type}</span>
                        <span>x{entry.query_count}</span>
                      </div>
                    </button>
                  </li>
                ))
              )}
            </ul>
          </aside>

          <main className="detail-pane">
            {detailError && <div className="error-box" role="alert">{detailError}</div>}
            {!detail && !detailError && (
              <div style={{ color: "#64748b", fontSize: 14 }}>
                {loadingDetail
                  ? "Loading history detail..."
                  : "Select a history record on the left to inspect its structural or phonics analysis."}
              </div>
            )}
            {detail && (
              <div className="detail-card">
                {loadingDetail && !detail.sentence_analysis && !detail.word_analysis && (
                  <div style={{ fontSize: 13, color: "#64748b", marginBottom: 10 }}>
                    Analyzing with General LLM...
                  </div>
                )}

                {detail.sentence_analysis ? (
                  <SentenceDetail
                    analysis={detail.sentence_analysis}
                    vocabMap={detail.vocab_map}
                    onToggleVocab={handleToggleVocab}
                    onSpeak={handleSpeak}
                  />
                ) : detail.word_analysis ? (
                  <WordPhonicsDetail
                    analysis={detail.word_analysis}
                    status={
                      detail.vocab_map[detail.analysis_target_text.toLowerCase()] ??
                      "unknown"
                    }
                    onToggleVocab={handleToggleVocab}
                    onSpeak={handleSpeak}
                  />
                ) : (
                  <div data-testid="analysis-fallback">
                    <div className="detail-toolbar">
                      <span className="badge">{detail.entry.entry_type}</span>
                      <button
                        type="button"
                        className="btn"
                        onClick={() => void handleSpeak()}
                      >
                        Play Audio
                      </button>
                    </div>
                    <div style={{ fontSize: 20, marginBottom: 10 }}>
                      {detail.analysis_target_text}
                    </div>
                    <div style={{ fontSize: 15, color: "#475569", marginBottom: 14 }}>
                      {fallbackTranslation}
                    </div>
                    {detail.analysis_error && (
                      <div className="error-box" role="alert">
                        <span>{detail.analysis_error}</span>
                        <button
                          type="button"
                          className="btn"
                          disabled={loadingDetail}
                          onClick={() => void handleRetryAnalysis()}
                        >
                          Retry
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}
          </main>
        </div>
      )}
    </div>
  );
}

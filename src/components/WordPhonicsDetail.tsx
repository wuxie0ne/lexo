import type { VocabStatus, WordPhonicsAnalysis } from "../types/models";

export function Phonics({ analysis }: { analysis: Pick<WordPhonicsAnalysis, "phonics" | "ipa" | "syllables"> }) {
  return <>
      <div className="phonics-word" aria-label="Phonics breakdown">
        {analysis.phonics.map((seg, idx) => {
          const kindClass =
            seg.kind === "vowel"
              ? "phonics-vowel"
              : seg.kind === "silent"
                ? "phonics-silent"
                : "phonics-consonant";
          return (
            <span
              key={`${seg.letters}-${idx}`}
              className={`phonics-segment ${kindClass}`}
              data-phonics-kind={seg.kind}
            >
              <span>{seg.letters}</span>
              <span className="phonics-sound-hint">
                {seg.sound || (seg.kind === "silent" ? "silent" : "")}
              </span>
            </span>
          );
        })}
      </div>

      <div className="phonics-meta">
        <span>{analysis.ipa}</span>
        <span>·</span>
        <span>Syllables: {analysis.syllables.join(" · ")}</span>
      </div>

  </>;
}

interface WordPhonicsDetailProps {
  analysis: WordPhonicsAnalysis;
  status: VocabStatus;
  onToggleVocab: (word: string, status: VocabStatus) => void | Promise<void>;
  onSpeak: () => void | Promise<void>;
}

export function WordPhonicsDetail({
  analysis,
  status,
  onToggleVocab,
  onSpeak,
}: WordPhonicsDetailProps) {
  const normWord = analysis.word.trim().toLowerCase();

  return (
    <div data-testid="word-phonics-detail">
      <div className="detail-toolbar">
        <span className="badge">Word Phonics</span>
        <div style={{ display: "flex", gap: 6 }}>
          <button type="button" className="btn" onClick={() => void onSpeak()}>
            Play Audio
          </button>
          {(["unknown", "review", "mastered"] as VocabStatus[]).map((st) => (
            <button
              key={st}
              type="button"
              className={status === st ? "btn btn-primary" : "btn"}
              onClick={() => void onToggleVocab(normWord, st)}
            >
              {st}
            </button>
          ))}
        </div>
      </div>

      <Phonics analysis={analysis} />

      {analysis.meanings.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <h4 style={{ margin: "0 0 6px", fontSize: 13, color: "#64748b" }}>Meanings</h4>
          <ul style={{ margin: 0, paddingLeft: 18 }}>
            {analysis.meanings.map((m, idx) => (
              <li key={idx} style={{ fontSize: 14, marginBottom: 4 }}>
                <strong>{m.pos}</strong> {m.zh}
              </li>
            ))}
          </ul>
        </div>
      )}

      {analysis.examples.length > 0 && (
        <div>
          <h4 style={{ margin: "0 0 6px", fontSize: 13, color: "#64748b" }}>Examples</h4>
          <ul style={{ margin: 0, paddingLeft: 18 }}>
            {analysis.examples.map((ex, idx) => (
              <li key={idx} style={{ fontSize: 13, marginBottom: 6 }}>
                <div>{ex.en}</div>
                <div style={{ color: "#64748b" }}>{ex.zh}</div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

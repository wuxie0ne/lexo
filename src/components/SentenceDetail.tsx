import { useState, type ReactNode } from "react";
import type {
  SentenceAnalysis,
  SentenceChunk,
  SentenceToken,
  VocabStatus,
} from "../types/models";

interface SentenceDetailProps {
  analysis: SentenceAnalysis;
  explore?: (text: string) => void;
  vocabMap: Record<string, VocabStatus>;
  onToggleVocab: (word: string, status: VocabStatus) => void | Promise<void>;
  onSpeak: () => void | Promise<void>;
}

const PUNCT_ONLY = /^[.,!?;:'"()[\]{}%]+$/;

function normalizeKey(token: SentenceToken): string {
  const base = (token.lemma || token.text).trim().toLowerCase();
  return base.replace(/^[^a-z0-9'-]+|[^a-z0-9'-]+$/gi, "");
}

function getTokenColorClass(
  token: SentenceToken,
  vocabMap: Record<string, VocabStatus>,
): string {
  if (PUNCT_ONLY.test(token.text.trim())) {
    return "vocab-default";
  }
  const key = normalizeKey(token);
  const rawKey = token.text.trim().toLowerCase().replace(/^[^a-z0-9'-]+|[^a-z0-9'-]+$/gi, "");
  const status = vocabMap[key] ?? vocabMap[rawKey];

  if (status === "unknown") return "vocab-unknown";
  if (token.special === "idiom_core") return "vocab-idiom";
  if (status === "review") return "vocab-review";
  return "vocab-default";
}

function needsSpaceBefore(prev: SentenceToken | undefined, curr: SentenceToken): boolean {
  if (!prev) return false;
  if (/^[.,!?;:)\]}%']/.test(curr.text)) return false;
  if (/^[(\[{]$/.test(prev.text)) return false;
  return true;
}

export function SentenceDetail({
  analysis,
  explore,
  vocabMap,
  onToggleVocab,
  onSpeak,
}: SentenceDetailProps) {
  const [selectedToken, setSelectedToken] = useState<SentenceToken | null>(null);

  const level0Chunks = analysis.chunks
    .filter((c) => c.level === 0)
    .sort((a, b) => a.start - b.start);
  const level1Chunks = analysis.chunks
    .filter((c) => c.level === 1)
    .sort((a, b) => a.start - b.start);

  const findChunkAt = (chunks: SentenceChunk[], idx: number): SentenceChunk | undefined =>
    chunks.find((c) => idx >= c.start && idx <= c.end);

  const renderToken = (token: SentenceToken, idx: number): ReactNode => {
    const colorClass = getTokenColorClass(token, vocabMap);
    const isPunct = PUNCT_ONLY.test(token.text.trim());
    const prefix = needsSpaceBefore(analysis.tokens[idx - 1], token) ? " " : "";

    if (isPunct) {
      return (
        <span key={token.index} className="vocab-default">
          {prefix}
          {token.text}
        </span>
      );
    }

    return (
      <span key={token.index}>
        {prefix}
        <button
          type="button"
          className={`token-btn ${colorClass}`}
          title={token.note ?? undefined}
          onClick={() => explore ? explore(token.text) : setSelectedToken(token)}
        >
          {token.text}
        </button>
      </span>
    );
  };

  // Group contiguous tokens sharing the same level-0 and level-1 chunk spans
  const renderedNodes: ReactNode[] = [];
  let i = 0;
  while (i < analysis.tokens.length) {
    const l0 = findChunkAt(level0Chunks, i);
    if (!l0) {
      renderedNodes.push(renderToken(analysis.tokens[i], i));
      i += 1;
      continue;
    }

    const innerNodes: ReactNode[] = [];
    let j = i;
    while (j <= l0.end && j < analysis.tokens.length) {
      const l1 = findChunkAt(level1Chunks, j);
      if (l1 && l1.start >= l0.start && l1.end <= l0.end) {
        const nestedTokens: ReactNode[] = [];
        const nestedEnd = Math.min(l1.end, l0.end);
        for (let k = j; k <= nestedEnd; k += 1) {
          nestedTokens.push(renderToken(analysis.tokens[k], k));
        }
        innerNodes.push(
          <span
            key={`l1-${l1.start}-${l1.end}`}
            className="token-wrap chunk-nested"
            data-chunk-role="nested"
            title={l1.label}
          >
            {nestedTokens}
          </span>,
        );
        j = nestedEnd + 1;
      } else {
        innerNodes.push(renderToken(analysis.tokens[j], j));
        j += 1;
      }
    }

    const l0Class = l0.role === "core" ? "chunk-core" : "chunk-modifier";
    renderedNodes.push(
      <span
        key={`l0-${l0.start}-${l0.end}`}
        className={`token-wrap ${l0Class}`}
        data-chunk-role={l0.role}
        title={l0.label}
      >
        {innerNodes}
      </span>,
    );
    i = j;
  }

  if (explore) return <div className="sentence-line">{renderedNodes}</div>;

  const selectedKey = selectedToken ? normalizeKey(selectedToken) : "";
  const selectedStatus: VocabStatus =
    (selectedKey && vocabMap[selectedKey]) || "mastered";

  return (
    <div>
      <div className="detail-toolbar">
        <span className="badge">Sentence Analysis</span>
        <button type="button" className="btn" onClick={() => void onSpeak()}>
          Play Audio
        </button>
      </div>

      <div className="sentence-line" data-testid="sentence-visualization">
        {renderedNodes}
      </div>

      <div style={{ fontSize: 15, color: "#475569", marginBottom: 12 }}>
        {analysis.translation}
      </div>

      {selectedToken && selectedKey && (
        <div className="vocab-popover" data-testid="vocab-popover">
          <strong>{selectedToken.text}</strong>
          <span>({selectedKey})</span>
          {selectedToken.note && (
            <span style={{ color: "#0d9488" }}>{selectedToken.note}</span>
          )}
          <span style={{ marginLeft: "auto", display: "flex", gap: 6 }}>
            {(["unknown", "review", "mastered"] as VocabStatus[]).map((st) => (
              <button
                key={st}
                type="button"
                className={selectedStatus === st ? "btn btn-primary" : "btn"}
                onClick={() => void onToggleVocab(selectedKey, st)}
              >
                {st}
              </button>
            ))}
          </span>
        </div>
      )}

      <div className="chunk-legend">
        <span>
          <span className="chunk-core">Solid underline</span>: Core backbone
        </span>
        <span>
          <span className="chunk-modifier">Dashed underline</span>: Modifier
        </span>
        <span>
          <span className="chunk-nested">Thin lower line</span>: Nested clause
        </span>
        <span className="vocab-unknown">Unknown</span>
        <span className="vocab-idiom">Idiom / Secondary</span>
        <span className="vocab-review">Review</span>
      </div>
    </div>
  );
}

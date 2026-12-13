export type HistoryMode = "lookup" | "compose";
export type EntryType = "word" | "sentence";
export type VocabStatus = "unknown" | "review" | "mastered";
export type ComposeProfileChoice = "general" | "translation";
export type TtsEngineChoice = "local_onnx" | "os_native";

export interface HistoryEntry {
  id: number;
  mode: HistoryMode;
  entry_type: EntryType;
  source_text: string;
  target_text: string;
  tone: string | null;
  source_app: string | null;
  query_count: number;
  analysis_json: string | null;
  created_at: number;
  updated_at: number;
}

export interface VocabItem {
  word: string;
  status: VocabStatus;
  lookup_count: number;
  notes: string | null;
  last_seen_at: number;
  updated_at: number;
}

export interface LlmProfile {
  base_url: string;
  api_key: string;
  model: string;
}

export interface TtsSettings {
  engine: TtsEngineChoice;
  voice: string;
  rate: number;
}

export interface HotkeySettings {
  popup: string;
  compose: string;
}

export interface AppSettings {
  translation: LlmProfile;
  general: LlmProfile;
  compose_profile: ComposeProfileChoice;
  tts: TtsSettings;
  hotkeys: HotkeySettings;
}

export interface ComposeCandidate {
  tone: string;
  label: string;
  text: string;
}

export interface SentenceToken {
  index: number;
  text: string;
  lemma: string;
  special?: string | null;
  note?: string | null;
}

export interface SentenceChunk {
  start: number;
  end: number;
  role: "core" | "modifier" | "nested" | string;
  label: string;
  level: 0 | 1 | number;
}

export interface SentenceAnalysis {
  translation: string;
  tokens: SentenceToken[];
  chunks: SentenceChunk[];
}

export interface PhonicsSegment {
  letters: string;
  sound: string;
  kind: "vowel" | "consonant" | "silent" | string;
}

export interface WordMeaning {
  pos: string;
  zh: string;
}

export interface WordExample {
  en: string;
  zh: string;
}

export interface WordPhonicsAnalysis {
  word: string;
  ipa: string;
  syllables: string[];
  phonics: PhonicsSegment[];
  meanings: WordMeaning[];
  examples: WordExample[];
}

export interface HistoryDetailResult {
  entry: HistoryEntry;
  analysis_target_text: string;
  sentence_analysis: SentenceAnalysis | null;
  word_analysis: WordPhonicsAnalysis | null;
  vocab_map: Record<string, VocabStatus>;
  analysis_error: string | null;
}

export interface ConnectionTestResult {
  ok: boolean;
  latency_ms: number;
  message: string;
}

export interface HotkeyUpdateResult {
  ok: boolean;
  action: string;
  active_shortcut: string;
  conflict_message: string | null;
}

export interface TtsPlayResult {
  ok: boolean;
  engine_used: string;
  fallback_used: boolean;
  audio_path: string | null;
  message: string;
}

export interface TtsVoiceInfo {
  id: string;
  name: string;
  engine: string;
}

export interface TtsVoicePack {
  id: string;
  name: string;
  size_mb: number;
  installed: boolean;
  description: string;
}

export interface PopupTranslateResult {
  entry: HistoryEntry;
  translation: string;
}

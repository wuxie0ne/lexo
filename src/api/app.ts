import { Call, Events, System } from "@wailsio/runtime";
import type {
  AppSettings,
  ComposeCandidate,
  ConnectionTestResult,
  HistoryDetailResult,
  HistoryEntry,
  HotkeyUpdateResult,
  LlmProfile,
  PopupTranslateResult,
  TtsPlayResult,
  TtsVoiceInfo,
  TtsVoicePack,
  VocabItem,
  VocabStatus,
} from "../types/models";

export interface AppApi {
  getSettings(): Promise<AppSettings>;
  saveSettings(settings: AppSettings): Promise<AppSettings>;
  testLlmConnection(profile: LlmProfile, roleName: string): Promise<ConnectionTestResult>;
  updateHotkey(action: "popup" | "compose", shortcut: string): Promise<HotkeyUpdateResult>;
  translatePopup(text: string): Promise<PopupTranslateResult>;
  generateCompose(chineseIntent: string): Promise<ComposeCandidate[]>;
  confirmComposeSelection(
    sourceText: string,
    targetText: string,
    tone: string | null,
  ): Promise<HistoryEntry>;
  dismissCompose(): Promise<void>;
  listHistory(query?: string, mode?: string, limit?: number): Promise<HistoryEntry[]>;
  getHistoryDetail(id: number): Promise<HistoryDetailResult>;
  analyzeHistoryEntry(id: number): Promise<HistoryDetailResult>;
  toggleVocabStatus(word: string, status: VocabStatus): Promise<VocabItem>;
  speakText(text: string): Promise<TtsPlayResult>;
  listTtsVoices(): Promise<TtsVoiceInfo[]>;
  listTtsVoicePacks(): Promise<TtsVoicePack[]>;
  hidePopup(): Promise<void>;
  openMainDetail(entryId: number): Promise<void>;
  openMainSettings(): Promise<void>;
}

function notPorted(feature: string): Promise<never> {
  return Promise.reject(new Error(`${feature} is not yet available in the desktop preview.`));
}

async function callShell(
  method: "DismissCompose" | "HidePopup" | "OpenMainDetail" | "OpenMainSettings",
  ...args: number[]
): Promise<void> {
  try {
    await Call.ByName(`main.ShellService.${method}`, ...args);
  } catch (error) {
    if (!System.IsDesktop()) {
      throw new Error("Window actions require the desktop app.");
    }
    throw error;
  }
}

export const appApi: AppApi = {
  getSettings: () => notPorted("Loading settings"),
  saveSettings: () => notPorted("Saving settings"),
  testLlmConnection: () => notPorted("LLM connection testing"),
  updateHotkey: () => notPorted("Global shortcut configuration"),
  translatePopup: () => notPorted("Quick Lookup translation"),
  generateCompose: () => notPorted("Compose generation"),
  confirmComposeSelection: () => notPorted("Compose selection and copy"),
  dismissCompose: () => callShell("DismissCompose"),
  listHistory: () => notPorted("History"),
  getHistoryDetail: () => notPorted("History detail"),
  analyzeHistoryEntry: () => notPorted("History analysis"),
  toggleVocabStatus: () => notPorted("Vocabulary tracking"),
  speakText: () => notPorted("Text-to-speech playback"),
  listTtsVoices: () => notPorted("Listing text-to-speech voices"),
  listTtsVoicePacks: () => notPorted("Listing text-to-speech voice packs"),
  hidePopup: () => callShell("HidePopup"),
  openMainDetail: (entryId) => callShell("OpenMainDetail", entryId),
  openMainSettings: () => callShell("OpenMainSettings"),
};

interface WindowEvents {
  "compose:focus-input": void;
  "popup:focus-input": void;
  "main:open-detail": number;
  "main:open-settings": void;
}

export function listenWindowEvent<E extends keyof WindowEvents>(
  event: E,
  handler: (payload: WindowEvents[E]) => void,
): () => void {
  return Events.On(event, ({ data }) => handler(data));
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

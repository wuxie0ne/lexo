import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { AppApi } from "../api/app";
import type { AppSettings } from "../types/models";
import { SettingsView } from "./SettingsView";

function makeApi(overrides: Partial<AppApi> = {}): AppApi {
  const initial: AppSettings = {
    translation: {
      base_url: "https://api.openai.com/v1",
      api_key: "sk-test",
      model: "gpt-4o-mini",
    },
    general: {
      base_url: "http://localhost:11434/v1",
      api_key: "",
      model: "qwen2.5:14b",
    },
    compose_profile: "general",
    tts: { engine: "local_onnx", voice: "en_US-lessac-medium", rate: 1.0 },
    hotkeys: { popup: "Alt+Shift+T", compose: "Alt+Shift+C" },
  };
  return {
    getSettings: vi.fn().mockResolvedValue(initial),
    saveSettings: vi.fn().mockImplementation(async (s) => s),
    testLlmConnection: vi.fn().mockResolvedValue({
      ok: true,
      latency_ms: 42,
      message: "Connected",
    }),
    updateHotkey: vi.fn().mockResolvedValue({
      ok: false,
      action: "compose",
      active_shortcut: "Alt+Shift+C",
      conflict_message: "Shortcut already claimed by OS",
    }),
    translatePopup: vi.fn(),
    generateCompose: vi.fn(),
    confirmComposeSelection: vi.fn(),
    dismissCompose: vi.fn(),
    listHistory: vi.fn(),
    getHistoryDetail: vi.fn(),
    analyzeHistoryEntry: vi.fn(),
    toggleVocabStatus: vi.fn(),
    speakText: vi.fn(),
    listTtsVoices: vi.fn().mockResolvedValue([]),
    listTtsVoicePacks: vi.fn().mockResolvedValue([]),
    hidePopup: vi.fn(),
    openMainDetail: vi.fn(),
    openMainSettings: vi.fn(),
    ...overrides,
  };
}

describe("SettingsView", () => {
  it("does not show editable defaults when settings are unavailable", async () => {
    const onBack = vi.fn();
    const user = userEvent.setup();
    render(<SettingsView onBack={onBack} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("Loading settings is not yet available");
    expect(screen.queryByRole("button", { name: "Save Settings" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Back to History" }));
    expect(onBack).toHaveBeenCalledOnce();
  });

  it("saves dual LLM profiles including empty-key local General LLM", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<SettingsView api={api} />);

    const genModel = await screen.findByLabelText("Model", {
      selector: "#gen-model",
    });
    await user.clear(genModel);
    await user.type(genModel, "llama3.1:8b");

    const composeSelect = screen.getByLabelText("Compose Bar LLM");
    await user.selectOptions(composeSelect, "translation");

    await user.click(screen.getByRole("button", { name: "Save Settings" }));

    await waitFor(() => {
      expect(api.saveSettings).toHaveBeenCalledTimes(1);
    });
    const savedArg = vi.mocked(api.saveSettings).mock.calls[0][0];
    expect(savedArg.general.model).toBe("llama3.1:8b");
    expect(savedArg.general.api_key).toBe("");
    expect(savedArg.compose_profile).toBe("translation");
    expect(screen.getByText("Settings saved.")).toBeInTheDocument();
  });

  it("tests LLM connection and surfaces hotkey conflict while preserving fallback", async () => {
    const user = userEvent.setup();
    const api = makeApi();
    render(<SettingsView api={api} />);

    await screen.findByDisplayValue("Alt+Shift+C");
    await user.click(
      screen.getByRole("button", { name: "Test Translation Connection" }),
    );
    expect(await screen.findByText(/OK \(42 ms\): Connected/)).toBeInTheDocument();

    const composeHotkeyInput = screen.getByLabelText("English Compose Bar");
    await user.clear(composeHotkeyInput);
    await user.type(composeHotkeyInput, "CmdOrCtrl+Space");
    await user.click(screen.getByRole("button", { name: "Apply Compose Hotkey" }));

    expect(
      await screen.findByText("Shortcut already claimed by OS"),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("English Compose Bar")).toHaveValue(
      "Alt+Shift+C",
    );
  });
});

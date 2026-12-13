import { useEffect, useState } from "react";
import { appApi, errorMessage, type AppApi } from "../api/app";
import type {
  AppSettings,
  ComposeProfileChoice,
  ConnectionTestResult,
  TtsEngineChoice,
  TtsVoicePack,
} from "../types/models";

interface SettingsViewProps {
  api?: AppApi;
  onBack?: () => void;
}

export function SettingsView({ api = appApi, onBack }: SettingsViewProps) {
  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [voicePacks, setVoicePacks] = useState<TtsVoicePack[]>([]);
  const [voicePacksError, setVoicePacksError] = useState<string | null>(null);
  const [saveStatus, setSaveStatus] = useState<{ message: string; ok: boolean } | null>(null);
  const [translationTest, setTranslationTest] = useState<ConnectionTestResult | null>(null);
  const [generalTest, setGeneralTest] = useState<ConnectionTestResult | null>(null);
  const [testingRole, setTestingRole] = useState<string | null>(null);
  const [hotkeyStatus, setHotkeyStatus] = useState<{
    popup?: string;
    compose?: string;
    isError?: boolean;
  }>({});

  useEffect(() => {
    let active = true;
    setLoadError(null);
    setSettings(null);
    async function loadSettings() {
      try {
        const loaded = await api.getSettings();
        if (!active) return;
        setSettings(loaded);
      } catch (err) {
        if (active) setLoadError(errorMessage(err));
        return;
      }
      try {
        const packs = await api.listTtsVoicePacks();
        if (!active) return;
        setVoicePacks(packs);
        setVoicePacksError(null);
      } catch (err) {
        if (active) setVoicePacksError(errorMessage(err));
      }
    }
    void loadSettings();
    return () => {
      active = false;
    };
  }, [api]);

  const header = (
    <div className="detail-toolbar">
      <h2 style={{ margin: 0, fontSize: 18 }}>Settings</h2>
      {onBack && (
        <button type="button" className="btn" onClick={onBack}>
          Back to History
        </button>
      )}
    </div>
  );

  if (!settings) {
    return (
      <div className="settings-panel">
        {header}
        {loadError ? (
          <div className="error-box" role="alert">{loadError}</div>
        ) : (
          <p role="status">Loading settings...</p>
        )}
      </div>
    );
  }

  const handleSave = async () => {
    setSaveStatus(null);
    try {
      const saved = await api.saveSettings(settings);
      setSettings(saved);
      setSaveStatus({ message: "Settings saved.", ok: true });
    } catch (err) {
      setSaveStatus({ message: errorMessage(err), ok: false });
    }
  };

  const handleTest = async (which: "translation" | "general") => {
    setTestingRole(which);
    const setResult = which === "translation" ? setTranslationTest : setGeneralTest;
    try {
      const profile = which === "translation" ? settings.translation : settings.general;
      const roleName = which === "translation" ? "Translation" : "General";
      setResult(await api.testLlmConnection(profile, roleName));
    } catch (err) {
      setResult({ ok: false, latency_ms: 0, message: errorMessage(err) });
    } finally {
      setTestingRole(null);
    }
  };

  const handleHotkeyApply = async (action: "popup" | "compose") => {
    const shortcut = action === "popup" ? settings.hotkeys.popup : settings.hotkeys.compose;
    try {
      const res = await api.updateHotkey(action, shortcut);
      setSettings((prev) => prev && ({
        ...prev,
        hotkeys: { ...prev.hotkeys, [action]: res.active_shortcut },
      }));
      setHotkeyStatus({
        [action]: res.ok
          ? `Registered ${res.active_shortcut}`
          : res.conflict_message ?? "Conflict detected",
        isError: !res.ok,
      });
    } catch (err) {
      setHotkeyStatus({ [action]: errorMessage(err), isError: true });
    }
  };

  return (
    <div className="settings-panel">
      {header}

      <section className="settings-section" aria-label="Translation LLM">
        <h3 style={{ margin: 0, fontSize: 15 }}>Translation LLM (Fast Popup Lookup)</h3>
        <div className="field-grid">
          <label htmlFor="trans-base-url">Base URL</label>
          <input
            id="trans-base-url"
            className="text-input"
            value={settings.translation.base_url}
            onChange={(e) =>
              setSettings({
                ...settings,
                translation: { ...settings.translation, base_url: e.target.value },
              })
            }
          />
          <label htmlFor="trans-api-key">API Key</label>
          <input
            id="trans-api-key"
            type="password"
            className="text-input"
            placeholder="Optional for local endpoints"
            value={settings.translation.api_key}
            onChange={(e) =>
              setSettings({
                ...settings,
                translation: { ...settings.translation, api_key: e.target.value },
              })
            }
          />
          <label htmlFor="trans-model">Model</label>
          <input
            id="trans-model"
            className="text-input"
            value={settings.translation.model}
            onChange={(e) =>
              setSettings({
                ...settings,
                translation: { ...settings.translation, model: e.target.value },
              })
            }
          />
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <button
            type="button"
            className="btn"
            disabled={testingRole === "translation"}
            onClick={() => handleTest("translation")}
          >
            Test Translation Connection
          </button>
          {translationTest && (
            <span className={translationTest.ok ? "status-ok" : "status-err"}>
              {translationTest.ok
                ? `OK (${translationTest.latency_ms} ms): ${translationTest.message}`
                : translationTest.message}
            </span>
          )}
        </div>
      </section>

      <section className="settings-section" aria-label="General LLM">
        <h3 style={{ margin: 0, fontSize: 15 }}>General LLM (Analysis &amp; Compose)</h3>
        <div className="field-grid">
          <label htmlFor="gen-base-url">Base URL</label>
          <input
            id="gen-base-url"
            className="text-input"
            value={settings.general.base_url}
            onChange={(e) =>
              setSettings({
                ...settings,
                general: { ...settings.general, base_url: e.target.value },
              })
            }
          />
          <label htmlFor="gen-api-key">API Key</label>
          <input
            id="gen-api-key"
            type="password"
            className="text-input"
            placeholder="Leave empty for Ollama / LM Studio"
            value={settings.general.api_key}
            onChange={(e) =>
              setSettings({
                ...settings,
                general: { ...settings.general, api_key: e.target.value },
              })
            }
          />
          <label htmlFor="gen-model">Model</label>
          <input
            id="gen-model"
            className="text-input"
            value={settings.general.model}
            onChange={(e) =>
              setSettings({
                ...settings,
                general: { ...settings.general, model: e.target.value },
              })
            }
          />
          <label htmlFor="compose-profile-select">Compose Bar LLM</label>
          <select
            id="compose-profile-select"
            className="text-input"
            value={settings.compose_profile}
            onChange={(e) =>
              setSettings({
                ...settings,
                compose_profile: e.target.value as ComposeProfileChoice,
              })
            }
          >
            <option value="general">General LLM (Default)</option>
            <option value="translation">Translation LLM</option>
          </select>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <button
            type="button"
            className="btn"
            disabled={testingRole === "general"}
            onClick={() => handleTest("general")}
          >
            Test General Connection
          </button>
          {generalTest && (
            <span className={generalTest.ok ? "status-ok" : "status-err"}>
              {generalTest.ok
                ? `OK (${generalTest.latency_ms} ms): ${generalTest.message}`
                : generalTest.message}
            </span>
          )}
        </div>
      </section>

      <section className="settings-section" aria-label="Local TTS">
        <h3 style={{ margin: 0, fontSize: 15 }}>Local Lightweight TTS</h3>
        <div className="field-grid">
          <label htmlFor="tts-engine">Engine</label>
          <select
            id="tts-engine"
            className="text-input"
            value={settings.tts.engine}
            onChange={(e) =>
              setSettings({
                ...settings,
                tts: { ...settings.tts, engine: e.target.value as TtsEngineChoice },
              })
            }
          >
            <option value="local_onnx">Local ONNX (with OS fallback)</option>
            <option value="os_native">OS Native TTS</option>
          </select>
          <label htmlFor="tts-voice">Voice</label>
          <input
            id="tts-voice"
            className="text-input"
            value={settings.tts.voice}
            onChange={(e) =>
              setSettings({
                ...settings,
                tts: { ...settings.tts, voice: e.target.value },
              })
            }
          />
          <label htmlFor="tts-rate">Speech Rate</label>
          <input
            id="tts-rate"
            type="number"
            step="0.1"
            min="0.5"
            max="2.0"
            className="text-input"
            value={settings.tts.rate}
            onChange={(e) =>
              setSettings({
                ...settings,
                tts: { ...settings.tts, rate: Number(e.target.value) || 1.0 },
              })
            }
          />
        </div>
        {voicePacksError && <div className="status-err" role="alert">{voicePacksError}</div>}
        {voicePacks.length > 0 && (
          <div style={{ fontSize: 12, color: "#475569" }}>
            Voice packs:{" "}
            {voicePacks
              .map((p) => `${p.name} (${p.installed ? "installed" : `${p.size_mb} MB, OS fallback active`})`)
              .join(" · ")}
          </div>
        )}
      </section>

      <section className="settings-section" aria-label="Global Hotkeys">
        <h3 style={{ margin: 0, fontSize: 15 }}>Global Hotkeys</h3>
        <div className="field-grid">
          <label htmlFor="hotkey-popup">Popup Translation</label>
          <div style={{ display: "flex", gap: 8 }}>
            <input
              id="hotkey-popup"
              className="text-input"
              value={settings.hotkeys.popup}
              onChange={(e) =>
                setSettings({
                  ...settings,
                  hotkeys: { ...settings.hotkeys, popup: e.target.value },
                })
              }
            />
            <button type="button" className="btn" onClick={() => handleHotkeyApply("popup")}>
              Apply Popup Hotkey
            </button>
          </div>
          <label htmlFor="hotkey-compose">English Compose Bar</label>
          <div style={{ display: "flex", gap: 8 }}>
            <input
              id="hotkey-compose"
              className="text-input"
              value={settings.hotkeys.compose}
              onChange={(e) =>
                setSettings({
                  ...settings,
                  hotkeys: { ...settings.hotkeys, compose: e.target.value },
                })
              }
            />
            <button type="button" className="btn" onClick={() => handleHotkeyApply("compose")}>
              Apply Compose Hotkey
            </button>
          </div>
        </div>
        {(hotkeyStatus.popup || hotkeyStatus.compose) && (
          <div className={hotkeyStatus.isError ? "status-err" : "status-ok"}>
            {hotkeyStatus.popup ?? hotkeyStatus.compose}
          </div>
        )}
      </section>

      <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
        <button type="button" className="btn btn-primary" onClick={handleSave}>
          Save Settings
        </button>
        {saveStatus && (
          <span className={saveStatus.ok ? "status-ok" : "status-err"} role={saveStatus.ok ? "status" : "alert"}>
            {saveStatus.message}
          </span>
        )}
      </div>
    </div>
  );
}

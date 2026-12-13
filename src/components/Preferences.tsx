import { useEffect, useState } from "react";
import { shell } from "../api/lexo";

const fields = {
  hotkey: "全局快捷键", baseURL: "API 地址（含 /v1）", model: "默认模型", key: "API Key（本地服务可留空）",
  translation: "英文输出模型（可选）", analysis: "查询模型（可选）",
};
type Settings = Record<keyof typeof fields, string> & { voice: string; rate: number };

export function Preferences() {
  const [voices, setVoices] = useState<string[]>([]);
  const [settings, setSettings] = useState<Settings>();
  const [message, setMessage] = useState("");
  useEffect(() => {
    void shell<string[]>("Voices").then(v => setVoices(v || [])).catch(() => {});
    void shell<Settings>("Settings").then(setSettings).catch(() => setMessage("无法读取设置"));
  }, []);
  async function run(test: boolean) {
    setMessage(test ? "测试中…" : "保存中…");
    try {
      await shell(test ? "TestSettings" : "SaveSettings", settings);
      setMessage(test ? "连接成功" : "已保存");
    } catch {
      setMessage(test ? "连接失败，请检查地址、模型与密钥" : "保存失败，请检查快捷键冲突、地址与默认模型");
    }
  }
  return <main className="lexo-panel">

    <h2>设置</h2>
    <p>使用 OpenAI 兼容接口。密钥仅保存在本机，提交的文本将发送到配置的服务。</p>
    {settings && <form onSubmit={e => { e.preventDefault(); void run(false); }}>
      {(Object.keys(fields) as (keyof typeof fields)[]).map(key => <label key={key}>{fields[key]}
        <input type={key === "key" ? "password" : "text"} autoComplete="off"
          value={settings[key] ?? ""} onChange={e => {
            const value = e.target.value;
            setSettings({ ...settings, ...(key === "baseURL" ? { key: "" } : {}), [key]: value });
            setMessage("");
          }} />
      </label>)}
      <h2>离线朗读</h2>
      <label>音色 <select value={settings.voice || ""} onChange={e => setSettings({...settings, voice:e.target.value})}>
        <option value="">系统默认</option>
        {voices.map(v => <option key={v}>{v}</option>)}
      </select></label>
      <label>语速 {settings.rate || 1}×
        <input type="range" min="0.5" max="2" step="0.1" value={settings.rate || 1}
          onChange={e => setSettings({...settings, rate:Number(e.target.value)})}/>
      </label>
      <button type="submit">保存</button>
      <button type="button" onClick={() => void run(true)}>测试连接</button>
    </form>}
    <p role="status">{message}</p>
  </main>;
}

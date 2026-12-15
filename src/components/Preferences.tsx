import { useEffect, useState } from "react";
import { shell } from "../api/lexo";

type Config = Record<"hotkey" | "baseURL" | "model" | "key" | "translation" | "analysis" | "voice" | "ttsProvider" | "ttsKey" | "ttsVoice" | "ttsStyle", string> & {rate: number};
type Field = Exclude<keyof Config, "voice" | "rate">;

const defaultKey = "CmdOrCtrl+Shift+L";
const mac = /Mac/.test(navigator.platform);
const displayKey = (value: string) => value.replace(/cmdorctrl/ig, mac ? "Cmd" : "Ctrl").replace(/super/ig, "Win");

function Shortcut({value, change}: {value: string; change: (key: string) => void}) {
  const [recording, setRecording] = useState(false);
  const [hint, setHint] = useState("");
  function stop() { setRecording(false); setHint(""); }
  function record(e: React.KeyboardEvent<HTMLButtonElement>) {
    if (!recording || e.key === "Tab") return;
    e.preventDefault();
    e.stopPropagation();
    if (e.key === "Escape") return stop();
    if (e.repeat || ["Control","Shift","Alt","Meta"].includes(e.key)) return;
    const modifiers = [
      e.ctrlKey && (mac ? "Ctrl" : "CmdOrCtrl"),
      e.metaKey && (mac ? "CmdOrCtrl" : "Super"),
      e.altKey && "Alt", e.shiftKey && "Shift",
    ].filter(Boolean);
    // Synthetic Windows input can omit the physical scan code in WebView2.
    const key = e.code === "Space" || e.key === " " ? "Space" :
      /^(Key[A-Z]|Digit[0-9])$/.test(e.code) ? e.code.slice(-1) :
      /^(F[1-9]|F1[0-9]|F2[0-4])$/.test(e.code) ? e.code :
      /^[a-z0-9]$/i.test(e.key) ? e.key.toUpperCase() :
      e.keyCode >= 65 && e.keyCode <= 90 ? String.fromCharCode(e.keyCode) : "";
    if (!key || (!e.ctrlKey && !e.metaKey && !e.altKey && !key.startsWith("F"))) {
      setHint(mac ? "请按 Cmd 或 Ctrl 加字母、数字或空格" : "请按 Ctrl 或 Alt 加字母、数字或空格");
      return;
    }
    change([...modifiers, key].join("+"));
    stop();
  }
  return <section className="pref-shortcut">
    <div><h2>全局快捷键</h2><p id="shortcut-help" aria-live="polite">
      {hint || (recording ? "按 Esc 取消" : "点击右侧录入，保存后生效")}
    </p></div>
    <div className="shortcut-actions">
      <button type="button" aria-label="全局快捷键" aria-describedby="shortcut-help"
        aria-pressed={recording} onClick={() => recording ? stop() : setRecording(true)}
        onBlur={stop} onKeyDown={record}>
        {recording ? "请按组合键…" : displayKey(value)}
      </button>
      <button type="button" disabled={displayKey(value) === displayKey(defaultKey)}
        onClick={() => change(defaultKey)}>恢复默认</button>
    </div>
  </section>;
}

export function Preferences({hidden = false}: {hidden?: boolean}) {
  const [voices, setVoices] = useState<string[]>([]);
  const [data, setData] = useState<Config>();
  const [previewing, setPreviewing] = useState(false);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [dirty, setDirty] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let active = true;
    void shell<string[]>("Voices").then(v => { if (active) setVoices(v || []); }).catch(() => {});
    void shell<Config>("Settings").then(v => { if (active) setData({...v, ttsProvider:v.ttsProvider || "local", ttsVoice:v.ttsVoice || "Chloe", hotkey: v.hotkey || defaultKey}); })
      .catch(() => { if (active) setError("无法读取设置"); });
    return () => { active = false; };
  }, [attempt]);
  function edit(patch: Partial<Config>) {
    setData(prev => prev && {...prev, ...patch});
    setDirty(true); setMessage(""); setError("");
  }
  async function preview() {
    if (!data) return;
    if (previewing) { await shell("StopSpeech"); return; }
    setError(""); setMessage("");
    if (data.ttsProvider === "mimo" && !data.ttsKey?.trim()) return setError("请填写 MiMo 语音密钥");
    setPreviewing(true);
    try {
      await shell("PreviewVoice", {...data, key:"", ttsKey:data.ttsKey?.trim(), ttsStyle:data.ttsStyle?.trim()});
    } catch (e) {
      const code = String(e).match(/HTTP (\d{3})/)?.[1];
      setError(code ? "试听失败 · HTTP " + code : "试听失败，请检查语音服务、密钥和音频设备");
    } finally { setPreviewing(false); }
  }
  async function run(test: boolean) {
    if (!data || busy) return;
    const next = {...data};
    for (const k of ["hotkey","baseURL","key","model","translation","analysis","ttsKey","ttsStyle"] as const)
      next[k] = (next[k] || "").trim();
    setMessage(""); setError("");
    if (!test && next.ttsProvider === "mimo" && !next.ttsKey) return setError("请填写 MiMo 语音密钥");
    if (!test && !next.hotkey) return setError("请输入全局快捷键");
    if (test || next.baseURL || next.model || next.key || next.translation || next.analysis) {
      try {
        const url = new URL(next.baseURL);
        if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.search || url.hash) throw Error();
      } catch { return setError("请输入有效的 API 地址，例如 https://example.com/v1"); }
      if (!next.model) return setError("请填写默认模型");
    }
    setBusy(test ? "正在测试连接…" : "正在保存…");
    try {
      await shell(test ? "TestSettings" : "SaveSettings", next);
      if (!test) { setData(next); setDirty(false); }
      setMessage(test ? "连接成功" : "已保存");
    } catch (e) {
      const reason = e instanceof Error ? e.message : String(e);
      const code = reason.match(/HTTP (\d{3})/)?.[1];
      setError(code ? "连接失败 · HTTP " + code + (code === "401" ? "，请检查密钥" : "") :
        test ? "连接失败，请检查地址、模型与密钥" :
        reason.includes("快捷键") ? "快捷键无效或被占用，请更换组合键" : "保存失败，请检查快捷键和服务配置");
    } finally { setBusy(""); }
  }
  function field(name: Field, title: string, placeholder: string) {
    return <label>{title}<input type={name === "key" || name === "ttsKey" ? "password" : "text"} spellCheck={false}
      autoComplete="off" placeholder={placeholder} value={data?.[name] || ""}
      onChange={e => {
        const value = e.target.value;
        edit({[name]: value});
        if (name === "baseURL" && data?.key) {
          edit({ key: "" });
          setMessage("地址已更改，请重新填写密钥");
        }
      }}/></label>;
  }
  return <main className="preferences" hidden={hidden}>
    <form onSubmit={e => {e.preventDefault(); void run(false);}}>
      <div className="pref-scroll"><div className="pref-body">
        <header><h1>设置</h1>{dirty && <span>未保存</span>}</header>
        {!data ? error ? <button type="button" onClick={() => {setError(""); setAttempt(attempt+1);}}>重新加载</button> : "正在读取设置…" :
        <fieldset disabled={!!busy}>
          <section>
            <h2>模型服务</h2>
            <div className="pref-pair">
              {field("baseURL","API 地址","https://example.com/v1")}
              {field("model","默认模型","输入模型名称")}
            </div>
            {field("key","API 密钥","本地服务可留空")}
            <p>使用 OpenAI 兼容接口。密钥以明文保存在本机，更改地址会清空密钥。</p>
            <details><summary>按任务指定模型</summary>
              <div className="pref-pair">
                {field("translation","英文输出模型","使用默认模型")}
                {field("analysis","查询与解析模型","使用默认模型")}
              </div>
            </details>
          </section>
          <Shortcut value={data.hotkey} change={hotkey => edit({hotkey})}/>
          <section>
            <div className="voice-head"><h2>朗读</h2>
              <button type="button" onClick={() => void preview()}>{previewing ? "停止试听" : "试听"}</button>
            </div>
            <div className="pref-pair">
              <label>语音服务<select disabled={previewing} value={data.ttsProvider} onChange={e=>edit({ttsProvider:e.target.value})}>
                <option value="local">系统语音 · 离线</option>
                <option value="mimo">小米 MiMo · v2.5 TTS</option>
              </select></label>
              {data.ttsProvider === "mimo" ?
              <label>音色<select value={data.ttsVoice} onChange={e=>edit({ttsVoice:e.target.value})}>
                {["Chloe","Mia","Milo","Dean","冰糖","茉莉","苏打","白桦"].map(v=><option key={v}>{v}</option>)}
              </select></label> :

            <label>音色<select value={data.voice || ""} onChange={e=>edit({voice:e.target.value})}>
              <option value="">系统默认</option>
              {voices.map(v => <option key={v}>{v}</option>)}
            </select></label>
            }
            </div>
            {data.ttsProvider === "mimo" ? <>
              {field("ttsKey","MiMo 语音密钥","独立于翻译服务的 API Key")}
              {field("ttsStyle","朗读风格（可选）","例如：语速稍慢，清晰自然，适合跟读")}
              <p>朗读内容和风格将发送至小米 MiMo。语音密钥仅以明文保存在本机。</p>
            </> :
            <label>语速 <b>{data.rate || 1}×</b>
              <input type="range" min="0.5" max="2" step="0.1" value={data.rate || 1}
                onChange={e=>edit({rate:Number(e.target.value)})}/>
            </label>
          }</section>
        </fieldset>}
      </div></div>
      <footer><span role={error ? "alert" : "status"}>{busy || error || message}</span>
        <button type="button" disabled={!data || !!busy} onClick={()=>void run(true)}>测试连接</button>
        <button type="submit" disabled={!data || !!busy}>保存设置</button>
      </footer>
    </form>
  </main>;
}

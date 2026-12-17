import { useEffect, useState } from "react";
import { shell } from "../api/lexo";

type State = { Installed: boolean; Busy: boolean; Message: string; LogPath?: string };

export function OfflineService({
  builtin,
  select,
}: {
  builtin: boolean;
  select: (enabled: boolean, voice?: boolean) => void;
}) {
  const [mode, setMode] = useState(() => {
    let saved;
    try {
      saved = window.localStorage?.getItem("offline-source");
    } catch {
      return "auto";
    }
    return saved === "mirror" || saved === "official" ? saved : "auto";
  });
  const [status, setStatus] = useState<State>();
  const [pathHint, setPathHint] = useState("");
  const [error, setError] = useState("");
  const [revision, refresh] = useState(0);
  useEffect(() => {
    let active = true;
    let timer: number | undefined;
    async function poll() {
      try {
        const v = await shell<State>("OfflineStatus");
        if (!active || !v) return;
        setStatus(v);
        if (v.Busy) timer = window.setTimeout(poll, 750);
      } catch {
        if (active) setError("无法读取安装状态");
      }
    }
    void poll();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [revision]);
  async function change(cancel: boolean) {
    setError("");
    setPathHint("");
    try {
      if (cancel) await shell("CancelOffline");
      else await shell("InstallOffline", mode);
      refresh((n) => n + 1);
    } catch {
      setError("未能更改安装状态，请重试");
    }
  }
  return (
    <section>
      <div className="voice-head">
        <h2>内置离线服务</h2>
        <button
          type="button"
          disabled={!status}
          onClick={() => void change(!!status?.Busy)}
        >
          {status?.Busy
            ? "取消安装"
            : status?.Installed
              ? "重新校验并安装"
              : "安装离线服务"}
        </button>
      </div>
      <p aria-live="polite" style={{ overflowWrap: "anywhere", userSelect: "text" }}>
        {error ||
          status?.Message ||
          (status?.Installed ? "已安装" : "安装后可断网使用 OPUS-MT 和 Kokoro")}
      </p>
      {status?.LogPath && (
        <>
          <button type="button" onClick={async () => {
            try {
              await shell("OpenOfflineLog");
              setPathHint("日志位置");
            } catch {
              setPathHint("无法自动打开，请手动查看");
            }
          }}>
            打开上次安装错误日志
          </button>
          {pathHint && (
            <p role="status" style={{ overflowWrap: "anywhere", userSelect: "text" }}>
              {pathHint} {status.LogPath}
            </p>
          )}
        </>
      )}
      <label>
        安装下载源
        <select
          disabled={status?.Busy}
          value={mode}
          onChange={(e) => {
            setMode(e.target.value);
            try {
              window.localStorage?.setItem("offline-source", e.target.value);
            } catch {
              // A restricted WebView can still use the current selection.
            }
          }}
        >
          <option value="auto">大陆镜像优先，失败后回退官方源</option>
          <option value="mirror">仅使用镜像</option>
          <option value="official">仅使用官方源</option>
        </select>
      </label>
      <p>
        {mode === "official"
          ? "从 PyPI、Astral、Hugging Face 和 GitHub 下载。"
          : "南京大学镜像提供 Python 环境和依赖，ModelScope 提供翻译模型，gh-proxy.com 加速 Kokoro 下载。"}
        首次安装需下载运行环境和模型。模型在 macOS 上约 403 MiB，在 Windows 上约 356 MiB。下载源仅影响安装，已校验的文件会复用。
      </p>
      <label>
        翻译来源
        <select
          value={builtin ? "builtin" : "external"}
          onChange={(e) => select(e.target.value === "builtin")}
        >
          <option value="external">外部服务 · Azure 或兼容模型</option>
          <option value="builtin" disabled={!status?.Installed || status.Busy}>
            内置 OPUS-MT · 离线
          </option>
        </select>
      </label>
      {status?.Installed && !status.Busy && (
        <button type="button" onClick={() => select(true, true)}>
          同时选用内置翻译和朗读
        </button>
      )}
      {builtin && (
        <p>
          Enter
          中译英，英文原样显示。查询支持英译中。主动深入解析仍使用外部模型。
        </p>
      )}
    </section>
  );
}

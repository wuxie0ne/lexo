# Lexo

从你真正需要使用的英语中学习英语。Lexo 是一款 Windows 和 macOS 桌面工具，提供英文写作辅助、即时查询和个人语料复习。

## 运行

解压 `release/lexo-windows-amd64.zip` 后运行 `lexo.exe`（需要 WebView2），或解压 `release/lexo-macos-arm64.zip` 打开 `Lexo.app`（Apple Silicon，未签名/公证）。关闭 Workspace 后应用留在托盘，选择「退出 Lexo」才会退出。

在 Workspace → 设置中填写 OpenAI 兼容 API 根地址（例如 `http://localhost:1234/v1`）、默认模型和可选密钥，测试连接后保存。测试向默认模型发送 ping，不证明模型能生成合法的解析结构。两个任务可以分别覆盖模型名。改地址会清空密钥，远程端点请用 HTTPS。

数据位于系统用户配置目录的 `Lexo/lexo.db`。包括最近输入、语料、学习状态及**未加密的密钥**。浏览最近输入不会发起模型请求。主动生成、查询或深入解析时会向所配置的服务发送相应文本及必要语境。

## 使用

- 默认 `Ctrl+Shift+L`（macOS `Cmd+Shift+L`）或托盘 Input 打开。快捷键可改，例如 `CmdOrCtrl+Shift+J`。冲突时保留原绑定。
- 输入中英文，Enter 生成英文；上下选，Tab 查看选中英文，再按 Enter 尝试插回原应用，不提交。Shift+Enter 换行。Ctrl+Enter（也支持 Cmd+Enter）双向查询。Esc 关闭 Input，不关闭 Insight。
- 跨应用插入需要原目标可识别。Windows 发送 Unicode 文本，macOS 使用辅助功能接口写入选中范围，需要在系统设置允许辅助功能且目标支持。多行、控制字符、目标不可确认时请在 Input 全选复制，手动粘贴。Lexo 不读取剪贴板；手动复制不计为已交付。
- 每次唤起从空白开始。空白时显示最近 20 条；输入后本地过滤。上下回填，越过首项恢复筛选词。关闭时保留最终编辑文本，成功输出另存一条。最近输入与长期历史分别管理。
- Insight 先显示翻译，再显示语境义、拼读、意群或段落。点击词、表达或句子继续探索，返回保留上层阅读位置。句法结构按需切换。播放键使用系统离线声音（macOS `say`、Windows System.Speech）；音色和语速在设置中选择，勾选循环后开始播放，停止或切换可中断。
- Workspace → 历史可搜索、查看解析及删除真实记录。只有完成的查询和交付才进入历史，快速输出不自动请求深度分析。解析后的词汇与表达关联原句；从词汇或表达可反查语境。
- 词汇出现不等于不认识。主动查询同一已索引表达或单词至少两次可以收到建议；点击「加入学习」或主动设置熟悉度才进入个人学习项。选择「已掌握」后不再建议。「未加入」取消学习状态。删除历史不会删除其他语境或用户独立选择的学习项。

## 开发与非图形检查

`mise install`、`mise exec -- pnpm install --frozen-lockfile`。目标平台 `mise run dev`。仅查看固定前端候选可运行 `pnpm dev`，打开 `http://localhost:1420/?window=input`。该浏览器预览只使用内存，不连接模型、操作系统或数据库。

- `mise run check`：TypeScript 和可移植 Go vet。
- `mise run test`：组件与 Go 单测。`pnpm test src/components/Desktop.test.tsx` 使用固定 Original、First、Second，检查 Ctrl+Enter、Tab、关闭、重开及事件监听清理，不验证原生焦点。
- `mise run release`：交叉构建两个 ZIP。已检查 ZIP 完整性、Windows PE AMD64、macOS Mach-O ARM64、包名与可执行权限；不是启动验收。

## 收尾手动验收（未执行）

| 项目 | Windows AMD64 | macOS ARM64 |
| --- | --- | --- |
| 解压启动、托盘、独立三窗口与退出 | 待测 | 待测 |
| 深浅色、长文本、缩放、多屏锚点、Insight 不抢焦点 | 待测 | 待测 |
| 快捷键重绑、冲突回退、真实中文组词确认 | 待测 | 待测 |
| 编辑器、浏览器、终端只插入不发送，剪贴板保持 | 待测 | 待测 |
| 失焦、目标关闭、多行、权限不足时降级 | 待测 | 待测 |
| 断网朗读单词、意群、全文，切换音色、重复和停止 | 待测 | 待测 |
| 中英混排、路径、否定约束的真实模型质量 | 待测 | 待测 |
| 中断恢复、查询、交付、重启搜索、语境与学习确认 | 待测 | 待测 |

# Lexo

从你真正需要使用的英语中学习英语。Lexo 是一款 Windows 和 macOS 桌面工具，提供英文写作辅助、即时查询和个人语料复习。

## 运行

- Windows x64 使用 `lexo-windows-amd64.exe`，Windows 11 ARM64 使用 `lexo-windows-arm64.exe`，均需 WebView2。两个版本共用模型与历史，ARM64 的 Python 环境独立放在 `Lexo/offline-v1/arm64`。
- macOS（Apple Silicon）：打开 `lexo-macos-arm64.dmg`，将 Lexo.app 拖到「应用程序」，推出磁盘映像，再从「应用程序」启动。

未公证版本可能被 macOS 拦截。如果仅提示无法验证开发者，确认来源可信后，可在尝试打开后前往「系统设置 → 隐私与安全性」选择「仍要打开」。如果提示「已损坏」或包含恶意软件，请停止安装，从可信发布页重新下载，仍有问题请反馈版本和完整提示。请勿关闭 Gatekeeper 或移除隔离属性。详见 [Apple 安全打开 App 指南](https://support.apple.com/zh-cn/102445)。

关闭 Workspace 后应用留在托盘。选择「退出 Lexo」会停止朗读、取消正在进行的离线安装并结束内置 Python 进程。已下载的离线文件会保留。

Windows 托盘使用固定 GUID。建议将 EXE 放在固定目录，升级时退出后原名覆盖。[Windows 会将图标标识和程序路径关联](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/ns-shellapi-notifyicondataw#troubleshooting)，改名或换目录可能重置托盘显示偏好。如果托盘里找不到图标，先检查任务栏的隐藏图标区域，再双击同一个 EXE 唤回 Workspace 并重新注册图标。左键打开 Workspace，右键显示菜单。任务栏设置可能仍保留旧版本的历史记录。

Windows 在同一用户的同一登录会话中只保留一个实例。重复运行新版（包括改名或放在不同目录的副本）会唤回已运行的 Workspace。升级时请先从各个旧版托盘菜单选择「退出 Lexo」，再启动新版。如果新版提示检测到旧版，退出旧版后点「重试」。旧版程序自身无法阻止重复启动，建议将旧快捷方式和开机启动项改指向新版。

不填密钥也可以使用本地查词、拼写提示、历史联想和系统朗读。内置词典来自 [ECDICT](https://github.com/skywind3000/ECDICT) 与 [CMUdict](https://github.com/cmusphinx/cmudict) 的精选数据，授权文本见设置和 internal/assist。可用包内 pack.py 从原始 CSV 与 cmudict.dict 重新生成词库。

整句翻译可在设置中填写微软 Azure 中国区翻译密钥和资源区域，或配置 OpenAI 兼容地址、模型与可选密钥。前者优先处理中译英及英译中，英文润色和深入解析使用兼容模型。测试连接优先测试 Azure 翻译。也可选用[手动管理的外部本机服务](offline/README.md)。

### 内置离线翻译与朗读

打开「设置 → 内置离线服务 → 安装离线服务」，无需预装 Python。首次安装下载独立 Python 3.11 环境、推理依赖以及 Xenova OPUS-MT 中英双向翻译和 Kokoro ONNX 美式英语朗读模型。模型下载量在 Windows 上约为 356 MiB，在 macOS 上约为 403 MiB。取消后可重试，已通过校验的模型会复用。数据位于用户配置目录的 Lexo/offline-v1，独立于历史数据库。

安装失败时，设置页会显示失败步骤和错误摘要。点击「打开上次安装错误日志」查看详情，按钮下方会显示可复制的文件路径。最近一次失败报告保存在 `Lexo/offline-v1/install-error.txt`，包含自检异常堆栈或安装程序的错误输出。日常翻译与朗读内容不会写入该文件。分享前请检查本机路径等个人信息。

安装时逐个下载文件。Lexo 下载 uv 安装包和模型时会显示当前文件的合计速度。下载源支持 HTTP Range 时，取消或断网后重新安装可从断点继续，8 MiB 及以上的文件同时下载 4 段。自动和仅镜像模式会让多个镜像同时下载同一文件的不同分段。线路失败或明显落后时，其他可用线路会从已写入的位置接手。若下载源不支持分段，将单连接从头下载。所有文件在使用前均校验 SHA-256。Python 和依赖包由 uv 管理。

「安装下载源」默认优先使用大陆镜像，单个下载或安装步骤失败后再尝试官方源。选「仅使用镜像」可禁用回退，选「仅使用官方源」可跳过镜像。选项自动记住，仅用于内置服务的安装和修复，不影响日常推理、外部服务或已校验的文件。

| 资源 | 镜像路径 |
| --- | --- |
| uv 安装包 | 南京大学、清华大学、中国科学技术大学、阿里云 |
| Python 依赖 | [南京大学 PyPI](https://mirror.nju.edu.cn/pypi/web/simple) |
| Python 3.11 | [南京大学 python-build-standalone](https://mirror.nju.edu.cn/github-release/astral-sh/python-build-standalone/) |
| OPUS-MT 翻译 | ModelScope 的两个接口，自动模式还使用 HF Mirror（可能跳转至 Hugging Face） |
| Kokoro 与音色 | gh-proxy.com、gh-proxy.org、hk.gh-proxy.com 和 cdn.gh-proxy.com，均为第三方转发线路，可能共享上游 |

镜像与官方源共用文件校验值。镜像可能重定向至对象存储或 CDN，“仅使用镜像”限制的是下载源选择，不保证网络流量的地理位置。

自检完成后点击「同时选用内置翻译和朗读」并保存，或者分别选择翻译来源和语音服务。切换到外部服务时保留原配置。内置服务按需启动，使用进程管道，不监听网络端口。连续 5 分钟没有推理请求时释放模型进程，下次使用时自动启动。中译英用 Enter，纯英文按 Enter 原样展示，英译中用 Ctrl/Cmd+Enter。内置服务失败不会自动转发给外部服务。主动点击深入解析仍使用配置的外部模型。

数据位于系统用户配置目录的 `Lexo/lexo.db`。包括最近输入、语料、学习状态及**未加密的密钥**。浏览最近输入不会发起模型请求。主动生成、查询或深入解析时会向所配置的服务发送相应文本及必要语境。

## 使用

- 默认 `Ctrl+Shift+L`（macOS `Cmd+Shift+L`）或托盘 Input 打开。快捷键可改，例如 `CmdOrCtrl+Shift+J`。冲突时保留原绑定。
- Enter 立即开始生成英文。400 毫秒内再按一次 Enter 会在生成后打开英文解析，长按回车不触发。单次回车完成后恢复原应用焦点。手动照打或点「复制」，Lexo 不主动写入原应用。拖动浮窗标题调整位置，点击单词查询，点击例句旁的「解析」分析整句。Shift+Enter 换行，Ctrl/Cmd+Enter 查询，Esc 关闭输入框。
- 「翻译与解析」与「本地联想」右上角的图钉各自控制置顶。固定后切换应用仍保留浮窗，联想继续更新，无匹配时保留上一组。取消固定后恢复随焦点收起。点 × 关闭并清除本次固定。拖动「翻译与解析」标题栏后，再次唤起或重启会恢复位置。
- 输入时就地显示本地词条，可用中文反查。查询优先使用本地精确词条，缺失时使用配置的翻译服务。点「查看解析」才向解析模型请求深入分析。
- 设置 → 本地联想默认跟随全部受支持的应用。已有非空允许名单继续使用「仅指定应用」，也可选「关闭联想」。排除正则优先于允许名单。Windows 匹配进程文件名，macOS 匹配 Bundle ID，按 Go 正则语法，不区分大小写，留空不排除。示例 `^(KeePassXC\.exe|1Password\.exe|com\.1password\..+)$`。浏览器按整个进程匹配，无法区分网站。建议排除处理敏感信息的程序。启用联想时，macOS 版会检测辅助功能权限，缺少权限时每次启动最多发起一次系统请求。按系统提示允许当前的 Lexo。若没有看到提示，可以点击 Lexo 中的「打开辅助功能设置」。返回后会自动复查。托盘可以暂停或恢复。
- 正常使用无需先点击「测试联想」。在支持的外部编辑框连续输入至少两个英文字母，匹配到词条后会自动显示联想窗。输入框和联想窗最多展示三个不重复的候选词。完整匹配的单词排在首位，继续输入时仍会更新补全和拼写建议。
- 如果看不到联想窗，打开「设置 → 本地联想 → 测试联想」。左下角会短暂展示拼写示例。30 秒内切换到记事本或文本编辑，输入 `confim`，再回到设置查看渲染和外部编辑框检测结果。「测试词已渲染」仅表示示例显示成功。「外部输入联想已渲染」表示已读取外部输入并收到实时联想窗的渲染回执。测试无需历史记录，诊断状态不包含输入内容。
- 输入时每次检测间隔约 85 ms，内容连续约两秒无变化时放宽到 200 ms。通过 Windows UI Automation TextPattern2、TextPattern 或 macOS AX 获取允许应用中普通编辑框光标左侧最多 96、右侧最多 64 个文本单位。macOS 优先读取指定范围，缺少字符总数时仅取光标左侧。普通单行框未提供范围读取时，只有确认全文在上述范围内才会尝试读取短文本值。Windows 上的 Chrome 富文本框（Group）和文档（Document）还需明确报告可编辑。对于没有可用光标接口的标准 Windows EDIT，验证焦点、进程与非密码状态后，从当前行开头临时读取到光标后最多 64 个单位（受 EM_GETLINE 的 65535 单位上限约束），仅将光标左 96、右 64 范围内的内容交给联想逻辑。仅本地临时匹配，不记录按键、保存外部文本或自动发给模型。敏感控件依赖应用准确标注。没有可用的光标信息时可短暂显示刚生成的译文。蓝色表示当前拼写，橙色提示可能的遗漏或颠倒，绿色标出已匹配词。同步显示可用的音标、部分常用词分段和释义。
- 最近输入保存最后草稿，最多 20 项。完成翻译会以「翻译」类型写入历史，查询另记，旧「输出」保留。翻译和查询中的英文句子会进入本地 FTS5 联想索引，包括 Hello. 这样的短句。快捷输入中输入至少两个连续英文字母，可按词组开头或句中片段匹配最多三条例句，用方向键回填。联想窗固定显示三行，优先展示首条例句和拼写候选；其余结果可滚动查看，长句悬停看全文。新译文在一分钟内获得额外的匹配权重，不再单独置顶。首次升级时从历史重建索引，删除记录时同步移除。
- 朗读按钮再次点击即可停止。可选系统离线语音、微软中国区（独立语音密钥，默认 en-US-JennyNeural，区域及音色需资源支持）、MiMo 或另装 Kokoro 本机服务。使用云语音时会向所选服务发送朗读内容。
- 本地词典命中的单词和表达自动关联已有查询历史，可直接查看释义、朗读和设置熟悉度，无需调用深入解析。主动查询同一已索引表达或单词至少两次可以收到建议；点击「加入学习」或主动设置熟悉度才进入个人学习项。选择「已掌握」后不再建议。「未加入」取消学习状态。删除历史不会删除其他语境或用户独立选择的学习项。

## 语音与缓存

在「设置 → 朗读」选择小米 MiMo，填写独立的语音密钥，选择音色和可选的风格说明。试听使用固定英文短句，保存后用于全文和片段朗读。切回系统语音即可离线朗读。MiMo 仅把朗读文本和风格发送到小米语音服务，读取完整的 PCM16 音频后播放。密钥与其他设置一起保存在本机数据库，未加密。

生成与查询共用最多 256 条、4 MiB 的内存缓存。MiMo 音频最多 64 条、32 MiB。缓存有效期一小时，退出后清空。模型、音色、风格或密钥不同会分别缓存。连接测试始终发起请求。历史记录和已有的语境解析仍保存在本地数据库。

## 开发与非图形检查

`mise install`、`mise exec -- pnpm install --frozen-lockfile`。目标平台 `mise run dev`。仅查看输入预览可运行 `pnpm dev`，打开 `http://localhost:1420/?window=input`。该浏览器预览只使用内存，不连接模型、操作系统或数据库。

- `mise run check`：TypeScript 和可移植 Go vet。
- `mise run test`：组件与 Go 单测。`pnpm test src/components/Desktop.test.tsx` 检查生成、查询、关闭、重开及事件监听清理，不验证原生焦点。
- `mise run build` 或 `mise run release` 在 Linux 或 macOS 上生成 macOS ARM64、Windows x64 和 Windows ARM64 三个本地构建。追加 `macos-arm64`、`windows-amd64` 或 `windows-arm64` 可单独构建。

### 日常输入验收

1. 从托盘完全退出，重新启动正式版。不要打开「测试联想」。在文本编辑或记事本逐字输入 `confim`，确认第二个字母后出现联想、首选最终为 `confirm`。退格修改并清空，检查联想跟随变化且编辑框保留焦点。
2. 在浏览器的普通文本框、多行框和富文本框分别输入英文。切入密码框时不应继续展示输入联想。切回普通文本框，继续输入应能恢复。
3. 将编辑器和浏览器加入允许名单，再排除浏览器，保存并退出重启。仅编辑器应触发联想。清空排除规则并保存，浏览器应立即恢复。再通过托盘暂停和恢复。
4. 从编辑器唤起输入窗，输入 `confirm` 后按 Ctrl/Cmd+Enter 查词。按 Esc，未固定的解析窗应收起，继续输入应落在原编辑框。再次唤起检查最近输入。
5. 点击托盘「退出 Lexo」，确认菜单、主进程和本次启动的离线子进程均已退出。

### Windows 桌面联想自动测试

在 Linux 开发机交叉编译，按目标机器架构选择 amd64 或 arm64。

```sh
pnpm build
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -tags=production -o lexo-desktop.test.exe .
```

将测试程序传到已登录的 Windows 测试桌面，校验文件后从 PowerShell 运行。程序会创建独立的临时数据库、原生编辑框和 WebView2 悬浮窗。运行时请保持测试窗口处于前台。

```powershell
$env:LEXO_TEST_DESKTOP = '1'
try {
    .\lexo-desktop.test.exe '-test.v' '-test.timeout=2m'
} finally {
    Remove-Item Env:LEXO_TEST_DESKTOP
}
```

测试分支 `test/lexo-windows-desktop` 的工作流在 Windows 11 ARM64 和 Windows Server 2025 x64 上分别执行上述检查。原生编辑框中光标位于 `please confi|m date` 的竖线处。长行测试会在示例前加上 200 个字符。测试检查两侧文本、词典纠错、悬浮窗可见性、漏字标记和前台焦点。

### macOS 签名与公证

Linux 首次构建请运行 `mise install` 安装 rcodesign。Linux 使用 rcodesign 临时签名，通过 Go 生成 HFS+ 磁盘映像，无需 hdiutil。macOS 默认使用 codesign 临时签名和 hdiutil 打包校验。公开分发建议使用 [Developer ID 签名和 Apple 公证](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)。

- macOS 本地构建时，设置环境变量 `MACOS_SIGN_IDENTITY` 为钥匙串中的 Developer ID Application 证书名称，`MACOS_NOTARY_PROFILE` 为通过 `xcrun notarytool store-credentials` 保存的凭据名称。
- GitHub Actions 中设置仓库变量 `MACOS_SIGN_IDENTITY` 启用公证，并配置 Secrets `MACOS_CERT_P12_BASE64`（含私钥的 P12 文件的 Base64）、`MACOS_CERT_PASSWORD`、`APPLE_ID`、`APPLE_TEAM_ID`、`APPLE_APP_PASSWORD`（App 专用密码）。
- 启用后会签名应用和 DMG，提交公证，将公证票据附加到 DMG 并验证。失败时停止发布。

## 桌面验收记录

| 项目 | Windows AMD64 | macOS ARM64 |
| --- | --- | --- |
| 安装启动、托盘、独立三窗口与退出 | 独立 EXE 已验证启动、暂停恢复、托盘退出与重启 | 待测 |
| 深浅色、长文本、缩放、多屏锚点、Insight 不抢焦点 | 待测 | 待测 |
| 快捷键重绑、冲突回退、真实中文组词确认 | 待测 | 待测 |
| 编辑器、浏览器和终端的跟随兼容性及无自动写入 | 记事本和 Chrome 已验证联想、密码框跳过与排除规则，终端待测 | 待测 |
| 失焦、目标关闭、多行、权限不足时降级 | 已验证查询后 Esc 返回记事本与 Chrome，目标关闭与权限降级待测 | 待测 |
| 断网朗读单词、意群、全文，切换音色和停止 | 待测 | 待测 |
| 中英混排、路径、否定约束的真实模型质量 | 待测 | 待测 |
| 中断恢复、查询、译文联想、重启搜索、语境与学习确认 | 待测 | 待测 |

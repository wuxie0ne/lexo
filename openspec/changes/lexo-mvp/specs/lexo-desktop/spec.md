# lexo-desktop

## Purpose

在 Windows 与 macOS 提供可随时主动唤起的桌面体验，让用户在当前显示器完成输入、独立保留解析，并管理本地数据与服务偏好。

## ADDED Requirements

### Requirement: 桌面入口
Lexo SHALL 在 Windows AMD64 和 macOS ARM64 提供全局快捷键与托盘入口，不自动捕获其他应用输入或选区。

#### Scenario: 托盘常驻
- **WHEN** 关闭 Workspace 后使用托盘
- **THEN** 可重新打开 Workspace、设置或 Input，也能完全退出。

#### Scenario: 快捷键冲突
- **WHEN** 重新绑定失败
- **THEN** 给出可操作反馈，旧绑定仍可用。

### Requirement: 独立窗口
Lexo SHALL Input 在活动屏中下水平居中，固定宽度和顶部锚点，列表向下有限伸缩；Insight 在右下独立显示。

#### Scenario: 多屏与长文本
- **WHEN** 在缩放不同的副屏上输入长文本并过滤列表
- **THEN** 锚点稳定，超限内部滚动，窗口不越出可用区域，适应系统深浅主题。

#### Scenario: 关闭解析
- **WHEN** 单独关闭 Insight
- **THEN** 不丢失 Input 的编辑或候选状态。

### Requirement: 服务偏好
Lexo SHALL 允许一个默认兼容模型、可选任务覆盖、连接测试、本地朗读音色和速度设置，重启后保留。

#### Scenario: 本地使用
- **WHEN** 用户只配置无需密钥的本地兼容端点，未安装额外音包
- **THEN** 查询与输出可共用默认端点，系统语音可离线朗读。

#### Scenario: 保护数据
- **WHEN** 连接失败或用户未提交输入
- **THEN** 错误信息与日志不含凭据或用户正文；未提交文本不发往模型。

### Requirement: 独立存储
Lexo SHALL 使用独立数据目录，不依赖或修改其他应用的数据。

#### Scenario: 首次启动
- **WHEN** 用户首次启动 Lexo
- **THEN** Lexo 创建独立空库，其他应用文件保持不变；再次启动保留 Lexo 自身数据。

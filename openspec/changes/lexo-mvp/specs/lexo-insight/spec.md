# lexo-insight

## Purpose

让用户从刚读到或准备使用的英文出发，先把握整体意义与声音，再按需探索意群、搭配、可迁移句型和语法，不打断当前工作。

## ADDED Requirements

### Requirement: 统一查询
Lexo SHALL Ctrl+Enter 双向查询编辑文本，Tab 解析选中的英文候选，两者复用右下 Insight，不在 Input 列表展示查询结果。

#### Scenario: 切换候选
- **WHEN** Tab 查看第一项后切换到第二项
- **THEN** 保持首项解析直到再按 Tab，焦点仍可直接确认输出。

#### Scenario: 中文查询
- **WHEN** Ctrl+Enter 查询中文
- **THEN** 显示英文对应表达及其解析，保留 Input 原文；关闭 Input 后仍能阅读。

### Requirement: 词与表达
Lexo SHALL 优先呈现语境义、声音、搭配和可迁移用法，不逐词拆解固定表达。

#### Scenario: 多义词
- **WHEN** 从 address this issue 点击 address
- **THEN** 优先展示处理这一含义、词性、IPA、例句、搭配，区分音节与自然拼读。

#### Scenario: 固定表达
- **WHEN** 打开 take something for granted
- **THEN** 说明整体含义、可替换部分和例句。

### Requirement: 句子与段落
Lexo SHALL 先给原文和整体译义，再呈现意群与可复用表达，按需显示语法。

#### Scenario: 学习句型
- **WHEN** 分析 It took me a long time to figure out the cause.
- **THEN** 展示意群、figure out 和花费时间的句型；语法层可单独查看，主干与修饰区分且最多两层。

#### Scenario: 长文本
- **WHEN** 查询多句段落
- **THEN** 展示整体翻译与重点表达，仅点选某句时深析该句。

### Requirement: 探索与回退
Lexo SHALL 支持逐层点击、返回、离线朗读、变速和重复播放。

#### Scenario: 连续探索
- **WHEN** 从段落进入句子、短语再进入单词，随后返回
- **THEN** 恢复上一层语境与阅读位置，可朗读单词、表达、意群或全文。

### Requirement: 可靠解析
Lexo SHALL 复用验证通过的同语境分析，不用过期或损坏的输出替代新内容。

#### Scenario: 错位响应
- **WHEN** 模型片段越界或与原文不符
- **THEN** 保留可用译文及原文，允许重试，不缓存错误或建立错误关联。

#### Scenario: 乱序
- **WHEN** 先前查询比最新查询更晚完成
- **THEN** 仍展示最新明确请求的内容。

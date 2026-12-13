# Proposal

## Why

Lexo 帮助用户从真实工作中需要的英语走向独立表达。应用让快速输出、即时理解和主动学习各自独立，又能共享真实语料。

## What Changes

- Input、Insight 和 Workspace 分别负责输入、理解和学习。提供统一全局入口，不自动接管键盘。
- Enter 生成英文，结果出现后再次确认才向原应用插入，不发送消息；Ctrl+Enter 查询原文，Tab 解析候选。
- 最近 20 条文本用于恢复现场；长期语料只保留已完成的查询与实际输出。解析时建立索引，用户决定学习项。
- 自动输入接管、主动练习、间隔复习算法与语音评分不进 MVP。

## Capabilities

### New Capabilities

- `lexo-input`：快捷输入、最近文本、英文候选与跨应用交付。
- `lexo-insight`：双向查询、分层理解、朗读与连续探索。
- `personal-corpus`：历史、词汇、表达、个人语境与学习选择。
- `lexo-desktop`：桌面窗口生命周期、托盘、快捷键、模型及声音偏好。

### Modified Capabilities

无。本次定义 Lexo 的首版能力。

## Impact

涉及 main.go、React 窗口与 AppApi、Go 本地服务、SQLite、设置、模型端点、离线朗读和 Windows/macOS 验收。详见 [设计](design.md) 和 [开发清单](tasks.md)。

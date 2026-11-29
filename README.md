# DreamEcho

**AI interactive storytelling for creators and players.**

DreamEcho 是一个正在建设的 AI 互动故事实验平台。创作者可以编辑角色与世界，试演并发布内容，玩家可以在手机网页中进入故事，与角色互动，查看和管理故事中的记忆。

项目希望探索持续关系与记忆如何服务于互动叙事。目前的重点是让创作、试演、玩家体验和结果观察形成可重复的实验流程。

## 探索 DreamEcho

- **创作世界**。在 Studio 中编辑角色、场景与世界版本。
- **体验故事**。以手机竖屏优先的玩家网页进入世界并推进互动。
- **观察和管理记忆**。查看故事画像的来源，并进行更正或遗忘。
- **建立可信边界**。业务状态由 Core 管理，隔离的 AI Runtime 返回候选结果，由 Core 校验结果并决定能否提交为世界事实。

这些能力目前处于不同的完成和验证阶段。已完成的本地合成供应方样本覆盖从内容编辑、审核发布到玩家互动和记忆管理的一条旅程。历史真实模型验证覆盖一次受限的私有回复。

## 开始使用

请先阅读[本地开发与验证指南](docs/getting-started.md)，其中包含依赖安装、专用数据库、启动和检查说明。本地开发环境是隔离的短期实验会话，停止后不保证数据保留。

产品方向与进展见[产品概览](docs/product/overview.md)。开发者可以从[项目结构](docs/engineering/project-structure.md)定位代码，按[编码规范](docs/engineering/coding-standards.md)整理改动。工具版本记录在 [toolchain.json](toolchain.json)。

## 技术结构

DreamEcho 使用 Go Core、隔离的 Python AI Runtime、React 和 TypeScript 网页应用以及 PostgreSQL。JSON Schema 是共享协议的源头，并生成供不同组件使用的类型。

主要目录包括 `apps/`、`services/`、`packages/`、`contracts/`、`migrations/`、`scripts/` 和 `tests/`。

## 当前状态

项目仍处于实验与开发阶段。真实支付、完整真实模型公开流程、原生设备验收和生产部署尚未完成。A14 分支挂载专项在本地通过，但综合运行中的后续提交时延仍有不稳定情况。

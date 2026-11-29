# DreamEcho 项目结构

本页根据当前仓库配置与目录整理，帮助定位变更。这里记录目录职责和可检查的依赖。运行时隔离与产品验收各有独立的行为测试。编码与验证约定见[编码规范](coding-standards.md)。

## 主要目录

- [apps](../../apps) 包含 React 和 TypeScript 的玩家网页与 Studio，以及独立的原生客户端工程。网页应用使用 Vite，原生目录包含 Android 和 iOS 相关内容。
- [services/dreamecho-core](../../services/dreamecho-core) 是 Go 业务核心，以模块组织领域、端口、应用与适配器。Core 是权威业务写入者。
- [services/dreamecho-agent-runtime](../../services/dreamecho-agent-runtime) 是隔离的 Python Runtime，接收受约束的执行请求并返回候选，不直接写业务状态。
- [packages](../../packages) 包含客户端核心、展示、共享 UI，以及 TypeScript 和 Python SDK。前端工作区成员由 [pnpm-workspace.yaml](../../pnpm-workspace.yaml) 声明。
- [contracts](../../contracts) 包含 JSON Schema、事件、示例、OpenAPI 和生成产物。构建清单记录生成文件身份。
- [migrations](../../migrations) 是 PostgreSQL 的有序规范迁移目录。`0001` 至 `0046` 和冻结设计保持不变。
- [scripts](../../scripts) 提供协议、生成、架构及其他检查入口。[tests](../../tests) 保存跨组件测试，组件目录也有各自测试。
- [docs/architecture](../architecture) 和 [docs/adr](../adr) 记录架构与决策，[deploy](../../deploy) 保存部署相关材料。

根目录 [package.json](../../package.json) 固定 PNPM 与 Node 版本并定义前端检查，[go.work](../../go.work) 指向 Core Go 模块。Python Runtime 自有项目配置。PostgreSQL 通过 Core 和规范迁移承载持久业务状态。

## 依赖方向

依赖关系以 [architecture-policy.json](../../architecture-policy.json) 为准，并由 [架构检查](../../scripts/dreamecho_architecture_check.py) 检查声明的源码范围。业务模块之间经公开的应用门面或契约交互，领域、端口和契约层保持允许的纯依赖。客户端使用共享包和协议，不导入服务实现。Core 与 Runtime 通过限定的协议边界交互，各自不导入对方实现。模块依赖须保持有向无环，新增依赖应先确认归属和允许的层次。

生成协议类型由源和生成流程维护，不能以手改生成文件替代源变更。调试跨层行为时沿请求、授权、派发、候选和 Core 提交的实际路径追踪，并保留原有身份和恢复语义。详见[协议归属与状态映射](../adr/ADR-D0-0001-contract-ownership-and-state-mapping.md)。

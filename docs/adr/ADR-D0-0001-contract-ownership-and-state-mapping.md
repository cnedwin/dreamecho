# ADR-D0-0001 — 机器契约所有权与状态裁决

状态：D0 实施裁决，2026-10-31。此记录是冻结设计的增量实施规范，不改写原文件。

1. `contracts/json-schema/dreamecho.schema.json` 是 wire 类型唯一源；`$defs` 的 PascalCase 名称是生成身份。OpenAPI、事件、样例和生成类型不能各自定义同名结构。OpenAPI 3.1.1、JSON Schema Draft 2020-12；不采用另一版本的 nullable 语法。
2. JSON 字段 camelCase，SQL 列 snake_case。UTC RFC3339 字符串必须带 `Z`；计数限制在 0..9007199254740991；信用额度以最多 18 位非负整数字符串传输，SQL 使用拒绝小数的精确 numeric domain，禁止浮点和先四舍五入。
3. 业务结果只用 OPEN/COMMITTED/ABORTED；wire 为 open/committed/aborted。执行阶段、COMMIT 知识状态、交付状态分别保存。Run 状态分支的合法组合由 canonical schema 约束；RECONCILING 不证明未提交。SQL CANCELED 对应 wire cancelled，逐字段映射见 wire/storage 规范。
4. **流排序裁决**：持久事件使用 run 范围严格递增 sequence，唯一键 `(run_id, sequence)`；attempt 只是生成代次。冻结 04 中 `(run_id, attempt, sequence)` 是较早描述，不作为本轮实现约束。事件 ID/续传游标须绑定当前主体/会话和治理权限，不能作为读取授权；保留窗口外显式 snapshotRequired。
5. Public director 和 public actor 接收公共专用投影，含公共 Delta；私聊 actor 使用单角色投影。来源/获知/披露/受众/擦除是独立类型。合法披露由 Core 创建新 Observation，不让 Runtime 自行降密。
6. ContextPack 的实际 source manifest 是删除血缘依据；SourceRef 的治理修订按依赖对象检查。无关画像新增不废弃既有结果；相关删除/撤权/更正/用途关闭立即阻断旧读取。范围水位用于证明补齐覆盖，不能代替依赖级重验。
7. 生成时间固定为 `2026-10-31T00:00:00Z`，它是可复现构建元数据，不冒充运行时间；报告单独记真实验证时间。buildId 使用完整 manifest 内容（除 buildId）规范 JSON 的 SHA-256。所有路径为仓库相对路径，不允许逸出。
8. 根 `migrations/` 是 SQL 唯一源。ContractBuildManifest 内的 `dreamecho-disposable-d0` 是逻辑测试目标，不是生产迁移批准。实际迁移批准必须另绑定实际数据库 incarnation 和完整有序原始字节清单；状态读取失败不允许产生空计划。

静态 wire 类型不能证明权限、来源真实性、跨字段身份相等或规则生效；这些分别由 Core、SQL 和未来应用集成测试承担。自检通过不能自动接受 59 个端到端场景。

规范依据：[OpenAPI 3.1.1](https://spec.openapis.org/oas/v3.1.1.html)、[PostgreSQL 17 RLS](https://www.postgresql.org/docs/17/ddl-rowsecurity.html)。

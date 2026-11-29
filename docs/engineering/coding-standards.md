# DreamEcho 编码规范

本文依据仓库配置和现有检查编写，适用于日常增量改动。目录职责与依赖方向见[项目结构](project-structure.md)。结构结论来自源码和静态检查。运行行为、来源身份和产品验收各有独立的证据。

## 基本做法

- 遵循 [.editorconfig](../../.editorconfig)，保留 UTF-8、LF、末尾换行和各语言缩进。Go 代码使用 `gofmt`。
- TypeScript 遵循 [tsconfig.json](../../tsconfig.json) 的严格类型、索引访问、可选属性和未使用变量检查。仅用于类型的导入使用 `import type`，在边界明确数据形状，避免用断言掩盖不可信输入。
- Python 代码沿用所在模块的类型标注和显式边界。注释说明约束、来源和不易看出的原因，并随行为同步更新。文件归属由目录与 [architecture-policy.json](../../architecture-policy.json) 确定，新增源码应落在声明的组件和层中。
- 根据具体职责和变更风险拆分复杂逻辑。行数和复杂度只作为人工调查线索，先确认实际调用、动态加载、公开契约及生成引用，再处理疑似未使用代码和依赖。删除前保留可复核证据，避免破坏恢复路径。
- Core 是业务状态的唯一权威写入者。Runtime 保持认知隔离，只返回候选结果。保留一次性派发、`RECONCILING`、独立账本、擦除血缘和纯依赖边界，恢复时保留原始操作身份。相关约束见[执行与恢复边界](../adr/ADR-D0-0002-execution-and-recovery-boundaries.md)。

## 协议、生成物与冻结内容

共享协议从 [JSON Schema](../../contracts/json-schema/dreamecho.schema.json) 和对应契约源维护。生成文件通过 [生成脚本](../../scripts/dreamecho_generate.py) 和 [构建清单](../../contracts/build-manifest.json) 管理，修改源后按项目流程生成并检查漂移，不直接手改生成结果。保留冻结设计及迁移 `0001` 至 `0046`，后续数据库变更使用新的有序迁移，并审查权限、事务和兼容性。

## 检查与证据

按变更选择最窄的相关检查，修复失败原因并保留未运行项。根目录的 `pnpm typecheck` 和 `pnpm test` 分别执行类型检查与声明的前端测试。协议和架构变更可使用以下现有入口，具体环境及范围以脚本为准。

```sh
python3 scripts/dreamecho_contracts.py
python3 scripts/dreamecho_generate.py
python3 scripts/dreamecho_architecture_check.py
```

生成脚本默认比较，`--write` 才写入生成结果。根据改动补充相关 Go、Python 或数据库定向检查，数据库检查使用隔离环境。检查通过只证明其覆盖范围。产品验收按独立用例核对，检查失败时保留原结果并追查原因。

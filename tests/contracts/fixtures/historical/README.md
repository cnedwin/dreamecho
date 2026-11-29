# 历史契约夹具

这些 JSON 保存 DreamEcho 的历史契约。测试先核对原始字节的 SHA-256，再运行结构、拒绝和可逆性断言。快照保留原始换行。

- `stage-843-schema.json` 用于恢复初版玩家回合之前的结构。
- 856 阶段的 Schema、示例索引和三份 OpenAPI 来自同一份移交 Git 快照。Schema 沿用 `player-turn-v1.schema.json`。
- `stage-865-schema.json` 逐字节取自移交包的 `work/unified-code-integration-20261102/canonical-before.json`。内容转移和角色 V4 的逆向检查会把这份输入还原至 856 阶段。
- `generation-adoption-v1.schema.json` 用于作者生成采用阶段的结构恢复。

上级目录的 [世界来源档案补丁](../world-authoring-contract-patch-v3.json) 由多个测试共用。

当前 API 的源契约位于 [contracts](../../../../contracts)。`publication-delta.json` 记录 856 阶段与首次发表的移交快照之间每项定义、示例和路径的前后规范化哈希。`stages.json` 保存快照来源和完整文档的校验值。之后变更当前契约时，在同一个 PR 审查受影响的条目和文档哈希，保留历史快照和逆向断言。

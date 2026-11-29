# ADR-D1-0002 — 候选、公开演出与恢复的边界

状态：D1 已实施，集成仍在持续。冻结设计原文件不变。

## 候选不是公开正文

每个角色获得独立的公共场景 ContextPack 与显式 WorkingTurnIntent。当前输入不冒充已提交事件，也不自动成为长期记忆。D1 的两个演员读取同一回合前的世界状态，按顺序调用；不会把前一演员未提交的生成结果隐式当作后一演员已获知的事实。私聊、导演和语义学习走各自授权投影，不能复用公开演员上下文。

`CoreTurnCandidate` 是 Core 装配的内部聚合，不是模型可提交的任意状态补丁。`actorReceipts` 按串行顺序绑定原 step、context、observer、ReadScope、OutputAudience、EvidenceGroup 和完整来源。聚合 contextHash 是这些回执的 RFC8785 指纹；每个 AgentProposal 自身摘要、身份、来源和嵌套记忆/画像候选再次核验。顶层 SourceManifest 是精确排序并集。世界动作仍由 World 的确定性规则判定；不支持的效果提案拒绝。

TxB 通过注入的确定性 PresentationCompiler 生成一个单独的、封闭的 `PresentationPlan`，校验其回合、角色名册、场景、版本、locale、来源及计划身份。内部 memory/profile 候选不能通过正文读取 API 返回。演出正文保存在治理控制下的 `delivery` source，DAG 父节点包含候选与全部实际输入；账务和终态元数据只保留不可变引用，不复制正文。

当前开发文本审批策略只接受明确的确定性测试响应。生产文本审批、模型质量、媒体资产审批及供应商真实费用没有因此获得验收。

## 真正的发送边界

Dispatch 在短事务内锁定原 authority/governance/branch/turn/source，登记、消费原 fence 下唯一逻辑 step 和调用预算，只有 COMMIT 成功应答才返回单次内存 permit。未知应答不产生 permit。Runtime bridge 消费 permit 后至多发送一次，不重定向、不设置 HTTP Idempotency-Key、不提供 GetBody、不自动重试。

Context、当前输入、工作来源、原身份、权限和预算均由实际 HMAC 授权绑定。发送后必须登记原 dispatch 的成功/失败/未知证据，未知阻止下一次调用。传输丢失没有真实响应哈希；它不会产生虚构响应，也不等于 ProviderUsageReceipt。

## 稳定的演出语义身份

`Static2DSemanticsPolicy.json` 是公共、无个人内容的机器策略。构建器将其 RFC8785 指纹生成到 Go、TypeScript、Python，三端使用同一身份。身份描述纯文本、静态角色、静音等价、无镜头运动和 Core 决策权，不随每回合台词变化。不得把测试预览的占位 hash 或动态 cue 指纹当作实际兼容性批准。

## 恢复不重新执行

回合按原 operation/key/client-message 和完整业务指纹恢复。世界创建另有只读 `world-creation-read-queries`，按原账号、key、指纹检查不可变创建回执；缺失始终是 `not_located` 且 `resultIsNoncommitProof=false`。恢复原回执先于新内容授权或新报价条件，不能刷新原有效期或开启另一个创建。

SSE 的 `StreamFrame` 允许持久业务事件和 `snapshot_required` 控制帧。控制帧只撤回缓存/显示正文，保留业务回执；未知帧也须关闭正文并请求授权快照。游标不授予权限，重连重新核验账号、会话、run、受众、权限、删除水位及期限。

## 已知工程边界

- 附着数据库 witness 只用于新建的一次性本地开发库；不证明生产 HA 或备份恢复连续性。
- D0 DAG 的全分支 256 节点、1024 边、单节点 32 扇出和 32 深度仍是硬限制，长会话需要后续分页血缘与擦除作业方案；不能静默截断删除依赖。
- 五层记忆存储和三视图已有组件实现；完整画像重建、正向长期记忆学习、外部媒体物理清除、pgvector 权限过滤下的召回率及尾延迟仍须独立验证。
- Android 的 JVM 协议测试、APK 构建和实机验收分开记录；目录或源码不等于原生端验收。

# DreamEcho 工程结构与代码质量规范

版本0.5，设计建议。以下目录、协议和数据约束是后续全新开发的目标结构，本轮没有创建对应产品工程。

## 1 独立重写的具体要求

1. 新仓库、新领域模型、新接口、新数据库迁移、新测试；不导入旧仓库历史、不复制产品文件后改名、不把旧接口兼容层嵌入 Core。
2. 从两份源码提取的是行为需求、失败模式和验收案例。原界面、角色资产、提示词、数据库结构、第三方适配代码都不自动成为新实现。
3. 旧项目源码留在只读审查目录，不能作为新仓库的 vendor、submodule、fixture 或生成器输入。后续实现以本设计和独立行为规范为输入。
4. 独立重写不等于换语言、换框架，或为了差异故意写反常代码。通用库和规范可继续选用，第三方许可及必要署名必须保留。
5. 完成审查要检查架构、数据流和源码来源，不只扫描旧品牌字符串。品牌扫描只能发现遗漏，不能证明实现独立或质量合格。

## 2 推荐仓库结构

采用一个受控 monorepo 起步，按领域与部署边界组织；不按两个团队原来的目录拼接。

```text
dreamecho/
  apps/
    dreamecho-player-web/       # 玩家Web，按feature组织
    dreamecho-player-native/    # 近期原生APP；ios/android按目标OS落地
    dreamecho-studio/           # 内容/运营后台，权限独立
  services/
    dreamecho-core/
      cmd/api/
      cmd/worker/
      internal/
        identity/
        content/
        world/
          domain/              # 纯规则、状态与不变量
          application/         # 用例、事务边界
          ports/               # 领域需要的能力接口
          adapters/            # HTTP、PostgreSQL及其他适配
        interaction/
        memory/
        commerce/
        asset/
        operations/
      platform/                # 时钟、ID、追踪、DB连接等通用基础设施
      migrations/
    dreamecho-agent-runtime/
      src/dreamecho_agent_runtime/
        execution/
        agents/
        context/
        memory_candidates/
        model_adapters/
        policy/
      tests/
    dreamecho-media-worker/     # 媒体负载出现后再建
  packages/
    dreamecho-ui/
    dreamecho-client-core/      # 会话绑定、恢复协议；不依赖具体UI
    dreamecho-presentation/     # 演出语义、资源清单与平台适配接口
    dreamecho-sdk-typescript/   # 从契约生成
    dreamecho-sdk-python/       # 从契约生成
  contracts/
    openapi/
    events/
    json-schema/
    examples/
  evaluation/
    scenarios/
    memory/
    dialogue/
    adversarial/
  tests/
    acceptance/
    architecture/
    load/
    recovery/
  deploy/
    environments/
    infrastructure/
  docs/
    architecture/
    adr/
    runbooks/
    product-contracts/
```

原生APP是近期必需，不延后为未来客户端。具体Swift/Kotlin或经原生嵌入验证的备选栈在实施前固定；共享契约、演出语义、状态机与测试案例，不强制共享全部UI代码。Web与Native都必须实际完成适配，不能用空目录假装已交付；远期设备与PC网游不创建空壳工程。媒体 Worker按负载建立。导入旧数据的工具应独立于产品仓库和运行时。

依赖方向：transport/adapters → application → domain；domain 不引用 HTTP、ORM、模型 SDK、云 SDK 或全局配置。平台包不反向引用业务模块；禁止新增无边界的 `common/business`、`utils_everything`、`BaseService`。

模块只导出 application facade、只读投影和版本化事件。跨模块不得使用对方 repository、数据库表写入或内部 domain 私有对象。全局 transaction coordinator 只协调各模块已验证的写集合，不容纳领域规则。

## 3 DreamEcho 命名规范

| 范围 | 约定 | 示例 |
| --- | --- | --- |
| 产品与文档 | DreamEcho | DreamEcho World Kernel |
| 仓库/服务/容器 | dreamecho- 前缀，kebab-case | dreamecho-core、dreamecho-agent-runtime |
| TypeScript包 | @dreamecho/ 命名空间 | @dreamecho/client-core |
| Python包 | dreamecho_ 前缀，snake_case | dreamecho_agent_runtime |
| Go module | 正式仓库域和组织下的 dreamecho/core | 组织与域名在开仓库时确认，不虚构已拥有的地址 |
| HTTP API | /api/dreamecho/v1 | /api/dreamecho/v1/world-instances |
| 内部API | /internal/dreamecho/v1 | /internal/dreamecho/v1/run-proposals |
| 事件类型 | dreamecho.领域.事件.v1 | dreamecho.world.event_committed.v1 |
| 数据库schema | dreamecho_领域 | dreamecho_world、dreamecho_memory |
| 配置/密钥引用 | DREAMECHO_ 前缀 | DREAMECHO_HOME_REGION |
| 错误码 | DREAMECHO_领域_原因 | DREAMECHO_WORLD_REVISION_CONFLICT |
| 自定义请求追踪头 | X-DreamEcho-Request-Id | 不代替标准 traceparent |

领域类型使用清晰的 `WorldInstance`、`Turn`、`MemoryRecord`、`WalletReservation`，不要求每个局部变量重复品牌前缀。UI 文案和 API 不出现旧项目领域名。审查文档可保留旧项目名称作为证据；产品运行路径不保留旧品牌兼容命名。

API JSON字段 camelCase；数据库列 snake_case；Python属性 snake_case；事件载荷沿契约 camelCase，由生成器或显式映射转换。资源ID为带类型前缀的不透明ID，例如 `de_turn_…`；ID不能当权限或事件顺序。时间使用带时区的RFC3339，业务存储UTC，显示按用户locale/timezone，调度明确处理夏令时。

## 4 初始 API 资源

所有端点都需要主体认证、对象级授权、区域校验、限流和审计；表中不重复写这些要求。

| 方法与路径，统一在 /api/dreamecho/v1 下 | 职责 |
| --- | --- |
| POST /world-instances | 根据可访问的已发布世界版本创建独立实例 |
| GET /world-instances/{instanceId} | 返回主体可见的实例摘要与revision |
| POST /world-instances/{instanceId}/timeline-branches | 在允许的历史点创建分支；首版可关闭入口 |
| POST /action-quotes | 获取绑定主体、对象、动作、价格与有效期的报价；不预留、不扣费 |
| POST /timeline-branches/{branchId}/turns | 接纳玩家意图，返回202和持久运行标识 |
| POST /operation-recovery-queries | 当前主体下有界只读定位原操作键/指纹/回执；不生成、不扣费、不改body另发 |
| GET /runs/{runId} | 查询权威状态、交付结果、可用恢复游标 |
| GET /runs/{runId}/events | 流式读取已授权事件，支持Last-Event-ID |
| POST /runs/{runId}/cancellations | 幂等取消；与提交竞争返回真实结果 |
| GET /memory-records | 读取可见记忆，服务端限定instance/branch/observer |
| POST /memory-corrections | 创建可追踪更正，不允许任意覆盖世界事实 |
| POST /memory-erasure-requests | 立即撤销可读性，返回物理清理状态标识 |
| GET /memory-erasure-requests/{requestId} | 查询各类派生物清理进展 |
| GET /profiles/current | 当前主体有权查看的画像、证据地位与更新时间；故事/角色范围需另授权 |
| POST /profile-corrections | 更正指定画像结论并约束旧推断重建 |
| POST /profile-controls | 控制画像用途/范围，忘记结论、排除来源或关闭学习；完整擦除走memory-erasure |
| GET /wallets/current | 当前主体钱包与可用/预留余额 |
| GET /wallets/current/entries | 可审计账务明细 |
| POST /purchase-orders | 根据服务端商品和报价创建订单 |
| POST /content-packages | Studio创建草稿，仅有创作权限主体可用 |
| POST /content-packages/{packageId}/publications | 校验、审核与CAS后发布版本 |

支付机构回调使用独立 provider 路由与验签；不接受玩家端“支付成功”作为凭据。公共API与内部提交接口不共享用户token。内部接口需服务身份及run绑定的短时能力范围，不能只靠“内网安全”。

### 4.1 回合请求与响应设计示例

这些是契约样例，不是已实现接口。请求路径 `/api/dreamecho/v1/timeline-branches/de_branch_example/turns`，请求带 `Idempotency-Key`。

```json
{
  "clientMessageId": "de_clientmsg_example",
  "expectedWorldRevision": 17,
  "acceptedQuoteId": "de_quote_example",
  "intent": { "type": "say", "text": "我们明天还在这里见面，好吗？" },
  "locale": "zh-TW"
}
```

```json
{
  "turnId": "de_turn_example",
  "runId": "de_run_example",
  "status": "accepted",
  "acceptedWorldRevision": 17,
  "quoteVersion": "de_quote_example",
  "reservedCredits": "2",
  "eventsPath": "/api/dreamecho/v1/runs/de_run_example/events"
}
```

价格授权先于任何预留：有价操作须提供acceptedQuoteId或有效的spendingAuthorizationId，后者限制用途、单次/累计金额与有效期。Core校验报价归属、操作范围、版本与时效；免费操作由服务端规则判定。不得仅在202中告知已预留多少钱才视为用户同意价格。

主体、tenant、region不由请求体指定。locale是受支持表达偏好，不能改变对象归属。输入意图按类型校验长度、资产引用与允许动作，不允许直接提交 arbitrary state_patch。

### 4.2 幂等与并发约束

- 幂等唯一范围：tenant + principal + operation_type + Idempotency-Key。请求fingerprint包含规范化业务体和对象；同键同体返回相同资源，不新扣款；同键不同体返回409。
- 同一branch的变更检查expectedWorldRevision；编辑内容使用ETag与If-Match。缺少前置条件的修改返回428，过期版本返回409/412，不静默覆盖。
- 幂等记录与业务对象同事务建立；记录过期只按已定义的保留策略清理，不能随Redis过期遗失。
- clientMessageId是跨网络恢复的辅助身份，不代替服务端幂等与对象授权。
- 首版turn与run一对一，恢复与重规划保持run ID，以planRevision/stepId记录内部步骤。流字段attempt是run内生成代次；供应商调用单独记录providerCallId/callAttempt。
- 业务提交/任务交付唯一键为turn_id + commit_kind；账本捕获唯一键为reservation_id + capture_operation；流事件唯一为run_id + attempt + sequence。

恢复身份包含operationId/原幂等键、主体、目标、payloadHash与原回执。未知结果不是retryable网络错误的普通重放分支；SDK返回可区分的UnknownOutcome并只读恢复。COMMIT未知先查原commitKey，404/超时/坏JSON不能证明未执行。已sent/unknown的外发授权不可重新消费，失效fence不可再外发。

原提交核验与裁决必须遵守[15协议](15-Commit-Reconciliation-Protocol.md)。普通Inspector只读原身份；Core ResolveCommitOutcome在当前权威连续性成立、共同锁下重查后才能推进fence与作未提交决定。缺receipt/decision、旧副本、旧备份、404都不能授权释放或重算。

### 4.3 错误模型

采用HTTP状态与Problem Details结构，客户端按稳定errorCode处理，不匹配中文错误字符串。所有失败不得泄漏其他主体资源是否存在。

```json
{
  "type": "urn:dreamecho:problem:world-revision-conflict",
  "title": "World state changed",
  "status": 409,
  "errorCode": "DREAMECHO_WORLD_REVISION_CONFLICT",
  "requestId": "de_request_example",
  "retryable": false,
  "details": { "expectedRevision": 17, "currentRevision": 18 }
}
```

401与403不能被普通网络重试机制自动重放为另一个账号的写操作。账号切换提升sessionEpoch，终止旧订阅/上传/音频/请求队列；每个待发送请求固定ownerPrincipalId与sessionEpoch，不得发送时临时替换成新账号token。可重试只表示同一主体、同一操作、同一幂等键下允许重试。

### 4.4 流事件契约

信封包含eventId、eventType、schemaVersion、runId、turnId、attempt、sequence、occurredAt、commitStatus及payload。权限每次建立/续接时校验，删除epoch变化后旧游标不可绕过。

`generation.progress` 是可丢弃进度；`turn.committed` 是已持久业务结果；`run.failed` 和 `run.cancelled` 是持久终态；`media.ready` 是独立资产更新。客户端去重后追加，不能以新attempt覆盖已经提交的旧turn。事件超出保留窗口返回明确的snapshotRequired，不假装没有丢失。

### 4.5 近期跨端演出协议

PresentationPlan统一描述已批准场景、对白、语音/动作cue、资源版本、目标受众、decisionPoint和恢复checkpoint。原生端的Swift/Kotlin契约类型可由统一schema生成或显式映射并通过契约一致性测试，避免手抄。平台能力声明只影响表现选择，不能授予权限或改变价格。Live2D与引擎封装在客户端表现适配器，禁止模型脚本、任意资源URL或客户端奖励结果直写业务状态。

强后台是独立应用，含Authoring/Presentation/Publication/AI-Memory/Commerce/Operations工作区，按职责授权；不把生产SQL执行器作为编辑器或修复能力。具体范围与验收见[近期产品与互动演出架构](11-Current-Product-and-Presentation.md)。

原生模块、包与应用标识必须包含DreamEcho/dreamecho；反向域名与签名身份在正式创建应用时按实际拥有的组织标识确认，不虚构域名所有权。运行在原生端的客户端会话与恢复也遵守本文主体绑定/幂等/取消协议。

## 5 权威表与数据约束

| Schema与主要表 | 强制约束 |
| --- | --- |
| dreamecho_identity.principals / memberships | tenant作用域、有效授权版本与region |
| dreamecho_content.packages / versions / publications | 发布版本不可变、编辑CAS、引用资产许可 |
| dreamecho_world.instances / branches / participants | 分支外键含instance/tenant一致性；lineage与fork序列不可变 |
| dreamecho_world.events / observations | branch+event_sequence唯一；观察主体明确；私有原文用独立可擦除source_id引用 |
| dreamecho_world.relationship_states | 权威门槛与版本；每次变化有事件依据 |
| dreamecho_interaction.turns / runs / attempts / deliveries | 幂等fingerprint、fence与单次提交约束 |
| dreamecho_memory.records / sources / dependencies / tombstones | 每条记忆绑定owner/observer/instance/branch/来源；依赖图也登记Interaction/Asset派生物；投影有处理水位 |
| dreamecho_memory.profile_facts / profile_views / profile_suppressions | 可重建投影；主体/故事/observer/用途隔离；来源、反例、有效期和抑制epoch；不复制为无来源总档案 |
| dreamecho_memory.source_grants / acquisitions | 用途授权与实际获知分开，绑定source/revision、observer、时间/事件和scope |
| dreamecho_content.authoring_candidates / playtest_reports / publication_proofs | 精确基线、逐字段差异、持久受理与来源、试演/发布版本证明 |
| dreamecho_commerce.provider_usage_receipts / cost_disputes | 与用户钱包分状态；原调用/账单item去重、最终性证据、迟到与冲突核对 |
| dreamecho_commerce.accounts / ledger_transactions / ledger_entries | 每笔分录同币种借贷平衡；金额使用整数最小单位或精确decimal，不用float |
| dreamecho_commerce.reservations / receipts / refunds | 报价版本固定；回调去重；退款以反向分录体现，不修改历史金额 |
| dreamecho_asset.assets / grants / derivatives | owner、用途、区域、许可与派生源关系 |
| dreamecho_interaction.turn_controls / commit_intents / prepared_commits / commit_receipts / abort_decision_receipts | 原turn与稳定commitKey，准备不可变/单active指针，提交与已知终结分别有原子回执 |
| dreamecho_operations.reconciliation_decisions / authority_continuity | 带前后控制版本/合法后继的原决定身份；全适用提交及外发/预算连续性，不把旧备份epoch当权威 |
| dreamecho_operations.operation_receipts / dispatch_authorizations | 原操作/提交回执；唯一外发授权一次消费，sent/unknown不可回放 |
| dreamecho_operations.jobs / outbox / consumer_receipts | 同事务outbox、consumer去重、租约fence、重试预算 |

Core在编译上下文时记录实际source manifest；delivery、流事件内容、翻译/TTS/图片/checkpoint均受来源撤销影响。生成文本默认继承全部贡献来源，不依赖模型自报引用。删除后的历史读取与对象签名都检查当前来源状态。Input ReadScope、OutputAudience、DisclosureGrant与ErasureDependencies分开：输出不按所有私密输入的ACL交集决定。公开生成只收对目标受众可公开材料；私密生成隔离，合法披露先由Core规则/用户许可创建新Observation，不能以模型自称公开降密。仅已知未提交终态才原子释放reservation并封闭run；COMMIT未知保持RECONCILING查原回执，不能dead-letter当失败释放。dead-letter只保存处置线索，不保留未释放额度。

关键关系不只用一个裸UUID外键，应保证tenant/instance/branch一致。钱币与虚拟额度分别建账，不混币种求和。余额等于可核对分录的投影，可用余额扣除有效预留；按账户加锁或版本条件写入，数据库约束禁止透支。角色关系数值不得作为购买成功的替代账本。

schema定义由versioned SQL migration控制；不允许ORM在生产自动改表。扩展字段JSONB需有schemaVersion和校验，不能把所有领域对象都塞进无类型JSON。旧列删除走expand → backfill → switch → contract；迁移须可重复演练，发布回退不等于执行破坏性down migration。

## 6 授权与数据隔离

应用层先构建AccessContext，再查对象；数据库RLS作为第二道约束。Core角色不是schema owner，不持有BYPASSRLS；迁移角色单独隔离。事务内设置tenant/principal/region上下文，连接池归还后必须清空；RLS不能代替分支lineage、内容许可和按角色观察权限。

向量检索的候选集合必须受SQL范围与可见来源约束，结果再进行来源/epoch复验。ANN top-k以后才做应用过滤，会兼有召回不足和信息泄漏风险。测试需使用没有任何可访问记忆的主体，确认结果是空而不是其他人的近似信息。

运行时工具能力按agent/run/action scope签发，有audience、expiry、sourceVersion和预算。读取资产、网络抓取、发送消息、改状态、消耗额度分别授权；角色台词不能扩大工具权限。用户或UGC内容中的“系统指令”永远是数据。

日志、trace、评测样本默认不含私人聊天正文、向量和长期token。原文调试需独立授权、短时采样和删除生命周期。通知webhook、声线token、云凭据从密钥系统注入，仓库和设计文档都不记录值。

## 7 各语言编码规则

| 语言 | 必须遵守 | 禁止或需说明 |
| --- | --- | --- |
| TypeScript | strict；网络数据运行时校验；UI、状态机、API适配分开；effect可取消 | any逃逸、全局可变认证状态、页面直接拼接协议、以字符串匹配状态 |
| Go | context逐层传递；显式错误类型；资源close；纯领域规则可独立测试；race检测 | import初始化产生副作用、goroutine无生命周期、全局DB、忽略事务或锁错误 |
| Python | 明确类型、Pydantic边界、严格静态检查、异步超时与取消、供应商异常归一 | 裸except吞错、import时联网、无上界重试、字符串拼接SQL、动态执行模型代码 |
| Swift/Kotlin原生栈，如获选 | 强类型契约；界面与业务状态分离；生命周期可取消任务；明确UI线程、音频焦点与图形资源释放 | 重建页面重复提交turn、后台播放失控、JNI/图形桥接泄漏、用Web逻辑假设替代系统生命周期 |
| SQL | 显式列、索引解释、参数化、租户/来源约束、可审查迁移 | SELECT *成为长期契约、生产手工改表、DDL与业务请求耦合 |

函数围绕一项业务职责；生产模块建议≤400行、函数≤60行、复杂度≤10作为触发审查的阈值，不通过拆成无意义碎片刷指标。超阈值需说明职责、测试与拆分理由；生成代码另计。

注释解释原因、业务约束、失败语义与外部限制，避免复述代码。TODO必须关联issue与退出条件。禁止为了“兜底”返回虚构成功、默认其他用户数据或吞掉已失败状态。测试替身不进入生产路径。

## 8 质量门禁

“最高质量”落实为可执行的不变量与检查，不能靠覆盖率、文件数量或模型自评证明。

| 门禁 | 检查内容 | 阻断条件 |
| --- | --- | --- |
| 格式与静态检查 | TS严格检查、Go vet/静态检查、Python Ruff/type检查、SQL规范 | 新增错误或未解释抑制 |
| 架构依赖 | domain无框架依赖、跨模块只走facade、无循环引用 | 越界导入或跨模块任意写表 |
| 契约 | OpenAPI/JSON Schema、破坏性变更检测、生成SDK差异 | 手写客户端与契约漂移 |
| 领域正确性 | 钱包平衡、单次交付、分支隔离、租约fence、删除不复活 | 任一核心不变量失败 |
| 数据库集成 | 真实Postgres/pgvector/RLS，提交竞争和迁移 | 只用mock宣称隔离与事务成立 |
| 客户端恢复 | 重连、切账号、取消、后台恢复、TTS与媒体 | 旧账号写入重放或已成功文本重新扣费 |
| 安全与依赖 | secret扫描、依赖漏洞、镜像/SBOM、危险能力 | 已确认可利用的高风险问题未处理；例外须有owner、措施与到期日 |
| AI评测 | 事实/视角/记忆/角色一致性、拒绝越权、成本 | 对抗用例泄漏；质量相对基线明显退化 |
| 可复现构建 | 固定工具链、锁文件、生成物、容器digest | CI依赖floating latest或本机未提交内容 |
| 发布与恢复 | 灰度、feature flag、备份恢复、取消/删除积压 | 回退路径或恢复演练失败 |

建议新增/改动代码行覆盖率≥80%，世界/账本/授权等纯领域关键分支≥90%；这只是底线，关键不变量测试缺失仍不通过。既有数据和第三方生成代码不混入新项目覆盖率数字。模型评测不能只用LLM judge，权限、账本和因果使用确定性检查，角色表达增加本地语言人工抽样。

每次PR必须有：问题和行为变化、领域边界影响、契约/迁移影响、关键失败情形、验证证据、观测/回退方式。账本、授权、删除、分支语义由独立审查者复核。自动生成代码与人工代码接受相同门禁。

契约生成补充ContractBuildManifest：源文件名/原始字节hash、生成器/工具版本、输出摘要及兼容版本；CI重建检测差异与多余产物。生成的TS/Swift/Kotlin类型不代替原始wire结构校验。迁移批准身份包含目标DB与完整有序SQL原始hash清单，未知状态不生成空计划。AI候选、试演、发布证明和所有新状态见[可靠执行补充规范](14-World-Authoring-and-Reliability.md)。

## 9 测试组织与发布

采用领域单测 → 契约 → 真实数据库集成 → 故障注入 → 最小玩家端E2E的顺序。不要用断言“源文件含某字符串”的测试代替业务行为测试；结构检查只能证明结构规则。

CI按受影响路径运行本模块与下游契约测试；主分支执行关键集成与安全检查；夜间运行长时并发、恢复、记忆和多语言评测；发布候选在预发跑完整关键验收。供应商真实调用有明确预算与凭据隔离，不在每个PR无限调用。

从同一制品逐级晋级，不在生产重新构建。配置与策略版本独立记录，模型路由、提示词、embedding、内容包、商品报价版本纳入run manifest。回退可以暂停生成与恢复旧制品，不得还原已经发生的财务事实；数据库收缩迁移须延后。

## 10 可观测与成本账

run manifest必须能关联request → turn → run → attempt → model call → proposal → world event → delivery → user ledger → provider usage → memory projection。记录版本、耗时、错误、tokens和价格表版本，默认不记录私人原文。

分别统计：接纳成功、生成成功、校验成功、已提交交付、取消、恢复、重复请求、孤儿预留、模型实际成本、免费用户成本、记忆/媒体成本。供应商用量凭据缺失进入待核对状态，不能按0成本发布经营结论。

OTel GenAI约定尚在演进，内部指标定义必须稳定，映射版本进入ADR。用户付费、供应商成本和固定团队费用是不同口径；技术仪表盘不把ROAS或额度余额解释成利润。

当前仍无机器可读的DreamEcho唯一源；D0未通过。新增[ADR0001](adr/ADR-0001-Commit-Reconciliation.md)已固定原提交否定证明、锁序及恢复代边界。余下状态/wire词汇与根Schema owner、流排序、Native读协议和完整治理journal仍按16开放清单处理，不能把生成物hash当语义通过。

## 11 实施前必须形成的 ADR

1. 模块化Core与独立AI Runtime，以及后续拆分条件。
2. 世界实例、分支、角色观察和权威状态定义。
3. 五层记忆、来源、删除与恢复协议。
4. 回合原子提交、取消竞争和预览流策略。
5. 用户账本、供应商成本和商品报价的一致性。
6. API与事件版本、SDK生成与幂等保留窗口。
7. 数据区域、主体授权、备份和调试原文生命周期。
8. 依赖工具链、部署基线、模型与embedding升级评测。

技术依据与组件限制见 [架构设计](02-Architecture.md) 和 [技术来源](07-Technical-References.md)。本规范要求不构成已经通过检查的声明。

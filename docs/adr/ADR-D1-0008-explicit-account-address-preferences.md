# ADR-D1-0008：明确账号称呼、原命令恢复与来源退休

状态：本片实现及定向验证完成，等待所有写入者冻结后的最终统一门禁。延续检查点 `97e0b7d65b7830625ef5bfaaa11e4d554a6c0fe6`；冻结设计原件及 `0001..0021` 迁移保持原字节。本 ADR 不代表渐进画像或 59 项完整产品验收通过。

## 范围与唯一事实

当前 PLAYER 只能明确设置、更正和查看自己账号的 `address`，以及读取准确原命令回执和本人来源。用途固定 `profile_personalization`、受众固定 `principal_only`；仅用于账号界面称呼，不进入角色、导演、故事 persona、报价、世界规则或自动画像。它是用户明确提供的称呼，不是经外部验证的真实姓名。

`0022` 继续使用 `account_sources.private_body` 和 `account_preference_facts.text_value`，新增的 residency/head/command 只保存定位、事件和不可变回执元数据，不建立另一份姓名 value 真相。更正同事务清空旧来源和旧事实两处正文、写原抑制 journal、插入新来源/事实/事件并推进 head。READY 账户的未跟踪旧 primitive、旧投影和来源不能提交；无完整证明的历史数据明确返回未迁移，不伪造旧时间、回执或空视图。

仅当真实账户无偏好事件，或已有治理严格为零且无 source/fact/suppression/journal/view 时，才返回 `not_initialized` 和真实数据库读取 cutoff。已证明空治理可完成首次设置；任意旧事实、缺证明、多区域历史冲突保持 `UNPROVEN_METADATA`。本人最小 residency 目录只用于拒绝跨区域假空，业务正文及回执仍受完整 tenant/principal/region RLS。

## 准确协议与事务

入口为 GET `profiles/current`、POST `explicit-preference-settings`、`profile-corrections`、`explicit-preference-command-read-queries` 和 `explicit-preference-source-read-queries`，均在 `/api/dreamecho/v1/` 下。operation 类型分别为 `profile.preference.set` / `profile.correct`，target 固定 `current-user-preferences`。原 operationId 与 tenant/principal/operationType/key 唯一；唯一范围不含 region，切区域不能重新借原键写入。

原成功 key/fingerprint 先核验，再比较当前 profile revision；原键换输入是幂等冲突，新键陈旧 revision 是独立版本冲突。身份、账号 authority、owner/key 屏障与账户治理/head 按顺序锁定，锁等待后及回调结束前重新核验当前 PLAYER 与 authority。COMMIT 未知不返回内存中的成功或私有正文，只允许原身份只读恢复。`not_located` 永不证明未提交；最新称呼相同也不能解锁另一笔写入。

姓名为 1..80 个 Unicode scalar、最多 320 UTF-8 字节；拒绝非法 UTF-8、孤立代理、C0/DEL 和精确 Unicode White_Space 全空白串，不 trim、不归一化。来源 hash 为原文本 UTF-8 的 SHA-256。请求 fingerprint 分别为 JCS `{kind:"dreamecho.profile.explicit_preference.set.v1",request}` 和 `{kind:"dreamecho.profile.explicit_preference.correct.v1",request}` 的 SHA-256；metadata-only 回执无姓名正文。

每个 address.v1 命令确实新增一个来源并固化一个账号事件：profileRevision/sourceSequence/scopeRevision/sourceEpoch 为 N；每次覆盖真实红删并抑制前一源，deletionEpoch/suppressionEpoch 为 N−1；本片无用途或权限变更，另两计数为 0。当前视图水位为该持久事件时间，等于事实 recordedAt；来源与事实 revision 均为 1。这些窄关系不冒充未来所有画像事件的通用规律。

## 隐私与权限边界

所有新表 ENABLE/FORCE RLS。约束函数由既有 NOLOGIN/NOBYPASSRLS owner 运行，只做同 context 检查及最小空态标记维护，固定 `pg_catalog`、全限定表名，不返回正文，Core/Runtime/discovery 无直接执行或任意挂载权。Core 只能额外看到本账户 ERASED 且正文为 NULL 的来源元数据，BLOCKED/旧正文不因此开放；原来源端点对非当前、抑制、擦除、错 ref、外账号和区域均返回相同 unavailable。

来源退休不按内容 hash：用户可明确新建同称呼 Source B，不能被旧 Source A 的退休误伤。任意错误 ref 的 unavailable 不能证明真实当前来源已退休；只有准确当前来源的拒绝证明或本人原回执中的 supersedes 才能退休其不可变身份。元数据回执持续可核验，不替代当前正文。

Web/Native 保留不含正文的身份见证、原请求元数据与 value hash。正文隐藏后仍拒绝同 revision 换 fact/source、跨 revision 换 profile/tenant；原 frame 不长期保存已退休姓名。读写准入、异步指纹及迟到应答绑定原会话和 epoch。来源读取错误隐藏对应服务器正文，保留独立本地草稿与会话；错误不自动成为永久 tombstone，复制的无关来源失败不清除当前合法来源。401 清理旧凭据资源，403 不冒充会话失效。

候选浏览器检查中的 18 项场景曾通过，后续实际页面操作仍发现版本冲突后缓存旧称呼继续显示。这不构成当前来源仍有效的证明。修复后，仅准确 `DREAMECHO_PROFILE_REVISION_CONFLICT` + `profile_revision_conflict` 触发对应旧 frame 正文隐藏；403 写入拒绝隐藏当前服务器私有正文。外发后结果 UNKNOWN 也可能意味着旧来源已被更正，因此隐藏该 frame 捕获的旧正文。409/UNKNOWN 的迟到结果不能清除已独立刷新出的新来源；所有路径保留会话、独立本地草稿、无正文见证和原操作引用，不生成永久退休证明。UNKNOWN 仍只能原命令查询，`not_located` 不解锁新写。

## 实证与门禁

Memory 定向新增 14 个真实 PostgreSQL 顶层场景；最终模块回归 `core/20261031T004717_1f1e5f8d` 为 40 顶层/37 子用例/0 skip。覆盖 20 同键并发、双设备 CAS、原键跨后续版本恢复、双正文红删、同名新来源、区域/角色/函数权限、孤立与伪造 SQL、旧 primitive/投影阻断、真实锁等待读取消，以及真实 `0021→0022` 历史 active/erased/空/多区域升级。历史 erased 存储夹具使用 owned 临时数据库管理员与真实触发器构造，不声称旧 Core 端点已支持该操作。

Root 的 12 项 HTTP 顶层/11 子用例在 `core/20261031T005803_97986a12` 定向通过。独立 scope 审计先实红：persona/character 或故事 query 曾返回账号正文；修复后非空不支持 scope 在已鉴权事务中拒绝。另一次独立红例发现显式空 optional query 被当缺省；修复后按“是否 supplied”执行 Schema 验证，空 scope 为 400。相同规则另验证 optional 空 header、仍保留 required If-Match 的 428 及 Schema 真允许空值的语义。

账号命令未知提交实验使用真实 SQL/COMMIT 后移除本地知识的包装器，不是本片真实 TCP 丢包。客户端原 frame 残留正文、丢失元数据见证和来源 403 后旧正文仍显示均先由生产 controller 的 Node 探针复现，再修复重跑通过；这些是状态机组件证据，不是数据库或设备物理擦除。

Web 初次实际 JUnit 为 185 个成功叶、0 failure/skip，CLI 的 194 项包含 9 个父 suite。补齐上述错误路径后，`work/d1-profile-conflict-final.junit.xml` 实际解析为 191 个成功叶、0 failure/skip，CLI 201 项含 10 个父 suite；不能混用两种计数。新增账号组件累计 47 个实际叶（初次 41 + 本次 6），本次 UNKNOWN 两条必须使用真实子级名，不能借父 suite 记执行。真实形状 XML fixture 只验证关联工具；缺失或跨文件同名仍使门禁失败。94 个 Core mandatory（原 68 + Memory 14 + HTTP 12）仍为 `dreamecho_core_check.py` 的唯一 inventory，本次只增客户端映射，不改变该库存；targeted runner 仍只报告本次实际组件范围。Native 错误路径回归和最后统一源码证据由新一轮正式报告记录，不沿用旧编译计数。

Native 协议真实 HTTP 的两次账号命令与两回合故事已在同一夹具执行。`profile-story-isolation/20261031T010422_c5f6e856` 记录账号 revision 2、两个演出 manifest、两个账号 source、四次交叉来源检查均 0、两次世界 capture 且 held=0。此证据不替代完整隐私、画像质量、原生设备、备份或媒体擦除验收。

A15/A18/A24、U01/U03/U07/U08/U09 仅增补相应组件；U03 不包含下一 AI 回合消费偏好，U07 不包含完整 DAG/历史媒体/备份/设备擦除。自动学习、私聊、其他画像视图、其他 facet、运营检索和完整画像生命周期继续未实现。全部 59 项完整 `runtimeStatus` 仍为 `NOT_RUN`，最终源码一致性由新一轮统一门禁记录。

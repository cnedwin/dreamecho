# ADR-D1-0006：私有作者快照、原提交恢复与不可逆正文擦除

状态：已实现并完成定向组件验证，等待本轮完整集成门禁。延续 `fd6da2356e3f56c27927c6fa18ba27fdea2e0222` 检查点，新增 `0020_private_content_drafts.sql` 与机器契约；冻结设计原件和 `0001` 至 `0019` 迁移保持原字节。本 ADR 记录本轮决策，不宣称完整 Studio 或 59 组产品验收通过。

## 第一片是私有不可变快照

AUTHOR 将完整 `ContentDefinition` 与 locale 保存为新的私有内容快照。成功结果固定 `revision: 1`、`status: draft`；packageId、draftId、contentHash、ETag、locale 和原提交身份随后保持稳定。Studio 按钮为 **Save new draft snapshot**，再次明确保存是另一份快照，不覆盖原包。

本片只有三个业务入口：

| 接口 | 结果与权限 |
| --- | --- |
| POST `/api/dreamecho/v1/content-packages` | 当前 AUTHOR 创建；必带原 Idempotency-Key；精确重放返回原 201 快照，原正文已擦除则返回有类型的 410 提交证明 |
| GET `/api/dreamecho/v1/content-packages/{packageId}` | 当前 AUTHOR 读取自己包的 available / erased 快照；外部主体与不存在的包均不暴露存在性 |
| POST `/api/dreamecho/v1/content-package-creation-read-queries` | 当前 AUTHOR 按原 key 与 requestFingerprint 只读核验原回执；不分配业务身份或重新保存 |

没有列表、PUT/PATCH、If-Match 编辑、候选采用、试演、审核、发布、公开删除界面或导出。ETag 固定表示准确快照身份，不能据此声称 CAS 编辑已经实现。Studio 的演出 cues 仍是独立本地排练，不在本片保存体内。

## 原 operation 是唯一业务提交身份

Go Core 产生服务端 operationId、packageId、draftId；成功提交以原 operationId 为唯一业务提交键。数据库同时约束账户作用域内 `package.create + Idempotency-Key` 唯一。原 key 同 fingerprint 始终关联原 operation 与快照；同 key 不同 fingerprint 返回 409，不产生替代包或回执。

账户作用域为服务端已验证的 tenant、principal、region，正文不能指定 owner、租户、驻留区、session epoch 或授权版本。内容没有虚构的 branch、turn、run 或钱包记录。原 `sessionEpoch` 与 `authorizationVersion` 作为提交元数据固定，不保存 JWT，也不把历史身份元数据转成新的执行能力。

包元数据、快照元数据和原创建回执同事务落库。复合外键、延迟闭环约束与不可变规则核对 package/draft/revision/hash/ETag/locale/operation 身份，缺少原回执的快照不能单独提交。原回执不携带正文，读取不能用最新包替换原提交结果。

通用 `OperationRecovered.receipt` 目前是 `RunResult`，不能表达内容创建。专用创建读取契约解决本片恢复，内容不塞入回合结果；通用跨业务恢复类型仍需后续单独设计。

## 准确字节、哈希与预算

所有业务 JSON 先执行严格 Schema、重复 key 与 RFC8785/JCS 校验。数组顺序与作者字符串原样参与规范化；不截断、不静默删除引用、不补写其他人的内容。

- `contentHash = sha256(JCS(definition))`，以 `sha256:` 加 64 位小写十六进制表示。locale 不属于 ContentDefinition，故进入请求指纹和 ETag。
- `requestFingerprint = sha256(JCS({kind: "dreamecho.content.package.create.v1", request: {definition, locale}}))`。Idempotency-Key 形成独立唯一范围，不代替业务指纹。
- ETag 为双引号包裹的 `de-draft-` 加 base64url 无 padding 摘要。摘要输入为 JCS `{kind: "dreamecho.content.draft_etag.v1", packageId, draftId, revision, contentHash, locale}`；输入不包含 ETag 自身。
- 原始 UTF-8 请求最多 1,048,576 字节；规范化定义最多 983,040 字节；每个规范化 HTTP 响应最多 1,048,576 字节。三个预算分别核验，超预算整包拒绝。

创建事务在提交前预检原 201、GET 快照与原回执读取三个响应封装，使一个合法持久快照可以通过所有读取入口交付。JSON 使用真实序列化和规范化，不用字符串拼接嵌入作者内容；HTTP ETag、正文和原回执元数据必须一致。预算拒绝使用有类型的原因与 limitBytes，不在错误中回显正文。

来源、资产、初始知识引用均须为空；avatarAsset、background 与带运行状态的 decisionPoints 在本片拒绝。空来源和资产 manifest 的六项 governanceRevision 为零，分别核验 JCS `{sources: [], governanceRevision}` 与 `{assets: [], governanceRevision}` 的摘要，排除各自 hash 字段。正确的空 seal 证明静态内容完整性，不产生来源 grant、角色获知或资产许可。

`approvedFallbackSemanticIdentity` 在草稿中只是作者声明：验证 Hash 形状并原样保存，不把它同运行时批准绑定，也不生成 CompatibilityAdmission。保存其他合法声明哈希不会发布版本、启动模型或取得媒体权限。将来接入来源与资产须经过独立可信授权和完整删除血缘。

## 正文可擦除，元数据和原回执稳定

`0020` 建立四张账户级强制 RLS 表：

| 表 | 保存的事实 |
| --- | --- |
| private_definition_bodies | 同 owner/contentHash 只有一份规范化私有正文；ACTIVE → ERASED 时清为 NULL |
| private_draft_snapshots | 不可变快照元数据；引用准确内容哈希，不复制正文 |
| package_creation_receipts | 不可变原 operation、原 key/fingerprint 与快照元数据 |
| draft_suppressions | append-only 的 owner/contentHash 擦除标记与原擦除时间 |

擦除一个包先定位准确 contentHash，再写抑制标记并红删唯一正文行。标记与正文转换在同一事务内；metadata/hash/ETag/原回执不改，ERASED 不能恢复 ACTIVE，标记不能删除或回退。所有同账户同 hash 的 package 和 locale 通过同一个正文与标记立即失去可读正文。

这是 **O(1) 正文写扇出**：擦除不遍历、重写或计数所有快照副本，目标正文行数与副本数无关；它不声称数据库索引查找、存储或网络耗时为常量。owner 内容写屏障序列化擦除和新 key 引用，避免竞态重建旧正文。

读取与恢复同时检查 suppression 与正文状态。available 返回原包与 locale；erased 返回 metadata、erasedAt，不能带 definition。原 key 精确重放在擦除后返回 `410 ContentPackageCreationErased`，保留原提交回执；新 key 换 package 或 locale 复用被抑制 hash 返回 422 `DREAMECHO_CONTENT_SUPPRESSED`，不得借用另一笔回执。

数据库新表显式 ENABLE/FORCE RLS，并分别限制 SELECT/INSERT 与仅正文擦除列的 UPDATE。Runtime 和 discovery 无这些表的读写权。内部擦除 primitive 由可信 Core 事务调用，本片没有对外删除入口。

## 当前授权、锁序与未知结果

三个入口显式要求 AUTHOR。当前有效 PLAYER-only 会话得到 403，保留会话与本地编辑；失效凭据、退出后的旧 epoch 或旧授权版本得到 401；数据库故障保留服务不可用语义。AUTHOR-only 凭据可完成内容路径，不能因开发入口存在就获得 PLAYER 的钱包或世界权限。

创建写锁顺序为：当前账户身份 SHARE → 同账户 authority SHARE → 内容 owner/key 屏障 → 内容正文、快照与原回执。锁等待后重入同一主体身份与同一账户权威证明；序列化完成、事务回调结束前再次核验。共享锁能阻止并发修改，却不能阻止有效期随墙钟到期，故不能用等待前的证明替代后验。此规则已由真实内容锁等待跨越 authority 过期的红绿场景验证。

只读 metadata 查询在不存在原回执时不持有内容共享屏障，避免两个“先读取缺失、再创建”事务同时升级共享锁造成死锁。读取已存在正文时保留内容读屏障和抑制检查；事务内的身份复验重入已持有的相同主体，不倒置为另一个主体的新身份锁。

本地 COMMIT 应答或知识未知返回 503 `DREAMECHO_OPERATION_UNKNOWN_OUTCOME`，不把已组装的内存响应当成成功。后续仅按原 key/fingerprint 只读查原回执。`not_located` 固定 `resultIsNoncommitProof: false`；404、坏 JSON、超时和未确认的读取事务都不能授权重新保存。读取仍须通过当前 owner/角色与原账户连续性检查，无法核验时保持未决。

Studio 分开跟踪提交知识与正文可用性。其他 package 的同 hash 擦除足以退休正文、缓存和迟到 available 响应，**不能证明当前 UNKNOWN 请求已经提交**。只有准确绑定原 key/fingerprint 的原回执才能关闭该未决状态。迟到 201 的正文不能复活已退休 hash；当前请求继续可用原键只读恢复，不能永久卡在 saving，也不能换成另一包的身份。切换会话清理旧正文、回调和请求引用，旧凭据请求不携带新账号凭据重放。

## 独立的本地 AUTHOR Host

显式开发模式下，Studio 使用独立回环端口、独立 principal/membership 和 AUTHOR-only token；PLAYER 不追加 AUTHOR。两个固定账户、原 expiry、数据库名称/OID、postmaster 启动身份、nonce 和 discovery service 都绑定到单次 bootstrap 标记。

fresh 只初始化缺失账户；resume 只核验原账户、当前授权版本、membership、原 expiry 与原 authority，不补角色、不续期、不重置标记。AUTHOR 初始化不建钱包、世界、回合或模型任务。启动在全部监听器绑定后才开始服务；部分绑定失败关闭已拥有的监听器。

静态 Host 检查准确 Host、Origin、回环来源与 Fetch-Site，使用 no-store、nonce CSP 和受限静态目录；两个 workspace 使用各自 bootstrap global。bootstrap 不代替 Core 当前数据库授权。这仍是显式本地开发夹具，不构成生产身份、互联网部署或设备安全验收。

## 本轮证据与验收边界

定向真实 PostgreSQL 证据覆盖同 key 20 并发、原指纹冲突、共享正文与跨 locale 擦除、新 key 抑制、正文不可复活、元数据不可改、缺回执整笔回滚、非 owner RLS、池作用域复用、Runtime/discovery 无读权，以及擦除/创建锁竞态和缺失回执读取的锁升级回归。HTTP 证据覆盖 AUTHOR-only 三入口、PLAYER-only 403、跨 owner 不泄漏、201/GET/原读取、擦除后的 410/422 与 authority 被动过期。

内容未知提交 HTTP 场景使用真实 SQL 与实际 COMMIT，再由故障包装器移除本地提交知识；它不伪造数据库行，也不重放业务回调。它证明本片应用恢复语义，**不是内容路径的真实 TCP COMMIT 丢包实验**；已有平台层真实网络故障证据继续单独记录。Node 的合成合法响应只验证客户端状态机和协议绑定，不冒充真实数据库或浏览器验收。

最终统一门禁须在所有写入者冻结并重新生成 ContractBuildManifest 后运行，验证本轮完整源码/契约/迁移的前后库存一致；定向通过不替代该门禁。证据只补充 A18/A24 等条目的组件条件；A23 的持续编辑 CAS、A22 的发布切换、L05 候选采用、L06 精确试演审批仍未由本片完成。59 项完整运行状态、备份恢复、媒体/导出副本、设备物理擦除和完整内容生命周期治理按原矩阵另验。

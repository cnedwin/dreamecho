# ADR-D1-0007：私有内容版本、CAS 编辑与原更新恢复

状态：已实现并完成定向组件验证，等待本轮源码冻结后的统一门禁。延续 `f35a7c35ac3e6a22ba0f11fcc208ac3d38ed519d` 检查点。新增 `0021_private_content_revisions.sql`；冻结设计原件及 `0001` 至 `0020` 迁移保持原字节。ADR-D1-0006 的原创建身份、revision-1 快照、正文抑制与授权规则继续有效。本 ADR 不宣称完整 Studio 或 59 项产品验收通过。

## 版本不可变，当前 head 单独推进

私有 package 保持原 packageId 和 draftId；每次成功更新产生新的不可变版本与原更新回执，当前 head 只指向最后成功提交的版本。初始版本固定为 1，更新固定推进一位；最大版本为 JavaScript 安全整数 `9007199254740991`。达到上限返回 409 `DREAMECHO_CONTENT_REVISION_EXHAUSTED`，不循环、不重置、不复用原版本。

`0021` 增加三张账户作用域的 ENABLE/FORCE RLS 表：

| 表 | 事实与可变性 |
| --- | --- |
| draft_revisions | 不可变 package/draft/revision/hash/ETag/locale、原 operation 和时间 |
| draft_heads | 单一当前版本指针；只允许同 package/draft 的连续版本推进 |
| draft_update_receipts | 不可变原 operation、key/fingerprint、准确 previousMetadata 和结果 metadata |

正文仍使用 `0020` 的 owner/contentHash 唯一正文与永久 suppression，不复制到版本目录或回执。复合外键、延迟闭环约束和不可变触发器校验 head、前驱、版本及原回执；缺回执、孤立版本、伪造前驱和跳跃 head 不能提交。数据库根据准确元数据独立重算强 ETag，不能用格式正确但内容错误的 tag，同时伪造目录、回执和 head 绕过校验。

新创建在同事务注册版本 1 与 head。升级已有 `0020` 数据只回填元数据和原创建 operation；原创建时间、正文状态、回执、擦除标记保持不变。临时只读迁移策略在同一迁移中移除；在后续 ALTER 前只刷新明确命名的 head 外键，避免待决延迟触发器阻止迁移。Runtime 和 discovery 不获得内容表读写权。

## 四个新增 AUTHOR 入口

| 接口 | 结果 |
| --- | --- |
| GET `/api/dreamecho/v1/content-packages/{packageId}/draft` | 当前 head 的 metadata、headOperationId 和 available / erased snapshot |
| PUT 同一路径 | 完整 definition 与 locale；必带单一 Idempotency-Key 和原强 If-Match；返回准确原更新 receipt 与 snapshot |
| POST `/api/dreamecho/v1/content-draft-revision-read-queries` | 按 packageId 与正整数 revision 读取准确历史版本 |
| POST `/api/dreamecho/v1/content-draft-update-read-queries` | 按 packageId、原 key/fingerprint 只读核验准确原更新 |

原 POST 创建、GET revision-1 快照与原创建读取接口不改语义。更新后的 head、历史版本和原创建回执分别读取；旧创建回执永远不能变成最新版本。snapshot 的 `available` 分支含准确版本 metadata 和 definition；`erased` 分支只含 metadata 与 erasedAt。

四个 operation 明确要求当前 AUTHOR。有效 PLAYER-only 会话返回 403，保留客户端会话；失效凭据、旧 epoch、旧授权版本或已到期身份返回 401。跨 owner 的包读取/更新与不存在的包同为 404；跨 owner 的原更新查询返回 `not_located`，不泄漏原回执。数据库故障与无法证明账户权威仍保留服务不可用语义。

## 原键先核验，再比较当前 head

原 `operationId` 是一次更新的唯一业务提交键；同账户 `package.update + Idempotency-Key` 唯一。服务端验证并冻结 packageId、完整原 If-Match、definition、locale、原 key/fingerprint，分配 operationId 一次。先按原 key 核验成功回执，再检查新的 CAS 前提：

- 同 key、同目标和同 fingerprint 成功重放，始终返回原结果版本，即使 head 已推进多次；它不改 head，也不以最新版本替代原回执。
- 同 key 改目标、正文、locale 或 If-Match 返回 409，不能当成新更新。
- 新 key 缺 If-Match 或 key 返回 428；弱 tag、星号、非法 tag 或重复写入头返回 400。存在但与当前 head 不同的强 tag 返回 412 `DREAMECHO_CONTENT_ETAG_CONFLICT`。
- 同 key 的并发保存只形成一个版本；不同 key 同时竞争相同 head，只有一个可以推进，其余返回 412。

精确原更新读取另有存在性边界：同 owner 的原 key 指向另一 package 时返回 `not_located`、`resultIsNoncommitProof: false`；同 package 的错误 fingerprint 仍返回 409。Store 使用可识别的 target-mismatch 错误，只有只读入口将该错误映射为未定位；PUT 继续保持 409。此前混用冲突语义的 P1 已通过真实 PostgreSQL/HTTP 红绿回归修正。

重复 If-Match/Idempotency-Key 不能被取第一个值或归类为“缺少头”。另一项 P1 回归确认两个重复头均返回 400 `DREAMECHO_REQUEST_INVALID`；真正缺失仍为 428。

## 精确指纹、ETag 与硬预算

沿用严格 Schema、重复 JSON key 拒绝、RFC8785/JCS 和空来源/资产治理规则。更新请求指纹为：

```text
sha256(JCS({kind:"dreamecho.content.package.update.v1",packageId,
            ifMatch:<完整原强 ETag>,request:{definition,locale}}))
```

`contentHash = sha256(JCS(definition))`。ETag 沿用 `dreamecho.content.draft_etag.v1` 元数据输入，加入准确递增 revision，再编码为双引号包裹的 `de-draft-` 加无 padding base64url SHA-256。locale 不进入定义正文哈希，但进入指纹与 ETag；相同定义仍不能冒作同一次更新。

原始请求最多 1,048,576 字节，规范化 definition 最多 983,040 字节，每个规范化响应最多 1,048,576 字节。更新在提交前预检保存、head、历史与原更新读取的响应形状，超预算整包拒绝；不截断或拼接作者 JSON。来源、资产、运行态决策和兼容性 admission 继续不在此片生成；保存草稿不授予来源、媒体、试演、审核或发布权限。

## 事务、当前权限与未知提交

写入依次持有当前主体身份 SHARE、同账户 authority SHARE、内容 owner/key 屏障，再锁 package head 并核验正文/版本/回执。业务 UOW 由 Core 提供；内容模块只写自己的 schema。锁等待后和事务回调结束前重验同一主体 AUTHOR 与同一账户 authority。共享锁能阻止行修改，不能阻止有效期随数据库墙钟过去；真实锁等待跨越 membership 或 authority 到期时必须整笔回滚，不留下新正文、版本、回执或 head 推进。

COMMIT 结果未知返回 503 `DREAMECHO_OPERATION_UNKNOWN_OUTCOME`，不能返回内存中的成功响应，也不能标成确定失败。后续仅使用原 packageId/key/fingerprint 只读恢复。`not_located` 固定不证明未提交；读取事务本身未知也不交付未确认结果。当前 head 或任意历史 GET 都不能关闭另一笔 UNKNOWN 更新。

Studio 保存时冻结原基线与请求引用；ACK 不覆盖等待期间继续输入的编辑。412 保留编辑与旧基线，只有用户显式采用当前 head 才改变下一次写入基线。UNKNOWN 阻止新建与更新，只允许原读取恢复；会话替换清理旧正文、引用和迟到回调。其他 package 或历史版本的同 hash 擦除只退休正文，不生成原更新回执；迟到 available/ACK 不得复活已退休正文。

客户端读入口共享单一控制器互斥：读取在途时不能采用新目标、创建或更新，也不能发起另一条读取。已发送写入仍允许只读查询擦除事实；迟到写应答不能清掉独立读请求的 reading 状态。新的创建和更新 admission 共享世代，异步指纹计算后再次核验会话、原选择、冻结请求、前驱与另一类 UNKNOWN；任一写入准备或发送期间不能导入另一类原提交引用。这样既防止迟到 A 恢复把已采用 B 的正文写回 A，也防止指纹等待期间新导入 UNKNOWN 后仍外发另一笔写入。合法擦除仍按 hash 退休所有相关正文，不因目标选择变更而被盲目丢弃。

应答与 catch 也绑定原 admission、选择和完整原请求引用，不能只在发送前校验。原请求经只读恢复后已有新写入时，旧 available、erased 或失败应答均不得改动新请求的 phase、回执、基线或原键；其中可独立核验的擦除事实仍按 hash 生效。永久回归 `a superseded write response cannot mutate the next admitted original` 分别覆盖创建与更新的三种迟到应答，共六个变体。

## 历史擦除保持准确含义

内部 `EraseRevision(packageId, revision)` 先解析所请求版本的准确 hash，再写原 suppression 并红删唯一正文，正文写扇出仍为 O(1)。所有同账户同 hash 版本即时返回 erased；不同 hash 的其他版本保留其真实状态。原创建擦除 primitive 仍定位原 revision-1 hash，不因当前 head 改变就擦除另一段正文。

擦除不改 metadata、版本链、head 或原提交回执。准确原键重放被擦除的成功更新返回有类型 410 及原 receipt；新 key 再保存被抑制 hash 返回 422，不借用其他回执、不复活正文。没有新增公开擦除入口，也未实现备份恢复、媒体副本或全生命周期删除验收。

## 本轮验证与门禁范围

13 项新增 Store 集成用例覆盖 20 同键并发、双键 CAS 单赢家、越过 head 的原成功重放、SQL 伪造与闭环、原输入变更、历史 hash 擦除、RLS/池复用、擦除竞态、真实锁等待取消与已有数据升级。8 项新增 HTTP 用例覆盖实际四入口、原创建不变、wrong-target 与 fingerprint 分离、重复/缺少/陈旧头、未知结果恢复、跨 owner、PLAYER-only、membership/authority 到期。统一门禁按准确 Go 事件强制这些 21 项执行，数量从 inventory 与实际日志动态核对。

定向 Store 最终记录为 `core/20261030T232531_048255b2`：原创建 9 项加 CAS 13 项，共 22 顶层、3 子用例、0 skip。SQL 伪造 tag 曾真实提交的 RED 为 `232031_9dc7a019`，精确 tag 约束后 GREEN 为 `232057_d465c804`；已有 `0020` 数据升级曾触发 SQLSTATE 55006 的 RED 为 `232453_c83859d4`，命名外键刷新后进入最终 GREEN。独立升级探针另核验 active/erased 原数据、时间、原 operation、RLS 与安全整数上界 tag。这些是定向证据，不替代最后统一门禁。

内容未知提交包装器在实际 PostgreSQL COMMIT 后只移除调用方本地知识，不伪造行、不回放回调；它不是内容路径的真实 TCP 应答丢包实验。平台既有网络故障试验继续分开记录。Node 合成响应只验证客户端协议与状态机，工具合成 Go 日志只验证门禁拒绝缺证据，均不作为数据库或产品验收。

独立客户端对抗探针先复现迟到原更新读取改写编辑目标，以及创建/更新在异步指纹期间互相导入 UNKNOWN 的 P1，修复后重跑通过。永久回归包括 `original update recovery excludes every target adoption and new write until its read completes`、`an admitted write excludes importing another kind of original during its asynchronous fingerprint`、`a late write ACK cannot clear an active erasure read or admit a different target`。另有会话切换探针确认旧读取 finally 不清理替换账号的在途读取。严格读互斥下，在途采用 B 被拒；读完成后用户仍能显式采用 B，不能将“禁止竞态发生”误述成“静默丢弃全部迟到擦除”。

实际本地双 Host 的 CLI `verify_studio` 已在开发 session `0bded2981d9347bda6cbbfe924db8087` 记录 revision 1 → 2 → 3、head、原 update 恢复、历史读取、旧键重放、陈旧 412、8 次角色拒绝和无 bootstrap 的公开预览导航；同时检查钱包、世界和 dispatch 未变。该显式开发夹具完成资源清理，早于最终源码冻结，不等于本轮完整源码闭环、生产身份、部署或完整浏览器/设备验收。

开发 Host 另冻结有界静态字节集，避免并行构建替换共享 dist 后改变既有 Host 的页面和脚本：最多 4,096 文件、8,192 目录项、目录深度 32、单文件 8 MiB、总字节 64 MiB。目录读取按最多 64 项、且最多剩余预算加一项的批次进行，先扣目录项预算再处理，不能让无界目录枚举先耗尽内存；两次完整字节库存一致后才启动。后续请求只读冻结 map，不读取可变 dist，也不产生新的凭据。`TestDevelopmentHostFreezesBuiltAssetsAcrossParallelBuilds` 和 `TestDevelopmentAssetCaptureRejectsAnOversizedBuildBeforeServing` 已有定向通过记录，目录批次加固后 Host/main 定向测试已重跑通过；最后统一门禁仍须另行记录。

验收映射只补充 A18 的原更新恢复、A23 的私有版本/CAS 组件、A24 的当前权限与 RLS。所有 A01–A29、P01–P08、U01–U10、L01–L12 仍为 `runtimeStatus: NOT_RUN`。列表、协作合并、来源/资产授权、候选采用、隔离试演、审核发布、生产 HA、备份与媒体/设备擦除继续独立实施和验收。

### JUnit 叶身份与证据关联

实际工程运行 `20261030T234953_0c69c00a35` 的 Node CLI 计 147 项，其中包含三个父级 suite；JUnit 实际有 144 个 testcase 叶，两种计数不矛盾。此前三个父级源码名称被误作可执行叶身份，导致 A18 的客户端计划项只关联 15/17、A23 只关联 10/12；不能将父级名称称为准确已执行证据。

修正只展开实际 JUnit 中的 9 个选择/读取/写入叶、2 个跨种类 admission 叶和 6 个迟到应答叶，保留源文件与 XML ancestry 的真实关系。按场景展开去重后，A18 客户端计划为 23 个唯一叶、A23 为 25 个，均可在该实际 JUnit 中准确关联；不改变实际运行数量，也不重写旧报告。最终源码闭环仍须由修正后的完整门禁重新记录。

完整 `client-behavior` 步骤即使 JUnit 通过，也必须让每个计划客户端名称在实际通过的叶集合中恰好出现一次。缺失或跨文件同名歧义均将步骤及总体门禁判为 FAIL，报告 missingNames / ambiguousNames；不修改 JUnit 解析器或把 suite 伪造为额外 testcase。工具中的真实形状 XML fixture 只验证这项证据关联检查，不是新增产品验收；无运行步骤、静态模式和全部 59 项完整 `NOT_RUN` 语义不变。

# ADR-D1-0009：主动忘记账号称呼与独立 Studio 入口

状态：实施增量；最终源码一致性与客户端计数以冻结后的统一报告为准。

本片基于 `a03e9cc02cce6eb70a861fddc6168efb94c1a544`，不修改 30 份冻结设计及 `0001`–`0022` 迁移。它只撤回已证明、READY、ACTIVE 的当前本人明确称呼，并允许之后重新明确设置；不实施阻断治理绕过、全账户删除、自动学习、角色获知或完整 U07 擦除。

## 原操作与真实清空态

PLAYER 的 POST `/api/dreamecho/v1/explicit-preference-erasures` 要求原 Idempotency-Key，请求精确为 `{factId,expectedProfileRevision,reason:"user_requested"}`。指纹为 SHA256/JCS `{kind:"dreamecho.profile.explicit_preference.forget.v1",request:<完整请求>}`；共享独立向量为 `sha256:3317777fce1be0b4d01d851c8e88d6914841f0110d4b4a4af83414979979aecf`。客户端不指定来源、姓名或授权。

201 返回独立、无正文的 `ExplicitPreferenceForgetReceipt`：原 operation/key/fingerprint、前后 profile revision、准确 erasedFactId/erasedSourceId/erasedSourceRevision、持久 suppressionId 与实际数据库时间。它不制造新 fact/source。原命令查询增加第三种 `profile.preference.forget`；原成功回执先于当前 CAS/事实检查，旧 forget 重放不会删除后来同名的新来源。新键的陈旧 revision 是版本冲突；准确 revision 的非当前目标为 `DREAMECHO_PROFILE_FACT_NOT_ACTIVE`。没有当前称呼时不创建空 profile 或伪原回执。

`cleared` 是第三种当前态：保留真实 profileId、正 revision、空 facts/manifest、真实治理计数和 forget 事件时间。它不等于正文暂时隐藏，也不返回 `not_initialized`/零历史，不创建空字符串或 unset 事实。旧 set/correct 回执与其时间、身份不改；cleared 后新 set 的 previous revision 为正，但 superseded 数组为空。

## 按真实效果计数

E 为所有已接受账号事件数，S 为真实来源生成数，D 为真实退休数。每条命令推进 E/profileRevision/scopeRevision/sourceEpoch；仅 set/correct 推进 S，仅退休现有来源推进 deletionEpoch/suppressionEpoch。另两治理计数在本能力内保持零。下表是实际集成路径，并非从 COUNT/MAX 重建时钟：

| 命令 | E | S | D | 当前态 |
| --- | ---: | ---: | ---: | --- |
| set | 1 | 1 | 0 | available |
| correct | 2 | 2 | 1 | available |
| forget | 3 | 2 | 2 | cleared |
| 明确新设同名来源 | 4 | 3 | 2 | available |

available 要求 D=S−1、0≤F=E−S≤S−1；cleared 要求 D=S、1≤F≤S。快照间还须保留无正文见证：E/S/六项治理/F 均不回退，ΔF≤ΔD；E 增加且新态为 cleared 时必须 ΔF>0。这些条件由本片三操作状态机推得，允许跳读多个合法事件，使用差值避免 2*S 的跨端溢出。服务端每次对准确持久前驱验证实际效果；不能用单次快照合法代替历史连续性。

这是预上线 `dreamecho.explicit-account-address.v2` 能力演进，Web、Native、Core 必须消费匹配 ContractBuildManifest；不对旧严格 decoder 返回伪零或提供另一套偏好真相。

## 同事务红删与授权

`0023` 演进唯一 head/commands，继续复用 `account_sources.private_body` 与 `account_preference_facts.text_value`。forget 在同事务把两处旧正文置 NULL、来源改为不可逆 ERASED、写准确 source suppression/journal、固化原回执并推进 head。来源与前驱索引支持闭环检查；不遍历所有历史正文。历史元数据保持不可变。

原 ENABLE/FORCE RLS、实际 session context、主体/region 范围和约束函数 ACL 保持。没有新增可调用的特权正文 UPDATE，Runtime/discovery 无账号正文权限。缺证明、blocked 或 read_ready=false 仍失败关闭，不借删除请求绕过治理。身份→账号 authority→owner/key→治理/head 顺序及锁等待后/事务尾复验由 Core 编排；内层 Memory 不提交事务。

公开 `de_suppression` ID 由 owner 范围 UNIQUE(tenant_id,principal_id,suppression_id) 绑定唯一 command，再经其 operationId 定位既有内部 suppression/journal。公开 ID 与内部 operation ID 是两个真实实体，不因命名不同丢失映射。只读审查发现原约束允许两个退休事件复用公开 ID；真实重用先红，增量约束后整笔拒绝并保持旧 active 事实。若历史库已存在重复，迁移拒绝启动，不改写已提交回执来修复。

数据库的永久抑制与不可逆行约束阻止正常重建恢复旧来源；它们不能证明整库与墓碑同时回滚的外部备份已被清除。独立删除锚、备份恢复隔离、历史媒体、设备副本及完整 DAG 仍需独立实验。

## 跨端恢复与缓存

UNKNOWN 不返回组装的成功或私有正文，不重发 mutation；只能查询原 operation type/key/fingerprint。cleared/current 或 `not_located,false` 不能证明这笔原操作提交。已知失败和 UNKNOWN 隐藏相应服务器缓存，保留会话、独立草稿与无正文见证，不因此生成永久擦除证明。

忘记回执只退休准确来源的不可变 ID/revision，不能按 hash 阻断新 Source B 的相同称呼；旧 Source A 也不能只换治理证书就复活。迟到回执/错误、读互斥、指纹准入与确认目标绑定会话、原引用和世代。Native 确认框冻结原 fact/revision/source，确认及执行再核验，正文不进入持久恢复字段。

独立 Web 探针曾证明 E7/S6/D5/F1 后错误接受 E8/S5/D4/F3，或 E8/S8/F0；两份投影各自通过单次解码，但不可能是同一事件链的前后继。修复使用跨隐藏仍保留的纯元数据见证。随后增加区间可行性反例及合法跳读，避免只守单调却接受无退休的 forget。这里是客户端矛盾投影拒收证据，不声称数据库已能产生或绕过这些非法链。

Native 对应永久行为测试另外实红：旧 sourceId/revision 换新治理证书可绕过全 ref 退休、普通 denial 被误记永久退休、已不再准确加载的 unavailable 被升级退休，以及不可达快照区间。修复保留无正文的不可变 source identity 与原 full ref 证据；普通 denial 仅隐藏，unavailable 只对仍准确匹配的当前事实形成退休证明。定向 JVM/Views/wire 运行通过后仍须正式验证器绑定最终输入，不能把组件运行称为 Android 设备擦除。

## Studio 两阶段入口

私有 PLAYER 文档仅在显式配置 StudioHost 时注入固定 same-origin `/_dreamecho/development/open-studio` 标记。宿主只重定向到配置的 literal-loopback 独立 host 的固定 `/_dreamecho/development/studio-entry`，不猜端口、不接受 caller redirect/query。

落地文档 scriptless、no-store、不可被 frame，不携带 bootstrap、token 或账号数据；用户再次点击固定 `/` 才进入独立 AUTHOR 文档。原 private-root Host/Origin 门禁不放宽，公开预览没有导航标记或私有 bootstrap。三条实际 Go HTTP 宿主测试分别验证私有根不变、非相邻配置端口/标记、恶意目标与来源；它们不冒充真实浏览器两阶段导航或生产身份验收。

## 证据与未完成条件

Memory 行为先红于 `core/20261031T014710_fe22cc1b`；该阶段完整模块 `core/20261031T015733_05bfbca8` 实际 51 顶层/49 子用例/0 skip PASS。随后公开 suppression 唯一性问题在 `core/20261031T020849_fd380d47` 实红；修复后 `core/20261031T020914_245a6205` 实际 22 PostgreSQL 顶层/19 子用例/0 skip PASS，含原 14 项与新增 8 项。覆盖 20 同键、双设备 CAS、同名新源/旧回执、两处 NULL、缺 journal/回执/head、错误 FP/目标/来源计数/安全计数越界的 SQL 拒绝，以及同 SQL 正控制提交。真实 `0022→0023` owned 临时数据库先在旧 Core 角色/触发器下写入 v1 active 原记录，升级后原元数据/时间/clock 不变；UNPROVEN/PROVEN_EMPTY/blocked 保持各自语义。没有对 live 业务数据库做这些写入；最新全部源码的完整结果仍由统一门禁记录。

Core mandatory inventory 增加 8 项 Memory、7 项 HTTP 与 3 项宿主组件，合计 112，仍只有一个来源；精确缺项/跳过使完整门禁失败。账号未知提交包装器在实际 SQL COMMIT 后丢失本地知识，只验证原回执只读恢复，不等于本路径 TCP 丢包或主节点切换。JVM/Node/Schema 与各自实际 HTTP、浏览器、数据库证据分层记录，合成 XML 仅验证检查器。

冻结候选 Web 的实际 JUnit `work/d1-forget-final.junit.xml` 为 244 叶、0 failure/skip；CLI 258 含 14 个父 suite。与前片 191 叶相比新增 53 个真实叶，含单调历史 6 条和共享区间 policy 的 20 条；它们均按实际唯一叶名映射，父 suite 不借名充执行。全部计划客户端证据在该报告中 153/153 唯一匹配；后续完整门禁仍须对最终源码重新记录，不把此 XML fixture 算作产品测试。

A15/A18/A24、U01/U03/U07/U08/U09 只增补相应组件；全部 59 项完整 `runtimeStatus` 仍为 `NOT_RUN`。本片不注入 Runtime/角色/导演、不消费故事钱包、不认证真实模型质量、Android 安装包/设备、生产发布或完整擦除生命周期。

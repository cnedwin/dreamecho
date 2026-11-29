# ADR-D1-0001 — 跨语言身份与模块事务协作

状态：D1 实施，2026-10-31。用户已授权无人值守开发与常规技术裁决。冻结设计保持原始字节。

## 业务指纹

业务请求、ContextPack 与 Runtime dispatch 的 JSON 指纹使用 RFC8785/JCS UTF-8 字节再计算 SHA-256，避免 Go/Python 的 1 与 1.0、Unicode 排序和转义差异。拒绝重复键、非有限数值和尾随文档。额度仍为十进制字符串，安全整数上限保持不变。

ContextHash 排除 `contextReceipt.contextHash` 本身后计算。带当前输入的 Runtime requestHash 对 `{contextPack:完整上下文,currentWorkingIntent:当前输入封套,executionSourceManifest:上下文与当前输入来源的精确排序并集,dispatch:剔除requestHash/status/authorizedAt/expiresAt/sendBoundary的原授权}` 计算。剔除字段是固定集合，不是 Runtime 任意选择。所有其他路由、预算、fence、来源和供应商原身份必须包含。

Go 的 JCS 参考库只接受对象/数组根。公共校验入口先验证原始 JSON 只有一个值，再以单元素数组规范化、移除数组边界，支持字符串 ID 等标量根；对象的原业务指纹保持不变。重复键、尾随值、注入逗号和非有限数值仍拒绝。

工程 ContractBuildManifest 的既有构建身份算法保持不变，它不是业务授权指纹。Go 使用固定的官方 JCS 参考实现模块；Python 使用固定 rfc8785==0.1.4。标准 Schema 校验不能证明哈希对应真实来源或权限。

## 同一事务中的模块边界

`platform/postgres.Manager` 只负责 READ COMMITTED、事务期限、事务内 `SET LOCAL ROLE dreamecho_core` 与 AccessContext、提交知识分类和连接归还。它不包含世界、钱包、记忆或回合规则。

业务协调由 application 完成，通过各模块 application/facade 调用。每个模块只写本模块 schema；其 PostgreSQL adapter 从当前 UoW context 获取受控 Session，不能自行开启嵌套事务，也不能把 SQL/pgx 暴露给 application/domain。协调器不会引用别的模块 repository。

锁序保持 authority → governance → branch → turn → 适用来源/内容/资产/quote → 按币种/ID排序账户 → reservation。共享事务的各 facade 在同一回调中顺序执行，禁止在锁内调用模型、支付或对象存储。

COMMIT 的数据库成功应答表示 COMMITTED；明确的服务器回滚/约束错误表示 KNOWN_NOT_COMMITTED；调用 COMMIT 后遇到连接、超时或不可读应答一律 RECONCILING。Manager 不重试、不释放业务预留，不凭空回执作否定证明；原身份核验由 Core 应用协议承担。

## World 度量的唯一权威

D0 的 relationship_states 只定义 trust 且尚无业务运行数据。D1 的 typed runtime_relationship_metrics 统一承载 trust/affinity/tension，作为唯一可写权威。0005 迁移在原表非空时拒绝执行并要求显式数据迁移，不删除历史、不静默忽略；原 D0 表撤销 Core 权限，禁止双写或回退读取。trust 继续限制在 [-10000,10000]，其他指标由已发布规则在安全整数内给出边界。

## 流序列起点与撤权

首个持久 run 事件的 sequence 为 0，与 D0 Counter 和合法样例一致；客户端内部尚无事件时可用 -1 或 null，不能作为 wire Counter 发送。attempt 不重置序列。恢复 snapshot 的 nextSequence 给出已证明的基线；未知缺口要求 snapshot，不能自动略过。相同 CommitReceipt 下 available→revoked/erased 是合法且必须处理的隐私更新；不能以“终态不可变”为由保留旧正文。客户端拥有者应同步释放演出/音频等可见资源。

## 验证边界

真实单机 PostgreSQL 测试证明连接复用隔离、回滚和提交响应分类；网络代理故障注入可证明丢失应答确有未知结果。它们不替代 HA/备份恢复、独立连续性证明、客户端、模型质量与完整59组验收。

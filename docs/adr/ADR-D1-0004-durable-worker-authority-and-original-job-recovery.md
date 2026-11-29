# ADR-D1-0004：持久任务、执行租约与原业务身份恢复

状态：已实现，组件验证进行中；冻结设计不变。新增存储版本为 `0018_durable_jobs.sql`，不修改已提交的 `0001` 至 `0017`。

## 权威与凭据

任务由 Go Core 在接纳原 turn 的事务中登记并绑定服务登录名、接纳时的 session epoch 与 authorization version。Python Runtime 不获得数据库连接。HTTP 接纳后的回调只发送唤醒提示，不保存玩家 Subject、JWT 或请求 context。

独立的 discovery LOGIN 只继承 `dreamecho_job_discovery`，通过 `session_user` 和服务注册的 region 读取本服务的任务定位元数据。它没有消息、记忆、候选、钱包或写入权限；Core、migration owner、Runtime，以及自身或任一可达成员角色带有 SUPERUSER、BYPASSRLS、CREATEDB、CREATEROLE、REPLICATION 的登录不能充当 discovery 身份。普通嵌套角色不会被误拒绝。执行写入仍经过 Go Core 的受控事务。

已接纳任务的执行授权使用持久账号 epoch/version 与当前 PLAYER membership，不依赖原 HTTP JWT 是否仍在内存或到期。当前账号或角色撤权、退出账号、服务撤权及服务版本变化都阻止新的执行阶段。服务停用、再启用或显式轮换递增版本；租约冻结的版本不能被当前版本覆盖。

## 精确恢复规则

| 已锁定的原任务状态 | 允许的动作 | 禁止的动作 |
| --- | --- | --- |
| PENDING，当前账号与服务仍授权，未超 deadline/retry | 确认 claim COMMIT 后签发进程内单次执行能力 | 用 discovery 结果直接调用模型 |
| LEASED 且未到期 | 保留当前执行者，返回 busy | 旧发现结果把赢家改成 RECONCILING |
| 租约到期，零 consumed、零 SENT/UNKNOWN、无 Prepared、无 ACTIVE lineage plan | 在原业务身份下递增 fence、lease generation 与 retry；重新核验当前执行授权 | 新建 turn/run/hold，重置采购预算 |
| 任一 dispatch 已消费、SENT/UNKNOWN、Prepared、ACTIVE lineage，或原状态 RECONCILING | 保留原任务并核验原始证据 | 接管后重新生成、重购或以超时退款 |
| deadline 或 retry 已耗尽且证明零发送 | 原事务终止原 turn、释放预留、关闭计划并登记 DEAD_LETTER | 先提交死信，稍后另行退款 |
| DONE / DEAD_LETTER | 核验所属服务与准确 job 身份后返回原回执 | 在终态早返回之前绕过服务范围检查 |

租约为 1 至 90 秒且不得越过接纳时固定的五分钟 deadline；重试不延长原 deadline。首次租约 generation=1、retry=0，后续每次安全接管均 generation+1、fence+1、retry+1。claim 的 COMMIT 应答未知时不签发执行能力；原 claim 仅可只读检查，不能通过检查重建能力。

关闭耗尽任务不要求已被撤销的玩家执行权限，但必须有当前服务身份，并在原锁序下重新证明零发送、无 Prepared、无 ACTIVE lineage 和已耗尽。跳过执行鉴权的路径显式记录 `executionAuthVerified=false`，绝不签发执行能力。已知不提交的持久终态与退款不可分割。

## 锁、时间与晚到证据

当前 membership 在 authority、governance、branch、turn、job、service registry 之前核验；写阶段遵守同一锁序。等待锁后重新取得数据库墙钟及当前授权版本，不能使用等待前的租约或 membership 有效期。claim 在提交前重入同主体、已持有共享锁的身份核验，角色在 branch 等待中到期时整个 claim 回滚，generation 保持零。执行事务结束前再次检查能力；即使最终候选已生成，也不能在租约失效后提交。

供应商证据使用原 dispatch 的独立、最多五秒的清理窗口保存。该窗口脱离调用者取消，只允许写准确原任务/dispatch 的结果与哈希，不读取正文，不延长执行权限，不提交世界状态、不捕获玩家预留。真实调用途中账号或服务被撤权时，已经完成的供应商调用仍有证据，第二演员不得发出。

执行阶段失败后只读检查原提交。RECONCILING 任务不会再次进入自动执行队列；原回执可由恢复读取核验，缺少回执不是未提交证明。独立主节点连续性、供应商 UNKNOWN 查询与人工处置仍需专门实现，不能由本地租约到期冒充。

## 调度硬边界与残余工作

当前进程最多四个 worker、64 个排队定位项；默认发现每批 16 个，接口硬上限 32，单次发现与 claim 最多五秒。发现失败指数退避至十秒；唤醒提示可合并，任务以数据库记录为准。

当前发现按原 available_at/job_id 排序。大量已撤权但尚未耗尽的页头任务可能阻挡后面的任务，最长受原五分钟 deadline 约束；后续应实现有界公平分页，并验证多主体压力和尾延迟。此限制不允许通过重置 deadline、放松 RLS 或重新授权旧任务解决。当前本地重启恢复也不等于生产多节点调度、主节点切换或完整 L01 验收。

## 验证约束

实际 PostgreSQL 场景覆盖未发送租约接管与真实双演员调用、claim 应答未知不发能力、旧发现结果不打断赢家、跨服务终态信息拒绝、耗尽且已撤权任务原子退款、租约/调用者到期后的晚到供应商凭据，以及三种执行途中撤权。失败与通过日志分别保留，完整入口要求这些场景确实执行。

这些证据只补充 A24、A28、L01、L02 等条目的组件验证；59 个完整产品场景继续保留 NOT_RUN，模型质量、独立主节点、备份、媒体和设备条件不能省略。

# ADR-D0-0002 — D0 执行、外发与恢复边界

状态：D0 实施裁决，2026-10-31；业务状态机在 D1 实现。

Go Core 是唯一状态写入者。迁移 owner 与 Core 分离；Core 非 owner、非 superuser、无 BYPASSRLS；Runtime 无业务 schema 权限。AccessContext 来自 Core 的认证/对象授权，使用事务内 SET LOCAL，RLS 是第二道防线。客户端和 Runtime 都不能获得 Core 数据库凭据。RLS 的自定义上下文不是对恶意 Core 凭据持有者的认证机制。

首版 turn/run 1:1，turn 是唯一业务提交身份。稳定 CommitIntent 在受理事务建立；PreparedCommit 内容不可变、active 指针唯一；CommitReceipt 与世界/交付引用/用户结算/outbox 原子提交。已知未提交终结与 AbortDecisionReceipt、释放预留及清除 branch 占用同事务。供应商费用归独立责任线，未知费用不等于零，也不阻塞已知未提交业务终结。

外发消费是 **不可撤销的发送许可边界**，不是“供应商已经收到”的证明。旧 fence 不能消费新许可；已消费许可不回放。许可消费后进程暂停，随后取消/接管仍可能发生一次晚到物理发送；不能承诺网络层零晚发。候选提交及交付仍核验当前控制/治理；不能再采购来修复未知响应。

读取或传输正文必须在受控 EgressGate 下取得短时 DeliveryPermit，绑定受众、依赖治理修订、交付序列及当前会话。撤权事务与后续 permit 受理具有确定顺序；撤权后不准入新 chunk。此前已不可逆发送的字节或用户离线保存不在可召回承诺内。D0 固定类型和存储治理边界，D1/D2 补真实 HTTP/SSE/对象签名竞态测试。

COMMIT 或恢复决定的应答未知时只查原 commitKey/decisionId；空回执、404、租约超时不能产生否定证明。统一锁序为 authority gate → sorted governance scopes → branches → turns → sorted source/content/assets → accounts/reservations。权威证明必须覆盖所有可能提交（含无 ACK）、外发 marker 和预算。旧主未隔离或恢复历史无法证明时 fail closed。

本轮使用真实单机 PostgreSQL 17.11 验证 DDL/RLS/约束。没有选择或验证生产 HA 供应商、RPO=0、跨地域切主、备份恢复和独立治理 journal 保全；这些是上线前的部署出口条件，不能用单机 SQL 成功替代。

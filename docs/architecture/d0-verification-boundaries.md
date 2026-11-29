# D0 验证的证据口径

本轮自检的 PASS 只表示版本、schema/reference/examples、生成差异、架构依赖、类型编译和真实 PostgreSQL 约束均在本次命令内通过。失败保留逐步日志，不通过自动重写生成物消除差异。

`outputs/dreamecho-d0/verification/acceptance-59.json` 逐条继承 A01–A29、P01–P08、U01–U10、L01–L12 的原场景与下一步。D0 的 schema/storage/tooling 列只表示部分组件依据；所有端到端场景保持 NOT_RUN，直到实际 Core/Runtime/客户端完成且对应实验执行。

没有用 Mock 数据库、SQL 字符串包含或模型自评替代行为测试。SQL 在专用真实 PG 中通过非 owner Core 角色执行，覆盖失败和成功提交。静态 import 图和源哈希只能证明相应工程结构；它们不能证明隐私、事务或独立实现的全部性质。

性能数字是初始拒绝预算，非测量成绩。源 DAG 上限 256 节点、1024 边、深度32、扇出32；富对象数据库 envelope 上限256KiB。超限拒绝，不截断权限闭包。上下文使用更小有界切片，投影未补齐拒绝依赖它的执行。供应商正常/额外调用池和恢复探测预算不随接管重置。

下一阶段首先实现纯领域状态机与 TxA/TxP/TxB，运行双连接并发、提交应答丢失、取消竞争和 RECONCILING 原身份恢复；随后把获知/ContextPack/擦除/演出恢复接入真实跨端链路。pgvector 召回、尾时延、HA 和原生体验单列实测。

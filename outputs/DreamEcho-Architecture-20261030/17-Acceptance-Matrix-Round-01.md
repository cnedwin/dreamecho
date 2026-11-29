# DreamEcho 第一轮59项验收逐条矩阵

日期2026年10月31日，设计v0.5。基准编号保持A01–A29、P01–P08、U01–U10、L01–L12，共59项；扩充的是原组内边缘条件，没有新增或漏掉编号。

## 状态含义

- 每项已作设计文本核对；“本轮加固”只表示15协议修改相关要求。
- 运行状态全部NOT_RUN：通过0、失败0、未执行59。没有产品实现，不能把没有测试失败解释成通过。
- 本轮13项直接关联恢复协议加固，其余46项核对后未修改；已知R02–R05/P2逐项列出。
- 抽象模型仅覆盖部分交错片段，不能证明数据库/客户端/模型实现，也不把父场景整组标通过。

## 有限模型与真实工程的边界

实际运行的[有限状态探索报告](verification/commit-model-results.json)与[可复现脚本](verification/commit_model_check.py)独立于旧项目源码和数据库。本轮模型在单turn/单branch、1单位预留等边界内探索2626状态/6093边，8个抽象不变量无违反；两项去掉guard的不安全候选算法产生反例。原子锁/事务和HA旧主隔离是模型假设，Prepared CAS与决定后继链不是独立验证对象，不能反向宣称其实现通过。

## 逐条核验

### A 核心交互与一致性

| 编号与原规范 | 本轮设计 / 仍开放 | 运行状态 | 缺少的真实证据与下一测试 |
| --- | --- | --- | --- |
| [A01](05-Delivery-and-Acceptance.md) | 已加固原提交协议 | NOT_RUN | 真实PG多连接20次同键；注入提交丢应答及旧备份/换主，不以缺回执重新受理。 |
| [A02](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实API/PG以同键变更正文、目标、分支，核对409及任务/预留均无新增。 |
| [A03](05-Delivery-and-Acceptance.md) | 已加固原提交协议；开放R03 | NOT_RUN | 在供应商完成至本地持久化之间杀Worker；核原provider身份及commitKey，不能自动重购。 |
| [A04](05-Delivery-and-Acceptance.md) | 已加固原提交协议；开放R03 | NOT_RUN | 旧Writer在取控制锁前暂停，恢复推进fence后再放行；真实PG拒绝旧准备。 |
| [A05](05-Delivery-and-Acceptance.md) | 已加固原提交协议；开放R03 | NOT_RUN | 真实PG让取消先取得共用控制，再放行迟到模型；业务无效果，费用沿原调用核对。 |
| [A06](05-Delivery-and-Acceptance.md) | 已加固原提交协议 | NOT_RUN | 真实PG先完成TxB再取消/重复提案，返回原终态且不因activeTurn已清除伪报失败。 |
| [A07](05-Delivery-and-Acceptance.md) | 已加固原提交协议 | NOT_RUN | 双设备/两连接争同branch，叠加reaper和恢复；验证锁序、单次变化及终结后slot可用。 |
| [A08](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 受控私聊秘密进入A投影，检查导演/B完整上下文和实际输出均无秘密。 |
| [A09](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实规则拒绝模型所述赠礼；PG库存/关系/账务不变且无成功对白交付。 |
| [A10](05-Delivery-and-Acceptance.md) | 已加固原提交协议 | NOT_RUN | 多演员第三步永久失败，验证已知未提交终态/AbortDecisionReceipt/释放/slot同事务。 |
| [A11](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R03 | NOT_RUN | 生成在途时删除或撤权；最终提交及出站门共同拒绝旧上下文，扩充R03屏障变体。 |
| [A12](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实PG与对象存储删除私人源片段，保留脱敏物品事件，检索/派生均不可读秘密。 |
| [A13](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R02 | NOT_RUN | 从删除与suppression之前的真实备份恢复；无完整治理水位时关闭读取/重建。 |
| [A14](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 构造父线10前分叉及父线11/兄弟私聊；真实查询严格按祖先前缀和角色授权。 |
| [A15](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R02 | NOT_RUN | 保留原S@1并新增纠正C，暂停投影；新推理与旧结果恢复检查相关治理证书。 |
| [A16](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 供应商返回结构合法但越权实体/动作，真实规则/权限拒绝且无财务和世界写。 |
| [A17](05-Delivery-and-Acceptance.md) | 已加固原提交协议；开放R02,R04,P2-CONTRACT | NOT_RUN | 真实SSE断流+两attempt+迟到事件+COMMIT丢应答；只恢复原操作、统一游标，无新采购。 |
| [A18](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R03 | NOT_RUN | Web/原生切账号并放行旧上传/请求/音频，核对主体绑定与出站会话撤销。 |
| [A19](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实支付验签路径和PG账本注入重复/乱序/伪造回调，退款以反向分录核对。 |
| [A20](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实客户端音频中断/重复播放，验证文本/turn不重算，媒体恢复不二次结算。 |
| [A21](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实PG/pgvector带RLS与不同选择率，对同scope精确基线测召回和扫描/尾延迟。 |
| [A22](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R05,P2-CONTRACT | NOT_RUN | 同时运行新Web与Native N-1并更新内容/报价/提示词；受理前检查协议，版本不混。 |
| [A23](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | Studio双编辑冲突及生产数据探测，真实CAS拒绝旧保存，sandbox不能动生产账/记忆。 |
| [A24](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实非owner PG角色与复用连接池，检验RLS、SET LOCAL作用域与租户清理。 |
| [A25](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | 真实断开Runtime/Redis/检索/DB，验证硬预算与限流，缺权限或连续性不降级猜测。 |
| [A26](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R02 | NOT_RUN | 暂停所有画像/记忆Worker，连续提交后回访；真实授权delta补齐且删除优先。 |
| [A27](05-Delivery-and-Acceptance.md) | 已核对，未改本组；开放R02,R03 | NOT_RUN | 生成故意漏引却复述秘密，删除后查历史/缓存/流/TTS/导出，测出站屏障与治理证书。 |
| [A28](05-Delivery-and-Acceptance.md) | 已加固原提交协议；开放R03,P2-CONTRACT | NOT_RUN | 真实双连接让reaper/取消/恢复竞争TxB；锁后重查，控制决定丢ACK不重复释放。 |
| [A29](05-Delivery-and-Acceptance.md) | 已核对，未改本组 | NOT_RUN | A有私密知识仍可正常公开发言；未获披露信息不入公开生成，获准转述不开放原私聊。 |

### P 跨端表现

| 编号与原规范 | 本轮设计 / 仍开放 | 运行状态 | 缺少的真实证据与下一测试 |
| --- | --- | --- | --- |
| [P01](11-Current-Product-and-Presentation.md) | 已核对，未改本组；开放R04,R05 | NOT_RUN | 新Web与Native N-1从同一存档/运行恢复，核对世界一致和reader/cue兼容门。 |
| [P02](11-Current-Product-and-Presentation.md) | 已核对，未改本组 | NOT_RUN | 实际客户端快进/跳过/重复收听，观察Core无新turn/奖励/费用。 |
| [P03](11-Current-Product-and-Presentation.md) | 已核对，未改本组；开放R05 | NOT_RUN | 禁用Live2D并注入必需未知cue，验证仅批准的等价降级或受理前不兼容拒绝。 |
| [P04](11-Current-Product-and-Presentation.md) | 已核对，未改本组 | NOT_RUN | 给表现计划注入脚本/越界参数/私有资源，实际渲染器与服务端均拒绝执行。 |
| [P05](11-Current-Product-and-Presentation.md) | 已核对，未改本组 | NOT_RUN | 两客户端竞争同decisionPoint/物品，真实PG只允许一个合法提交。 |
| [P06](11-Current-Product-and-Presentation.md) | 已核对，未改本组；开放R04 | NOT_RUN | 原生切后台/电话打断并跨attempt续接，校验实际音频/事件顺序和原run恢复。 |
| [P07](11-Current-Product-and-Presentation.md) | 已核对，未改本组 | NOT_RUN | Studio预览私密分支与购买，真实权限阻断生产记忆/钱包，发布走独立证明。 |
| [P08](11-Current-Product-and-Presentation.md) | 已核对，未改本组；开放R03 | NOT_RUN | 最终鉴权后冻结TTS range/缓存输出，再删除；区分未准入片段与已下载窗口。 |

### U 渐进画像

| 编号与原规范 | 本轮设计 / 仍开放 | 运行状态 | 缺少的真实证据与下一测试 |
| --- | --- | --- | --- |
| [U01](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 受控引用/反话/第三人/故事职业样本验证真实账号、persona和角色视图归属。 |
| [U02](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 同一来源反复摘要/转述与一次选择，不提升独立证据或已确认地位。 |
| [U03](12-Progressive-User-Profile.md) | 已核对，未改本组；开放R02 | NOT_RUN | 画像投影暂停时更正S，真实PG证书/新事实立即生效，旧闭包不得绕过纠正。 |
| [U04](12-Progressive-User-Profile.md) | 已核对，未改本组；开放R02 | NOT_RUN | 跨时间与场景冲突样本，含否定/例外；验证成组保真，不按次数或最后写入覆盖。 |
| [U05](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 实际ContextPack编译跨A/B/世界/分支读画像，未授权片段始终不可达。 |
| [U06](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 只给引导选项/默认播放/AI复述样本，画像不得把系统塑造行为当独立主动认可。 |
| [U07](12-Progressive-User-Profile.md) | 已核对，未改本组；开放R02 | NOT_RUN | 保留原文忘结论、用途关再开、备份回退、旧任务晚到组合，抑制不丢失/不复活。 |
| [U08](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 用户画像来源和Studio权限逐项检查，实际API不暴露他人私聊或隐藏剧情。 |
| [U09](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 真实规则/报价拒绝画像扩大权限、抽卡概率或消费同意的提案。 |
| [U10](12-Progressive-User-Profile.md) | 已核对，未改本组 | NOT_RUN | 固定标注集与语言子集评估提取/归属/时效/更正/拒答及人工体验，单报质量与缺口。 |

### L 可靠执行补充

| 编号与原规范 | 本轮设计 / 仍开放 | 运行状态 | 缺少的真实证据与下一测试 |
| --- | --- | --- | --- |
| [L01](14-World-Authoring-and-Reliability.md) | 已加固原提交协议；开放P2-CONTRACT | NOT_RUN | 真实PG：未结束事务receipt不可见+锁等待；COMMIT/恢复决定丢ACK；无ACK提交在换主仍保全或冻结。 |
| [L02](14-World-Authoring-and-Reliability.md) | 已加固原提交协议；开放R03,R04,P2-CONTRACT | NOT_RUN | 真实外发协议：marker消费后HTTP前暂停并接管/取消，验证原调用/预算不回放及明确采购边界。 |
| [L03](14-World-Authoring-and-Reliability.md) | 已核对，未改本组；开放R02 | NOT_RUN | 真实grant无Acquisition、删除初始知识后恢复模板/备份，当前治理水位不足则拒绝。 |
| [L04](14-World-Authoring-and-Reliability.md) | 已核对，未改本组；开放R02 | NOT_RUN | 真实编译器输入偏好+否定/反例组，超预算时整组排除/拒绝，旧纠正不能漏掉。 |
| [L05](14-World-Authoring-and-Reliability.md) | 已核对，未改本组 | NOT_RUN | 生成候选后本地同字段继续编辑/刷新，真实持久基线与三方冲突检查不覆盖新输入。 |
| [L06](14-World-Authoring-and-Reliability.md) | 已核对，未改本组；开放R05 | NOT_RUN | 试演后改草稿/相关route/reader要求或NOT_RUN，真实发布事务拒绝旧证明。 |
| [L07](14-World-Authoring-and-Reliability.md) | 已核对，未改本组 | NOT_RUN | 预检后撤来源/替换素材，真实对象版本和PG治理控制在最终提交再次验证。 |
| [L08](14-World-Authoring-and-Reliability.md) | 已加固原提交协议；开放R02 | NOT_RUN | 原结果后新增无关事实应可恢复；相关更正/撤权阻断；原回执读取不依赖旧lease。 |
| [L09](14-World-Authoring-and-Reliability.md) | 已核对，未改本组 | NOT_RUN | 完整迁移计划末项/顺序/字节/目标变化及读状态错误，真实PG迁移核对不产伪空成功。 |
| [L10](14-World-Authoring-and-Reliability.md) | 已核对，未改本组 | NOT_RUN | 真实隔离导入有坏路径/私人画像/凭据/未许可工具，不执行且普通保存不能洗来源。 |
| [L11](14-World-Authoring-and-Reliability.md) | 已核对，未改本组 | NOT_RUN | 真实血缘图注入环/高扇出/共享祖先/超预算/并发删除，拒绝或分片不截权限闭包。 |
| [L12](14-World-Authoring-and-Reliability.md) | 已加固原提交协议；开放R03 | NOT_RUN | 真实费用账本注入迟到账单/重复item/不同金额，保留供应商责任、不补扣玩家；本地已知终态释放branch。 |

## 片段覆盖说明

| 编号 | 抽象模型实际涉及的片段，均非本组运行通过 |
| --- | --- |
| A01 | 有限单turn模型：至多一次业务/捕获；非20请求/真实SQL测试。 |
| A03 | 有限模型包含COMMIT成功丢应答；不含真实供应商或进程杀死。 |
| A04 | 有限模型含旧fence拒绝；Prepared CAS本身是假设。 |
| A05 | 有限模型有取消/已知回滚及费用UNKNOWN；不含真实网络出站。 |
| A06 | 有限模型有已有终态回放；实际取消API未执行。 |
| A07 | 仅单branch单turn控制交错；未模拟双设备/多turn。 |
| A28 | 有限模型含锁等待、终结释放及恢复决定丢ACK；真锁/账本未验证。 |
| L01 | 有限模型含丢ACK、旧备份无receipt冻结及两类不安全算法反例。 |
| L02 | 有限模型只检查fence；外发marker、修复池及网络未模拟。 |
| L12 | 有限模型包含供应商UNKNOWN时branch可释放；账单去重未模拟。 |

## 可核对的记录

机器可读[矩阵JSON](verification/acceptance-matrix-round-01.json)保留每条原断言、来源散列、设计状态、开放发现、模型片段和下一测试。ID数量/链接/散列检查仅是文档数据完整性检查，不是59项业务测试。

独立设计审查只闭合R01本轮协议；不替代R02–R05，也不批准D0或上线。下一轮目标见[16审计记录](16-Self-Improvement-Round-01.md)。

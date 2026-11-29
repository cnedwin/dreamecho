# DreamEcho 事务提交核验与恢复屏障

版本0.5，第一轮自我完善，日期2026年10月31日。状态：设计规范已细化，未实现、未通过真实数据库验收。本文件是02/03/04/05/14中“确认原事务已结束且未提交”的规范性展开；领域与近期客户端范围保持不变。

## 1 修复的具体缺口

v0.4已经禁止把UNKNOWN当失败，但尚未定义可执行的“未提交证明”。下列情形都不能证明原事务回滚：一次404、普通SELECT未见receipt、API超时、Worker租约过期、应用进程已退出、只读副本没有记录，或旧备份成为当前主库。

本轮将**原回执的只读检查**与**取得统一控制锁后的受控裁决**分开。前者不能变更业务，后者仅在权威连续性成立、原写事务已被串行排除且旧写者已封闭时，才能确认未提交并终结或恢复原操作。

## 2 稳定身份及数据约束

以下字段为未来契约/数据库的设计定义，不是已经存在的表。JSON使用camelCase；数据库使用snake_case。Core拥有全部写入权。

| 对象 | 必需字段与约束 |
| --- | --- |
| TurnControl | tenantId、instanceId、branchId、turnId、runId、inputFingerprint、authorityGeneration、executionFence、businessOutcome、activeCommitAttemptId。turn/run首版1:1；身份不可随重试改变 |
| CommitIntent | commitKey、turnId、inputFingerprint；在TxA中与turn/run、预留、持久任务同事务登记。每turn只有一个稳定commitKey |
| PreparedCommit | commitAttemptId、commitKey、proposalDigest、planRevision、expectedWorldRevision、expectedFence、expectedAuthorityGeneration、不可变候选引用和来源manifest身份；在TxB开始前以短事务持久化；状态PREPARED/COMMITTED/SUPERSEDED/ABORTED，内容身份不可变 |
| CommitReceipt | receiptId、commitKey、turnId、inputFingerprint、proposalDigest、commitAttemptId、authorityGeneration、worldRevisionAfter、userSettlementId及结果/事件引用。不包含可绕过擦除的私人正文 |
| AbortDecisionReceipt | abortDecisionId、turnId、commitKey、已知终态原因、releaseOperationId、封闭fence与branch释放结果；与ABORTED及整笔未提交释放同事务记录，不是CommitReceipt |
| ReconciliationDecision | decisionId、commitKey、核验过的authorityGeneration、控制行版本、先前/新fence、证据种类、决策、时间及预算版本；仅Core可签发 |
| BranchControl | 当前revision及activeTurnId；已提交或已知未提交终结时仅清除仍指向本turn的占用 |
| AuthorityContinuity | cluster/database身份、独立恢复代、唯一可接受写入者、连续性证明及ready状态；不能只相信从旧业务备份恢复出来的一行epoch |

约束要求：`turnId`、`runId`、`commitKey`各自唯一且归属一致；CommitReceipt以turn/commitKey各有唯一性约束。同一turn不得同时具有合法CommitReceipt与AbortDecisionReceipt，由同一控制行的终态CAS保证；若同时出现按损坏隔离。Receipt、权威世界变化、批准文本、用户账本、运行COMMITTED和outbox必须由同一TxB提交。账户/币种/turn的捕获操作也使用稳定唯一身份。

`activeCommitAttemptId`指向唯一有效准备记录。TxP在持有控制锁的同一事务创建并激活它；TxB必须检查该指针严格等于自己携带的commitAttemptId。

`PreparedCommit`只固定一个候选的执行身份，不代表已提交，也不包含新模型调用许可。更换合法候选或执行fence/generation需要核实旧尝试未提交，封闭旧fence并将旧准备标为SUPERSEDED，再以新的commitAttemptId创建不可变PreparedCommit并CAS激活。可以复用仍合法的候选内容引用，不能重绑或改写旧准备的expectedFence/expectedAuthorityGeneration；commitKey仍属于原turn。禁止用新的commitKey掩盖原操作状态。

业务结果采用`OPEN / COMMITTED / ABORTED`三种不变量状态；ABORTED另记录已知原因FAILED、CONFLICTED、CANCELED、EXPIRED或受理后拒绝。原03的RECEIVED/PROPOSED/VALIDATING等是执行阶段，PRESENTED属于交付，不能替代业务结果。

RECONCILING表示当前对原操作的核验状态，不等于“数据库已写入一条FAILED”。数据库失联时，API/SDK仍呈现原操作待核实，保留稳定身份；不得为了持久化RECONCILING去盲写可能已提交的run。接管见未决PreparedCommit就必须先核验，即使上个进程未能记录“响应丢失”。

## 3 所有裁决路径共用的锁与比较规则

TxB、取消、到期/reaper、dead-letter终结、恢复裁决和接管都必须通过同一Core应用接口及控制行。任何路径都不能绕到“直接改任务状态”或“直接释放钱包”。

初始锁类别总序为：

1. AuthorityContinuity门：TxA、TxP、TxB、终结、恢复裁决和外发授权消费在事务内取得共享门并保持到实际事务结束；同库维护/恢复代切换取排他门，等待既有共享持有者排空。普通SELECT后放手不满足此约束；跨主还必须在部署层隔离旧主。
2. 适用的治理scope控制行，按规范身份排序；只读校验使用可共享模式，治理写使用排他模式。
3. BranchControl，按tenant/instance/branch排序。
4. TurnControl，按turnId排序。
5. 必需世界对象、内容/来源/资产治理控制行，按resourceKind与稳定ID全序。
6. 账务账户按币种与稳定ID排序，然后对应reservation；回执/事件/outbox写入在已有控制保护下进行。

所有调用者使用同一rank比较器。同rank多资源先排序；所需集合在事务前从已批准结构形成，事务内重新核验。发现未预集或更低rank资源时回滚并重建计划，不能边执行边反向取锁。跨多个branch的命令先取得全体branch，再取turn，不允许取消路径先锁turn再回头锁branch。

不在这些锁内执行LLM、支付、对象存储网络读取、SSE推送或睡眠退避。锁冲突可短时等待，超过预算回滚当前探测并保持RECONCILING；不将等待超时解释成原事务已回滚。

这里的控制行锁是数据库一致性边界；在另一旧主库上仍持有的同名行锁并不构成跨主库保护。AuthorityContinuity必须同时有部署/HA层的旧主隔离证据。

## 4 正常提交路径

### 4.1 TxA与候选准备

TxA授权并登记原turn/run、输入指纹、commitKey、报价与用户预留，关联activeTurnId，写持久任务/outbox。相同请求只返回原身份，同键不同体仍拒绝。

模型生成在事务外，候选经校验后，通过短TxP在同一控制链上保存PreparedCommit。TxP检查当前fence、世界版本、来源与隐私；未决准备记录不能被新接管者当作重新生成的许可。

### 4.2 TxB

1. 在当前可接受权威中，验证当前服务/主体的状态读取资格及原turn/commitKey/inputFingerprint归属，按总序取得控制。先不要求旧activeTurnId、fence或执行lease仍有效。
2. 先查本turn原receipt和业务终态。COMMITTED且身份/回执一致则返回原回执，ABORTED且释放回执一致则返回原已知终态；二者均不再执行。私人正文另检查当前读/治理资格。原回执存在时不能因为branch占用已清除而伪报失败。
3. 只有OPEN进入新写分支，才核验当前authorityGeneration、activeTurnId、expectedFence、activeCommitAttemptId、PreparedCommit及当前执行权限/来源；匹配原准备身份时，验证世界规则、资源条件与报价。写世界变化、批准文本、最终用户结算、COMMITTED、当前PreparedCommit的COMMITTED状态、receipt和outbox；释放未用预留与branch占用。
4. 成功收到COMMIT应答后才报告已知提交；应答不明则只进入原操作核验，不另发模型请求。

Receipt与结果引用即使存在，也不赋予当前私人正文读取资格。来源已删或受众已撤销时，可返回经授权的最小业务状态/账务回执，正文仍隐藏；不凭核验回执重建已擦除消息。

## 5 原回执检查与未提交证明

### 5.1 只读核验

`InspectOriginalCommit`接收服务端保管的turnId/commitKey/inputFingerprint，不接受调用方提供“已回滚=true”。检查当前主体，向**当前可接受权威主库**读取原回执。缓存、搜索索引、outbox消费状态和读副本都不能提供否定证明。

如果匹配receipt与COMMITTED一致，返回KNOWN_COMMITTED及原引用。若身份冲突、缺失关联世界/账务记录或摘要不符，返回INCONSISTENT_AUTHORITY并隔离，不挑一个状态继续。普通“没查到”只返回STILL_RECONCILING。

### 5.2 恢复屏障裁决

需要确认未提交时，由Core恢复协调器发出`ResolveCommitOutcome`控制命令，而非由客户端直接写状态：

1. AuthorityContinuity已证明当前可接受主库保留本操作应有的提交历史。证明缺失则停在RECONCILING。
2. 在新的READ COMMITTED事务中按统一顺序取得BranchControl/TurnControl等控制锁。不能用恢复前或副本上的旧快照作决定。
3. **取得锁之后重新读取**原receipt、业务状态、捕获记录及PreparedCommit。若旧TxB已经持锁，该探测只能等待其提交/回滚或超时；不能先看空receipt再忽略锁。
4. 看到COMMITTED就返回原结果。看到ABORTED且AbortDecisionReceipt/释放记录一致，就返回原已知终态。状态与记录不一致则隔离。
5. 仅在同一当前权威中持锁、仍OPEN、无receipt/捕获/部分成立效果、原写者已被串行排除的情况下，才取得“截至屏障此操作未提交”的证明。推进executionFence，使此前准备但尚未取得锁的旧写者也失效；记录ReconciliationDecision。
6. 在同一控制事务选择：进入已知未提交终态并释放用户预留/branch；或保留原turn/commitKey，在同一恢复控制事务将旧PreparedCommit标SUPERSEDED、创建带新fence/generation的新commitAttemptId记录并CAS activeCommitAttemptId，复用仍合法候选做有限本地继续。后者重新验证世界版本、权限、来源与预算，不发起新的供应商采购。

只读核验与控制命令分离，是为了保证核验不改业务。第5/6步的fence、决策与终态是**在否定证明已成立之后**的Core控制写，不是模型回调、SDK重试或普通查询的副作用。

decisionId唯一绑定原commitKey、原控制版本与决策请求摘要。恢复控制事务自身COMMIT应答丢失时，仍按其稳定decisionId/原操作身份查询，不重新释放或反复增加fence。缺decision仍为STILL_RECONCILING，不能自动重发；存在decision也须核对其持久原子效果及合法后继决定链，一致才回原结果/当前结果。所有改变控制head的合法操作记录前后controlVersion、前驱decision/receipt与效果摘要；不要求旧decision的新fence或activePrepared至今仍为当前值。比如继续决定D1丢应答后取消D2已合法终结，查询D1应返回已被替代与当前终态，不能误判损坏，更不能凭旧D1继续执行。缺失或冲突的后继证明才隔离。若必须重发该控制命令，也要先经相同权威/控制屏障证明其前次未提交，不能把缺记录当许可。禁止把一个未知控制命令当成功的未提交证明继续TxB。

## 6 取消、到期、资金与branch的闭合

| 串行后观察到的状态 | 允许的行为 |
| --- | --- |
| 原TxB仍活跃，或权威连续性不明 | 等待/有界退避；不终结、不释放用户预留、不新开同branch变更 |
| COMMITTED与receipt一致 | 返回原状态，取消返回已提交；退款或改世界另发明确命令 |
| ABORTED且AbortDecisionReceipt/释放记录一致 | 重放原已知终态，不要求也不创建CommitReceipt，不重复释放 |
| OPEN且已取得未提交证明 | 同事务封闭旧fence，记终态及当前准备的ABORTED状态、释放用户预留、清除本turn branch占用及outbox |
| 本地明确无提交但供应商费用仍UNKNOWN | 可以封闭业务与释放用户预留/branch；保留原供应商成本责任，费用核对不阻塞branch |

每个reservation的`capturedUnits + releasedUnits + heldUnits = reservedUnits`。ABORTED时captured为0、held为0；COMMITTED按原报价捕获一次，未用额度可释放。不能把未用额度释放与整笔失败释放混淆；退款是独立反向分录。

用户终态、世界状态与ProviderUsageReceipt的最终性独立。供应商unknown既不能授权补扣玩家，也不能让已经已知未提交的branch永远被占住。相反，本地COMMIT尚未确定时不能仅因供应商费用已结清就释放branch或用户预留。

## 7 主库切换、旧备份与RPO

RPO≤15min是恢复目标，不是“允许已确认钱包、幂等与世界提交丢失后重做”的许可。换主库、切时间线、恢复旧备份或改变database incarnation时，创建新的authorityGeneration；业务恢复就绪前验证旧写入者已隔离及历史连续性；不能只证明客户端已收到ACK的事务仍在。

| 连续性分类 | 对旧操作的含义 |
| --- | --- |
| SAME_AUTHORITY_CONTINUOUS | 未发生数据回退，当前权威及控制行可建立本操作串行证明 |
| NEW_AUTHORITY_PRESERVED | 有部署/持久性证据证明新主保留本操作适用的全部可能已提交历史（包括未收到ACK的TxB）和准备身份，且旧主不能再成为可接受写者 |
| RECOVERED_HISTORY_UNPROVEN | 数据可能回退或无法证明：旧操作缺receipt不等于未提交，受影响scope的写入/重放与否定判定关闭 |

连续性证据至少绑定cluster/database身份、generation、保全的提交/幂等/账务范围，以及DispatchAuthorization消费marker、providerCallId/原请求身份、已用正常/额外调用预算与必要费用责任，原权威关闭边界/适用WAL范围或具体原attempt未提交证明、证据来源与有效期，不能让管理员只填一个ready布尔值。同步复制、WAL保全、独立提交见证或供应商对账采用哪种组合，在D0部署ADR中实测选择；本轮不宣称已经具备RPO=0。

恢复连续性闭包也包含可能已经消费的外发授权和不可重置预算：旧快照里的AUTHORIZED不能覆盖原权威可能已SENT的marker；新generation不会产生第二次采购资格。缺这部分证明时相应外发同样冻结。

仅保全所有已确认提交仍不足以核验UNKNOWN；原TxB可能已提交却从未回ACK。跨代否定证明须覆盖该attempt所有可能提交，或取得原权威对该attempt已结束且未提交的证据；两者都没有时继续RECONCILING。

恢复必须重建可证明的完整适用提交历史及原回执，核对受影响账务/外部回执后才解封。证据缺失时保持冻结并交人工核对；不能给旧turn换键、把余额手工归零、强填“未提交”或重发旧outbox制造确定性。无法安全区分受影响范围时，扩大到相关tenant/钱包/branch依赖范围冻结。

当前隐私删除/撤权就绪也是开放读取/生成的独立前置条件；本文件不以业务连续性证明代替ProfileSuppression、用途关闭、更正和墓碑的恢复证明。此治理登记完整性属于本轮待修问题，见16文件，不能标为已解决。

## 8 有界恢复与可观测性

初始RecoveryBudgetProfile是保守设计值，尚未压测：单次探测lockTimeoutMs=250、statementTimeoutMs=1500、总耗时≤2000ms，每次等待/语句都取阶段上限与剩余周期预算的较小值；每恢复周期最多3次原回执读取，单操作自动周期最多10次，接管/重启不重置计数。之后保持RECONCILING，进入受控人工处置；人工增加的是原操作只读核验预算，不是生成或释放授权。

恢复周期计数以tenant/turn/budgetVersion为稳定身份持久化，每周期有唯一probeCycleId；登记预算消费后才进入该周期，不因Worker接管清零。预算登记自身结果未知时查原probeCycleId，不重复扣计数或获得新探测额度；数据库不可达且无法登记时暂停操作级自动探测，连接健康检查另有全局限流。

恢复队列独立限流，不能阻塞全部新请求；正常outbox公平处理。退避在事务外。数据库不可用时不忙轮询；branch保持冻结的原因与最早待核实身份可观测，但私人文本不进入日志。

记录commitKey摘要、原turn/run、prepared身份、authorityGeneration、旧/新fence、控制锁等待、探测证据、receipt核对结果与预算消耗。监控reconciling时长、branch冻结、已知终态残留预留与供应商责任。SLO超标报警不能触发绕过屏障的自动失败。

## 9 本轮验证的边界与后续测试

本轮只做设计一致性审查与有限抽象状态探索；没有PostgreSQL、RLS、真账本、网络故障、客户端或模型运行证据。抽象模型不能证明实际SQL隔离、集群fencing或复制持久性已经成立。

D0→D1必须在真实PostgreSQL补充：两独立连接的提交前后断连；持锁会话未结束时恢复探测超时；旧Writer未取锁即暂停、恢复先推进fence后旧Writer再进入；取消/reaper/Worker双向竞争；PreparedCommit后崩溃；恢复裁决自身COMMIT丢失、其后取消/提交合法改变控制head再查询旧decision；跨主库/恢复代缺历史证明时冻结；业务终结后供应商费用未知不阻塞branch。单数据库不能替代真实HA/旧主隔离演练。

与59项基准的逐条关系见[17验收矩阵](17-Acceptance-Matrix-Round-01.md)，发现和优先级见[16第一轮审计](16-Self-Improvement-Round-01.md)。

## 10 技术依据与设计判断

- [PostgreSQL事务隔离](https://www.postgresql.org/docs/current/transaction-iso.html)：Read Committed按语句取快照；不能用旧快照的缺失结果作当前否定证明。
- [PostgreSQL显式锁](https://www.postgresql.org/docs/current/explicit-locking.html)：行锁与统一获取顺序是同数据库串行和减少死锁的基础，不是跨主库证明。
- [PostgreSQL备用服务器与复制](https://www.postgresql.org/docs/current/warm-standby.html)：异步复制存在丢失提交的窗口，数据库可启动不等于历史完整。

TurnControl、PreparedCommit、恢复证书、锁rank与预算是DreamEcho设计决策，以上资料不代表该设计已通过实现验收。

import {translate,type StudioCatalog,type StudioLocale,type StudioParams} from './i18n-core.ts';
import {localizeStudioStatus} from './status-i18n.ts';

/** Only built-in Studio copy. Authored names, prompts, IDs and story bodies never enter this catalog. */
export const mainCatalog={
  "Check authored choice labels and IDs before saving.": {"en":"Check authored choice labels and IDs before saving.","zh":"请先检查作者选项的标签及 ID 再保存。"},
  "Committed original revision": {
    "en": "Committed original revision",
    "zh": "已提交的原始版本"
  },
  "Original save reference": {
    "en": "Original save reference",
    "zh": "原始保存凭证"
  },
  "Inspect original save": {
    "en": "Inspect original save",
    "zh": "核验原始保存结果"
  },
  "Start a new local definition": {
    "en": "Start a new local definition",
    "zh": "新建本地草稿"
  },
  "Disconnect and clear session": {
    "en": "Disconnect and clear session",
    "zh": "断开连接并清理会话"
  },
  "Local cue edits are not saved in definition snapshots.": {
    "en": "Local cue edits are not saved in definition snapshots.",
    "zh": "本地演出编辑不包含在内容快照中。"
  },
  "CREATOR WORKSPACE": {
    "en": "CREATOR WORKSPACE",
    "zh": "创作者工作台"
  },
  "Original story · local workbench": {
    "en": "Original story · local workbench",
    "zh": "原创故事 · 本地工作台"
  },
  "WORKSPACE": {
    "en": "WORKSPACE",
    "zh": "工作区"
  },
  "▷ Open player preview": {
    "en": "▷ Open player preview",
    "zh": "▷ 打开玩家预览"
  },
  "Workspace": {
    "en": "Workspace",
    "zh": "工作区"
  },
  "DREAMECHO STUDIO /": {
    "en": "DREAMECHO STUDIO /",
    "zh": "DREAMECHO 创作后台 /"
  },
  "新建空白世界": {
    "en": "New empty world",
    "zh": "新建空白世界"
  },
  "✓ Validate draft": {
    "en": "✓ Validate draft",
    "zh": "✓ 检查草稿"
  },
  "保存世界版本": {
    "en": "Save world version",
    "zh": "保存世界版本"
  },
  "Start a new world?": {
    "en": "Start a new world?",
    "zh": "新建一个世界？"
  },
  "Your unsaved local world edits will be discarded. Saved versions and library characters stay in Core. An unresolved operation must be inspected first.": {
    "en": "Your unsaved local world edits will be discarded. Saved versions and library characters stay in Core. An unresolved operation must be inspected first.",
    "zh": "尚未保存的世界编辑将被丢弃，已保存版本和角色库内容会保留。结果未确定的操作必须先核验。"
  },
  "Keep current world": {
    "en": "Keep current world",
    "zh": "保留当前世界"
  },
  "Discard unsaved edits and create a new world": {
    "en": "Discard unsaved edits and create a new world",
    "zh": "放弃未保存编辑并新建世界"
  },
  "English · static 2D": {
    "en": "English · static 2D",
    "zh": "作品：英语 · 静态 2D"
  },
  "characters ·": {
    "en": "characters ·",
    "zh": "位角色 ·"
  },
  "scene": {
    "en": "scene",
    "zh": "场景"
  },
  "Saves the content definition only. Local cue edits are not included. Each save creates a new immutable private snapshot.": {
    "en": "Saves the content definition only. Local cue edits are not included. Each save creates a new immutable private snapshot.",
    "zh": "仅保存内容定义，不包含本地演出编辑。每次保存均创建不可变的私有版本。"
  },
  "Original package ID": {
    "en": "Original package ID",
    "zh": "原始内容包编号"
  },
  "Load original revision": {
    "en": "Load original revision",
    "zh": "读取原始版本"
  },
  "Use loaded original definition": {
    "en": "Use loaded original definition",
    "zh": "采用已读取的原始内容"
  },
  "Discard the current unsaved world edits and use the loaded version?": {
    "en": "Discard the current unsaved world edits and use the loaded version?",
    "zh": "放弃当前未保存的世界编辑，并采用已加载版本吗？"
  },
  "Loaded original revision": {
    "en": "Loaded original revision",
    "zh": "已读取原始版本"
  },
  "is erased.": {
    "en": "is erased.",
    "zh": "正文已删除。"
  },
  "Inspect an original save reference": {
    "en": "Inspect an original save reference",
    "zh": "核验原始保存凭证"
  },
  "Use its original key and fingerprint after reconnecting. This performs a read only.": {
    "en": "Use its original key and fingerprint after reconnecting. This performs a read only.",
    "zh": "重新连接后，使用原始操作标识和指纹进行只读核验。"
  },
  "Original idempotency key": {
    "en": "Original idempotency key",
    "zh": "原始操作标识"
  },
  "Original request fingerprint": {
    "en": "Original request fingerprint",
    "zh": "原始请求指纹"
  },
  "Inspect reference without replay": {
    "en": "Inspect reference without replay",
    "zh": "只读核验，不重放操作"
  },
  "Reading a card stages the current draft in the revision controls above. Choose “Use loaded revision as baseline” there to replace local edits, then continue in the world editor.": {
    "en": "Reading a card stages the current draft in the revision controls above. Choose “Use loaded revision as baseline” there to replace local edits, then continue in the world editor.",
    "zh": "读取世界后，请在上方版本面板中明确选择“采用已读取版本”，再继续编辑。读取本身不会替换本地草稿。"
  },
  "Continue in world editor": {
    "en": "Continue in world editor",
    "zh": "继续编辑世界"
  },
  "Story foundation": {
    "en": "Story foundation",
    "zh": "世界基础"
  },
  "The public definition your world will build on.": {
    "en": "The public definition your world will build on.",
    "zh": "世界使用的公开基础内容。"
  },
  "CONTENT V1": {
    "en": "CONTENT V1",
    "zh": "内容格式 V1"
  },
  "Story title": {
    "en": "Story title",
    "zh": "世界标题"
  },
  "Synopsis": {
    "en": "Synopsis",
    "zh": "简介"
  },
  "Public story context. Keep private character knowledge in its authorized scope.": {
    "en": "Public story context. Keep private character knowledge in its authorized scope.",
    "zh": "填写公开故事背景；角色私有认知须保持在获准范围内。"
  },
  "Source language": {
    "en": "Source language",
    "zh": "作品语言"
  },
  "English (United States)": {
    "en": "English (United States)",
    "zh": "英语（美国）"
  },
  "Presentation target": {
    "en": "Presentation target",
    "zh": "呈现方式"
  },
  "Web · static 2D fallback": {
    "en": "Web · static 2D fallback",
    "zh": "网页 · 静态 2D 兼容呈现"
  },
  "A foundation, not a live world edit": {
    "en": "A foundation, not a live world edit",
    "zh": "版本化内容基础"
  },
  "Saving creates a versioned draft package. Running worlds and user state remain under Core authority.": {
    "en": "Saving creates a versioned draft package. Running worlds and user state remain under Core authority.",
    "zh": "保存生成新的草稿版本；运行中的世界与用户状态仍由 Core 控制。"
  },
  "Characters & knowledge": {
    "en": "Characters & knowledge",
    "zh": "角色与认知"
  },
  "Public identity and scoped story knowledge.": {
    "en": "Public identity and scoped story knowledge.",
    "zh": "公开身份和受权限约束的故事认知。"
  },
  "从角色库选择 / 创建新角色": {
    "en": "Choose from library / create character",
    "zh": "从角色库选择 / 创建新角色"
  },
  "添加独立角色": {
    "en": "Add independent character",
    "zh": "添加独立角色"
  },
  "Display name": {
    "en": "Display name",
    "zh": "显示名称"
  },
  "Public description": {
    "en": "Public description",
    "zh": "公开介绍"
  },
  "角色库版本": {
    "en": "Library version",
    "zh": "角色库版本"
  },
  "这是确定版本的公开资料。修改角色库不会自动改变当前世界。": {
    "en": "This is an exact library version. Editing the library does not automatically change this world.",
    "zh": "这里引用角色库的确定版本，修改角色库不会自动改变当前世界。"
  },
  "从世界移除角色及其场景选择": {
    "en": "Remove character from world and scenes",
    "zh": "从世界及其场景中移除角色"
  },
  "CHARACTER ID": {
    "en": "CHARACTER ID",
    "zh": "角色编号"
  },
  "initial knowledge sources": {
    "en": "initial knowledge sources",
    "zh": "条初始认知来源"
  },
  "Source adoption and private knowledge require authorized Core provenance. No private profile or memory is loaded into this editor.": {
    "en": "Source adoption and private knowledge require authorized Core provenance. No private profile or memory is loaded into this editor.",
    "zh": "采用来源和私有认知需要 Core 授权及来源证据。本编辑器没有载入玩家私有画像或记忆。"
  },
  "Scenes & interactions": {
    "en": "Scenes & interactions",
    "zh": "场景与互动"
  },
  "Cast, location and decision references.": {
    "en": "Cast, location and decision references.",
    "zh": "配置角色、地点与选择引用。"
  },
  "添加场景": {
    "en": "Add scene",
    "zh": "添加场景"
  },
  "Scene": {
    "en": "Scene",
    "zh": "场景"
  },
  "title": {
    "en": "title",
    "zh": "标题"
  },
  "Present in this scene": {
    "en": "Present in this scene",
    "zh": "本场景在场角色"
  },
  "SCENE ID": {
    "en": "SCENE ID",
    "zh": "场景编号"
  },
  "content decision points. Runtime options must be issued by Core for the current world revision.": {
    "en": "content decision points. Runtime options must be issued by Core for the current world revision.",
    "zh": "个内容选择点；运行时选项必须由 Core 根据当前世界版本签发。"
  },
  "ORIGINAL STORY": {
    "en": "ORIGINAL STORY",
    "zh": "原创故事"
  },
  "PUBLIC SYNTHETIC PREVIEW": {
    "en": "PUBLIC SYNTHETIC PREVIEW",
    "zh": "公开合成内容预览"
  },
  "Draft readiness": {
    "en": "Draft readiness",
    "zh": "草稿准备情况"
  },
  "characters defined": {
    "en": "characters defined",
    "zh": "位角色已配置"
  },
  "scenes connected": {
    "en": "scenes connected",
    "zh": "个场景已关联"
  },
  "Versioned asset manifest": {
    "en": "Versioned asset manifest",
    "zh": "版本化资产清单"
  },
  "Core playtest evidence required": {
    "en": "Core playtest evidence required",
    "zh": "需要 Core 试演证据"
  },
  "Reviewer approval required": {
    "en": "Reviewer approval required",
    "zh": "需要审核批准"
  },
  "Local cue rehearsal": {
    "en": "Local cue rehearsal",
    "zh": "本地演出预演"
  },
  "Local cue edits are not included in content definition snapshots.": {
    "en": "Local cue edits are not included in content definition snapshots.",
    "zh": "本地演出编辑不会保存到内容定义快照中。"
  },
  "UNSAVED": {
    "en": "UNSAVED",
    "zh": "未保存"
  },
  "s ·": {
    "en": "s ·",
    "zh": "秒 ·"
  },
  "ms": {
    "en": "ms",
    "zh": "毫秒"
  },
  "CUE": {
    "en": "CUE",
    "zh": "演出片段"
  },
  "Start offset (ms)": {
    "en": "Start offset (ms)",
    "zh": "起始偏移（毫秒）"
  },
  "Duration (ms)": {
    "en": "Duration (ms)",
    "zh": "时长（毫秒）"
  },
  "Speaker": {
    "en": "Speaker",
    "zh": "发言角色"
  },
  "Draft dialogue": {
    "en": "Draft dialogue",
    "zh": "台词草稿"
  },
  "Expression": {
    "en": "Expression",
    "zh": "表情"
  },
  "Intensity (0–100)": {
    "en": "Intensity (0–100)",
    "zh": "强度（0–100）"
  },
  "This rehearsal pauses at a Core validated decision. Static preview cannot purchase, modify worlds, or run AI.": {
    "en": "This rehearsal pauses at a Core validated decision. Static preview cannot purchase, modify worlds, or run AI.",
    "zh": "预演遇到需 Core 校验的选择时会暂停。静态预览不会购买、修改世界或运行 AI。"
  },
  "STATIC PREVIEW · LOCAL DRAFT": {
    "en": "STATIC PREVIEW · LOCAL DRAFT",
    "zh": "静态预览 · 本地草稿"
  },
  "Presentation boundaries": {
    "en": "Presentation boundaries",
    "zh": "呈现能力边界"
  },
  "authorized assets in this draft manifest. Original CSS and SVG art belong to the public preview only.": {
    "en": "authorized assets in this draft manifest. Original CSS and SVG art belong to the public preview only.",
    "zh": "个获准资产。本预览使用的原创 CSS 和 SVG 图形仅属于公开预览内容。"
  },
  "No Live2D model, audio asset or native renderer has been verified.": {
    "en": "No Live2D model, audio asset or native renderer has been verified.",
    "zh": "尚未验证 Live2D 模型、音频资产或原生渲染器。"
  },
  "Release requirements": {
    "en": "Release requirements",
    "zh": "发布要求"
  },
  "Evidence must bind this exact immutable content version.": {
    "en": "Evidence must bind this exact immutable content version.",
    "zh": "证据必须绑定当前不可变内容版本。"
  },
  "Authorized publication request": {
    "en": "Authorized publication request",
    "zh": "获准发布请求"
  },
  "Paste the canonical proof bundle supplied by the trusted review workflow. Local validation does not create approval evidence.": {
    "en": "Paste the canonical proof bundle supplied by the trusted review workflow. Local validation does not create approval evidence.",
    "zh": "使用可信审核流程提供的标准证据包。本地检查不能代替审核批准。"
  },
  "PublicationRequest JSON": {
    "en": "PublicationRequest JSON",
    "zh": "发布请求数据（JSON）"
  },
  "Publication not connected": {
    "en": "Publication not connected",
    "zh": "发布功能尚未接通"
  },
  "Authorized memory view": {
    "en": "Authorized memory view",
    "zh": "获准记忆视图"
  },
  "Current session scope only · Core enforces provenance.": {
    "en": "Current session scope only · Core enforces provenance.",
    "zh": "仅限当前会话的授权范围，Core 负责来源校验。"
  },
  "Refresh": {
    "en": "Refresh",
    "zh": "刷新"
  },
  "memory records returned for the current authorized session.": {
    "en": "memory records returned for the current authorized session.",
    "zh": "条当前会话获准读取的记忆记录。"
  },
  "Private bodies are not shown by this Studio metadata workbench.": {
    "en": "Private bodies are not shown by this Studio metadata workbench.",
    "zh": "此后台只显示元数据，不展示私有正文。"
  },
  "Connect an authorized session to inspect its scoped memory metadata. Empty is a real state.": {
    "en": "Connect an authorized session to inspect its scoped memory metadata. Empty is a real state.",
    "zh": "连接获准会话后可查看范围内的记忆元数据；空结果会如实显示。"
  },
  "Three profile views": {
    "en": "Three profile views",
    "zh": "三种画像视图"
  },
  "Preferences · player persona · character perspective.": {
    "en": "Preferences · player persona · character perspective.",
    "zh": "账号偏好 · 玩家扮演 · 角色视角。"
  },
  "profile views · revision": {
    "en": "profile views · revision",
    "zh": "个画像视图 · 版本"
  },
  "Public authoring context does not grant access to private player data. No profile has been inferred.": {
    "en": "Public authoring context does not grant access to private player data. No profile has been inferred.",
    "zh": "公开创作上下文不提供玩家私有数据权限，此处没有推断玩家画像。"
  },
  "No AI route connected to this workbench": {
    "en": "No AI route connected to this workbench",
    "zh": "此工作台尚未接入 AI 路由"
  },
  "Model routing, candidate adoption, provenance repair and sensitive memory debugging require dedicated authorized Core APIs and audit evidence.": {
    "en": "Model routing, candidate adoption, provenance repair and sensitive memory debugging require dedicated authorized Core APIs and audit evidence.",
    "zh": "模型路由、候选采用、来源修复和敏感记忆调试，需要专用的获准接口与审计证据。"
  },
  "Current Core wallet": {
    "en": "Current Core wallet",
    "zh": "当前 Core 钱包"
  },
  "Read-only credit balances for the authorized principal.": {
    "en": "Read-only credit balances for the authorized principal.",
    "zh": "只读查看当前身份获准访问的余额。"
  },
  "AVAILABLE CREDITS": {
    "en": "AVAILABLE CREDITS",
    "zh": "可用点数"
  },
  "Core revision": {
    "en": "Core revision",
    "zh": "Core 版本"
  },
  "Posted balance": {
    "en": "Posted balance",
    "zh": "入账余额"
  },
  "Held in operations": {
    "en": "Held in operations",
    "zh": "操作预留点数"
  },
  "Connect an authorized session to view posted, available and held credits from Core.": {
    "en": "Connect an authorized session to view posted, available and held credits from Core.",
    "zh": "连接获准会话后，可查看 Core 的入账余额、可用点数与预留点数。"
  },
  "Orders & reconciliation": {
    "en": "Orders & reconciliation",
    "zh": "订单与对账"
  },
  "This slice has no provider checkout, refund approval or entitlement administration adapter. No payment or fulfillment is simulated.": {
    "en": "This slice has no provider checkout, refund approval or entitlement administration adapter. No payment or fulfillment is simulated.",
    "zh": "当前阶段尚未接入支付、退款审核或权益管理，不模拟付款或履约成功。"
  },
  "Ledger authority stays with Core": {
    "en": "Ledger authority stays with Core",
    "zh": "账本由 Core 统一控制"
  },
  "Balances and historical entries cannot be edited from this workspace.": {
    "en": "Balances and historical entries cannot be edited from this workspace.",
    "zh": "不能在此工作区直接编辑余额和历史账目。"
  },
  "Authorized run inspection": {
    "en": "Authorized run inspection",
    "zh": "获准执行记录查询"
  },
  "A read-only snapshot of an existing run.": {
    "en": "A read-only snapshot of an existing run.",
    "zh": "只读查看已有执行记录的快照。"
  },
  "Canonical run ID": {
    "en": "Canonical run ID",
    "zh": "执行记录编号"
  },
  "Inspect run": {
    "en": "Inspect run",
    "zh": "查询执行记录"
  },
  "Execution": {
    "en": "Execution",
    "zh": "执行状态"
  },
  "Business outcome": {
    "en": "Business outcome",
    "zh": "业务结果"
  },
  "World revision": {
    "en": "World revision",
    "zh": "世界版本"
  },
  "Recovery mode": {
    "en": "Recovery mode",
    "zh": "恢复方式"
  },
  "Next sequence": {
    "en": "Next sequence",
    "zh": "下一序号"
  },
  "Body availability": {
    "en": "Body availability",
    "zh": "正文可用性"
  },
  "No run loaded. Only current authorized scope can be inspected.": {
    "en": "No run loaded. Only current authorized scope can be inspected.",
    "zh": "尚未读取执行记录；只能查询当前获准范围。"
  },
  "Operations evidence": {
    "en": "Operations evidence",
    "zh": "运行证据"
  },
  "Queues, deletion backlogs, audit records and provider costs require scoped Operations APIs. No production database console is exposed.": {
    "en": "Queues, deletion backlogs, audit records and provider costs require scoped Operations APIs. No production database console is exposed.",
    "zh": "队列、删除积压、审计记录及供应商成本需要受权限约束的运营接口，此处不暴露生产数据库控制台。"
  },
  "Core schema, provenance, permissions and publication checks remain authoritative.": {
    "en": "Core schema, provenance, permissions and publication checks remain authoritative.",
    "zh": "最终以 Core 的结构、来源、权限和发布校验为准。"
  },
  "DreamEcho Studio · Development slice": {
    "en": "DreamEcho Studio · Development slice",
    "zh": "DreamEcho 创作后台 · 开发阶段"
  },
  "LOCAL PREVIEW ≠ ISOLATED PLAYTEST ≠ PUBLICATION": {
    "en": "LOCAL PREVIEW ≠ ISOLATED PLAYTEST ≠ PUBLICATION",
    "zh": "本地预览 ≠ 隔离试演 ≠ 已发布"
  },
  "Studio workspaces": {
    "en": "Studio workspaces",
    "zh": "后台工作区"
  },
  "Disconnect development session": {
    "en": "Disconnect development session",
    "zh": "断开开发会话"
  },
  "Discard unsaved world edits": {
    "en": "Discard unsaved world edits",
    "zh": "放弃未保存的世界编辑"
  },
  "Authoring sections": {
    "en": "Authoring sections",
    "zh": "世界编辑分区"
  },
  "Awaiting Core draft, playtest and approval proof…": {
    "en": "Awaiting Core draft, playtest and approval proof…",
    "zh": "等待 Core 草稿、试演和批准证据…"
  },
  "No memory data loaded": {
    "en": "No memory data loaded",
    "zh": "尚未读取记忆数据"
  },
  "Profile access is scoped": {
    "en": "Profile access is scoped",
    "zh": "画像读取受权限范围约束"
  },
  "No wallet loaded": {
    "en": "No wallet loaded",
    "zh": "尚未读取钱包"
  },
  "Commerce workflow not connected": {
    "en": "Commerce workflow not connected",
    "zh": "交易流程尚未接通"
  },
  "No service telemetry connected": {
    "en": "No service telemetry connected",
    "zh": "尚未接入运行监测数据"
  },
  "Local validation results": {
    "en": "Local validation results",
    "zh": "本地检查结果"
  },
  "Original save needs inspection.": {
    "en": "Original save needs inspection.",
    "zh": "需要核验原始保存结果。"
  },
  "Draft body unavailable.": {
    "en": "Draft body unavailable.",
    "zh": "草稿正文不可用。"
  },
  "Local content and cue checks passed. No isolated AI playtest, review approval or publication has been claimed.": {
    "en": "Local content and cue checks passed. No isolated AI playtest, review approval or publication has been claimed.",
    "zh": "本地内容和演出检查通过；这不代表已完成隔离 AI 试演、审核批准或发布。"
  },
  "Open the public player fixture": {
    "en": "Open the public player fixture",
    "zh": "打开公开玩家测试内容"
  },
  "Host connection required": {
    "en": "Host connection required",
    "zh": "需要连接受信任的本地主机"
  },
  "Development session": {
    "en": "Development session",
    "zh": "开发会话"
  },
  "Development workbench": {
    "en": "Development workbench",
    "zh": "开发工作台"
  },
  "Core permissions apply": {
    "en": "Core permissions apply",
    "zh": "由 Core 校验权限"
  },
  "DEVELOPMENT CONNECTED": {
    "en": "DEVELOPMENT CONNECTED",
    "zh": "开发环境已连接"
  },
  "LOCAL WORKBENCH": {
    "en": "LOCAL WORKBENCH",
    "zh": "本地工作台"
  },
  "Your worlds, ready to continue.": {
    "en": "Your worlds, ready to continue.",
    "zh": "继续创作你的世界。"
  },
  "让每个角色都有自己的故事。": {
    "en": "Let every character have a story.",
    "zh": "让每个角色都有自己的故事。"
  },
  "Every world begins with a story.": {
    "en": "Every world begins with a story.",
    "zh": "每个世界，都从故事开始。"
  },
  "Give the story a presence.": {
    "en": "Give the story a presence.",
    "zh": "让故事跃然眼前。"
  },
  "A considered path to release.": {
    "en": "A considered path to release.",
    "zh": "准备好证据，再发布作品。"
  },
  "Keep every perspective in its place.": {
    "en": "Keep every perspective in its place.",
    "zh": "让每种视角都保有边界。"
  },
  "Every credit has a history.": {
    "en": "Every credit has a history.",
    "zh": "让每一次消费都有据可查。"
  },
  "A clear view of every run.": {
    "en": "A clear view of every run.",
    "zh": "看清每次执行的结果。"
  },
  "Browse private saved drafts. Read a current version, then explicitly choose whether to replace your local editor.": {
    "en": "Browse private saved drafts. Read a current version, then explicitly choose whether to replace your local editor.",
    "zh": "浏览已保存的私有草稿。读取当前版本后，再明确选择是否替换本地编辑。"
  },
  "集中创建、管理和挑选角色，世界引用确定的角色版本。": {
    "en": "Create, manage and choose characters. Worlds reference exact character versions.",
    "zh": "集中创建、管理和挑选角色，世界引用确定的角色版本。"
  },
  "Build a coherent world, a memorable cast, and choices that matter.": {
    "en": "Build a coherent world, a memorable cast, and choices that matter.",
    "zh": "构建连贯的世界、鲜明的角色和有分量的选择。"
  },
  "Arrange typed cues. Preview safely. Preserve the approved story.": {
    "en": "Arrange typed cues. Preview safely. Preserve the approved story.",
    "zh": "编排演出片段，在权限边界内预览，并保留获准故事内容。"
  },
  "Publish immutable content only with current review and playtest evidence.": {
    "en": "Publish immutable content only with current review and playtest evidence.",
    "zh": "只有具备当前审核与试演证据的不可变内容，才能发布。"
  },
  "Source-bound memory, governed profiles, and visible access boundaries.": {
    "en": "Source-bound memory, governed profiles, and visible access boundaries.",
    "zh": "来源可查的记忆、受控画像和清晰的访问边界。"
  },
  "Read Core balances and settlement evidence through authorized APIs.": {
    "en": "Read Core balances and settlement evidence through authorized APIs.",
    "zh": "通过获准接口查看 Core 余额和结算证据。"
  },
  "Inspect original execution and recovery evidence without replaying writes.": {
    "en": "Inspect original execution and recovery evidence without replaying writes.",
    "zh": "只读核验原始执行与恢复证据，不重放写入。"
  },
  "UNKNOWN ORIGINAL UPDATE": {
    "en": "UNKNOWN ORIGINAL UPDATE",
    "zh": "原始更新结果未知"
  },
  "SAVE CONFLICT": {
    "en": "SAVE CONFLICT",
    "zh": "保存冲突"
  },
  "WORKING DRAFT REVISION": {
    "en": "WORKING DRAFT REVISION",
    "zh": "正在编辑草稿版本"
  },
  "UNKNOWN ORIGINAL SAVE": {
    "en": "UNKNOWN ORIGINAL SAVE",
    "zh": "原始保存结果未知"
  },
  "COMMITTED · ERASED": {
    "en": "COMMITTED · ERASED",
    "zh": "已提交 · 正文已删除"
  },
  "CORE DRAFT SNAPSHOT": {
    "en": "CORE DRAFT SNAPSHOT",
    "zh": "Core 草稿快照"
  },
  "LOCAL DRAFT": {
    "en": "LOCAL DRAFT",
    "zh": "本地草稿"
  },
  " · Local changes not saved": {
    "en": " · Local changes not saved",
    "zh": " · 本地修改尚未保存"
  },
  " · Definition unchanged": {
    "en": " · Definition unchanged",
    "zh": " · 内容未变更"
  },
  "Not saved to Core": {
    "en": "Not saved to Core",
    "zh": "尚未保存到 Core"
  },
  "Needs attention": {
    "en": "Needs attention",
    "zh": "需要处理"
  },
  "Locally coherent": {
    "en": "Locally coherent",
    "zh": "本地结构连贯"
  },
  "Select a dialogue cue to rehearse the scene.": {
    "en": "Select a dialogue cue to rehearse the scene.",
    "zh": "选择一个台词片段来预演场景。"
  },
  "Save a draft through an authorized authoring session.": {
    "en": "Save a draft through an authorized authoring session.",
    "zh": "通过获准创作会话保存草稿。"
  },
  "No committed body": {
    "en": "No committed body",
    "zh": "没有已提交正文"
  },
  "Local draft checks passed": {
    "en": "Local draft checks passed",
    "zh": "本地草稿检查通过"
  },
  "Worlds": {
    "en": "Worlds",
    "zh": "世界库"
  },
  "Character Library": {
    "en": "Character Library",
    "zh": "角色库"
  },
  "Authoring": {
    "en": "Authoring",
    "zh": "世界编辑"
  },
  "Presentation": {
    "en": "Presentation",
    "zh": "演出"
  },
  "Publication": {
    "en": "Publication",
    "zh": "发布"
  },
  "AI & Memory": {
    "en": "AI & Memory",
    "zh": "AI 与记忆"
  },
  "Commerce": {
    "en": "Commerce",
    "zh": "交易"
  },
  "Operations": {
    "en": "Operations",
    "zh": "运行管理"
  },
  "Private saved world directory": {
    "en": "Private saved world directory",
    "zh": "已保存的私有世界"
  },
  "World, cast & scenes": {
    "en": "World, cast & scenes",
    "zh": "世界、角色与场景"
  },
  "Reusable characters & versions": {
    "en": "Reusable characters & versions",
    "zh": "可复用角色与版本"
  },
  "Cues, assets & preview": {
    "en": "Cues, assets & preview",
    "zh": "演出、资产与预览"
  },
  "Review & release": {
    "en": "Review & release",
    "zh": "审核与发布"
  },
  "Routes & governance": {
    "en": "Routes & governance",
    "zh": "路由与治理"
  },
  "Credits & entitlements": {
    "en": "Credits & entitlements",
    "zh": "点数与权益"
  },
  "Runs & recovery": {
    "en": "Runs & recovery",
    "zh": "执行与恢复"
  },
  "Overview": {
    "en": "Overview",
    "zh": "概览"
  },
  "Characters": {
    "en": "Characters",
    "zh": "角色"
  },
  "Scenes": {
    "en": "Scenes",
    "zh": "场景"
  },
  "Working": {
    "en": "Working",
    "zh": "工作记忆"
  },
  "Session": {
    "en": "Session",
    "zh": "会话记忆"
  },
  "Episodic": {
    "en": "Episodic",
    "zh": "情景记忆"
  },
  "Semantic": {
    "en": "Semantic",
    "zh": "语义记忆"
  },
  "Relationship": {
    "en": "Relationship",
    "zh": "关系记忆"
  },
  "Current turn context": {
    "en": "Current turn context",
    "zh": "当前回合上下文"
  },
  "Conversation continuity": {
    "en": "Conversation continuity",
    "zh": "对话连续性"
  },
  "Source-bound events": {
    "en": "Source-bound events",
    "zh": "有来源的事件"
  },
  "Consolidated knowledge": {
    "en": "Consolidated knowledge",
    "zh": "整理后的知识"
  },
  "Character perspectives": {
    "en": "Character perspectives",
    "zh": "角色视角"
  },
  "Interface language": {
    "en": "Interface language",
    "zh": "界面语言"
  },
  "DreamEcho home": {
    "en": "DreamEcho home",
    "zh": "DreamEcho 首页"
  },
  "STORIES THAT REMEMBER YOU": {
    "en": "STORIES THAT REMEMBER YOU",
    "zh": "与你共忆的故事"
  },
  "Core saved draft": {
    "en": "Core saved draft",
    "zh": "已由 Core 保存的草稿"
  },
  "A committed draft snapshot is required before playtest.": {
    "en": "A committed draft snapshot is required before playtest.",
    "zh": "试演前需要已提交的草稿快照。"
  },
  "Isolated playtest evidence": {
    "en": "Isolated playtest evidence",
    "zh": "隔离试演证据"
  },
  "Must cover content, effective route, assets and platform capabilities.": {
    "en": "Must cover content, effective route, assets and platform capabilities.",
    "zh": "必须覆盖内容、实际路由、资产与客户端能力。"
  },
  "Current approval proof": {
    "en": "Current approval proof",
    "zh": "当前批准证据"
  },
  "Core rechecks permissions, sources and compatibility at publication.": {
    "en": "Core rechecks permissions, sources and compatibility at publication.",
    "zh": "发布时 Core 会重新校验权限、来源与兼容性。"
  },
  "Immutable publication": {
    "en": "Immutable publication",
    "zh": "不可变发布版本"
  },
  "Publication is not connected in this private draft snapshot slice.": {
    "en": "Publication is not connected in this private draft snapshot slice.",
    "zh": "当前私有草稿阶段尚未接通发布。"
  },
  "Publication requires a separate trusted review and playtest workflow.": {
    "en": "Publication requires a separate trusted review and playtest workflow.",
    "zh": "发布需要独立可信的审核和试演流程。"
  },
  "世界内角色设定": {
    "en": "World-specific character settings",
    "zh": "世界内角色设定"
  },
  "身份、动机、秘密和初始关系独立于角色库版本，只保存在当前世界中。": {
    "en": "Identity, motives, secrets and initial relationships are independent of the library version and saved only in this world.",
    "zh": "身份、动机、秘密和初始关系独立于角色库版本，只保存在当前世界中。"
  },
  "添加世界内设定": {
    "en": "Add world-specific settings",
    "zh": "添加世界内设定"
  },
  "世界内角色设定 · 仅作者": {
    "en": "World-specific settings · Author only",
    "zh": "世界内角色设定 · 仅作者"
  },
  "这些创作资料尚未接入 AI 认知。当前公开试演不支持带有本组设定的世界，会明确提示不支持。": {
    "en": "These author declarations are not connected to AI knowledge. The current public playtest explicitly rejects worlds containing these settings.",
    "zh": "这些创作资料尚未接入 AI 认知。当前公开试演暂不支持本组设定，会明确提示不支持。"
  },
  "设置角色显示颜色": {
    "en": "Set character display color",
    "zh": "设置角色显示颜色"
  },
  "显示颜色（#RRGGBB）": {
    "en": "Display color (#RRGGBB)",
    "zh": "显示颜色（#RRGGBB）"
  },
  "世界内身份": {
    "en": "World-specific identity",
    "zh": "世界内身份"
  },
  "动机": {
    "en": "Motivation",
    "zh": "动机"
  },
  "人物关系设定": {
    "en": "Relationship setting",
    "zh": "人物关系设定"
  },
  "该角色的秘密": {
    "en": "Character secret",
    "zh": "该角色的秘密"
  },
  "初始认知声明": {
    "en": "Initial knowledge declaration",
    "zh": "初始认知声明"
  },
  "初始关系倾向（−100 到 100）": {
    "en": "Initial relationship (−100 to 100)",
    "zh": "初始关系倾向（−100 到 100）"
  },
  "请填完整的 −100 到 100 整数后再保存。": {
    "en": "Enter a complete integer from −100 to 100 before saving.",
    "zh": "请填完整的 −100 到 100 整数后再保存。"
  },
  "作者设定的起点，保存不会修改玩家当前的关系数值。": {
    "en": "An authored starting point. Saving does not change the player’s current relationship value.",
    "zh": "作者设定的起点，保存不会修改玩家当前的关系数值。"
  },
  "初始关系说明": {
    "en": "Initial relationship description",
    "zh": "初始关系说明"
  },
  "角色是否在场，请在 Scenes 中为各个场景勾选；此处不建立重复的在场状态。": {
    "en": "Choose present characters for each scene in Scenes. No duplicate presence state is created here.",
    "zh": "角色是否在场，请在“场景”中分别勾选；此处不建立重复的在场状态。"
  },
  "移除本世界的私有设定": {
    "en": "Remove private settings from this world",
    "zh": "移除本世界的私有设定"
  },
  "Give the story a title of 1–256 characters.": {
    "en": "Give the story a title of 1–256 characters.",
    "zh": "世界标题须为 1–256 个字符。"
  },
  "Add a synopsis before saving the package.": {
    "en": "Add a synopsis before saving the package.",
    "zh": "保存前请填写简介。"
  },
  "Add at least one character.": {
    "en": "Add at least one character.",
    "zh": "请至少添加一位角色。"
  },
  "Add at least one scene.": {
    "en": "Add at least one scene.",
    "zh": "请至少添加一个场景。"
  },
  "Character IDs must be unique.": {
    "en": "Character IDs must be unique.",
    "zh": "角色编号不能重复。"
  },
  "Every character needs a display name.": {
    "en": "Every character needs a display name.",
    "zh": "每位角色都需要显示名称。"
  },
  "Add a public description.": {
    "en": "Add a public description.",
    "zh": "请填写公开介绍。"
  },
  "Check author-only casting: valid color, text limits and an integer relationship start from −100 to 100.": {
    "en": "Check author-only casting: valid color, text limits and an integer relationship start from −100 to 100.",
    "zh": "请检查角色私有设定：有效颜色、文本长度以及 −100 到 100 的整数关系起点。"
  },
  "Scene IDs must be unique.": {
    "en": "Scene IDs must be unique.",
    "zh": "场景编号不能重复。"
  },
  "Every scene needs a title.": {
    "en": "Every scene needs a title.",
    "zh": "每个场景都需要标题。"
  },
  "Background must belong to the approved asset manifest.": {
    "en": "Background must belong to the approved asset manifest.",
    "zh": "背景必须属于获准资产清单。"
  },
  "Decision IDs must be unique.": {
    "en": "Decision IDs must be unique.",
    "zh": "选择点编号不能重复。"
  },
  "Option intent must bind its original decision and option.": {
    "en": "Option intent must bind its original decision and option.",
    "zh": "选项意图必须绑定其原始选择点与选项。"
  },
  "Core validated decision semantics are required.": {
    "en": "Core validated decision semantics are required.",
    "zh": "必须使用 Core 校验的选择语义。"
  },
  "Unsupported cue type.": {
    "en": "Unsupported cue type.",
    "zh": "不支持的演出片段类型。"
  },
  "Executable or unsupported cue fields are not allowed.": {
    "en": "Executable or unsupported cue fields are not allowed.",
    "zh": "不能使用可执行或不支持的演出字段。"
  },
  "Cue IDs must be present and unique.": {
    "en": "Cue IDs must be present and unique.",
    "zh": "演出片段编号必须存在且不重复。"
  },
  "Cue sequences must strictly increase.": {
    "en": "Cue sequences must strictly increase.",
    "zh": "演出序号必须严格递增。"
  },
  "Cue offsets must be nonnegative and ordered.": {
    "en": "Cue offsets must be nonnegative and ordered.",
    "zh": "演出偏移须为非负数且按顺序排列。"
  },
  "Cue duration must be a nonnegative integer.": {
    "en": "Cue duration must be a nonnegative integer.",
    "zh": "演出时长须为非负整数。"
  },
  "Cue references a character outside this package.": {
    "en": "Cue references a character outside this package.",
    "zh": "演出引用了当前内容包之外的角色。"
  },
  "Cue references a scene outside this package.": {
    "en": "Cue references a scene outside this package.",
    "zh": "演出引用了当前内容包之外的场景。"
  },
  "Cue asset must exactly match the approved manifest; arbitrary URLs are forbidden.": {
    "en": "Cue asset must exactly match the approved manifest; arbitrary URLs are forbidden.",
    "zh": "演出资产必须与获准清单完全匹配，不能使用任意地址。"
  },
  "Add dialogue text.": {
    "en": "Add dialogue text.",
    "zh": "请填写台词。"
  },
  "Choose a supported expression.": {
    "en": "Choose a supported expression.",
    "zh": "请选择受支持的表情。"
  },
  "Expression intensity must be an integer from 0 to 100.": {
    "en": "Expression intensity must be an integer from 0 to 100.",
    "zh": "表情强度须为 0 到 100 的整数。"
  },
  "世界草稿已变动，已保留当前编辑。请重新选择角色。": {
    "en": "The world draft changed. Your current edits were preserved. Choose the character again.",
    "zh": "世界草稿已变动，已保留当前编辑。请重新选择角色。"
  },
  "这个角色版本已在当前世界中。": {
    "en": "This character version is already in the current world.",
    "zh": "这个角色版本已在当前世界中。"
  },
  "角色版本已加入当前草稿。保存世界时，Core 会再次验证引用。": {
    "en": "The character version was added to the draft. Core will recheck the reference when the world is saved.",
    "zh": "角色版本已加入当前草稿。保存世界时，Core 会再次验证引用。"
  },
  "角色已归档或不可用，请刷新角色库。": {
    "en": "The character is archived or unavailable. Refresh the library.",
    "zh": "角色已归档或不可用，请刷新角色库。"
  },
  "角色版本已不可用，请重新选择。": {
    "en": "The character version is unavailable. Choose again.",
    "zh": "角色版本已不可用，请重新选择。"
  },
  "Development session required. Connect through the trusted local host to access Core.": {
    "en": "Development session required. Connect through the trusted local host to access Core.",
    "zh": "需要开发会话，请通过受信任的本地主机连接 Core。"
  },
  "请先完成尚未填好的世界字段。": {
    "en": "Complete the unfinished world fields first.",
    "zh": "请先完成尚未填好的世界字段。"
  },
  "Resolve draft validation findings before saving.": {
    "en": "Resolve draft validation findings before saving.",
    "zh": "请先修复草稿检查发现的问题。"
  },
  "Connect the trusted AUTHOR development host to save a private world version.": {
    "en": "Connect the trusted AUTHOR development host to save a private world version.",
    "zh": "请连接受信任的作者开发主机，再保存私有世界版本。"
  },
  "Authorized memory metadata loaded from Core.": {
    "en": "Authorized memory metadata loaded from Core.",
    "zh": "已从 Core 读取获准记忆元数据。"
  },
  "Current authorized profile views loaded from Core.": {
    "en": "Current authorized profile views loaded from Core.",
    "zh": "已从 Core 读取当前获准画像视图。"
  },
  "Current wallet read from Core. No balance was changed.": {
    "en": "Current wallet read from Core. No balance was changed.",
    "zh": "已从 Core 读取当前钱包，余额没有变更。"
  },
  "Authorized run snapshot loaded. The original operation was not replayed.": {
    "en": "Authorized run snapshot loaded. The original operation was not replayed.",
    "zh": "已读取获准执行快照，没有重放原始操作。"
  },
  "Baseline revision {revision}{dirty}": {
    "en": "Baseline revision {revision}{dirty}",
    "zh": "基准版本 {revision}{dirty}"
  },
  "Original revision {revision}{dirty}": {
    "en": "Original revision {revision}{dirty}",
    "zh": "原始版本 {revision}{dirty}"
  },
  "{count} local validation findings": {
    "en": "{count} local validation findings",
    "zh": "发现 {count} 项本地检查问题"
  },
  "{count} local validation findings. Core authorization and playtest are still required.": {
    "en": "{count} local validation findings. Core authorization and playtest are still required.",
    "zh": "发现 {count} 项本地检查问题，仍需要 Core 授权和试演。"
  },
  "Scene references an unknown character: {id}.": {
    "en": "Scene references an unknown character: {id}.",
    "zh": "场景引用了未知角色：{id}。"
  },
  "{count} / {maximum} characters": {
    "en": "{count} / {maximum} characters",
    "zh": "{count} / {maximum} 个字符"
  },
  "Character {number}": {
    "en": "Character {number}",
    "zh": "角色 {number}"
  },
  "neutral": {
    "en": "neutral",
    "zh": "自然"
  },
  "smile": {
    "en": "smile",
    "zh": "微笑"
  },
  "sad": {
    "en": "sad",
    "zh": "悲伤"
  },
  "surprised": {
    "en": "surprised",
    "zh": "惊讶"
  },
  "concerned": {
    "en": "concerned",
    "zh": "担忧"
  },
  "angry": {
    "en": "angry",
    "zh": "生气"
  },
  "dialogue": {
    "en": "dialogue",
    "zh": "台词"
  },
  "expression": {
    "en": "expression",
    "zh": "表情"
  },
  "gesture": {
    "en": "gesture",
    "zh": "动作"
  },
  "voice": {
    "en": "voice",
    "zh": "语音"
  },
  "sound": {
    "en": "sound",
    "zh": "音效"
  },
  "transition": {
    "en": "transition",
    "zh": "转场"
  },
  "camera": {
    "en": "camera",
    "zh": "镜头"
  },
  "interaction": {
    "en": "interaction",
    "zh": "互动"
  },
  "checkpoint": {
    "en": "checkpoint",
    "zh": "检查点"
  },
  "background": {
    "en": "background",
    "zh": "背景"
  },
  "未命名世界": {
    "en": "Untitled world",
    "zh": "未命名世界"
  },
  "Versioned Core draft": {
    "en": "Versioned Core draft",
    "zh": "Core 草稿版本"
  },
  "Isolated playtest report": {
    "en": "Isolated playtest report",
    "zh": "隔离试演报告"
  },
  "A matching report must cover content, effective route, assets and platform capabilities.": {
    "en": "A matching report must cover content, effective route, assets and platform capabilities.",
    "zh": "匹配报告必须覆盖内容、实际路由、资产与客户端能力。"
  },
  "Saved package {id}, revision {revision}": {
    "en": "Saved package {id}, revision {revision}",
    "zh": "已保存内容包 {id}，版本 {revision}"
  },
  "从一句故事开始。": {
    "en": "Begin with a story.",
    "zh": "从一句故事开始。"
  },
  "Character illustration: {name}": {
    "en": "Character illustration: {name}",
    "zh": "角色插画：{name}"
  }
} as const satisfies StudioCatalog;

export function mainText(locale:StudioLocale,key:string,params?:StudioParams):string{if(!Object.hasOwn(mainCatalog,key))throw new Error("Unknown built-in Studio text key");return translate(mainCatalog,locale,key as keyof typeof mainCatalog,params);}
export function localizeMainStatus(message:string,locale:StudioLocale):string{if(Object.hasOwn(mainCatalog,message))return mainText(locale,message);const count=/^(\d+) local validation findings(?:\. Core authorization and playtest are still required\.)?$/.exec(message);if(count)return mainText(locale,message.endsWith('required.')?'{count} local validation findings. Core authorization and playtest are still required.':'{count} local validation findings',{count:Number(count[1])});const missing=/^Scene references an unknown character: (de_character_[0-9a-hjkmnp-tv-z]{26})\.$/.exec(message);if(missing)return mainText(locale,'Scene references an unknown character: {id}.',{id:missing[1]!});return localizeStudioStatus(message,locale);}

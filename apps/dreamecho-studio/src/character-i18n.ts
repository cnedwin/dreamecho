import {translate,type StudioCatalog,type StudioLocale} from './i18n-core.ts';
import {localizeStudioStatus} from './status-i18n.ts';

/** Explicit UI copy only. Never pass authored text, URLs or wire values as translation keys. */
export const characterCatalog = {
  'library.discardConfirm':{en:'Discard the unsaved character changes, including incomplete fields? This cannot be undone.',zh:'要丢弃当前角色尚未保存的修改（包括未填写完成的字段）吗？此操作无法撤销。'},
  'import.code.REFERENCE_TARGET_MISSING':{en:'The referenced opening or material is missing. Correct the source or choose it explicitly before adopting.',zh:'缺少所引用的开场或素材。请修正来源，或在采用前明确选择。'},
  'import.code.LOCAL_KEY_COLLISION':{en:'Two source paths produced the same local material key. The import was rejected.',zh:'两条来源路径生成了相同的本地素材键，已拒绝导入。'},
  "import.entry":{"en":"Import character JSON","zh":"导入角色 JSON"},
  "import.title":{"en":"Local character import preview","zh":"本地角色导入预览"},
  "import.intro":{"en":"Choose one source format and a single local JSON file, or paste JSON. Previewing does not save. Media addresses remain text.","zh":"请选择一种来源格式，读取单个本地 JSON 文件或粘贴 JSON。预览不会保存；媒体地址仅作为文字。"},
  "import.format":{"en":"Source format","zh":"来源格式"},
  "import.selectFormat":{"en":"Choose source format explicitly","zh":"请明确选择来源格式"},
  "import.format.dreamecho":{"en":"DreamEcho definition V1 / V2 / V3","zh":"DreamEcho 定义 V1 / V2 / V3"},
  "import.format.jtgo_rolecontent":{"en":"JTGO nested roleContent","zh":"JTGO 嵌套 roleContent"},
  "import.format.jtgo_stored_flat":{"en":"JTGO stored flat role","zh":"JTGO 已存储平铺角色"},
  "import.format.wishhh_rolecontent":{"en":"Wishhh nested roleContent","zh":"Wishhh 嵌套 roleContent"},
  "import.format.wishhh_ugc":{"en":"Wishhh UGC content","zh":"Wishhh UGC 角色内容"},
  "import.format.wishhh_flat":{"en":"Wishhh flat role","zh":"Wishhh 平铺角色"},
  "import.file":{"en":"Single UTF-8 JSON file (up to 524,288 bytes)","zh":"单个 UTF-8 JSON 文件（最多 524,288 字节）"},
  "import.fileName":{"en":"Selected file:","zh":"所选文件："},
  "import.paste":{"en":"JSON source (editable local text)","zh":"JSON 原文（可编辑本地文本）"},
  "import.preview":{"en":"Preview mapping","zh":"预览字段映射"},
  "import.pending":{"en":"Reading or checking the local import…","zh":"正在读取或检查本地导入…"},
  "import.summary":{"en":"{bytes} source bytes · {count} diagnostic entries","zh":"来源共 {bytes} 字节 · {count} 条诊断"},
  "import.sourceHash":{"en":"Original UTF-8 SHA-256:","zh":"原始 UTF-8 SHA-256："},
  "import.mapped":{"en":"Mapped","zh":"已映射"},
  "import.preserved":{"en":"Source only","zh":"仅保留来源"},
  "import.unsupported":{"en":"Unsupported","zh":"不支持采用"},
  "import.error":{"en":"Error","zh":"错误"},
  "import.ledger":{"en":"Complete source leaf mapping report","zh":"完整来源叶值映射报告"},
  "import.pointer":{"en":"Source pointer","zh":"来源路径"},
  "import.raw":{"en":"Exact source JSON","zh":"精确来源 JSON"},
  "import.disposition":{"en":"Disposition","zh":"处理方式"},
  "import.targets":{"en":"Candidate target paths","zh":"候选目标路径"},
  "import.reason":{"en":"Explanation","zh":"说明"},
  "import.root":{"en":"(root)","zh":"（根对象）"},
  "import.noReason":{"en":"No additional diagnostic","zh":"无附加诊断"},
  "import.defaults":{"en":"Generated local preset values ({count})","zh":"生成的本地预设值（{count} 项）"},
  "import.defaultsNote":{"en":"These target values come from the local base preset, not the source.","zh":"这些目标值来自本地基础预设，并非来源数据。"},
  "import.candidate":{"en":"Read-only V3 candidate","zh":"只读 V3 候选定义"},
  "import.blocked":{"en":"This report contains blocking errors or no valid complete candidate. Exclusion cannot bypass an error.","zh":"报告中有阻断错误，或没有合法完整候选；勾选排除不能绕过错误。"},
  "import.downloadOriginal":{"en":"Download original JSON","zh":"下载原始 JSON"},
  "import.downloadReport":{"en":"Download mapping report","zh":"下载映射报告"},
  "import.excludeAck":{"en":"I explicitly exclude every source-only and unsupported item from the new draft. Their exact values remain only in this local report and the original JSON.","zh":"我明确排除所有“仅保留来源”和“不支持采用”的项目，不将其写入新草稿。精确原值仅保留在本地报告与原始 JSON 中。"},
  "import.replaceAck":{"en":"I confirm replacing the current local editor draft with a new character draft.","zh":"我确认用全新角色草稿替换当前本地编辑草稿。"},
  "import.adopt":{"en":"Adopt as new local draft","zh":"采用为全新本地草稿"},
  "import.adoptVersion":{"en":"Adopt as new local V{version} draft","zh":"采用为全新本地 V{version} 草稿"},
  "import.adopted":{"en":"Imported character is a new local draft. Review it and save explicitly.","zh":"已采用为全新本地角色草稿。请检查后明确点击保存。"},
  "import.code.SOURCE_PREVIEW_BUDGET_EXCEEDED":{"en":"The source exceeds the byte, depth, node or object-member limit.","zh":"来源超过字节、嵌套深度、节点或对象成员上限。"},
  "import.code.JSON_INVALID_UTF8":{"en":"The source is not valid UTF-8.","zh":"来源不是有效的 UTF-8。"},
  "import.code.JSON_INVALID_UNICODE_SCALAR":{"en":"The source contains an isolated Unicode surrogate.","zh":"来源包含孤立的 Unicode 代理字符。"},
  "import.code.JSON_INVALID_SYNTAX":{"en":"The source is not valid JSON. UTF-8 BOM is not accepted.","zh":"来源不是有效 JSON；不接受 UTF-8 BOM。"},
  "import.code.JSON_OBJECT_REQUIRED":{"en":"The source must be one JSON object.","zh":"来源必须是单个 JSON 对象。"},
  "import.code.DUPLICATE_JSON_KEY":{"en":"The source contains duplicate object keys.","zh":"来源包含重复的对象键。"},
  "import.code.DIAGNOSTIC_BUDGET_EXCEEDED":{"en":"The source exceeds the complete diagnostic-report limit.","zh":"来源超过完整诊断报告条目上限。"},
  "import.code.FIELD_MAPPED":{"en":"Mapped without changing the source value.","zh":"保持来源值完成映射。"},
  "import.code.EMPTY_VALUE_PRESERVED":{"en":"This empty or null source value remains source-only.","zh":"该空值或 null 仅保留于来源。"},
  "import.code.EMPTY_SOURCE_CONTAINER":{"en":"This empty source container remains source-only.","zh":"该来源空容器仅保留于来源。"},
  "import.code.UNKNOWN_SOURCE_FIELD":{"en":"This source field has no supported target.","zh":"该来源字段没有受支持的目标。"},
  "import.code.SOURCE_SYSTEM_FIELD":{"en":"System data is retained as source evidence only.","zh":"系统数据仅保留为来源证据。"},
  "import.code.STORY_SOURCE_ONLY":{"en":"Story and world rules remain source-only and are not executed.","zh":"故事与世界规则仅保留于来源，不会执行。"},
  "import.code.TYPE_MISMATCH":{"en":"The source type does not match the target field.","zh":"来源类型与目标字段不匹配。"},
  "import.code.TYPE_NULL_UNSUPPORTED":{"en":"The target does not accept this null value.","zh":"目标不接受此 null 值。"},
  "import.code.INTEGER_TOKEN_REQUIRED":{"en":"This field requires an exact integer token without a fraction or exponent.","zh":"该字段需要不含小数或指数的精确整数标记。"},
  "import.code.INTEGER_RANGE":{"en":"The source integer is outside the target range.","zh":"来源整数超出目标范围。"},
  "import.code.ALIAS_CONFLICT":{"en":"Source aliases conflict; no alias was chosen.","zh":"来源别名互相冲突，未选择任何一项。"},
  "import.code.FORMAT_AMBIGUOUS":{"en":"Mixed nested and flat source fields make this format ambiguous.","zh":"嵌套与平铺主体混用，来源格式存在歧义。"},
  "import.code.TARGET_CONSTRAINT":{"en":"The value violates a target field constraint.","zh":"该值不符合目标字段约束。"},
  "import.code.TARGET_VALIDATION_FAILED":{"en":"The complete candidate fails strict validation.","zh":"完整候选未通过严格校验。"},
  "import.code.TARGET_BODY_BUDGET_EXCEEDED":{"en":"The complete candidate exceeds the character body limit.","zh":"完整候选超过角色正文大小上限。"},
  "import.code.TARGET_REQUEST_BUDGET_EXCEEDED":{"en":"The candidate exceeds the existing save-request limit.","zh":"候选超过现有保存请求大小上限。"},
  "import.code.HTTPS_LOCATOR_UNSUPPORTED":{"en":"The material address is not a supported HTTPS declaration.","zh":"素材地址不是受支持的 HTTPS 声明。"},
  "import.code.INCOMPLETE_PROVIDER_DECLARATION":{"en":"The provider declaration is incomplete and was not guessed.","zh":"提供方声明不完整，未推断补全。"},
  "import.code.SOURCE_IDENTIFIER_ONLY":{"en":"The original identifier is source evidence, not a new character identifier.","zh":"原标识仅作为来源证据，不作为新角色标识。"},
  "import.code.DEFAULT_SAMPLE_AMBIGUOUS":{"en":"The default sample is ambiguous; choose it after import.","zh":"默认样本存在歧义，请在导入后选择。"},
  "import.code.DEFAULT_SAMPLE_NOT_FOUND":{"en":"The declared default sample was not found.","zh":"未找到声明的默认样本。"},
  "import.code.CUSTOM_SAMPLE_REQUIRES_CHOICE":{"en":"A custom sample requires an explicit target choice.","zh":"自定义样本需要明确选择目标。"},
  "import.code.REFERENCE_SLOT_EMPTY":{"en":"The referenced material slot is empty.","zh":"被引用的素材槽为空。"},
  "import.code.USAGE_SCOPE_UNSUPPORTED":{"en":"The declared usage scope has no supported target.","zh":"声明的使用范围没有受支持的目标。"},
  "import.code.VISIBILITY_INTENT_ONLY":{"en":"Visibility is a source declaration and grants no publication permission.","zh":"可见性仅是来源声明，不授予发布权限。"},
  "import.code.IMPORT_PREVIEW_FAILED":{"en":"The local preview could not be completed. Check the source and try again.","zh":"无法完成本地预览，请检查来源后重试。"},
  "import.code.IMPORT_FILE_READ_FAILED":{"en":"The local file could not be read. Select it again.","zh":"无法读取本地文件，请重新选择。"},
  "import.code.IMPORT_FORMAT_REQUIRED":{"en":"Choose the source format before previewing.","zh":"请先选择来源格式再预览。"},
  "import.code.IMPORT_ADOPTION_STALE":{"en":"The editor or session changed. Preview again before adopting.","zh":"编辑器或会话已变化，请重新预览后采用。"},
  'Apparent age declaration':{en:'Apparent age declaration',zh:'表观年龄声明'},
  'Human declaration':{en:'Human declaration',zh:'是否人类声明'},
  'Occupation in English':{en:'Occupation in English',zh:'英文职业声明'},
  'Intimacy level declaration':{en:'Intimacy level declaration',zh:'亲密程度声明'},
  'Relationship mode declaration':{en:'Relationship mode declaration',zh:'关系模式声明'},
  'Narrative mode declaration':{en:'Narrative mode declaration',zh:'叙事模式声明'},
  'Audition language dictionary key':{en:'Audition language dictionary key',zh:'试听语言字典键'},
  'Style prompt variants':{en:'Style prompt variants',zh:'风格提示词变体'},
  'Style prompt variant':{en:'Style prompt variant',zh:'风格提示词变体条目'},
  'Literal style key':{en:'Literal style key',zh:'原始风格键'},
  'field.uniqueStyleKeys':{en:'Style keys must be unique, including the empty key. Keep each literal key once.',zh:'风格键必须唯一，包括空键；每个原始键只能保留一次。'},
  'library.basePreset':{en:'DreamEcho base preset V1',zh:'DreamEcho 基础预设 V1'},
  'library.applyBasePreset':{en:'Apply base preset V1',zh:'采用基础预设 V1'},
  'status.basePreset':{en:'Base character preset V1 is a local draft. Save it as a new version; private declarations are not runtime permissions.',zh:'基础角色预设 V1 仍是本地草稿。保存会创建新版本；私有声明不授予运行时权限。'},
  "Local key": {
    "en": "Local key",
    "zh": "本地键"
  },
  "Tag": {
    "en": "Tag",
    "zh": "标签"
  },
  "Custom instructions": {
    "en": "Custom instructions",
    "zh": "自定义说明"
  },
  "Model declaration": {
    "en": "Model declaration",
    "zh": "模型声明"
  },
  "Provider declaration": {
    "en": "Provider declaration",
    "zh": "提供方声明"
  },
  "Catalogue key": {
    "en": "Catalogue key",
    "zh": "目录键"
  },
  "Voice binding declaration": {
    "en": "Voice binding declaration",
    "zh": "音色绑定声明"
  },
  "Provider": {
    "en": "Provider",
    "zh": "提供方"
  },
  "Voice key declaration": {
    "en": "Voice key declaration",
    "zh": "音色键声明"
  },
  "Voice label": {
    "en": "Voice label",
    "zh": "音色名称"
  },
  "Language declaration": {
    "en": "Language declaration",
    "zh": "语言声明"
  },
  "Clone source audio": {
    "en": "Clone source audio",
    "zh": "克隆来源音频"
  },
  "Clone label": {
    "en": "Clone label",
    "zh": "克隆名称"
  },
  "Scenario": {
    "en": "Scenario",
    "zh": "使用场景"
  },
  "Opening reference": {
    "en": "Opening reference",
    "zh": "开场引用"
  },
  "Material locator declaration": {
    "en": "Material locator declaration",
    "zh": "素材位置声明"
  },
  "HTTPS URL (stored only)": {
    "en": "HTTPS URL (stored only)",
    "zh": "HTTPS 地址（仅保存数据）"
  },
  "Upload label (no upload receipt)": {
    "en": "Upload label (no upload receipt)",
    "zh": "上传标记（不代表已上传）"
  },
  "Language preference": {
    "en": "Language preference",
    "zh": "语言偏好"
  },
  "Language tag": {
    "en": "Language tag",
    "zh": "语言标签"
  },
  "Speed declaration": {
    "en": "Speed declaration",
    "zh": "语速声明"
  },
  "Expression preferences": {
    "en": "Expression preferences",
    "zh": "表达偏好"
  },
  "Enable declared preferences": {
    "en": "Enable declared preferences",
    "zh": "启用所声明的偏好"
  },
  "Tone": {
    "en": "Tone",
    "zh": "语气"
  },
  "Verbosity": {
    "en": "Verbosity",
    "zh": "详略程度"
  },
  "Help style": {
    "en": "Help style",
    "zh": "协助方式"
  },
  "Expression notes": {
    "en": "Expression notes",
    "zh": "表达备注"
  },
  "Emotion offsets": {
    "en": "Emotion offsets",
    "zh": "情绪语速偏移"
  },
  "angry offset": {
    "en": "angry offset",
    "zh": "愤怒时的偏移"
  },
  "excited offset": {
    "en": "excited offset",
    "zh": "兴奋时的偏移"
  },
  "teasing offset": {
    "en": "teasing offset",
    "zh": "调侃时的偏移"
  },
  "daily offset": {
    "en": "daily offset",
    "zh": "日常时的偏移"
  },
  "shy offset": {
    "en": "shy offset",
    "zh": "害羞时的偏移"
  },
  "gentle offset": {
    "en": "gentle offset",
    "zh": "温柔时的偏移"
  },
  "storytelling offset": {
    "en": "storytelling offset",
    "zh": "叙述时的偏移"
  },
  "whisper offset": {
    "en": "whisper offset",
    "zh": "低语时的偏移"
  },
  "Dynamic speed declaration": {
    "en": "Dynamic speed declaration",
    "zh": "动态语速声明"
  },
  "Enable dynamic speed declaration": {
    "en": "Enable dynamic speed declaration",
    "zh": "启用动态语速声明"
  },
  "Minimum": {
    "en": "Minimum",
    "zh": "最小值"
  },
  "Maximum": {
    "en": "Maximum",
    "zh": "最大值"
  },
  "Voice performance declaration": {
    "en": "Voice performance declaration",
    "zh": "声音演绎声明"
  },
  "Pace": {
    "en": "Pace",
    "zh": "节奏"
  },
  "Expressiveness": {
    "en": "Expressiveness",
    "zh": "表现力"
  },
  "Pause style": {
    "en": "Pause style",
    "zh": "停顿风格"
  },
  "Direction": {
    "en": "Direction",
    "zh": "演绎指导"
  },
  "Environment": {
    "en": "Environment",
    "zh": "环境"
  },
  "Delivery": {
    "en": "Delivery",
    "zh": "表达方式"
  },
  "Subtext": {
    "en": "Subtext",
    "zh": "潜台词"
  },
  "Display name": {
    "en": "Display name",
    "zh": "显示名称"
  },
  "Public description": {
    "en": "Public description",
    "zh": "公开介绍"
  },
  "Catalog tags": {
    "en": "Catalog tags",
    "zh": "目录标签"
  },
  "Typed attributes": {
    "en": "Typed attributes",
    "zh": "类型化属性"
  },
  "Attribute": {
    "en": "Attribute",
    "zh": "属性"
  },
  "Namespace": {
    "en": "Namespace",
    "zh": "命名空间"
  },
  "Attribute key": {
    "en": "Attribute key",
    "zh": "属性键"
  },
  "Attribute format": {
    "en": "Attribute format",
    "zh": "属性格式"
  },
  "Value type": {
    "en": "Value type",
    "zh": "值类型"
  },
  "Text value": {
    "en": "Text value",
    "zh": "文本值"
  },
  "Integer value": {
    "en": "Integer value",
    "zh": "整数值"
  },
  "Boolean value": {
    "en": "Boolean value",
    "zh": "布尔值"
  },
  "Author profile": {
    "en": "Author profile",
    "zh": "作者私有角色资料"
  },
  "Gender declaration": {
    "en": "Gender declaration",
    "zh": "性别设定"
  },
  "Fictional age": {
    "en": "Fictional age",
    "zh": "虚构年龄"
  },
  "Occupation": {
    "en": "Occupation",
    "zh": "职业"
  },
  "City": {
    "en": "City",
    "zh": "城市"
  },
  "Headline": {
    "en": "Headline",
    "zh": "角色短介绍"
  },
  "Genre tags": {
    "en": "Genre tags",
    "zh": "题材标签"
  },
  "Personality tags": {
    "en": "Personality tags",
    "zh": "性格标签"
  },
  "Private portrayal": {
    "en": "Private portrayal",
    "zh": "私有人设"
  },
  "Background story": {
    "en": "Background story",
    "zh": "背景故事"
  },
  "Opening background": {
    "en": "Opening background",
    "zh": "开场背景"
  },
  "Speaking style": {
    "en": "Speaking style",
    "zh": "说话风格"
  },
  "Boundaries": {
    "en": "Boundaries",
    "zh": "互动边界"
  },
  "Relationship setting": {
    "en": "Relationship setting",
    "zh": "关系设定"
  },
  "Character notes": {
    "en": "Character notes",
    "zh": "角色备注"
  },
  "Welcome messages": {
    "en": "Welcome messages",
    "zh": "欢迎语列表"
  },
  "Welcome message": {
    "en": "Welcome message",
    "zh": "欢迎语"
  },
  "Welcome label": {
    "en": "Welcome label",
    "zh": "欢迎语名称"
  },
  "Default welcome message": {
    "en": "Default welcome message",
    "zh": "默认欢迎语"
  },
  "Example dialogues": {
    "en": "Example dialogues",
    "zh": "示例对话列表"
  },
  "Example dialogue": {
    "en": "Example dialogue",
    "zh": "示例对话"
  },
  "Example user text": {
    "en": "Example user text",
    "zh": "示例用户话语"
  },
  "Example character text": {
    "en": "Example character text",
    "zh": "示例角色话语"
  },
  "Authored knowledge declarations": {
    "en": "Authored knowledge declarations",
    "zh": "作者知识声明"
  },
  "Literal keyword entries": {
    "en": "Literal keyword entries",
    "zh": "字面关键词条目"
  },
  "Knowledge entry": {
    "en": "Knowledge entry",
    "zh": "知识条目"
  },
  "Literal keyword": {
    "en": "Literal keyword",
    "zh": "字面关键词"
  },
  "Authored conditional content": {
    "en": "Authored conditional content",
    "zh": "作者编写的条件内容"
  },
  "Media declarations": {
    "en": "Media declarations",
    "zh": "媒体声明"
  },
  "Materials": {
    "en": "Materials",
    "zh": "素材列表"
  },
  "Material": {
    "en": "Material",
    "zh": "素材"
  },
  "Material kind": {
    "en": "Material kind",
    "zh": "素材类型"
  },
  "Material label": {
    "en": "Material label",
    "zh": "素材名称"
  },
  "Portrait material": {
    "en": "Portrait material",
    "zh": "立绘素材"
  },
  "Motion material": {
    "en": "Motion material",
    "zh": "动态素材"
  },
  "Voice declarations": {
    "en": "Voice declarations",
    "zh": "声音声明"
  },
  "Voice characteristics": {
    "en": "Voice characteristics",
    "zh": "声音特征"
  },
  "TTS style declaration": {
    "en": "TTS style declaration",
    "zh": "语音合成风格声明"
  },
  "Voice sample declarations": {
    "en": "Voice sample declarations",
    "zh": "声音样例声明"
  },
  "Voice sample": {
    "en": "Voice sample",
    "zh": "声音样例"
  },
  "Sample label": {
    "en": "Sample label",
    "zh": "样例名称"
  },
  "Audio material": {
    "en": "Audio material",
    "zh": "音频素材"
  },
  "Default voice sample": {
    "en": "Default voice sample",
    "zh": "默认声音样例"
  },
  "Creation specifications": {
    "en": "Creation specifications",
    "zh": "创作规格"
  },
  "Image specification": {
    "en": "Image specification",
    "zh": "图像创作规格"
  },
  "Style label": {
    "en": "Style label",
    "zh": "风格名称"
  },
  "Image prompt (not executed)": {
    "en": "Image prompt (not executed)",
    "zh": "图像提示词（不执行生成）"
  },
  "Input image": {
    "en": "Input image",
    "zh": "输入图像"
  },
  "Image references": {
    "en": "Image references",
    "zh": "图像参考列表"
  },
  "Reference image": {
    "en": "Reference image",
    "zh": "参考图像"
  },
  "Desired image count": {
    "en": "Desired image count",
    "zh": "期望图像数量"
  },
  "Image candidates": {
    "en": "Image candidates",
    "zh": "图像候选列表"
  },
  "Candidate image": {
    "en": "Candidate image",
    "zh": "候选图像"
  },
  "Motion specification": {
    "en": "Motion specification",
    "zh": "动态创作规格"
  },
  "Motion prompt (not executed)": {
    "en": "Motion prompt (not executed)",
    "zh": "动态提示词（不执行生成）"
  },
  "First frame": {
    "en": "First frame",
    "zh": "首帧"
  },
  "Motion references": {
    "en": "Motion references",
    "zh": "动态参考列表"
  },
  "Desired duration in seconds": {
    "en": "Desired duration in seconds",
    "zh": "期望时长（秒）"
  },
  "Video candidates": {
    "en": "Video candidates",
    "zh": "视频候选列表"
  },
  "Candidate video": {
    "en": "Candidate video",
    "zh": "候选视频"
  },
  "Voice clone specification": {
    "en": "Voice clone specification",
    "zh": "声音克隆规格"
  },
  "Source audio": {
    "en": "Source audio",
    "zh": "来源音频"
  },
  "Clone candidates": {
    "en": "Clone candidates",
    "zh": "克隆候选列表"
  },
  "Clone candidate": {
    "en": "Clone candidate",
    "zh": "克隆候选"
  },
  "Candidate label": {
    "en": "Candidate label",
    "zh": "候选名称"
  },
  "Candidate sample audio": {
    "en": "Candidate sample audio",
    "zh": "候选样例音频"
  },
  "Audition specifications": {
    "en": "Audition specifications",
    "zh": "试听创作规格列表"
  },
  "Audition specification": {
    "en": "Audition specification",
    "zh": "试听创作规格"
  },
  "Audition text": {
    "en": "Audition text",
    "zh": "试听文本"
  },
  "Audition style": {
    "en": "Audition style",
    "zh": "试听风格"
  },
  "Candidate audition audio": {
    "en": "Candidate audition audio",
    "zh": "候选试听音频"
  },
  "Distribution intent": {
    "en": "Distribution intent",
    "zh": "使用与发布意图"
  },
  "Intended use": {
    "en": "Intended use",
    "zh": "预期用途"
  },
  "Planned visibility": {
    "en": "Planned visibility",
    "zh": "计划可见性"
  },
  "library.title": {
    "en": "Character library",
    "zh": "角色库"
  },
  "library.aria": {
    "en": "Private character library",
    "zh": "私有角色库"
  },
  "library.intro": {
    "en": "Reusable private characters, separate from story actors and player memory. Saving a character does not publish it.",
    "zh": "可复用的私有角色，与故事演员和玩家记忆分开管理。保存角色不会将其发布。"
  },
  "library.search": {
    "en": "Search name or public description",
    "zh": "搜索名称或公开介绍"
  },
  "library.tagFilter": {
    "en": "Exact tag filter",
    "zh": "精确标签筛选"
  },
  "library.status": {
    "en": "Status",
    "zh": "状态"
  },
  "library.searchButton": {
    "en": "Search private library",
    "zh": "搜索私有角色库"
  },
  "library.new": {
    "en": "New character",
    "zh": "新建角色"
  },
  "library.connect": {
    "en": "Connect an author session to read or save the private library. Local fields do not create server records.",
    "zh": "请连接作者会话后读取或保存私有角色库。本地填写不会建立服务器记录。"
  },
  "library.reading": {
    "en": "Reading the private catalog…",
    "zh": "正在读取私有目录…"
  },
  "library.results": {
    "en": "Character search results",
    "zh": "角色搜索结果"
  },
  "library.emptyPage": {
    "en": "No matching characters on this page.",
    "zh": "本页没有匹配的角色。"
  },
  "library.itemMeta": {
    "en": "Revision {revision} · {status} · {tags}",
    "zh": "修订版 {revision} · {status} · {tags}"
  },
  "library.noTags": {
    "en": "No tags",
    "zh": "无标签"
  },
  "library.watermark": {
    "en": "Catalog watermark {watermark}. This is a versioned page, not a total usage count.",
    "zh": "目录水位 {watermark}。这是带版本的分页，不是使用总量统计。"
  },
  "library.nextPage": {
    "en": "Next catalog page",
    "zh": "目录下一页"
  },
  "library.characterId": {
    "en": "Character ID",
    "zh": "角色 ID"
  },
  "library.load": {
    "en": "Load current character",
    "zh": "加载角色当前版本"
  },
  "library.format": {
    "en": "Card format: {format}",
    "zh": "角色卡格式：{format}"
  },
  "library.formatV1": {
    "en": "Legacy simple card",
    "zh": "旧简卡"
  },
  "library.formatV2": {
    "en": "Earlier full card (wire format 2)",
    "zh": "既有完整卡（数据格式 2）"
  },
  "library.legacyNote": {
    "en": "Reading and ordinary edits preserve this saved format. Explicitly applying the base preset retains all existing values and adds the new declarations to a local draft; saving creates a new version.",
    "zh": "读取和普通编辑保持原保存格式。明确采用基础预设会保留全部已有值，并为本地草稿加入新声明；保存才会创建新版本。"
  },
  "library.enableV2": {
    "en": "Enable full V2 character card",
    "zh": "启用完整 V2 角色卡"
  },
  "library.v2Note": {
    "en": "All new sections are author-only data. Saving does not activate new runtime behavior, upload media or publish the character.",
    "zh": "所有新增分区均为作者私有资料。保存不会激活新的运行时行为、上传媒体或发布角色。"
  },
  "library.validation": {
    "en": "Complete the required fields. Names use 1–100 characters; descriptions 1–4000; each unique tag 1–40. Complete every recorded group, unique local or style key, material reference and numeric draft. The complete byte budget also applies.",
    "zh": "请完善必填项：名称为 1–100 个字符，介绍为 1–4000 个字符，每个唯一标签为 1–40 个字符。各声明分区、本地键或风格键的唯一性、素材引用和数字草稿须完整有效，并满足完整对象的字节预算。"
  },
  "library.baseline": {
    "en": "Baseline revision {revision} · {status}{dirty}",
    "zh": "工作基线修订版 {revision} · {status}{dirty}"
  },
  "library.unsaved": {
    "en": " · Local edits not saved",
    "zh": " · 本地修改尚未保存"
  },
  "library.exactTag": {
    "en": "Exact version tag",
    "zh": "精确版本标签"
  },
  "library.archivedNote": {
    "en": "This asset is archived. Historical text remains readable; new edits and new story adoption are blocked.",
    "zh": "该角色已归档。历史内容仍可读取，但不允许继续编辑或新采用到故事。"
  },
  "library.save": {
    "en": "Save character",
    "zh": "保存角色"
  },
  "library.saveRevision": {
    "en": "Save character as a new version",
    "zh": "保存角色为新版本"
  },
  "library.use": {
    "en": "Use saved version in story",
    "zh": "在故事中使用已保存版本"
  },
  "library.archive": {
    "en": "Archive character…",
    "zh": "归档角色…"
  },
  "library.archiveNote": {
    "en": "Archive creates a new version that blocks new story adoption. It retains the definition and existing story references; it does not erase content.",
    "zh": "归档会创建一个不再允许新采用到故事的版本，同时保留角色定义与现有故事引用；归档不会擦除内容。"
  },
  "library.archiveConfirm": {
    "en": "Confirm archive",
    "zh": "确认归档"
  },
  "library.keepActive": {
    "en": "Keep active",
    "zh": "保持活跃"
  },
  "library.unknownNote": {
    "en": "The original outcome is unknown. New writes and target changes stay blocked; this library will only inspect the original receipt.",
    "zh": "原操作结果未知。新写入与目标切换仍被阻止；此时只能查询原操作回执。"
  },
  "library.conflictNote": {
    "en": "Your text and old tag are preserved. Read current, compare, then explicitly use a loaded baseline.",
    "zh": "你的文本和原版本标签已保留。请读取当前版本、对照差异，再明确采用已加载的工作基线。"
  },
  "library.history": {
    "en": "Read an exact historical revision",
    "zh": "读取精确历史修订版"
  },
  "library.revision": {
    "en": "Revision",
    "zh": "修订版"
  },
  "library.readRevision": {
    "en": "Read character revision",
    "zh": "读取角色修订版"
  },
  "library.loaded": {
    "en": "Loaded revision {revision} · {status} · {availability}",
    "zh": "已加载修订版 {revision} · {status} · {availability}"
  },
  "library.loadedNote": {
    "en": "Reading does not replace local edits or prove an unknown operation.",
    "zh": "读取不会替换本地修改，也不能证明结果未知的原操作已经提交。"
  },
  "library.useLoaded": {
    "en": "Use loaded version as editor baseline",
    "zh": "将已加载版本设为编辑基线"
  },
  "library.original": {
    "en": "Original character operation · {phase}",
    "zh": "角色原操作 · {phase}"
  },
  "library.inspectOriginal": {
    "en": "Inspect original character operation",
    "zh": "查询角色原操作"
  },
  "library.knownCommit": {
    "en": "Known committed revision {revision}. The receipt is not a current adoption grant.",
    "zh": "已确认提交的修订版为 {revision}。该回执不是当前采用授权。"
  },
  "library.copied": {
    "en": "Inspect a copied original reference",
    "zh": "查询复制的原操作引用"
  },
  "library.operation": {
    "en": "Operation",
    "zh": "操作"
  },
  "library.originalAssetId": {
    "en": "Original character asset ID",
    "zh": "原角色资源 ID"
  },
  "library.originalKey": {
    "en": "Original key",
    "zh": "原幂等键"
  },
  "library.originalFingerprint": {
    "en": "Original request fingerprint",
    "zh": "原请求指纹"
  },
  "library.inspectReadOnly": {
    "en": "Inspect without writing",
    "zh": "仅查询，不写入"
  },
  "library.adoptSuccess": {
    "en": "The exact saved version was offered to the story editor. Check its pending or saved association there.",
    "zh": "精确的已保存版本已交给故事编辑器。请在故事编辑器中查看待保存或已保存的关联。"
  },
  "library.adoptFailure": {
    "en": "The story association was not completed. Your saved character is still in the library.",
    "zh": "故事关联未完成；已保存的角色仍保留在角色库中。"
  },
  "field.integer": {
    "en": "Integer",
    "zh": "整数"
  },
  "field.decimal": {
    "en": "Decimal",
    "zh": "小数"
  },
  "field.numberRange": {
    "en": "{kind} from {minimum} to {maximum}.",
    "zh": "{kind}范围：{minimum} 至 {maximum}。"
  },
  "field.incompleteNumber": {
    "en": "Complete this number before saving.",
    "zh": "请先填写完整有效的数字再保存。"
  },
  "field.arrayCount": {
    "en": "{label} · {current}/{maximum}",
    "zh": "{label} · {current}/{maximum}"
  },
  "field.removeItem": {
    "en": "Remove item {index}: {label}",
    "zh": "移除第 {index} 项：{label}"
  },
  "field.addItem": {
    "en": "Add item: {label}",
    "zh": "添加条目：{label}"
  },
  "field.record": {
    "en": "Record this declaration",
    "zh": "记录此项声明"
  },
  "field.scalarCount": {
    "en": "{current}/{maximum} characters",
    "zh": "{current}/{maximum} 个字符"
  },
  "field.literal": {
    "en": "{label}: {value}",
    "zh": "{label}：{value}"
  },
  "field.referenceMissing": {
    "en": "Missing reference: {key}",
    "zh": "缺失的引用：{key}"
  },
  "field.referenceFix": {
    "en": "Fix this missing reference before saving.",
    "zh": "请先修复缺失的引用再保存。"
  },
  "field.notSet": {
    "en": "Not set",
    "zh": "未设置"
  },
  "field.chooseReference": {
    "en": "Choose an existing reference",
    "zh": "选择已有引用"
  },
  "field.declarationType": {
    "en": "Declaration type",
    "zh": "声明类型"
  },
  "section.public": {
    "en": "Public base",
    "zh": "公开基础资料"
  },
  "section.publicNote": {
    "en": "Only the display name and public description are copied into the current story. Tags are private catalog labels; attributes are inert data.",
    "zh": "当前故事仅复制显示名称与公开介绍。标签是私有目录标记，类型化属性只作为数据保存。"
  },
  "section.profile": {
    "en": "Author-only profile",
    "zh": "作者私有角色资料"
  },
  "section.profileNote": {
    "en": "These fictional declarations are saved privately. They do not verify the player identity or enter the current story automatically.",
    "zh": "这些虚构设定将私有保存，不用于核验玩家身份，也不会自动进入当前故事。"
  },
  "section.private": {
    "en": "Private portrayal and knowledge",
    "zh": "私有人设与知识声明"
  },
  "section.privateNote": {
    "en": "Author-only declarations. Welcome messages, examples and literal keyword entries are not sent messages, acquired memories or active runtime instructions.",
    "zh": "仅供作者使用的声明。欢迎语、示例对话和字面关键词条目不是已发送消息、已获知记忆或已生效的运行时指令。"
  },
  "section.media": {
    "en": "Media and voice declarations",
    "zh": "媒体与声音声明"
  },
  "section.mediaNote": {
    "en": "Stored data only. URLs are never fetched or played here. Upload labels, provider voices and clone materials do not prove availability, rights or registration.",
    "zh": "仅保存数据，此处不会获取或播放地址中的资源。上传标记、提供方音色与克隆素材不代表资源可用、权利有效或已完成注册。"
  },
  "section.creation": {
    "en": "Creation specifications and distribution intent",
    "zh": "创作规格与使用发布意图"
  },
  "section.creationNote": {
    "en": "No generation, cloning, audition, publication or recommendation is performed. Candidate material keys are author records, not completed task receipts. Planned visibility does not change actual access.",
    "zh": "此处不执行生成、克隆、试听、发布或推荐。候选素材键只是作者记录，并非已完成任务的回执；计划可见性不会改变实际访问权限。"
  },
  "option.active": {
    "en": "Active",
    "zh": "活跃"
  },
  "option.archived": {
    "en": "Archived",
    "zh": "已归档"
  },
  "option.all": {
    "en": "All",
    "zh": "全部"
  },
  "option.available": {
    "en": "Available",
    "zh": "可读取"
  },
  "option.erased": {
    "en": "Erased",
    "zh": "已擦除"
  },
  "option.idle": {
    "en": "Idle",
    "zh": "尚未开始"
  },
  "option.local": {
    "en": "Local draft",
    "zh": "本地草稿"
  },
  "option.saving": {
    "en": "Saving",
    "zh": "正在保存"
  },
  "option.unknown": {
    "en": "Outcome unknown",
    "zh": "结果未知"
  },
  "option.saved": {
    "en": "Saved",
    "zh": "已保存"
  },
  "option.conflict": {
    "en": "Conflict",
    "zh": "版本冲突"
  },
  "option.rejected": {
    "en": "Not accepted",
    "zh": "未被接受"
  },
  "option.disposed": {
    "en": "Session cleared",
    "zh": "会话已清理"
  },
  "option.character.create": {
    "en": "Create",
    "zh": "新建"
  },
  "option.character.update": {
    "en": "Update",
    "zh": "更新"
  },
  "option.character.archive": {
    "en": "Archive",
    "zh": "归档"
  },
  "option.text": {
    "en": "Text",
    "zh": "文本"
  },
  "option.integer": {
    "en": "Integer",
    "zh": "整数"
  },
  "option.boolean": {
    "en": "Boolean",
    "zh": "布尔值"
  },
  "option.unspecified": {
    "en": "Unspecified",
    "zh": "未指定"
  },
  "option.warm": {
    "en": "Warm",
    "zh": "温暖"
  },
  "option.professional": {
    "en": "Professional",
    "zh": "专业"
  },
  "option.playful": {
    "en": "Playful",
    "zh": "俏皮"
  },
  "option.gentle": {
    "en": "Gentle",
    "zh": "温柔"
  },
  "option.direct": {
    "en": "Direct",
    "zh": "直接"
  },
  "option.custom": {
    "en": "Custom",
    "zh": "自定义"
  },
  "option.brief": {
    "en": "Brief",
    "zh": "简短"
  },
  "option.balanced": {
    "en": "Balanced",
    "zh": "适中"
  },
  "option.detailed": {
    "en": "Detailed",
    "zh": "详细"
  },
  "option.step_by_step": {
    "en": "Step by step",
    "zh": "逐步引导"
  },
  "option.coaching": {
    "en": "Coaching",
    "zh": "教练式引导"
  },
  "option.inherit_story": {
    "en": "Inherit story language",
    "zh": "继承故事语言"
  },
  "option.prefer_player_language": {
    "en": "Prefer player language",
    "zh": "优先使用玩家语言"
  },
  "option.fixed": {
    "en": "Fixed language",
    "zh": "固定语言"
  },
  "option.provider_declaration": {
    "en": "Provider declaration",
    "zh": "提供方声明"
  },
  "option.clone_material": {
    "en": "Clone material",
    "zh": "克隆素材声明"
  },
  "option.https_url": {
    "en": "HTTPS URL",
    "zh": "HTTPS 地址"
  },
  "option.creator_upload_label": {
    "en": "Creator upload label",
    "zh": "创作者上传标记"
  },
  "option.opening": {
    "en": "Opening",
    "zh": "开场"
  },
  "option.care": {
    "en": "Care",
    "zh": "关怀"
  },
  "option.tease": {
    "en": "Teasing",
    "zh": "调侃"
  },
  "option.image": {
    "en": "Image",
    "zh": "图像"
  },
  "option.video": {
    "en": "Video",
    "zh": "视频"
  },
  "option.audio": {
    "en": "Audio",
    "zh": "音频"
  },
  "option.conversation": {
    "en": "Conversation",
    "zh": "对话"
  },
  "option.interactive_story": {
    "en": "Interactive story",
    "zh": "互动故事"
  },
  "option.both": {
    "en": "Both",
    "zh": "两者兼用"
  },
  "option.private": {
    "en": "Private",
    "zh": "私有"
  },
  "option.unlisted": {
    "en": "Unlisted",
    "zh": "不列入目录"
  },
  "option.public": {
    "en": "Public",
    "zh": "公开"
  },
  "status.initial": {
    "en": "Private reusable characters. Archive and erasure are separate actions.",
    "zh": "私有的可复用角色；归档与擦除是不同操作。"
  },
  "status.new": {
    "en": "New local character. Save it before adding a version to a story.",
    "zh": "已建立本地角色草稿，请先保存，再将精确版本采用到故事。"
  },
  "status.v2": {
    "en": "V2 local character draft. New author-only fields are not saved or used by the runtime yet.",
    "zh": "这是 V2 本地角色草稿；新增作者私有字段尚未保存，也尚未被运行时使用。"
  },
  "status.dirty": {
    "en": "Local character edits are not saved yet.",
    "zh": "角色的本地修改尚未保存。"
  },
  "status.disposed": {
    "en": "Character library session disposed.",
    "zh": "角色库会话已清理。"
  },
  "status.choose": {
    "en": "Choose an exact saved character version.",
    "zh": "请选择精确的已保存角色版本。"
  },
  "status.noMatches": {
    "en": "No matching private characters.",
    "zh": "没有匹配的私有角色。"
  },
  "status.erased": {
    "en": "This character body was erased. Its version metadata remains.",
    "zh": "该角色正文已被擦除，版本元数据仍然保留。"
  },
  "status.loaded": {
    "en": "Loaded an exact version. Later local edits are preserved.",
    "zh": "已加载精确版本；后续本地修改仍被保留。"
  },
  "status.erasedLoaded": {
    "en": "Erased version metadata loaded.",
    "zh": "已加载被擦除版本的元数据。"
  },
  "status.archivedLoaded": {
    "en": "Archived character: readable history, unavailable for new story adoption.",
    "zh": "该角色已归档：历史仍可读取，但不可新采用到故事。"
  },
  "status.savedLoaded": {
    "en": "Saved character loaded. Edits require its original strong tag.",
    "zh": "已加载已保存角色；编辑须绑定原精确版本标签。"
  },
  "status.numberIncomplete": {
    "en": "Complete the numeric field draft before saving.",
    "zh": "请先填写完整有效的数字草稿再保存。"
  },
  "status.connect": {
    "en": "Connect an author session before saving.",
    "zh": "请先连接作者会话再保存。"
  },
  "status.saving": {
    "en": "Saving the original character operation…",
    "zh": "正在保存角色原操作…"
  },
  "status.cannotResave": {
    "en": "This exact character body was erased. It cannot be saved again.",
    "zh": "该精确角色正文已被擦除，不能重新保存。"
  },
  "status.unknown": {
    "en": "The original character operation is unresolved. Inspect its receipt; no new write will be sent.",
    "zh": "角色原操作结果仍未决；请查询其回执，不会发送新的写入。"
  },
  "status.conflict": {
    "en": "The saved version changed. Refresh and explicitly adopt a baseline before another write.",
    "zh": "已保存版本发生变化。请刷新并明确采用工作基线，再进行下一次写入。"
  },
  "status.notLocated": {
    "en": "No original receipt was located. This is not proof of noncommit; the original remains unresolved.",
    "zh": "未找到原操作回执。这不能证明未提交；原操作结果仍未决。"
  },
  "status.committedErased": {
    "en": "Original character operation committed, and its body was erased.",
    "zh": "角色原操作已提交，且其正文已被擦除。"
  },
  "status.committed": {
    "en": "Original character operation committed. Exact version metadata is preserved.",
    "zh": "角色原操作已提交，精确版本元数据已保留。"
  },
  "status.metadataCommitted": {
    "en": "Original operation committed. Its metadata is known; read again to verify current body access.",
    "zh": "原操作已提交，元数据已确认；请重新读取以核验当前正文访问权限。"
  },
  "status.originalUnverified": {
    "en": "Original receipt could not be verified. {reason}",
    "zh": "无法核验原操作回执。{reason}"
  },
  "status.failure": {
    "en": "This character action could not be completed. Check the current state; if its outcome is unknown, only inspect the original operation.",
    "zh": "角色操作未能完成。请检查当前状态；若结果未知，仅查询原操作。"
  },
  "status.failureCode": {
    "en": "This character result could not be verified. Check the current state. Error code: {code}",
    "zh": "无法核验角色操作结果，请检查当前状态。错误码：{code}"
  },
  "status.invalidResponse": {
    "en": "The character response could not be verified, so its result was not applied.",
    "zh": "无法核验角色响应，因此未应用该结果。"
  },
  "status.invalidReceipt": {
    "en": "The original character receipt did not match its recorded identity; no result was applied.",
    "zh": "角色原操作回执与已记录身份不一致，未应用该结果。"
  },
  "status.fieldInvalid": {
    "en": "This character field cannot be edited in the current state.",
    "zh": "当前状态下无法编辑此角色字段。"
  },
  "status.numberInvalid": {
    "en": "This numeric draft could not be verified. Complete it before saving.",
    "zh": "无法核验该数字草稿，请填写完整有效的值再保存。"
  },
  "status.formatInvalid": {
    "en": "This character card format is not supported by the current editor.",
    "zh": "当前编辑器不支持此角色卡格式。"
  }
} as const satisfies StudioCatalog;
export type CharacterCopyKey=keyof typeof characterCatalog;
const options = {
  "active": "option.active",
  "archived": "option.archived",
  "all": "option.all",
  "available": "option.available",
  "erased": "option.erased",
  "idle": "option.idle",
  "local": "option.local",
  "saving": "option.saving",
  "unknown": "option.unknown",
  "saved": "option.saved",
  "conflict": "option.conflict",
  "rejected": "option.rejected",
  "disposed": "option.disposed",
  "character.create": "option.character.create",
  "character.update": "option.character.update",
  "character.archive": "option.character.archive",
  "text": "option.text",
  "integer": "option.integer",
  "boolean": "option.boolean",
  "unspecified": "option.unspecified",
  "warm": "option.warm",
  "professional": "option.professional",
  "playful": "option.playful",
  "gentle": "option.gentle",
  "direct": "option.direct",
  "custom": "option.custom",
  "brief": "option.brief",
  "balanced": "option.balanced",
  "detailed": "option.detailed",
  "step_by_step": "option.step_by_step",
  "coaching": "option.coaching",
  "inherit_story": "option.inherit_story",
  "prefer_player_language": "option.prefer_player_language",
  "fixed": "option.fixed",
  "provider_declaration": "option.provider_declaration",
  "clone_material": "option.clone_material",
  "https_url": "option.https_url",
  "creator_upload_label": "option.creator_upload_label",
  "opening": "option.opening",
  "care": "option.care",
  "tease": "option.tease",
  "image": "option.image",
  "video": "option.video",
  "audio": "option.audio",
  "conversation": "option.conversation",
  "interactive_story": "option.interactive_story",
  "both": "option.both",
  "private": "option.private",
  "unlisted": "option.unlisted",
  "public": "option.public"
} as const;
export function characterOptionKey(value:string):CharacterCopyKey{
 if(!Object.hasOwn(options,value))throw Error('Unknown character UI option.');
 return options[value as keyof typeof options];
}
const knownStatus = {
  "Imported character is a new local draft. Review it and save explicitly.": "import.adopted",
  "Private reusable characters. Archive and erasure are separate actions.": "status.initial",
  "New local character. Save it before adding a version to a story.": "status.new",
  "V2 local character draft. New author-only fields are not saved or used by the runtime yet.": "status.v2",
  "Base character preset V1 is a local draft. Save it as a new version; private declarations are not runtime permissions.": "status.basePreset",
  "Local character edits are not saved yet.": "status.dirty",
  "Character library session disposed.": "status.disposed",
  "Choose an exact saved character version.": "status.choose",
  "No matching private characters.": "status.noMatches",
  "This character body was erased. Its version metadata remains.": "status.erased",
  "Loaded an exact version. Later local edits are preserved.": "status.loaded",
  "Erased version metadata loaded.": "status.erasedLoaded",
  "Archived character: readable history, unavailable for new story adoption.": "status.archivedLoaded",
  "Saved character loaded. Edits require its original strong tag.": "status.savedLoaded",
  "Complete the numeric field draft before saving.": "status.numberIncomplete",
  "Connect an author session before saving.": "status.connect",
  "Saving the original character operation…": "status.saving",
  "This exact character body was erased. It cannot be saved again.": "status.cannotResave",
  "The original character operation is unresolved. Inspect its receipt; no new write will be sent.": "status.unknown",
  "The saved version changed. Refresh and explicitly adopt a baseline before another write.": "status.conflict",
  "No original receipt was located. This is not proof of noncommit; the original remains unresolved.": "status.notLocated",
  "Original character operation committed, and its body was erased.": "status.committedErased",
  "Original character operation committed. Exact version metadata is preserved.": "status.committed",
  "Original operation committed. Its metadata is known; read again to verify current body access.": "status.metadataCommitted",
  "Character library disposed": "status.disposed",
  "Character head identity mismatch": "status.invalidResponse",
  "Character history identity mismatch": "status.invalidResponse",
  "Character original receipt identity mismatch": "status.invalidReceipt",
  "Character receipt differs from the frozen request or predecessor": "status.invalidReceipt",
  "Character original receipt changed": "status.invalidReceipt",
  "Character original query returned a different immutable receipt": "status.invalidReceipt",
  "Character head moved backwards or changed the same version": "status.invalidResponse",
  "Unknown character card field.": "status.fieldInvalid",
  "Enable the full character card before editing this field.": "status.fieldInvalid",
  "The character format is not editable.": "status.fieldInvalid",
  "Invalid decimal comparison.": "status.numberInvalid",
  "Decimal comparison budget exceeded.": "status.numberInvalid",
  "Unsupported character card format.": "status.formatInvalid"
} as const;
function safeCharacterFailure(message:string,locale:StudioLocale):string{
 const code=message.match(/\bDREAMECHO_[A-Z0-9_]{1,96}\b/)?.[0];
 return code?translate(characterCatalog,locale,'status.failureCode',{code}):localizeStudioStatus(message,locale);
}
/** Only controller-owned status/error strings enter this exact gettext-style adapter. Not user data. */
export function localizeCharacterStatus(message:string,locale:StudioLocale):string{
 if(Object.hasOwn(knownStatus,message))return translate(characterCatalog,locale,knownStatus[message as keyof typeof knownStatus]);
 const prefix='Original receipt could not be verified. ';
 if(message.startsWith(prefix))return translate(characterCatalog,locale,'status.originalUnverified',{reason:safeCharacterFailure(message.slice(prefix.length),locale)});
 return safeCharacterFailure(message,locale);
}

const importCodes = {
  "REFERENCE_TARGET_MISSING": "import.code.REFERENCE_TARGET_MISSING",
  "LOCAL_KEY_COLLISION": "import.code.LOCAL_KEY_COLLISION",
  "SOURCE_PREVIEW_BUDGET_EXCEEDED": "import.code.SOURCE_PREVIEW_BUDGET_EXCEEDED",
  "JSON_INVALID_UTF8": "import.code.JSON_INVALID_UTF8",
  "JSON_INVALID_UNICODE_SCALAR": "import.code.JSON_INVALID_UNICODE_SCALAR",
  "JSON_INVALID_SYNTAX": "import.code.JSON_INVALID_SYNTAX",
  "JSON_OBJECT_REQUIRED": "import.code.JSON_OBJECT_REQUIRED",
  "DUPLICATE_JSON_KEY": "import.code.DUPLICATE_JSON_KEY",
  "DIAGNOSTIC_BUDGET_EXCEEDED": "import.code.DIAGNOSTIC_BUDGET_EXCEEDED",
  "FIELD_MAPPED": "import.code.FIELD_MAPPED",
  "EMPTY_VALUE_PRESERVED": "import.code.EMPTY_VALUE_PRESERVED",
  "EMPTY_SOURCE_CONTAINER": "import.code.EMPTY_SOURCE_CONTAINER",
  "UNKNOWN_SOURCE_FIELD": "import.code.UNKNOWN_SOURCE_FIELD",
  "SOURCE_SYSTEM_FIELD": "import.code.SOURCE_SYSTEM_FIELD",
  "STORY_SOURCE_ONLY": "import.code.STORY_SOURCE_ONLY",
  "TYPE_MISMATCH": "import.code.TYPE_MISMATCH",
  "TYPE_NULL_UNSUPPORTED": "import.code.TYPE_NULL_UNSUPPORTED",
  "INTEGER_TOKEN_REQUIRED": "import.code.INTEGER_TOKEN_REQUIRED",
  "INTEGER_RANGE": "import.code.INTEGER_RANGE",
  "ALIAS_CONFLICT": "import.code.ALIAS_CONFLICT",
  "FORMAT_AMBIGUOUS": "import.code.FORMAT_AMBIGUOUS",
  "TARGET_CONSTRAINT": "import.code.TARGET_CONSTRAINT",
  "TARGET_VALIDATION_FAILED": "import.code.TARGET_VALIDATION_FAILED",
  "TARGET_BODY_BUDGET_EXCEEDED": "import.code.TARGET_BODY_BUDGET_EXCEEDED",
  "TARGET_REQUEST_BUDGET_EXCEEDED": "import.code.TARGET_REQUEST_BUDGET_EXCEEDED",
  "HTTPS_LOCATOR_UNSUPPORTED": "import.code.HTTPS_LOCATOR_UNSUPPORTED",
  "INCOMPLETE_PROVIDER_DECLARATION": "import.code.INCOMPLETE_PROVIDER_DECLARATION",
  "SOURCE_IDENTIFIER_ONLY": "import.code.SOURCE_IDENTIFIER_ONLY",
  "DEFAULT_SAMPLE_AMBIGUOUS": "import.code.DEFAULT_SAMPLE_AMBIGUOUS",
  "DEFAULT_SAMPLE_NOT_FOUND": "import.code.DEFAULT_SAMPLE_NOT_FOUND",
  "CUSTOM_SAMPLE_REQUIRES_CHOICE": "import.code.CUSTOM_SAMPLE_REQUIRES_CHOICE",
  "REFERENCE_SLOT_EMPTY": "import.code.REFERENCE_SLOT_EMPTY",
  "USAGE_SCOPE_UNSUPPORTED": "import.code.USAGE_SCOPE_UNSUPPORTED",
  "VISIBILITY_INTENT_ONLY": "import.code.VISIBILITY_INTENT_ONLY",
  "IMPORT_PREVIEW_FAILED": "import.code.IMPORT_PREVIEW_FAILED",
  "IMPORT_FILE_READ_FAILED": "import.code.IMPORT_FILE_READ_FAILED",
  "IMPORT_FORMAT_REQUIRED": "import.code.IMPORT_FORMAT_REQUIRED",
  "IMPORT_ADOPTION_STALE": "import.code.IMPORT_ADOPTION_STALE"
} as const;
/** Finite trusted codes only; error messages and source text never become UI copy. */
export function characterImportCodeKey(code:string):CharacterCopyKey{return Object.hasOwn(importCodes,code)?importCodes[code as keyof typeof importCodes]:'import.code.IMPORT_PREVIEW_FAILED';}


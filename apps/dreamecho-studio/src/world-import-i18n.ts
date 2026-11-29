import {translate,type StudioLocale} from './i18n-core.ts';
import type {WorldImportState} from './world-import-session.ts';
export const worldImportCatalog={
 title:{en:'Import a text world draft',zh:'导入文字世界草稿'},
 localOnly:{en:'Local preview',zh:'仅本地预览'},
 intro:{en:'Choose a DreamEcho world JSON file or paste its definition. Review every field before using it as a new local world.',zh:'选择 DreamEcho 世界 JSON 文件，或粘贴世界定义。先逐项预览，再明确采用为一个新的本地世界。'},
 boundary:{en:'Saved versions stay unchanged. Media, knowledge sources and interactive options outside this text draft are blocked and explained; nothing is silently removed.',zh:'已保存版本保持原样。当前文字草稿不支持的媒体、知识来源和互动选项会被阻止并说明，不会静默清理。'},
 file:{en:'Choose a JSON file',zh:'选择 JSON 文件'},
 paste:{en:'Or paste a world definition',zh:'或粘贴世界定义'},
 budget:{en:'Up to 512 KiB of UTF-8 JSON. This preview makes no network requests and does not save.',zh:'最多 512 KiB UTF-8 JSON。预览不发送网络请求，也不会保存。'},
 preview:{en:'Preview fields',zh:'预览字段'},
 sample:{en:'Try a local example',zh:'试用本地示例'},
 clear:{en:'Clear import input',zh:'清空导入内容'},
 idle:{en:'Choose a file, paste JSON or try the local example.',zh:'请选择文件、粘贴 JSON，或试用本地示例。'},
 reading:{en:'Reading this local file…',zh:'正在读取本地文件…'},
 previewing:{en:'Checking the local world definition…',zh:'正在检查本地世界定义…'},
 ready:{en:'The text draft can be used locally. Review its fields first.',zh:'该文字草稿可以在本地采用，请先核对各字段。'},
 blocked:{en:'This draft cannot be adopted. Review the findings; no field was removed.',zh:'该草稿暂不能采用。请检查下方说明，没有字段被清理。'},
 stale:{en:'The editor or session changed. Preview again before adopting.',zh:'编辑器或会话已变化，请重新预览后再采用。'},
 editorBlocked:{en:'Finish the current save or original-operation inspection, and resolve invalid field edits before importing.',zh:'请先完成当前保存或原操作核验，并处理无效字段，再进行导入。'},
 sourceTooLarge:{en:'The input exceeds the preview limit. Use a smaller complete file; nothing was truncated.',zh:'内容超过预览上限。请使用较小的完整文件，没有进行截断。'},
 fileFailed:{en:'The local file could not be read. Select it again.',zh:'无法读取本地文件，请重新选择。'},
 invalid:{en:'This input could not be previewed safely. Check the complete JSON and the details below.',zh:'无法安全预览该内容，请检查完整 JSON 和下方详情。'},
 details:{en:'Rejection details',zh:'查看阻止原因'},
 sourceDetails:{en:'Source details',zh:'查看来源信息'},
 fileName:{en:'File',zh:'文件'},
 bytes:{en:'UTF-8 bytes',zh:'UTF-8 字节数'},
 hash:{en:'Source fingerprint',zh:'来源指纹'},
 summary:{en:'World preview',zh:'世界预览'},
 storyTitle:{en:'Title',zh:'标题'},
 synopsis:{en:'Synopsis',zh:'简介'},
 characters:{en:'Characters',zh:'角色数'},
 scenes:{en:'Scenes',zh:'场景数'},
 sourceLanguage:{en:'Source language when saved',zh:'保存时的作品来源语言'},
 english:{en:'English (United States)',zh:'英语（美国）'},
 chinese:{en:'Chinese (Simplified, China)',zh:'简体中文（中国）'},
 languageNote:{en:'This labels the saved source. It does not translate the imported text.',zh:'该选项标记保存的作品语言，不会翻译导入原文。'},
 adopt:{en:'Use as a new local world',zh:'采用为新的本地世界'},
 adoptNote:{en:'Only the local editor is replaced. Use the existing Save action to create a new private world; this does not update the old saved world.',zh:'仅替换本地编辑器。之后使用现有保存操作创建新的私有世界，不会更新旧世界版本。'},
 discardTitle:{en:'Replace unsaved local edits?',zh:'替换尚未保存的本地内容？'},
 discardBody:{en:'Your current unsaved world edits will be discarded. Saved worlds and library characters stay in Core.',zh:'当前世界未保存的本地编辑将被舍弃。Core 中已保存的世界和角色库不会改变。'},
 keep:{en:'Keep current edits',zh:'保留当前编辑'},
 discard:{en:'Discard unsaved edits and use this world',zh:'舍弃未保存编辑并采用该世界'},
 trialLimit:{en:'Earlier saved formats require two present characters; V5 with story settings supports 2–10 catalog characters and 1–50 scenes, each with at least one present character. Core checks the exact saved version and its presentation requirements before granting access.',zh:'早期保存格式要求两名角色在场；带故事设置的 V5 支持 2–10 名目录角色、1–50 个场景，每个场景至少一名角色在场。Core 会在授权前核对确切保存版本及其呈现要求。'}
} as const;
export function worldImportStatusKey(state:WorldImportState):keyof typeof worldImportCatalog{
 if(state.code==='EDITOR_CHANGED'||state.phase==='stale'||state.phase==='disposed')return 'stale';
 if(state.code==='EDITOR_BLOCKED')return 'editorBlocked';
 if(state.code==='SOURCE_PREVIEW_BUDGET_EXCEEDED'||state.code==='DIAGNOSTIC_BUDGET_EXCEEDED')return 'sourceTooLarge';
 if(state.code==='FILE_READ_FAILED')return 'fileFailed';
 if(state.code==='PREVIEW_BLOCKED')return 'blocked';
 if(state.code)return 'invalid';
 return state.phase==='reading'?'reading':state.phase==='previewing'?'previewing':state.phase==='ready'?'ready':'idle';
}
export const worldImportText=(locale:StudioLocale,key:keyof typeof worldImportCatalog)=>translate(worldImportCatalog,locale,key);

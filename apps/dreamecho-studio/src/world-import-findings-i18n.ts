import {translate,type StudioCatalog,type StudioLocale} from './i18n-core.ts';

export const worldImportFindingsCatalog={
 title:{en:'Import findings',zh:'导入诊断'},
 total:{en:'Total',zh:'总数'},mapped:{en:'Mapped',zh:'已映射'},unsupported:{en:'Unsupported',zh:'不支持'},error:{en:'Error',zh:'错误'},
 filters:{en:'Filter findings',zh:'筛选诊断'},all:{en:'All',zh:'全部'},problems:{en:'Problems',zh:'仅问题'},
 pointer:{en:'Source pointer',zh:'来源路径'},root:{en:'Document root',zh:'文档根节点'},raw:{en:'Original JSON value',zh:'原始 JSON 值'},targets:{en:'Target fields',zh:'目标字段'},noTargets:{en:'No target fields',zh:'没有目标字段'},code:{en:'Diagnostic code',zh:'诊断码'},
 showing:{en:'Showing {start}–{end} of {total}',zh:'显示 {start}–{end} 项，共 {total} 项'},page:{en:'Page {page} of {pages}',zh:'第 {page} 页，共 {pages} 页'},pages:{en:'Finding pages',zh:'诊断分页'},previous:{en:'Previous page',zh:'上一页'},next:{en:'Next page',zh:'下一页'},
 empty:{en:'No findings.',zh:'没有诊断项。'},noProblems:{en:'No problem findings.',zh:'没有问题项。'},
 exceeded:{en:'This report exceeds the 512-item display limit. Generate a new bounded preview; no partial report is shown.',zh:'此报告超出 512 项显示上限。请重新生成符合限制的预览；这里不会显示不完整的报告。'},
 mappedDetail:{en:'Mapped without changes',zh:'原样映射'},unknownField:{en:'Unknown field; adoption is blocked',zh:'未知字段，暂不可采用'},typeMismatch:{en:'Value has the wrong JSON type',zh:'字段的 JSON 类型不符'},nullUnsupported:{en:'Null is not supported for this field',zh:'此字段不支持 null'},constraint:{en:'Value is outside the allowed range or format',zh:'数值或格式不符合要求'},integerToken:{en:'A JSON integer token is required',zh:'需要 JSON 整数字面量'},integerRange:{en:'Integer is outside the safe supported range',zh:'整数超出安全支持范围'},invalidTarget:{en:'World definition or references need correction',zh:'世界定义或引用需要修正'},format:{en:'A raw DreamEcho world definition is required',zh:'需要原始 DreamEcho 世界定义'},privateSlice:{en:'Outside the current private text draft support',zh:'超出当前私有文字草稿支持范围'},noCode:{en:'No diagnostic code',zh:'无诊断码'},additional:{en:'Additional diagnostic',zh:'其他诊断'},
} as const satisfies StudioCatalog;

const codeKeys={FIELD_MAPPED:'mappedDetail',UNKNOWN_SOURCE_FIELD:'unknownField',TYPE_MISMATCH:'typeMismatch',TYPE_NULL_UNSUPPORTED:'nullUnsupported',TARGET_CONSTRAINT:'constraint',INTEGER_TOKEN_REQUIRED:'integerToken',INTEGER_RANGE:'integerRange',TARGET_VALIDATION_FAILED:'invalidTarget',FORMAT_AMBIGUOUS:'format',PRIVATE_SLICE_UNSUPPORTED:'privateSlice'} as const;
export function worldImportFindingCodeText(locale:StudioLocale,code:string|null):string {
 const key=code===null?'noCode':Object.hasOwn(codeKeys,code)?codeKeys[code as keyof typeof codeKeys]:'additional';
 return translate(worldImportFindingsCatalog,locale,key);
}

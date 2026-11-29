import type {ContentChoiceTemplateV1}from '../../dreamecho-sdk-typescript/generated/types.ts';
export type ContentChoiceLabelIssue='label_required'|'label_length'|'label_unicode';
export function contentChoiceLabelIssue(value:string):ContentChoiceLabelIssue|null {
 if(/[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/u.test(value))return'label_unicode';
 if(!value.replace(/\p{White_Space}/gu,''))return'label_required';
 return [...value].length>512?'label_length':null;
}
function invalid():never{throw Error('Invalid authored choice definition');}
function closed(value:unknown,fields:readonly string[]):Record<string,unknown>{if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype||Object.keys(value).length!==fields.length||fields.some(f=>!Object.hasOwn(value,f)))invalid();return value as Record<string,unknown>;}
const typed=(value:unknown,kind:string):value is string=>typeof value==='string'&&new RegExp('^de_'+kind+'_[0-9a-hjkmnp-tv-z]{26}$(?![\\s\\S])').test(value);
/** Closed author data only. Runtime availability, source rights and private topology remain Core-owned. */
export function validateContentAuthoredChoices(value:unknown):readonly ContentChoiceTemplateV1[]{
 if(!Array.isArray(value)||value.length>1)invalid();const decisions=new Set<string>(),options=new Set<string>();
 for(const item of value){const c=closed(item,['schemaVersion','decisionPointId','options']);if(c.schemaVersion!=='1'||!typed(c.decisionPointId,'decisionpoint')||decisions.has(c.decisionPointId)||!Array.isArray(c.options)||c.options.length<2||c.options.length>4)invalid();decisions.add(c.decisionPointId);
  for(const raw of c.options){const o=closed(raw,['optionId','label']);if(!typed(o.optionId,'option')||options.has(o.optionId)||typeof o.label!=='string'||contentChoiceLabelIssue(o.label)!==null)invalid();options.add(o.optionId);}
 }
 return value as unknown as readonly ContentChoiceTemplateV1[];
}

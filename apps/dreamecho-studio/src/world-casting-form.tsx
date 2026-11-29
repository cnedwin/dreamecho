import {useStudioI18n} from './i18n.tsx';
import {mainCatalog} from './main-i18n.ts';
import { useEffect, useId, useRef, useState } from 'react';
import type { CharacterCastingV1 } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { newWorldCasting, parseWorldRelationshipDraft } from './world-authoring.ts';

type Props={value:CharacterCastingV1|undefined;disabled:boolean;onChange:(value:CharacterCastingV1|undefined)=>void;onInvalid:(id:string,invalid:boolean)=>void};
const textFields=[['identity','世界内身份',2000],['motivation','动机',4000],['relationships','人物关系设定',4000],['secret','该角色的秘密',4000],['knownFactsDeclaration','初始认知声明',4000]] as const;
function RelationshipStart({value,disabled,onChange,onInvalid}:{value:number;disabled:boolean;onChange:(value:number)=>void;onInvalid:(id:string,invalid:boolean)=>void}){
 const {t}=useStudioI18n(mainCatalog);
 const id=useId();const [raw,setRaw]=useState(String(value));const clear=useRef(onInvalid);clear.current=onInvalid;
 useEffect(()=>{if(parseWorldRelationshipDraft(raw)!==value){setRaw(String(value));clear.current(id,false);}},[value]);
 useEffect(()=>()=>clear.current(id,false),[id]);
 const invalid=parseWorldRelationshipDraft(raw)===null;
 return <label htmlFor={id}>{t("初始关系倾向（−100 到 100）")}<input id={id} disabled={disabled} type="text" inputMode="numeric" maxLength={8} value={raw} aria-invalid={invalid} onChange={event=>{const next=event.target.value;setRaw(next);const parsed=parseWorldRelationshipDraft(next);onInvalid(id,parsed===null);if(parsed!==null)onChange(parsed);}}/><small>{invalid?t("请填完整的 −100 到 100 整数后再保存。"):t("作者设定的起点，保存不会修改玩家当前的关系数值。")}</small></label>;
}
/** Typed author-only data. This component has no Runtime, media or publication side effect. */
export function WorldCastingForm({value,disabled,onChange,onInvalid}:Props){
 const {t}=useStudioI18n(mainCatalog);
 if(!value)return <section className="world-casting"><h3>{t("世界内角色设定")}</h3><p>{t("身份、动机、秘密和初始关系独立于角色库版本，只保存在当前世界中。")}</p><button disabled={disabled} onClick={()=>onChange(newWorldCasting())}>{t("添加世界内设定")}</button></section>;
 const patch=(next:Partial<CharacterCastingV1>)=>onChange({...value,...next});
 return <fieldset disabled={disabled} className="world-casting"><legend>{t("世界内角色设定 · 仅作者")}</legend><p>{t("这些创作资料尚未接入 AI 认知。当前公开试演不支持带有本组设定的世界，会明确提示不支持。")}</p><label><input type="checkbox" checked={value.displayColor!==null} onChange={event=>patch({displayColor:event.target.checked?'#808080':null})}/>{t("设置角色显示颜色")}</label>{value.displayColor!==null&&<label>{t("显示颜色（#RRGGBB）")}<input type="text" maxLength={7} placeholder="#808080" value={value.displayColor} onChange={event=>patch({displayColor:event.target.value})}/></label>}{textFields.map(([key,label,limit])=><label key={key}>{t(label)}<textarea rows={key==='secret'||key==='knownFactsDeclaration'?4:3} maxLength={limit*2} value={value[key]} onChange={event=>patch({[key]:event.target.value})}/><small>{t('{count} / {maximum} characters',{count:[...value[key]].length,maximum:limit})}</small></label>)}<RelationshipStart value={value.initialRelationship.favorability} disabled={disabled} onInvalid={onInvalid} onChange={favorability=>patch({initialRelationship:{...value.initialRelationship,favorability}})}/><label>{t("初始关系说明")}<textarea rows={3} maxLength={4000} value={value.initialRelationship.summary} onChange={event=>patch({initialRelationship:{...value.initialRelationship,summary:event.target.value}})}/></label><p>{t("角色是否在场，请在 Scenes 中为各个场景勾选；此处不建立重复的在场状态。")}</p><button type="button" onClick={()=>onChange(undefined)}>{t("移除本世界的私有设定")}</button></fieldset>;
}

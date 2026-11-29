import {useEffect,useId,useRef,useState} from 'react';
import type {CharacterAssetDefinition} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {isFullCharacterCard,newCardFieldValue,enableCardFieldValue,parseCardNumber,type CardField,type CardPath} from './character-card-editor.ts';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog,characterOptionKey,type CharacterCopyKey} from './character-i18n.ts';

export type CharacterCardFormProps=Readonly<{definition:CharacterAssetDefinition;disabled:boolean;onChange:(path:CardPath,value:unknown)=>void;onInvalid:(id:string,invalid:boolean)=>void;onRawEdit:()=>void}>;
type FieldProps=CharacterCardFormProps&Readonly<{field:CardField;value:unknown;path:CardPath}>;
function choices(field:Extract<CardField,{kind:'reference'}>,definition:CharacterAssetDefinition):ReadonlyArray<Readonly<{key:string;label:string}>>{
 if(!isFullCharacterCard(definition))return [];
 if(field.source==='materials')return definition.media.materials.filter(item=>!field.materialKind||item.kind===field.materialKind).map(item=>({key:item.key,label:item.label||item.key}));
 if(field.source==='openings')return definition.portrayal.openings.map(item=>({key:item.key,label:item.label||item.key}));
 return definition.media.voice.samples.map(item=>({key:item.key,label:item.label||item.key}));
}
function NumericField(props:FieldProps&{field:Extract<CardField,{kind:'number'}>}){
 const {t}=useStudioI18n(characterCatalog);const {field,value,path,onChange,onInvalid,onRawEdit}=props;const id=useId();const [raw,setRaw]=useState(String(value));const invalid=parseCardNumber(raw,field)===null;const cleanup=useRef(onInvalid);cleanup.current=onInvalid;
 useEffect(()=>{setRaw(String(value));cleanup.current(id,false);},[value,id]);
 useEffect(()=>()=>cleanup.current(id,false),[id]);
 return <label htmlFor={id}>{t(field.label as CharacterCopyKey)}<input id={id} inputMode={field.integer?'numeric':'decimal'} maxLength={128} value={raw} aria-invalid={invalid} aria-describedby={id+'-range'} onChange={event=>{const text=event.target.value;setRaw(text);const parsed=parseCardNumber(text,field);onInvalid(id,parsed===null);if(parsed===null)onRawEdit();else onChange(path,parsed);}}/><small id={id+'-range'}>{t('field.numberRange',{kind:t(field.integer?'field.integer':'field.decimal'),minimum:field.minimum,maximum:field.maximum})}{invalid?' '+t('field.incompleteNumber'):''}</small></label>;
}
function ArrayField(props:FieldProps&{field:Extract<CardField,{kind:'array'}>}){
 const {t}=useStudioI18n(characterCatalog);const {field,value,path,onChange}=props;const items=Array.isArray(value)?value:[];const keys=useRef<number[]>([]),nextKey=useRef(0);
 const uniqueValues=field.uniqueBy?items.map(item=>(item as Record<string,unknown>)?.[field.uniqueBy!]):[];const duplicated=field.uniqueBy!==undefined&&new Set(uniqueValues).size!==uniqueValues.length;
 while(keys.current.length<items.length)keys.current.push(nextKey.current++);if(keys.current.length>items.length)keys.current.length=items.length;
 return <fieldset className="character-card-array"><legend>{t('field.arrayCount',{label:t(field.label as CharacterCopyKey),current:items.length,maximum:field.maximum})}</legend>
  {items.map((item,index)=><div className="character-card-row" key={keys.current[index]}><CardFieldControl {...props} field={field.item} value={item} path={[...path,index]}/><button type="button" onClick={()=>{keys.current.splice(index,1);onChange(path,items.filter((_,i)=>i!==index));}}>{t('field.removeItem',{index:index+1,label:t(field.item.label as CharacterCopyKey)})}</button></div>)}
  <button type="button" disabled={props.disabled||items.length>=field.maximum} onClick={()=>{keys.current.push(nextKey.current++);onChange(path,[...items,newCardFieldValue(field.item)]);}}>{t('field.addItem',{label:t(field.item.label as CharacterCopyKey)})}</button>
  {duplicated&&<p role="status">{t('field.uniqueStyleKeys')}</p>}
 </fieldset>;
}
export function CardFieldControl(props:FieldProps){
 const {t}=useStudioI18n(characterCatalog);const {field,value,path,onChange}=props;const id=useId();
 if('nullable'in field&&field.nullable)return <fieldset><legend>{t(field.label as CharacterCopyKey)}</legend><label className="character-card-toggle"><input type="checkbox" checked={value!==null} onChange={event=>onChange(path,event.target.checked?enableCardFieldValue(field):null)}/>{t('field.record')}</label>{value!==null&&<CardFieldControl {...props} field={{...field,nullable:false} as CardField}/>}</fieldset>;
 switch(field.kind){
  case 'text':{const text=typeof value==='string'?value:'';const attributes={id,value:text,maxLength:field.maximum*2,onChange:(event:React.ChangeEvent<HTMLInputElement|HTMLTextAreaElement>)=>onChange(path,event.target.value)};return <label htmlFor={id}>{t(field.label as CharacterCopyKey)}<small>{t('field.scalarCount',{current:[...text].length,maximum:field.maximum})}</small>{field.multiline?<textarea {...attributes} rows={field.maximum>4000?5:3}/>:<input {...attributes}/>}</label>;}
  case 'number':return <NumericField {...props} field={field}/>;
  case 'boolean':return <label className="character-card-toggle" htmlFor={id}><input id={id} type="checkbox" checked={value===true} onChange={event=>onChange(path,event.target.checked)}/>{t(field.label as CharacterCopyKey)}</label>;
  case 'literal':return <p className="muted">{t('field.literal',{label:t(field.label as CharacterCopyKey),value:String(value)})}</p>;
  case 'select':return <label htmlFor={id}>{t(field.label as CharacterCopyKey)}<select id={id} value={String(value)} onChange={event=>onChange(path,event.target.value)}>{field.options.map(option=><option key={option} value={option}>{t(characterOptionKey(option))}</option>)}</select></label>;
  case 'reference':{const options=choices(field,props.definition);const selected=value===null?'':String(value);const missing=selected!==''&&!options.some(item=>item.key===selected);return <label htmlFor={id}>{t(field.label as CharacterCopyKey)}<select id={id} value={selected} onChange={event=>onChange(path,event.target.value===''&&field.nullable?null:event.target.value)}><option value="">{t(field.nullable?'field.notSet':'field.chooseReference')}</option>{missing&&<option value={selected}>{t('field.referenceMissing',{key:selected})}</option>}{options.map(item=><option value={item.key} key={item.key}>{item.label} · {item.key}</option>)}</select>{missing&&<small role="status">{t('field.referenceFix')}</small>}</label>;}
  case 'object':{const fields=value as Record<string,unknown>;return <fieldset><legend>{t(field.label as CharacterCopyKey)}</legend>{Object.entries(field.fields).map(([name,item])=><CardFieldControl {...props} key={name} field={item} value={fields?.[name]} path={[...path,name]}/>)}</fieldset>;}
  case 'union':{const current=value as Record<string,unknown>;const kind=String(current.kind);return <fieldset><legend>{t(field.label as CharacterCopyKey)}</legend><label htmlFor={id}>{t('field.declarationType')}<select id={id} value={kind} onChange={event=>{const next=event.target.value;onChange(path,{kind:next,...Object.fromEntries(Object.entries(field.variants[next]!).map(([name,item])=>[name,newCardFieldValue(item)]))});}}>{Object.keys(field.variants).map(option=><option key={option} value={option}>{t(characterOptionKey(option))}</option>)}</select></label>{Object.entries(field.variants[kind]??{}).map(([name,item])=><CardFieldControl {...props} key={kind+'.'+name} field={item} value={current[name]} path={[...path,name]}/>)}</fieldset>;}
  case 'array':return <ArrayField {...props} field={field}/>;
 }
}
export function CardSectionFields({fields,...props}:CharacterCardFormProps&{fields:Readonly<Record<string,CardField>>}){
 return <fieldset className="character-card-fields" disabled={props.disabled}>{Object.entries(fields).map(([name,field])=><CardFieldControl {...props} key={name} field={field} value={(props.definition as unknown as Record<string,unknown>)[name]} path={[name]}/>)}</fieldset>;
}

import {useEffect,useId,useRef,useState}from 'react';
import type {ContentDefinition}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {useStudioI18n}from './i18n.tsx';
import {worldChoicesCatalog}from './world-choices-i18n.ts';
import {addWorldAuthoredChoice,addWorldAuthoredChoiceOption,canAddWorldAuthoredChoice,removeWorldAuthoredChoice,removeWorldAuthoredChoiceOption,setWorldAuthoredChoiceLabel,worldAuthoredChoiceIssues}from './world-choices.ts';
import './world-choices.css';
import {WorldSceneTransitionPanel}from './world-scene-transition-panel.tsx';
import {WorldPublicConsequencePanel}from './world-public-consequence-panel.tsx';
type Props={definition:ContentDefinition;disabled:boolean;onChange:(next:ContentDefinition)=>void};
type Context=Readonly<{definition:ContentDefinition;disabled:boolean}>;
type Removal=Readonly<{context:Context;sceneId:string}>;
export function resolveWorldChoiceRemoval(request:Removal|null,current:Context):ContentDefinition|null {
 if(!request||request.context!==current||current.disabled)return null;
 try{return removeWorldAuthoredChoice(current.definition,request.sceneId);}catch{return null;}
}
export function WorldChoicesPanel({definition,disabled,onChange}:Props){
 const {t,locale}=useStudioI18n(worldChoicesCatalog),id=useId();
 const context=useRef<Context>({definition,disabled});if(context.current.definition!==definition||context.current.disabled!==disabled)context.current={definition,disabled};
 const current=context.current,latest=useRef(onChange);latest.current=onChange;
 const mounted=useRef(true),pending=useRef<Removal|null>(null);const[removal,setRemoval]=useState<Removal|null>(null);
 useEffect(()=>{pending.current=null;setRemoval(null);},[current]);
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;pending.current=null;};},[]);
 const publish=(next:ContentDefinition)=>{if(mounted.current&&context.current===current&&!disabled&&next!==definition)latest.current(next);};
 const issues=worldAuthoredChoiceIssues(definition),choices=definition.scenes.filter(s=>!!s.authoredChoices?.length);
 const scene=choices[0]??definition.scenes[0],choice=scene?.authoredChoices?.[0];
 const canAdd=!!scene&&!choice&&canAddWorldAuthoredChoice(definition,scene.sceneId);
 const structural=issues.some(i=>['invalid_shape','invalid_identity','duplicate_identity'].includes(i.code));
 const displayed=removal?.context===current&&!disabled?removal:null;
 return<section className="world-choices" aria-labelledby={`${id}-title`}><h3 id={`${id}-title`}>{t('title')}</h3><p>{t('introduction')}</p>
  <fieldset disabled={disabled} className="world-choices-fields">
   {!choice?<><p className="world-choice-note">{t('scope')}</p><button type="button" disabled={disabled||!canAdd} onClick={()=>{if(scene)publish(addWorldAuthoredChoice(definition,scene.sceneId,locale));}}>{t('add')}</button></>:<>
    <div className="world-choice-identity"><span>{t('decisionId')}</span><code>{choice.decisionPointId}</code></div>
    {choice.options.map((option,index)=>{const path=`scenes.${definition.scenes.indexOf(scene!)}.authoredChoices.0.options.${index}.label`,errors=issues.filter(i=>i.path===path);return<div className="world-choice-option" key={option.optionId}><label htmlFor={`${id}-${option.optionId}`}>{t('option',{number:index+1})}</label><textarea id={`${id}-${option.optionId}`} rows={2} value={option.label} disabled={disabled||structural} aria-invalid={errors.length?true:undefined} aria-describedby={`${id}-${option.optionId}-help`} onChange={event=>publish(setWorldAuthoredChoiceLabel(definition,scene!.sceneId,option.optionId,event.target.value))}/><div id={`${id}-${option.optionId}-help`} className="world-choice-note">{t('count',{count:[...option.label].length})}{errors.map(error=><p role="alert" key={error.code}>{t(error.code)}</p>)}</div><div className="world-choice-identity"><span>{t('optionId')}</span><code>{option.optionId}</code></div><button type="button" disabled={disabled||structural||choice.options.length<=2} onClick={()=>publish(removeWorldAuthoredChoiceOption(definition,scene!.sceneId,option.optionId))}>{t('removeOption',{number:index+1})}</button></div>;})}
    <WorldPublicConsequencePanel definition={definition} disabled={disabled||structural} onChange={publish}/>
    <WorldSceneTransitionPanel definition={definition} disabled={disabled||structural} onChange={publish}/>
    <p className="world-choice-note">{t('keepTwo')}</p><div className="world-choice-actions"><button type="button" disabled={disabled||structural||choice.options.length>=4} onClick={()=>publish(addWorldAuthoredChoiceOption(definition,scene!.sceneId,locale))}>{t('addOption')}</button><button type="button" disabled={disabled||structural||!!definition.entrySceneId} onClick={()=>{if(!mounted.current||context.current!==current||disabled)return;const request={context:current,sceneId:scene!.sceneId};pending.current=request;setRemoval(request);}}>{t('remove')}</button></div>
   </>}
   {issues.filter(issue=>!issue.path.endsWith('.label')).map((issue,index)=><p role="alert" key={index}>{t(issue.code)}</p>)}
   {displayed&&<section className="world-choice-confirm" aria-labelledby={`${id}-remove-title`}><h4 id={`${id}-remove-title`}>{t('removeTitle')}</h4><p>{t('removeDescription')}</p><div className="world-choice-actions"><button type="button" onClick={()=>{if(pending.current!==displayed)return;const next=resolveWorldChoiceRemoval(displayed,context.current);pending.current=null;setRemoval(null);if(next)publish(next);}}>{t('confirmRemove')}</button><button type="button" onClick={()=>{pending.current=null;setRemoval(null);}}>{t('cancel')}</button></div></section>}
  </fieldset><p className="world-choice-note">{t('localOnly')}</p>
 </section>;
}
